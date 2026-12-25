package nexus

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// An accumulator a recursion threads through itself: a visited set, a memo or a counter that one walk hands
// from each call to the next, so a node reached twice is handled once or every subquery claims its own alias.
// Writing into it is the walk's own bookkeeping, not a write into a caller's data, when the walk owns it: the
// function is on a cycle of calls, every call on the cycle passes the value on as it came in, and the value is
// made fresh where the cycle is entered. nexus/correctness-no-caller-data-mutation declines a write through such
// a parameter, and keeps reporting one where any of the three can't be shown.

// correctnessNoCallerDataMutationAccumulatorOf says whether a parameter is an accumulator its function's
// recursion owns, and answers with the note key the decline is counted under: the function, the parameter and
// the file. All three must hold:
//
//  1. The function is on a cycle of calls the file resolves by symbol, itself or through partners that call
//     it back. A call through a function value, a callback the checker can't tie to a declaration, is no edge,
//     so a recursion through one is no cycle.
//  2. Every call from one function of the cycle to another passes the value on as the binding it came in as,
//     at one position per function, and no function of the cycle reassigns it.
//  3. The value is fresh where the cycle is entered. Each call into the cycle from outside it passes a value
//     made for it: a `new` expression, an object or array literal, or a `const` the calling function declares
//     with one. A call that leaves the argument out takes the parameter's default, which must be such a value.
//     Where callers can't all be seen, a function exported or handed on as a value, or a method that is neither
//     `private` nor `#`, the parameter's own fresh default is what makes the value fresh, as the ruling has it.
func correctnessNoCallerDataMutationAccumulatorOf(
	ruleContext rule.Context,
	program rule.Program,
	parameter *ast.Symbol,
) (string, bool) {
	declaration := correctnessNoCallerDataMutationParameterOf(ruleContext, parameter)
	if declaration == nil || declaration.Kind != ast.KindParameter || declaration.Parent == nil ||
		!callerDataMutationIsNamedFunction(declaration.Parent) {
		return "", false
	}
	function := declaration.Parent
	graph := callerDataMutationCallGraphOf(ruleContext, program)
	members := graph.cycle(function)
	if members == nil {
		return "", false
	}
	// The accumulators of each cycle, by its first member.
	known := rule.Cached(ruleContext.FileCache, "nexus/correctness-no-caller-data-mutation/accumulators",
		func() map[*ast.Node]map[*ast.Node]bool { return map[*ast.Node]map[*ast.Node]bool{} })
	accumulators, isKnown := known[members[0]]
	if !isKnown {
		accumulators = callerDataMutationAccumulatorsOf(ruleContext, graph, members)
		known[members[0]] = accumulators
	}
	if !accumulators[declaration] {
		return "", false
	}
	name := "default"
	if function.Name() != nil {
		// As it's written, since a method's name may stand in brackets, `['visit']`, and has no text of its own then.
		name = rule.TokenSpelling(function.Name())
	}
	return "accumulator " + name + "(" + parameter.Name() + ") in " +
		ruleContext.SourceFile.FileName().AsString(), true
}

// callerDataMutationAccumulatorsOf is every parameter of a cycle's functions that is an accumulator the cycle owns.
//
// Starting from the first member's parameters finds them all. Every call on the cycle passes an accumulator on, so
// following those calls from any member goes through all of them, the first among them, and finds one position in
// each. Followed from there it finds the same positions. So the calls of a cycle are gone through once for each
// parameter of one function, however many of its parameters are asked about.
func callerDataMutationAccumulatorsOf(
	ruleContext rule.Context,
	graph *callerDataMutationCallGraph,
	members []*ast.Node,
) map[*ast.Node]bool {
	accumulators := map[*ast.Node]bool{}
	for position := range members[0].Parameters() {
		positions, isPassedOn := callerDataMutationPositionsOnCycle(ruleContext, graph, members, position)
		if !isPassedOn || slices.ContainsFunc(members, func(member *ast.Node) bool {
			return !callerDataMutationIsFreshWhereEntered(ruleContext, graph, members, member, positions[member])
		}) {
			continue
		}
		for member, at := range positions {
			accumulators[member.Parameters()[at]] = true
		}
	}
	return accumulators
}

// callerDataMutationPositionsOnCycle is where each function of the cycle takes the accumulator, read from the
// calls between them, starting from the first at position. False where a call on the cycle doesn't pass the
// binding on, passes it at two positions into one function, passes it after a spread, or where a function of
// the cycle reassigns it or takes it by a pattern.
//
// Mutates: graph the calls followed are counted there
func callerDataMutationPositionsOnCycle(
	ruleContext rule.Context,
	graph *callerDataMutationCallGraph,
	members []*ast.Node,
	position int,
) (map[*ast.Node]int, bool) {
	positions := map[*ast.Node]int{members[0]: position}
	pending := []*ast.Node{members[0]}
	for len(pending) > 0 {
		member := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		parameters := member.Parameters()
		at := positions[member]
		if at < 0 || at >= len(parameters) {
			return nil, false
		}
		parameter := parameters[at]
		if parameter.Name() == nil || parameter.Name().Kind != ast.KindIdentifier ||
			parameter.AsParameterDeclaration().DotDotDotToken != nil {
			return nil, false
		}
		symbol := ruleContext.TypeChecker.GetSymbolAtLocation(parameter.Name())
		if symbol == nil || correctnessNoCallerDataMutationIsReassigned(ruleContext, symbol) {
			return nil, false
		}
		for _, call := range graph.calls[member] {
			callee := graph.callee[call]
			if !graph.isOn(members, callee) {
				continue
			}
			graph.followed++
			passed := callerDataMutationArgumentPosition(ruleContext, call, symbol)
			if passed < 0 {
				return nil, false
			}
			if known, seen := positions[callee]; seen {
				if known != passed {
					return nil, false
				}
				continue
			}
			positions[callee] = passed
			pending = append(pending, callee)
		}
	}
	return positions, len(positions) == len(members)
}

