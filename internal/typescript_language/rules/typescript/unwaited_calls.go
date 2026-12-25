package typescript

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/caught_promise"
)

// unwaitedCalls tells which calls that stand as a statement, with nothing to wait for their promise, lose nothing by
// it. no-floating-promises asks before it reports one (#qfr228d).
type unwaitedCalls struct {
	ruleContext rule.Context
}

// losesNothing is whether statement is a call that needs nobody to wait for it: Node's test runner does, or the
// function it calls looks after itself where nobody could have waited.
func (calls unwaitedCalls) losesNothing(statement *ast.Node) bool {
	call := ast.SkipParentheses(statement.Expression())
	if !ast.IsCallExpression(call) {
		return false
	}
	around := runsAround(call)
	return calls.isWaitedForByNode(call, around) ||
		calls.isNobodysToWaitIn(around) &&
			caught_promise.HasNothingToTell(calls.ruleContext, call.Expression()) &&
			caught_promise.FateOfCall(calls.ruleContext, call) == caught_promise.Caught
}

// runsAround is the function or the class's `static` block node runs in, and nil at the top of a file.
func runsAround(node *ast.Node) *ast.Node {
	around := node.Parent
	for around != nil && !ast.IsFunctionLikeDeclaration(around) && !ast.IsClassStaticBlockDeclaration(around) {
		around = around.Parent
	}
	return around
}

// isNobodysToWaitIn is whether nobody could wait for a promise in function: `await` can't be written there, and only a
// library calls it, which takes nothing back from it.
//
// It has to be handed over where it's written. One with a name, a method and a constructor may be called by our own
// code too, which may need the work done. So may the code after one that is run at once, as `new Promise(...)` runs its
// own. function is nil at the top of a file, where a module may wait.
func (calls unwaitedCalls) isNobodysToWaitIn(function *ast.Node) bool {
	if function == nil || !ast.IsFunctionExpressionOrArrowFunction(function) || ast.IsAsyncFunction(function) ||
		!isHandedOver(function) {
		return false
	}
	places := libraryPlaces{voidPlaces{typeChecker: calls.ruleContext.TypeChecker}}
	return calls.isAskedForNothing(function) && places.isLibrarysPlace(function)
}

// isAskedForNothing is whether the type wanted where function stands takes nothing from it: `() => void`, and React's
// `() => void | (() => void)`. The DOM writes `() => any` for a listener, and `Function` for a timer, which has no
// signature to say more.
//
// One that takes a promise too, `() => void | Promise<void>`, may wait for it. One that takes a value, as `some` does,
// needs it at once, so our own code goes on right after.
func (calls unwaitedCalls) isAskedForNothing(function *ast.Node) bool {
	typeChecker := calls.ruleContext.TypeChecker
	wanted := checker.CheckerGetContextualType(typeChecker, function, checker.ContextFlagsNone)
	if wanted == nil {
		return false
	}
	for part := range type_checking.UnionTypePartsSequence(wanted) {
		for _, signature := range type_checking.GetCallSignatures(typeChecker, part) {
			given := typeChecker.GetReturnTypeOfSignature(signature)
			if type_checking.IsThenableType(typeChecker, function, given) || !takesNothing(given) {
				return false
			}
		}
	}
	return true
}

// takesNothing is whether given, the type of what a function may give back, says that whoever calls it doesn't read it.
func takesNothing(given *checker.Type) bool {
	for part := range type_checking.UnionTypePartsSequence(given) {
		if type_checking.IsTypeFlagSet(part, checker.TypeFlagsVoid|checker.TypeFlagsAny) {
			return true
		}
	}
	return false
}

// isHandedOver is whether function stands right in a place libraryPlaces knows: an argument, a JSX attribute, a
// property of an object literal, or what is assigned.
func isHandedOver(function *ast.Node) bool {
	switch place := function.Parent; place.Kind {
	case ast.KindCallExpression:
		return true
	case ast.KindNewExpression:
		// A promise runs its function at once, JavaScript's own and a library's.
		return writtenName(lastNameOf(place.Expression())) != "Promise"
	case ast.KindJsxExpression:
		return ast.IsJsxAttribute(place.Parent)
	case ast.KindPropertyAssignment:
		return true
	case ast.KindBinaryExpression:
		return ast.IsAssignmentExpression(place, false)
	}
	return false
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
