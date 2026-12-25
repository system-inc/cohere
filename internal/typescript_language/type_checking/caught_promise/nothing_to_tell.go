package caught_promise

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// nothing is what a promise with no answer gives.
const nothing = checker.TypeFlagsVoid | checker.TypeFlagsUndefined | checker.TypeFlagsNever

// objectLike is the type of an object. Node's `response` is two put together, `ServerResponse & { req: ... }`.
const objectLike = checker.TypeFlagsObject | checker.TypeFlagsIntersection

// HasNothingToTell is whether given, a function where it is handed over or a method, gives back nothing once its
// promise is done: `Promise<void>`, however it is called.
//
// One that catches everything may still answer how it went, `Promise<boolean>`, and where nothing waits for it that
// answer is what gets lost. The `null` of `() => save().catch(() => null)` is no answer: it stands where nothing came.
// Nor is the `response` that `return response.end('done')` gives back, which nobody in the project asked for.
func HasNothingToTell(ruleContext rule.Context, given *ast.Node) bool {
	typeChecker := ruleContext.TypeChecker
	signatures := type_checking.CollectAllCallSignatures(typeChecker, typeChecker.GetTypeAtLocation(given))
	for _, signature := range signatures {
		told := typeChecker.GetReturnTypeOfSignature(signature)
		if !tellsOnly(typeChecker, told, nothing) &&
			(!tellsOnly(typeChecker, told, nothing|checker.TypeFlagsNull) || !isNullOfItsCatch(ruleContext, given)) &&
			!givesOnlyWhatItCalledOn(ruleContext, given, signature) {
			return false
		}
	}
	return len(signatures) > 0
}

// givesOnlyWhatItCalledOn is whether each `return` of the function given stands for has nothing to tell, or gives back
// what a library's method handed back (isWhatItCalledOn). signature is given's own. One whose type is written, by the
// function or by the constant it's kept in, tells what that type says, since somebody asked for it.
func givesOnlyWhatItCalledOn(ruleContext rule.Context, given *ast.Node, signature *checker.Signature) bool {
	function := newPromiseJudgment(ruleContext).functionOf(given)
	if function == nil || function.Body() == nil || function.Type() != nil || signature.Declaration() != function {
		return false
	}
	typeChecker := ruleContext.TypeChecker
	tells := func(value *ast.Node) bool {
		return !tellsOnly(typeChecker, typeChecker.GetTypeAtLocation(value), nothing) &&
			!isWhatItCalledOn(typeChecker, value)
	}
	if body := function.Body(); body.Kind != ast.KindBlock {
		return !tells(body)
	}
	// A `return` in a function written inside is that function's.
	return !findsInOwnCode(function.Body(), func(node *ast.Node) bool {
		return ast.IsReturnStatement(node) && node.Expression() != nil && tells(node.Expression())
	})
}

// isWhatItCalledOn is whether value is a call of a library's own method that hands back the object it's called on, by
// their types, for more to be said to it: `response.end('done')`, `reply.status(404).send()`. It did its work, and the
// object was there before. Any other value is an answer, `names.join()` and `Response.json(done)`. So are a text, a
// list and a promise, whose methods make a new one of the same type.
func isWhatItCalledOn(typeChecker *checker.Checker, value *ast.Node) bool {
	call := ast.SkipParentheses(value)
	if !ast.IsCallExpression(call) || !ast.IsPropertyAccessExpression(call.Expression()) {
		return false
	}
	object := typeChecker.GetTypeAtLocation(call.Expression().Expression())
	return typeChecker.GetTypeAtLocation(call) == object && type_checking.IsTypeFlagSet(object, objectLike) &&
		!checker.CheckerIsArrayType(typeChecker, object) && !type_checking.IsThenableType(typeChecker, value, object) &&
		rule.IsDeclaredOnlyInDeclarationFiles(typeChecker.GetSymbolAtLocation(call.Expression().Name()))
}

// tellsOnly is whether every part of what told, a promise's type or a plain one, comes to is one of flags.
func tellsOnly(typeChecker *checker.Checker, told *checker.Type, flags checker.TypeFlags) bool {
	for part := range type_checking.UnionTypePartsSequence(checker.CheckerGetAwaitedType(typeChecker, told)) {
		if !type_checking.IsTypeFlagSet(part, flags) {
			return false
		}
	}
	return true
}

// isNullOfItsCatch is whether given, which may give back `null`, ends in a `.catch` that does nothing, on a promise
// that has nothing to tell itself. So its `null` can only be what that `.catch` gives.
func isNullOfItsCatch(ruleContext rule.Context, given *ast.Node) bool {
	judgment := newPromiseJudgment(ruleContext)
	return judgment.isFunctionCaught(judgment.functionOf(given), atItsEnd) && judgment.beforeCatch != nil &&
		tellsOnly(ruleContext.TypeChecker, ruleContext.TypeChecker.GetTypeAtLocation(judgment.beforeCatch), nothing)
}
