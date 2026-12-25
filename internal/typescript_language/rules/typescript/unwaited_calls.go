package typescript

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/reference"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/caught_promise"
)

// nodeTestForms are the forms that `test`, `it`, `describe` and `suite` each have, as `test.skip`. Node's runner waits
// for them where it waits for the plain ones.
var nodeTestForms = []string{"skip", "only", "todo"}

// unwaitedCalls tells of a call that stands as a statement, with nothing to wait for its promise, whether anything is
// lost by it. no-floating-promises asks before it reports one (#qfr228d).
type unwaitedCalls struct {
	ruleContext rule.Context
}

// losesNothing is whether statement is a call that needs nobody to wait for it, since Node's test runner does. Where
// the file may end its own process, the runner may be gone before a test is done, with nothing to say so.
func (calls unwaitedCalls) losesNothing(statement *ast.Node) bool {
	call := ast.SkipParentheses(statement.Expression())
	if !ast.IsCallExpression(call) {
		return false
	}
	return calls.isWaitedForByNode(call, type_checking.GetParentFunctionNode(call)) && !calls.mayEndTheProcess()
}

// mayEndTheProcess is whether the file calls Node's own `process.exit` or `process.abort` anywhere, hands it to a call,
// as `setTimeout(process.exit, 100)` does, or imports it by itself. The answer is one for the whole file, so the file
// is looked through once, however many tests ask, and not at all where its text holds neither name.
func (calls unwaitedCalls) mayEndTheProcess() bool {
	return rule.Cached(calls.ruleContext.FileCache, "typescript.mayEndTheProcess", func() bool {
		return slices.ContainsFunc([]string{"exit", "abort"}, func(name string) bool {
			return strings.Contains(calls.ruleContext.SourceFile.Text(), name) &&
				slices.ContainsFunc(reference.IdentifiersNamed(calls.ruleContext, name), calls.isEndOfTheProcess)
		})
	})
}

// isEndOfTheProcess is whether identifier names what ends the process (mayEndTheProcess) where it's called, handed to a
// call or imported. One that's only read or written over, as a test does that puts its own in its place, ends nothing.
func (calls unwaitedCalls) isEndOfTheProcess(identifier *ast.Node) bool {
	function := identifier
	if ast.IsPropertyAccessExpression(function.Parent) && function.Parent.Name() == function {
		function = function.Parent
	}
	return (ast.IsCallExpression(function.Parent) || ast.IsImportSpecifier(function.Parent)) &&
		type_checking.EndsTheProgram(calls.ruleContext.TypeChecker, function)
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
// has here, or a form of one: `it.skip`, `it.only` or `it.todo`. The module gives `test` as its default too, and the
// forms of `test` by themselves.
func (calls unwaitedCalls) isOfNodeTest(call *ast.Node, names ...string) bool {
	typeChecker, called := calls.ruleContext.TypeChecker, call.Expression()
	exported := rule.ExportNameIn(typeChecker, called, "node:test")
	if exported == "" && ast.IsPropertyAccessExpression(called) &&
		slices.Contains(nodeTestForms, called.Name().Text()) {
		exported = rule.ExportNameIn(typeChecker, called.Expression(), "node:test")
	}
	if exported == "default" || slices.Contains(nodeTestForms, exported) {
		exported = "test"
	}
	return slices.Contains(names, exported)
}
