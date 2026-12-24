package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// callerDataMutationCallGraph is the file's calls between its own named functions and methods, read once for
// the file, on the first write that asks. A function here is a function declaration or a method declaration
// with a body. A call written inside an arrow or a function expression belongs to the named function around it,
// since a callback handed to `map` runs inside that function's call.
type callerDataMutationCallGraph struct {
	// calls are each function's calls of another function of the file, or of itself.
	calls map[*ast.Node][]*ast.Node
	// callee is the function each of those calls resolves to.
	callee map[*ast.Node]*ast.Node
	// callers are every call of a function, and caller the named function each call is written in, nil at the
	// module's top level.
	callers map[*ast.Node][]*ast.Node
	caller  map[*ast.Node]*ast.Node
	// escapes are the functions referenced other than as a call's callee, handed on as a value, whose callers
	// the file can't show.
	escapes map[*ast.Node]bool
}

// callerDataMutationCallGraphOf is the file's call graph, built on its first ask and kept for the file.
func callerDataMutationCallGraphOf(ruleContext rule.Context) *callerDataMutationCallGraph {
	return rule.Cached(ruleContext.FileCache, "nexus/correctness-no-caller-data-mutation/call-graph",
		func() *callerDataMutationCallGraph {
			return callerDataMutationBuildCallGraph(ruleContext)
		})
}

// callerDataMutationIsNamedFunction says whether a node is a function the call graph holds: a function or
// method declaration with a body.
func callerDataMutationIsNamedFunction(node *ast.Node) bool {
	return (node.Kind == ast.KindFunctionDeclaration || node.Kind == ast.KindMethodDeclaration) &&
		node.Body() != nil
}

// callerDataMutationIsReferenceName says whether a node is a name a function of the file can be declared and
// reached under: an identifier, or a private name, `#subquery` in `this.#subquery(...)`, which is the same method
// as a TypeScript-private `subquery` and is followed the same way. The name's text, `#` and all, only narrows which
// references are asked of the checker; the symbol the checker answers decides which function a call reaches, so
// `#visit` and a public `visit` stay two functions.
func callerDataMutationIsReferenceName(node *ast.Node) bool {
	return node.Kind == ast.KindIdentifier || node.Kind == ast.KindPrivateIdentifier
}

// callerDataMutationBuildCallGraph walks the file once. Only a name some function of the file is declared under
// is asked of the checker, so most identifiers cost a map lookup.
func callerDataMutationBuildCallGraph(ruleContext rule.Context) *callerDataMutationCallGraph {
	graph := &callerDataMutationCallGraph{
		calls:   map[*ast.Node][]*ast.Node{},
		callee:  map[*ast.Node]*ast.Node{},
		callers: map[*ast.Node][]*ast.Node{},
		caller:  map[*ast.Node]*ast.Node{},
		escapes: map[*ast.Node]bool{},
	}
	names := map[string]bool{}
	var collect func(node *ast.Node) bool
	collect = func(node *ast.Node) bool {
		if callerDataMutationIsNamedFunction(node) && node.Name() != nil &&
			callerDataMutationIsReferenceName(node.Name()) {
			names[node.Name().Text()] = true
		}
		node.ForEachChild(collect)
		return false
	}
	ruleContext.SourceFile.AsNode().ForEachChild(collect)
	if len(names) == 0 {
		return graph
	}
	var walk func(node *ast.Node, enclosing *ast.Node)
	walk = func(node *ast.Node, enclosing *ast.Node) {
		// A named function is the enclosing function of everything written inside it.
		inside := enclosing
		if callerDataMutationIsNamedFunction(node) {
			inside = node
		}
		if callerDataMutationIsReferenceName(node) && names[node.Text()] {
			graph.record(ruleContext, node, inside)
		}
		node.ForEachChild(func(child *ast.Node) bool {
			walk(child, inside)
			return false
		})
	}
	walk(ruleContext.SourceFile.AsNode(), nil)
	return graph
}

// record files one reference to a name a function of the file is declared under: a call's callee is an edge
// from the function it is written in, the declaration's own name is nothing, and any other reference to the
// function is an escape.
func (graph *callerDataMutationCallGraph) record(ruleContext rule.Context, name *ast.Node, enclosing *ast.Node) {
	if parent := name.Parent; parent != nil && callerDataMutationIsNamedFunction(parent) && parent.Name() == name {
		return
	}
	symbol := callerDataMutationReferencedSymbol(ruleContext, name)
	if symbol == nil {
		return
	}
	var function *ast.Node
	for _, declaration := range rule.DeclarationsIn(ruleContext.SourceFile, symbol) {
		if callerDataMutationIsNamedFunction(declaration) {
			function = declaration
		}
	}
	if function == nil {
		return
	}
	reference := name
	if parent := name.Parent; parent != nil && parent.Kind == ast.KindPropertyAccessExpression &&
		parent.AsPropertyAccessExpression().Name() == name {
		reference = parent
	}
	call := ast.WalkUpParenthesizedExpressions(reference.Parent)
	if call == nil || call.Kind != ast.KindCallExpression ||
		ast.SkipParentheses(call.AsCallExpression().Expression) != reference {
		graph.escapes[function] = true
		return
	}
	graph.callee[call] = function
	graph.caller[call] = enclosing
	graph.callers[function] = append(graph.callers[function], call)
	if enclosing != nil {
		graph.calls[enclosing] = append(graph.calls[enclosing], call)
	}
}

// callerDataMutationReferencedSymbol is the symbol a reference reaches. In `{ visit }` and `export { visit }` the
// one name is two things: the property or the export it declares, which is what the checker answers with, and the
// function it hands on, which is asked for here.
func callerDataMutationReferencedSymbol(ruleContext rule.Context, name *ast.Node) *ast.Symbol {
	if parent := name.Parent; parent != nil && parent.Name() == name {
		switch parent.Kind {
		case ast.KindShorthandPropertyAssignment:
			return ruleContext.TypeChecker.GetShorthandAssignmentValueSymbol(parent)
		case ast.KindExportSpecifier:
			if parent.PropertyName() == nil {
				return ruleContext.TypeChecker.GetExportSpecifierLocalTargetSymbol(parent)
			}
		}
	}
	return ruleContext.TypeChecker.GetSymbolAtLocation(name)
}

// cycle is the functions on a cycle of calls through function, itself among them, or nil where no call path
// leads back to it.
func (graph *callerDataMutationCallGraph) cycle(function *ast.Node) []*ast.Node {
	reaches := func(from *ast.Node, forward bool) map[*ast.Node]bool {
		seen := map[*ast.Node]bool{}
		pending := []*ast.Node{from}
		for len(pending) > 0 {
			current := pending[len(pending)-1]
			pending = pending[:len(pending)-1]
			var next []*ast.Node
			if forward {
				for _, call := range graph.calls[current] {
					next = append(next, graph.callee[call])
				}
			} else {
				for _, call := range graph.callers[current] {
					if caller := graph.caller[call]; caller != nil {
						next = append(next, caller)
					}
				}
			}
			for _, reached := range next {
				if !seen[reached] {
					seen[reached] = true
					pending = append(pending, reached)
				}
			}
		}
		return seen
	}
	forward := reaches(function, true)
	if !forward[function] {
		return nil
	}
	backward := reaches(function, false)
	var members []*ast.Node
	for member := range forward {
		if backward[member] {
			members = append(members, member)
		}
	}
	return members
}
