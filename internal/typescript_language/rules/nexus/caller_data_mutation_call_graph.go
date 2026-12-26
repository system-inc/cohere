package nexus

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/reference"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// callerDataMutationCallGraph is the file's calls between its own functions and methods, read once for the file, on
// the first write that asks. Which functions it holds is `holds`'s to say. A call written inside a function it
// doesn't hold belongs to the one it holds around it, since a callback handed to `map` runs inside that function's
// call.
type callerDataMutationCallGraph struct {
	program rule.Program
	// holds says whether a node is a function of this graph.
	holds func(node *ast.Node) bool
	// calls are each function's calls of another function of the file, or of itself.
	calls map[*ast.Node][]*ast.Node
	// callee is the function each of those calls resolves to.
	callee map[*ast.Node]*ast.Node
	// callers are every call of a function, and caller the named function each call is written in, nil at the
	// module's top level.
	callers map[*ast.Node][]*ast.Node
	caller  map[*ast.Node]*ast.Node
	// escapes are the functions referenced other than as a call's callee, handed on as a value, whose callers
	// the file can't show, and exported those another file can import by a statement of its own, `export { visit }`
	// or `export default visit`.
	escapes  map[*ast.Node]bool
	exported map[*ast.Node]bool
	// listed are those a list or a record of the file's own holds, `const steps = [visit]`
	// (isInKeptRecord). They're called there too, and by nobody outside the file.
	listed map[*ast.Node]bool
	// runs are the calls of the language's methods that run a function they're handed, `entries.forEach(visit)`
	// (callerDataMutationIsRunByMethod).
	runs map[*ast.Node][]*ast.Node
	// private are the `private` methods by their names, and named those of them that something takes out of an object
	// by its name and not by a dot (recordNamed).
	private map[string][]*ast.Node
	named   map[*ast.Node]bool
	// cycles are the functions on a cycle of calls through each function that is on one, nil until cycle is asked.
	cycles map[*ast.Node][]*ast.Node
	// followed counts the calls gone through to learn what a cycle passes on, so a test can hold that to the calls
	// there are.
	followed int
}

// callerDataMutationCallGraphOf is the file's calls between its function and method declarations, built on its first
// ask and kept for the file. It is the one an accumulator's recursion is read from.
func callerDataMutationCallGraphOf(ruleContext rule.Context, program rule.Program) *callerDataMutationCallGraph {
	return rule.Cached(ruleContext.FileCache, "nexus/correctness-no-caller-data-mutation/call-graph",
		func() *callerDataMutationCallGraph {
			return callerDataMutationBuildCallGraph(ruleContext, program, callerDataMutationIsNamedFunction)
		})
}

// callerDataMutationHelperGraphOf is the file's calls between everything a helper is written as: a function, a method,
// a class's constructor, or a `const` that holds an arrow or a function expression. It is a graph of its own, since an
// arrow in the first one would take over the calls written inside it, and let a recursion own an accumulator it doesn't
// own today.
func callerDataMutationHelperGraphOf(ruleContext rule.Context, program rule.Program) *callerDataMutationCallGraph {
	return rule.Cached(ruleContext.FileCache, "nexus/correctness-no-caller-data-mutation/helper-graph",
		func() *callerDataMutationCallGraph {
			return callerDataMutationBuildCallGraph(ruleContext, program, callerDataMutationIsHelper)
		})
}

// callerDataMutationIsNamedFunction says whether a node is a function or method declaration with a body.
func callerDataMutationIsNamedFunction(node *ast.Node) bool {
	return (node.Kind == ast.KindFunctionDeclaration || node.Kind == ast.KindMethodDeclaration) &&
		node.Body() != nil
}

// callerDataMutationIsHelper says whether a node is a function or method declaration with a body, the function a
// `const` is declared with, which nothing can put another in the place of, or the constructor of a class that is
// declared or that a `const` is declared with, which is called by a `new` of it. A decorator can put another class in
// the place of its own.
func callerDataMutationIsHelper(node *ast.Node) bool {
	if node.Kind == ast.KindConstructor {
		return node.Body() != nil && !ast.HasDecorators(node.Parent) &&
			(node.Parent.Kind == ast.KindClassDeclaration || callerDataMutationConstHolding(node) != nil)
	}
	return callerDataMutationIsNamedFunction(node) || callerDataMutationConstHolding(node) != nil
}

