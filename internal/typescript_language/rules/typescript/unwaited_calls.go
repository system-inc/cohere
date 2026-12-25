package typescript

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/caught_promise"
)

// unwaitedCalls tells of a call that stands as a statement, with nothing to wait for its promise, whether anything is
// lost by it. no-floating-promises asks before it reports one (#qfr228d).
type unwaitedCalls struct {
	ruleContext rule.Context
}

// losesNothing is whether statement is a call that needs nobody to wait for it, since Node's test runner does.
func (calls unwaitedCalls) losesNothing(statement *ast.Node) bool {
	call := ast.SkipParentheses(statement.Expression())
	if !ast.IsCallExpression(call) {
		return false
	}
	return calls.isWaitedForByNode(call, type_checking.GetParentFunctionNode(call))
}

// isCaughtInside is whether statement is a call of a function that is seen to catch every failure itself and to have no
// answer, so that neither a `.catch` nor what it gives back is what's missing.
func (calls unwaitedCalls) isCaughtInside(statement *ast.Node) bool {
	call := ast.SkipParentheses(statement.Expression())
	return ast.IsCallExpression(call) &&
		caught_promise.FateOfCall(calls.ruleContext, call) == caught_promise.Caught &&
		caught_promise.HasNothingToTell(calls.ruleContext, call.Expression())
}

// isWaitedForByNode is whether call is a test of `node:test` where the runner waits for it by itself and reports its
// failure: at the top of a file, or in the body of a `describe` or a `suite`. In another test's body Node 22 cancels it
// as that one ends, and which Node runs it can't be seen. around is the function call stands in, nil at the top.
func (calls unwaitedCalls) isWaitedForByNode(call *ast.Node, around *ast.Node) bool {
	if !calls.isOfNodeTest(call, "test", "it", "describe", "suite") {
		return false
	}
	return around == nil ||
		ast.IsCallExpression(around.Parent) && calls.isOfNodeTest(around.Parent, "describe", "suite")
}

// isOfNodeTest is whether call runs what `node:test` exports under one of names, by its import and not by the name it
// has here. The module gives `test` as its default too.
func (calls unwaitedCalls) isOfNodeTest(call *ast.Node, names ...string) bool {
	exported := rule.ExportNameIn(calls.ruleContext.TypeChecker, call.Expression(), "node:test")
	if exported == "default" {
		exported = "test"
	}
	return slices.Contains(names, exported)
}
