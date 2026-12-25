package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/reference"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// callerDataMutationCallGraph is the file's calls between its own functions and methods, read once for the file, on
// the first write that asks. Which functions it holds is `holds`'s to say. A call written inside a function it
// doesn't hold belongs to the one it holds around it, since a callback handed to `map` runs inside that function's
// call.
type callerDataMutationCallGraph struct {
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
	// reduces are, of the references that make a function escape, the calls named `reduce` or `reduceRight` it's handed
	// to as the reducer, whose caller is kept as well. strays are the functions that escape in any other way.
	reduces map[*ast.Node][]*ast.Node
	strays  map[*ast.Node]bool
}

// callerDataMutationCallGraphOf is the file's calls between its function and method declarations, built on its first
// ask and kept for the file. It is the one an accumulator's recursion is read from.
func callerDataMutationCallGraphOf(ruleContext rule.Context) *callerDataMutationCallGraph {
	return rule.Cached(ruleContext.FileCache, "nexus/correctness-no-caller-data-mutation/call-graph",
		func() *callerDataMutationCallGraph {
			return callerDataMutationBuildCallGraph(ruleContext, callerDataMutationIsNamedFunction)
		})
}

// callerDataMutationHelperGraphOf is the file's calls between everything a helper is written as: a function, a method,
// or a `const` that holds an arrow or a function expression. It is a graph of its own, since an arrow in the first
// one would take over the calls written inside it, and let a recursion own an accumulator it doesn't own today.
func callerDataMutationHelperGraphOf(ruleContext rule.Context) *callerDataMutationCallGraph {
	return rule.Cached(ruleContext.FileCache, "nexus/correctness-no-caller-data-mutation/helper-graph",
		func() *callerDataMutationCallGraph {
			return callerDataMutationBuildCallGraph(ruleContext, callerDataMutationIsHelper)
		})
}

// callerDataMutationIsNamedFunction says whether a node is a function or method declaration with a body.
func callerDataMutationIsNamedFunction(node *ast.Node) bool {
	return (node.Kind == ast.KindFunctionDeclaration || node.Kind == ast.KindMethodDeclaration) &&
		node.Body() != nil
}

// callerDataMutationIsHelper says whether a node is a function or method declaration with a body, or the function a
// `const` is declared with, which nothing can put another in the place of.
func callerDataMutationIsHelper(node *ast.Node) bool {
	return callerDataMutationIsNamedFunction(node) || callerDataMutationConstHolding(node) != nil
}

// callerDataMutationConstHolding is the declaration of the `const` an arrow or a function expression is the whole
// value of, and nil for any other function: one handed to a call, kept in a `let` or a property, or destructured.
func callerDataMutationConstHolding(function *ast.Node) *ast.Node {
	if function.Kind != ast.KindArrowFunction && function.Kind != ast.KindFunctionExpression {
		return nil
	}
	variable := ast.WalkUpParenthesizedExpressions(function.Parent)
	if variable == nil || variable.Kind != ast.KindVariableDeclaration || variable.Name().Kind != ast.KindIdentifier {
		return nil
	}
	list := variable.Parent
	if list == nil || list.Kind != ast.KindVariableDeclarationList || list.Flags&ast.NodeFlagsConst == 0 {
		return nil
	}
	return variable
}

// callerDataMutationNameOf is the name a function a call graph holds is called by: its own, or its `const`'s. Nil for
// one with none, as `export default function(entry)` is.
func callerDataMutationNameOf(function *ast.Node) *ast.Node {
	if variable := callerDataMutationConstHolding(function); variable != nil {
		return variable.Name()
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
	holds func(node *ast.Node) bool,
) *callerDataMutationCallGraph {
	graph := &callerDataMutationCallGraph{
		holds:    holds,
		calls:    map[*ast.Node][]*ast.Node{},
		callee:   map[*ast.Node]*ast.Node{},
		callers:  map[*ast.Node][]*ast.Node{},
		caller:   map[*ast.Node]*ast.Node{},
		escapes:  map[*ast.Node]bool{},
		exported: map[*ast.Node]bool{},
		reduces:  map[*ast.Node][]*ast.Node{},
		strays:   map[*ast.Node]bool{},
	}
	names := map[string]bool{}
	var collect func(node *ast.Node) bool
	collect = func(node *ast.Node) bool {
		if holds(node) {
			if name := callerDataMutationNameOf(node); name != nil && callerDataMutationIsReferenceName(name) {
				names[name.Text()] = true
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
		node.ForEachChild(func(child *ast.Node) bool {
			walk(child, inside)
			return false
		})
	}
	walk(ruleContext.SourceFile.AsNode(), nil)
	return graph
}

// record files one reference to a name a function of the file is declared under: a call's callee is an edge
// from the function it is written in, the declaration's own name is nothing, an export of it makes it exported, and
// any other reference to the function is an escape.
func (graph *callerDataMutationCallGraph) record(ruleContext rule.Context, name *ast.Node, enclosing *ast.Node) {
	if parent := name.Parent; parent != nil && graph.declaredBy(parent) != nil && parent.Name() == name {
		return
	}
	// In `{ visit }` and `export { visit }` the one name is the property or export it declares and the function it
	// hands on, and the second is the one asked for.
	symbol := reference.ReadSymbol(ruleContext.TypeChecker, name)
	if symbol == nil {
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
	call := ast.WalkUpParenthesizedExpressions(referring.Parent)
	if call == nil || call.Kind != ast.KindCallExpression ||
		ast.SkipParentheses(call.AsCallExpression().Expression) != referring {
		graph.escapes[function] = true
		if callerDataMutationReducerIn(call) != referring {
			graph.strays[function] = true
			return
		}
		graph.reduces[function] = append(graph.reduces[function], call)
		graph.caller[call] = enclosing
		return
	}
	graph.callee[call] = function
	graph.caller[call] = enclosing
	graph.callers[function] = append(graph.callers[function], call)
	if enclosing != nil {
		graph.calls[enclosing] = append(graph.calls[enclosing], call)
	}
}

// declaredBy is the function of the graph a declaration declares: itself, or the one its `const` holds. Nil where it
// declares none.
func (graph *callerDataMutationCallGraph) declaredBy(declaration *ast.Node) *ast.Node {
	function := declaration
	if declaration.Kind == ast.KindVariableDeclaration {
		if declaration.Initializer() == nil {
			return nil
		}
		function = ast.SkipParentheses(declaration.Initializer())
	}
	if !graph.holds(function) {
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