// callerDataMutationConstHolding is the declaration of the `const` whose whole value is an arrow, a function expression
// or, for a constructor, its class, parentheses and casts aside. Nil for any other function: one handed to a call, kept
// in a `let` or a property, or destructured.
func callerDataMutationConstHolding(function *ast.Node) *ast.Node {
	value := function
	if function.Kind == ast.KindConstructor {
		value = function.Parent
	} else if !ast.IsFunctionExpressionOrArrowFunction(function) {
		return nil
	}
	variable := callerDataMutationOutermost(value).Parent
	if variable == nil || variable.Kind != ast.KindVariableDeclaration || variable.Name().Kind != ast.KindIdentifier {
		return nil
	}
	list := variable.Parent
	if list == nil || list.Kind != ast.KindVariableDeclarationList || list.Flags&ast.NodeFlagsConst == 0 {
		return nil
	}
	return variable
}

// callerDataMutationNameOf is the name a function a call graph holds is called by: its `const`'s, its own, or its
// class's. Nil for one with none, as `export default function(entry)` is.
func callerDataMutationNameOf(function *ast.Node) *ast.Node {
	if variable := callerDataMutationConstHolding(function); variable != nil {
		return variable.Name()
	}
	return callerDataMutationOwnNameOf(function)
}

// callerDataMutationOwnNameOf is the name a function or, for a constructor, its class is written with. One that a
// `const` holds goes by it only inside itself, `const Stack = class Inner { ... }`.
func callerDataMutationOwnNameOf(function *ast.Node) *ast.Node {
	if function.Kind == ast.KindConstructor {
		return function.Parent.Name()
	}
	return function.Name()
}

// callerDataMutationIsReferenceName says whether a node is a name a function of the file can be declared and
// reached under: an identifier, or a private name, `#subquery` in `this.#subquery(...)`, which is the same method
// as a TypeScript-private `subquery` and is followed the same way. The name's text, `#` and all, only narrows which
// references are asked of the checker; the symbol the checker answers decides which function a call reaches, so
// `#visit` and a public `visit` stay two functions.
func callerDataMutationIsReferenceName(node *ast.Node) bool {
	return node.Kind == ast.KindIdentifier || node.Kind == ast.KindPrivateIdentifier
}

