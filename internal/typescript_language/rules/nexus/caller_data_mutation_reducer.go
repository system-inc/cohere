package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/reference"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// A `reduce` is a call of its reducer for each element. What it hands over first is its start, `{}` in
// `sales.reduce(add, {})`, and from then on whatever the reducer last answered. So a reducer that changes its running
// total changes something new where the start is, every answer is, and nobody else has the total
// (callerDataMutationIsOnlyHandedNew). With no start the first total is the list's own first element.

// callerDataMutationReducerIn is what a call of a method named `reduce` or `reduceRight` is handed to run, nil for any
// other call. Whether the method is the language's is callerDataMutationStartOf's to say.
func callerDataMutationReducerIn(call *ast.Node) *ast.Node {
	if call == nil || call.Kind != ast.KindCallExpression || len(call.Arguments()) == 0 {
		return nil
	}
	callee := ast.SkipParentheses(call.Expression())
	if callee.Kind != ast.KindPropertyAccessExpression ||
		callee.Name().Text() != "reduce" && callee.Name().Text() != "reduceRight" {
		return nil
	}
	return ast.SkipParentheses(call.Arguments()[0])
}

// callerDataMutationReducerOf is the function a `reduce` runs, written in the call or named there, nil where neither
// shows one.
func callerDataMutationReducerOf(
	ruleContext rule.Context,
	graph *callerDataMutationCallGraph,
	reduce *ast.Node,
) *ast.Node {
	reducer := callerDataMutationReducerIn(reduce)
	if reducer == nil || reducer.Kind == ast.KindArrowFunction || reducer.Kind == ast.KindFunctionExpression {
		return reducer
	}
	return graph.functionNamed(ruleContext, reducer)
}

// callerDataMutationStartOf is what a `reduce` of the language's own starts from, nil where it's another's, or shows no
// start.
func callerDataMutationStartOf(ruleContext rule.Context, program rule.Program, reduce *ast.Node) *ast.Node {
	method := ast.SkipParentheses(reduce.Expression()).Name()
	if len(reduce.Arguments()) < 2 || ast.IsSpreadElement(reduce.Arguments()[1]) ||
		!rule.IsLanguageLibraryComputation(program, ruleContext.TypeChecker.GetSymbolAtLocation(method)) {
		return nil
	}
	return reduce.Arguments()[1]
}

// callerDataMutationReducesOf are the calls that hand a function to a `reduce` as its reducer: those its name stands
// in, or the one it's written in.
func callerDataMutationReducesOf(graph *callerDataMutationCallGraph, function *ast.Node) []*ast.Node {
	if graph.holds(function) {
		return graph.reduces[function]
	}
	call := ast.WalkUpParenthesizedExpressions(function.Parent)
	if callerDataMutationReducerIn(call) != function {
		return nil
	}
	return []*ast.Node{call}
}

// callerDataMutationIsTotal says whether a parameter takes the running total of a `reduce`, by a name that is never
// given another value.
func callerDataMutationIsTotal(
	ruleContext rule.Context,
	graph *callerDataMutationCallGraph,
	parameter *ast.Node,
) bool {
	function := parameter.Parent
	if callerDataMutationParameterTaking(function, 0) != parameter || callerDataMutationIsRest(parameter) ||
		len(callerDataMutationReducesOf(graph, function)) == 0 || parameter.Name().Kind != ast.KindIdentifier {
		return false
	}
	symbol := reference.ReadSymbol(ruleContext.TypeChecker, parameter.Name())
	return symbol != nil && !correctnessNoCallerDataMutationIsReassigned(ruleContext, symbol)
}
