package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/reference"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// A `reduce` is a call of its reducer for each element. What it hands over first is its start, `{}` in
// `sales.reduce(add, {})`, and from then on whatever the reducer last answered. So a reducer that changes its running
// total changes something new where the start is, every answer is, and nobody else has the total
// (callerDataMutationIsOnlyHandedNew). With no start the first total is the list's own first element.
//
// A reducer may also answer nothing, by a bare `return;` or by coming to its end. The next total is `undefined` then,
// and in its place the language puts a parameter's default, `(total = totals, sale) => ...`, which may be the caller's.
// So a start and an answer count only where their types say there always is one (callerDataMutationIsNeverMissing).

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
// start, or one that may be missing.
func callerDataMutationStartOf(ruleContext rule.Context, program rule.Program, reduce *ast.Node) *ast.Node {
	method := ast.SkipParentheses(reduce.Expression()).Name()
	if len(reduce.Arguments()) < 2 || ast.IsSpreadElement(reduce.Arguments()[1]) ||
		!rule.IsLanguageLibraryComputation(program, ruleContext.TypeChecker.GetSymbolAtLocation(method)) ||
		!callerDataMutationIsNeverMissing(program, ruleContext.TypeChecker.GetTypeAtLocation(reduce.Arguments()[1])) {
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

// callerDataMutationIsTotal says whether a parameter takes the running total of a `reduce`, by a name that always holds
// one and is never given another value. Every answer of the reducer is the next total, so it has to answer each time.
func callerDataMutationIsTotal(
	ruleContext rule.Context,
	helpers *callerDataMutationHelpers,
	parameter *ast.Node,
) bool {
	function := parameter.Parent
	if callerDataMutationParameterTaking(function, 0) != parameter || callerDataMutationIsRest(parameter) ||
		len(callerDataMutationReducesOf(helpers.graph, function)) == 0 ||
		parameter.Name().Kind != ast.KindIdentifier || parameter.Initializer() != nil {
		return false
	}
	typeChecker := ruleContext.TypeChecker
	symbol := reference.ReadSymbol(typeChecker, parameter.Name())
	signature := typeChecker.GetSignatureFromDeclaration(function)
	return symbol != nil && !correctnessNoCallerDataMutationIsReassigned(ruleContext, symbol) && signature != nil &&
		callerDataMutationIsNeverMissing(helpers.program, typeChecker.GetTypeAtLocation(parameter.Name())) &&
		callerDataMutationIsNeverMissing(helpers.program, typeChecker.GetReturnTypeOfSignature(signature))
}

// callerDataMutationTypesShowMissing says whether a type tells that its value may be `undefined`, which it does only
// where the project asks for strict null checks.
func callerDataMutationTypesShowMissing(program rule.Program) bool {
	options := program.Options()
	return type_checking.IsStrictCompilerOptionEnabled(options, options.StrictNullChecks)
}

// callerDataMutationIsNeverMissing says whether a value of a type is always there and never `undefined`. An `any` may
// be anything, and so may a value of a type that is left open. Without strict null checks no type says that a value may
// be missing, so there none is known to be there.
func callerDataMutationIsNeverMissing(program rule.Program, given *checker.Type) bool {
	const mayBeMissing = checker.TypeFlagsAnyOrUnknown | checker.TypeFlagsVoidLike | checker.TypeFlagsInstantiable
	if given == nil || !callerDataMutationTypesShowMissing(program) {
		return false
	}
	for part := range type_checking.UnionTypePartsSequence(given) {
		if type_checking.IsTypeFlagSet(part, mayBeMissing) {
			return false
		}
	}
	return true
}