// callerDataMutationBuildCallGraph walks the file once, for the functions holds says yes to. Only a name one of them
// is declared under is asked of the checker, so most identifiers cost a map lookup.
func callerDataMutationBuildCallGraph(
	ruleContext rule.Context,
	program rule.Program,
	holds func(node *ast.Node) bool,
) *callerDataMutationCallGraph {
	graph := &callerDataMutationCallGraph{
		program:  program,
		holds:    holds,
		calls:    map[*ast.Node][]*ast.Node{},
		callee:   map[*ast.Node]*ast.Node{},
		callers:  map[*ast.Node][]*ast.Node{},
		caller:   map[*ast.Node]*ast.Node{},
		escapes:  map[*ast.Node]bool{},
		exported: map[*ast.Node]bool{},
		listed:   map[*ast.Node]bool{},
		runs:     map[*ast.Node][]*ast.Node{},
		private:  map[string][]*ast.Node{},
		named:    map[*ast.Node]bool{},
	}
	names := map[string]bool{}
	var collect func(node *ast.Node) bool
	collect = func(node *ast.Node) bool {
		if holds(node) {
			if own := callerDataMutationOwnNameOf(node); own != nil && callerDataMutationIsReferenceName(own) {
				names[own.Text()] = true
			}
			if name := callerDataMutationNameOf(node); name != nil && callerDataMutationIsReferenceName(name) {
				names[name.Text()] = true
				if node.ModifierFlags()&ast.ModifierFlagsPrivate != 0 {
					graph.private[name.Text()] = append(graph.private[name.Text()], node)
				}
			}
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
		// A function of the graph is the enclosing function of everything written inside it.
		inside := enclosing
		if holds(node) {
			inside = node
		}
		if callerDataMutationIsReferenceName(node) && names[node.Text()] {
			graph.record(ruleContext, node, inside)
		}
		if node.Kind == ast.KindNewExpression && ast.SkipParentheses(node.Expression()).Kind == ast.KindThisKeyword {
			// `static of(jobs) { return new this(jobs); }` names no class.
			if class := ast.GetContainingClass(node); class != nil && graph.declaredBy(class) != nil {
				graph.recordCall(node, graph.declaredBy(class), inside)
			}
		}
		if len(graph.private) != 0 {
			graph.recordNamed(ruleContext.TypeChecker, node)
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
// from the function it is written in, a declaration's own name is nothing, each signature of its overloads among them,
// and neither is a type that asks for its kind, `ReturnType<typeof visit>`. An export of it makes it exported, a place
// in a list the file keeps to itself makes it listed, and any other reference to the function is an escape.
//
// A class's name stands for its constructor, whose callee it is in a `new`. As a type, before a dot, `Queue.empty`, and
// after `instanceof` it makes no object, and a class that extends it hands on what its own `new` is handed, an escape.
func (graph *callerDataMutationCallGraph) record(ruleContext rule.Context, name *ast.Node, enclosing *ast.Node) {
	if ast.IsPartOfTypeQuery(name) || ast.IsPartOfTypeNode(name) {
		return
	}
	// In `{ visit }` and `export { visit }` the one name is the property or export it declares and the function it
	// hands on, and the second is the one asked for.
	symbol := reference.ReadSymbol(ruleContext.TypeChecker, name)
	if symbol == nil || name.Parent.Name() == name && slices.Contains(symbol.Declarations(), name.Parent) {
		return
	}
	var function *ast.Node
	for _, declaration := range rule.DeclarationsIn(ruleContext.SourceFile, symbol) {
		if declared := graph.declaredBy(declaration); declared != nil {
			function = declared
		}
	}
	if function == nil {
		return
	}
	if name.Parent.Kind == ast.KindExportSpecifier || name.Parent.Kind == ast.KindExportAssignment {
		graph.exported[function] = true
		return
	}
	// The whole of what refers to the function: its name, or the member access that ends in it.
	referring := name
	if parent := name.Parent; parent != nil && parent.Kind == ast.KindPropertyAccessExpression &&
		parent.AsPropertyAccessExpression().Name() == name {
		referring = parent
	}
	isClass := function.Kind == ast.KindConstructor
	calling := ast.KindCallExpression
	if isClass {
		calling = ast.KindNewExpression
	}
	switch around := ast.WalkUpParenthesizedExpressions(referring.Parent); {
	case around.Kind == calling && ast.SkipParentheses(around.Expression()) == referring:
		graph.recordCall(around, function, enclosing)
	case isClass && (around.Kind == ast.KindPropertyAccessExpression || around.Kind == ast.KindBinaryExpression &&
		around.AsBinaryExpression().OperatorToken.Kind == ast.KindInstanceOfKeyword):
	case callerDataMutationIsRunByMethod(graph.program, ruleContext.TypeChecker, around, referring):
		graph.runs[function] = append(graph.runs[function], around)
	case graph.isInKeptRecord(ruleContext, referring):
		graph.listed[function] = true
	default:
		graph.escapes[function] = true
	}
}

// recordCall files a call of a function that is written in another.
func (graph *callerDataMutationCallGraph) recordCall(call *ast.Node, function *ast.Node, enclosing *ast.Node) {
	graph.callee[call] = function
	graph.caller[call] = enclosing
	graph.callers[function] = append(graph.callers[function], call)
	if enclosing != nil {
		graph.calls[enclosing] = append(graph.calls[enclosing], call)
	}
}

// recordNamed files a `private` method that a node takes out of an object by its name and not by a dot the graph can
// follow, `this['add'](items)` or `const { add } = this`. A key that's worked out, `hand[key]`, is let go.
func (graph *callerDataMutationCallGraph) recordNamed(typeChecker *checker.Checker, node *ast.Node) {
	var object *ast.Node
	var key *ast.Node
	switch node.Kind {
	case ast.KindElementAccessExpression:
		object, key = node.Expression(), node.AsElementAccessExpression().ArgumentExpression
	case ast.KindCallExpression:
		callee, arguments := ast.SkipParentheses(node.Expression()), node.Arguments()
		if callee.Kind == ast.KindPropertyAccessExpression && callee.Name().Text() == "get" &&
			callerDataMutationIsNamedReflect(callee.Expression()) && len(arguments) > 1 {
			object, key = arguments[0], arguments[1]
		}
	case ast.KindPropertyAccessExpression:
		object, key = node.Expression(), node.Name()
	case ast.KindBindingElement:
		if node.Parent.Kind == ast.KindObjectBindingPattern && node.AsBindingElement().DotDotDotToken == nil {
			object, key = node.Parent, node.PropertyNameOrName()
		}
	case ast.KindPropertyAssignment, ast.KindShorthandPropertyAssignment:
		if ast.IsArrayLiteralOrObjectLiteralDestructuringPattern(node.Parent) {
			object, key = type_checking.AssignedValue(node.Parent), node.Name()
		}
	}
	if key == nil || node.Kind == ast.KindElementAccessExpression && key.Kind == ast.KindIdentifier {
		return
	}
	isByDot := node.Kind == ast.KindPropertyAccessExpression
	name, _ := ast.TryGetTextOfPropertyName(key)
	for _, method := range graph.private[name] {
		// What a longer pattern that is assigned to takes apart may be anything.
		held := typeChecker.GetAnyType()
		if object != nil {
			held = type_checking.GetConstrainedTypeAtLocation(typeChecker, object)
		}
		for part := range type_checking.UnionTypePartsSequence(held) {
			member := checker.CheckerGetPropertyOfType(typeChecker, part, name)
			graph.named[method] = graph.named[method] || type_checking.IsTypeAnyType(part) ||
				!isByDot && member != nil && slices.Contains(member.Declarations(), method)
		}
	}
}

// isKeptInFile says whether every call of a function can be seen in the graph: it's exported in no way, it's no method
// another file can call, nothing in the file reaches it but by a dot, and the file is a module, whose names no other
// file has. One that is handed on, an escape, isn't asked about here. Another file can still call a `private` method by
// its name in quotes, `hand['add'](items)`, and is taken not to.
func (graph *callerDataMutationCallGraph) isKeptInFile(ruleContext rule.Context, function *ast.Node) bool {
	if graph.exported[function] || graph.named[function] ||
		!ast.IsExternalOrCommonJSModule(ruleContext.SourceFile) {
		return false
	}
	if variable := callerDataMutationConstHolding(function); variable != nil {
		return ast.GetCombinedModifierFlags(variable)&ast.ModifierFlagsExport == 0
	}
	if function.Kind == ast.KindConstructor {
		return function.Parent.ModifierFlags()&ast.ModifierFlagsExport == 0
	}
	// A method declared under a name in quotes or in brackets is called by none that the graph has.
	return !callerDataMutationIsCallableFromElsewhere(function) &&
		(function.Name() == nil || callerDataMutationIsReferenceName(function.Name()))
}

// isInKeptRecord says whether a function, or a name for one, stands in a list or a record that the file keeps to
// itself, `const steps = { pay(order) { ... }, ship }`: a `const` that isn't exported, each mention of which stands
// before a dot or a bracket, in a `for...of`, or in a call of the language's, `Object.values(steps)`. Its calls are all
// in the file then, and which of them runs what isn't followed.
func (graph *callerDataMutationCallGraph) isInKeptRecord(ruleContext rule.Context, held *ast.Node) bool {
	holder := callerDataMutationOutermost(held).Parent
	if holder.Kind == ast.KindPropertyAssignment || holder.Kind == ast.KindShorthandPropertyAssignment {
		holder = holder.Parent
	}
	if holder.Kind != ast.KindArrayLiteralExpression && holder.Kind != ast.KindObjectLiteralExpression {
		return false
	}
	variable := callerDataMutationOutermost(holder).Parent
	if variable.Kind != ast.KindVariableDeclaration || variable.Name().Kind != ast.KindIdentifier {
		// A list in a list, or a record in a record.
		return graph.isInKeptRecord(ruleContext, holder)
	}
	if !ast.IsExternalOrCommonJSModule(ruleContext.SourceFile) || variable.Parent.Flags&ast.NodeFlagsConst == 0 ||
		ast.GetCombinedModifierFlags(variable)&ast.ModifierFlagsExport != 0 {
		return false
	}
	record := ruleContext.TypeChecker.GetSymbolAtLocation(variable.Name())
	return !slices.ContainsFunc(callerDataMutationMentionsOf(ruleContext, record), func(mention *ast.Node) bool {
		whole := callerDataMutationOutermost(mention)
		switch around := whole.Parent; around.Kind {
		case ast.KindPropertyAccessExpression, ast.KindElementAccessExpression, ast.KindForOfStatement:
			return around.Expression() != whole
		case ast.KindCallExpression:
			callee := ast.SkipParentheses(around.Expression())
			if callee.Kind == ast.KindPropertyAccessExpression {
				callee = callee.Name()
			}
			return !rule.IsLanguageLibraryComputation(
				graph.program,
				ruleContext.TypeChecker.GetSymbolAtLocation(callee),
			)
		}
		return true
	})
}

// callerDataMutationMentionsOf is every place in the file that reads or writes a variable's value, a type that names it
// left out, since that's gone when the code runs. The file's names are found in one walk, on the first ask.
func callerDataMutationMentionsOf(ruleContext rule.Context, symbol *ast.Symbol) []*ast.Node {
	spelled := rule.Cached(ruleContext.FileCache, "nexus/correctness-no-caller-data-mutation/mentions",
		func() map[string][]*ast.Node {
			names := map[string][]*ast.Node{}
			var visit ast.Visitor
			visit = func(node *ast.Node) bool {
				if node.Kind == ast.KindIdentifier && reference.IsValueReference(node) {
					names[node.Text()] = append(names[node.Text()], node)
				}
				return node.ForEachChild(visit)
			}
			ruleContext.SourceFile.AsNode().ForEachChild(visit)
			return names
		})
	var mentions []*ast.Node
	for _, name := range spelled[symbol.Name()] {
		if reference.ReadSymbol(ruleContext.TypeChecker, name) == symbol {
			mentions = append(mentions, name)
		}
	}
	return mentions
}

// declaredBy is the function of the graph a declaration declares: itself, the one its `const` holds, or the constructor
// of the class that is either. Nil where it declares none.
func (graph *callerDataMutationCallGraph) declaredBy(declaration *ast.Node) *ast.Node {
	function := declaration
	if declaration.Kind == ast.KindVariableDeclaration && declaration.Initializer() != nil {
		function = ast.SkipOuterExpressions(declaration.Initializer(), ast.OEKParentheses|ast.OEKAssertions)
	}
	if ast.IsClassLike(function) {
		function = ast.GetFirstConstructorWithBody(function)
	}
	if function == nil || !graph.holds(function) {
		return nil
	}
	return function
}

// functionNamed is the function of the graph an expression names, by itself or as the end of a member access. Nil where
// it names none.
func (graph *callerDataMutationCallGraph) functionNamed(ruleContext rule.Context, expression *ast.Node) *ast.Node {
	name := expression
	if name.Kind == ast.KindPropertyAccessExpression {
		name = name.AsPropertyAccessExpression().Name()
	}
	if !callerDataMutationIsReferenceName(name) {
		return nil
	}
	symbol := ruleContext.TypeChecker.GetSymbolAtLocation(name)
	for _, declaration := range rule.DeclarationsIn(ruleContext.SourceFile, symbol) {
		if function := graph.declaredBy(declaration); function != nil {
			return function
		}
	}
	return nil
}

// isOn says whether a function, or nil for the module's top level, is on the cycle of calls that members are. All of
// them are handed the same list, so its first one tells.
func (graph *callerDataMutationCallGraph) isOn(members []*ast.Node, function *ast.Node) bool {
	own := graph.cycle(function)
	return own != nil && own[0] == members[0]
}

// cycle is the functions on a cycle of calls through function, itself among them, or nil where no call path
// leads back to it. All of the file's are worked out at the first ask, since a file whose functions call each other
// in a long line asks about each of them in turn.
func (graph *callerDataMutationCallGraph) cycle(function *ast.Node) []*ast.Node {
	if graph.cycles != nil {
		return graph.cycles[function]
	}
	graph.cycles = map[*ast.Node][]*ast.Node{}
	// Each function after all those it calls, a cycle's own aside. Gone through from the end, by callers, what is
	// come to from one of them and not taken yet is what calls it and is called by it.
	var inOrder []*ast.Node
	seen, taken := map[*ast.Node]bool{}, map[*ast.Node]bool{}
	var follow func(caller *ast.Node)
	follow = func(caller *ast.Node) {
		seen[caller] = true
		for _, call := range graph.calls[caller] {
			if callee := graph.callee[call]; !seen[callee] {
				follow(callee)
			}
		}
		inOrder = append(inOrder, caller)
	}
	for caller := range graph.calls {
		if !seen[caller] {
			follow(caller)
		}
	}
	for _, first := range slices.Backward(inOrder) {
		if taken[first] {
			continue
		}
		taken[first] = true
		members, isCycle := []*ast.Node{first}, false
		for index := 0; index < len(members); index++ {
			for _, call := range graph.callers[members[index]] {
				caller := graph.caller[call]
				isCycle = isCycle || caller == first
				if caller != nil && !taken[caller] {
					taken[caller] = true
					members = append(members, caller)
				}
			}
		}
		for _, member := range members {
			if isCycle {
				graph.cycles[member] = members
			}
		}
	}
	return graph.cycles[function]
}