// callerDataMutationArgumentPosition is the position a call passes a binding at, the binding itself rather than
// anything made from it, or -1 where it passes it nowhere, more than once, or after a spread that hides where it
// lands.
func callerDataMutationArgumentPosition(ruleContext rule.Context, call *ast.Node, symbol *ast.Symbol) int {
	arguments := call.AsCallExpression().Arguments
	if arguments == nil {
		return -1
	}
	found := -1
	spread := false
	for index, argument := range arguments.Nodes {
		if argument.Kind == ast.KindSpreadElement {
			spread = true
			continue
		}
		written := ast.SkipParentheses(argument)
		if written.Kind != ast.KindIdentifier || ruleContext.TypeChecker.GetSymbolAtLocation(written) != symbol {
			continue
		}
		if found >= 0 || spread {
			return -1
		}
		found = index
	}
	return found
}

// callerDataMutationIsFreshWhereEntered says whether every way into the cycle at member hands it a value made
// for it, at position.
func callerDataMutationIsFreshWhereEntered(
	ruleContext rule.Context,
	graph *callerDataMutationCallGraph,
	members []*ast.Node,
	member *ast.Node,
	position int,
) bool {
	parameter := member.Parameters()[position]
	freshDefault := parameter.Initializer() != nil && callerDataMutationIsFreshValue(parameter.Initializer())
	if !freshDefault && (graph.escapes[member] || graph.listed[member] || len(graph.runs[member]) != 0 ||
		graph.exported[member] || callerDataMutationIsCallableFromElsewhere(member)) {
		return false
	}
	for _, call := range graph.callers[member] {
		if graph.isOn(members, graph.caller[call]) {
			continue
		}
		arguments := call.AsCallExpression().Arguments
		if arguments == nil || position >= len(arguments.Nodes) {
			if !freshDefault {
				return false
			}
			continue
		}
		for _, argument := range arguments.Nodes[:position+1] {
			if argument.Kind == ast.KindSpreadElement {
				return false
			}
		}
		if !callerDataMutationIsFreshArgument(ruleContext, graph.caller[call], arguments.Nodes[position]) {
			return false
		}
	}
	return true
}

// callerDataMutationIsCallableFromElsewhere says whether code outside the file can call a function: a function
// declaration the file exports, or a method that isn't private, which a subclass or any holder of the object can
// call.
func callerDataMutationIsCallableFromElsewhere(function *ast.Node) bool {
	if function.Kind == ast.KindFunctionDeclaration {
		return function.ModifierFlags()&ast.ModifierFlagsExport != 0
	}
	if function.Name() != nil && function.Name().Kind == ast.KindPrivateIdentifier {
		return false
	}
	return function.ModifierFlags()&ast.ModifierFlagsPrivate == 0
}

// callerDataMutationIsFreshValue says whether an expression makes a new value each time it runs: a `new`
// expression, an object literal or an array literal.
func callerDataMutationIsFreshValue(expression *ast.Node) bool {
	switch ast.SkipParentheses(expression).Kind {
	case ast.KindNewExpression, ast.KindObjectLiteralExpression, ast.KindArrayLiteralExpression:
		return true
	}
	return false
}

// callerDataMutationIsFreshArgument says whether an argument a call into the cycle passes is made for it: a
// fresh value written there, or a `const` the calling function declares with one. A `const` the module declares
// outlives every call and is shared by all of them.
func callerDataMutationIsFreshArgument(ruleContext rule.Context, caller *ast.Node, argument *ast.Node) bool {
	written := ast.SkipParentheses(argument)
	if callerDataMutationIsFreshValue(written) {
		return true
	}
	if written.Kind != ast.KindIdentifier || caller == nil {
		return false
	}
	symbol := ruleContext.TypeChecker.GetSymbolAtLocation(written)
	if symbol == nil {
		return false
	}
	declarations := rule.DeclarationsIn(ruleContext.SourceFile, symbol)
	if len(declarations) != 1 || declarations[0].Kind != ast.KindVariableDeclaration {
		return false
	}
	variable := declarations[0]
	list := variable.Parent
	if list == nil || list.Kind != ast.KindVariableDeclarationList || list.Flags&ast.NodeFlagsConst == 0 {
		return false
	}
	if variable.Initializer() == nil || !callerDataMutationIsFreshValue(variable.Initializer()) {
		return false
	}
	declaredIn := ast.FindAncestor(variable.Parent, callerDataMutationIsNamedFunction)
	return declaredIn == caller
}
