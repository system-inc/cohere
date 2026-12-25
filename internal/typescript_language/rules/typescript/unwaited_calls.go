package typescript

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// unwaitedCalls tells which calls that stand as a statement, with nothing to wait for their promise, lose nothing by
// it. no-floating-promises asks before it reports one (#qfr228d).
type unwaitedCalls struct {
	ruleContext rule.Context
}

// losesNothing is whether statement is a call that needs nobody to wait for it, since Node's test runner does.
func (calls unwaitedCalls) losesNothing(statement *ast.Node) bool {
	call := ast.SkipParentheses(statement.Expression())
	if !ast.IsCallExpression(call) {
		return false
	}
	return calls.isWaitedForByNode(call, runsAround(call))
}

// runsAround is the function or the class's `static` block node runs in, and nil at the top of a file.
func runsAround(node *ast.Node) *ast.Node {
	around := node.Parent
	for around != nil && !ast.IsFunctionLikeDeclaration(around) && !ast.IsClassStaticBlockDeclaration(around) {
		around = around.Parent
	}
	return around
}

// isWaitedForByNode is whether call is a test of `node:test` where the runner waits for it by itself and reports its
// failure: at the top of a file, or in the body of a `describe` or a `suite`. In another test's body Node 22 cancels it
// as that one ends, and which Node runs it can't be seen.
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
