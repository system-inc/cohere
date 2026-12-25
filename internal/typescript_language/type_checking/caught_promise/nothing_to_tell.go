package caught_promise

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// HasNothingToTell is whether given, a function where it is handed over or a method, gives back nothing once its
// promise is done: `Promise<void>`, however it is called.
//
// One that catches everything may still answer how it went, `Promise<boolean>`, and where nothing waits for it that
// answer is what gets lost. The `null` of `() => save().catch(() => null)` is no answer: it stands where nothing came.
func HasNothingToTell(ruleContext rule.Context, given *ast.Node) bool {
	typeChecker := ruleContext.TypeChecker
	signatures := type_checking.CollectAllCallSignatures(typeChecker, typeChecker.GetTypeAtLocation(given))
	for _, signature := range signatures {
		told := typeChecker.GetReturnTypeOfSignature(signature)
		if !tellsOnly(typeChecker, told, nothing) &&
			(!tellsOnly(typeChecker, told, nothing|checker.TypeFlagsNull) || !isNullOfItsCatch(ruleContext, given)) {
			return false
		}
	}
	return len(signatures) > 0
}

// nothing is what a promise with no answer gives.
const nothing = checker.TypeFlagsVoid | checker.TypeFlagsUndefined | checker.TypeFlagsNever

// tellsOnly is whether every part of what told, a promise's type or a plain one, comes to is one of flags.
func tellsOnly(typeChecker *checker.Checker, told *checker.Type, flags checker.TypeFlags) bool {
	for part := range type_checking.UnionTypePartsSequence(checker.CheckerGetAwaitedType(typeChecker, told)) {
		if !type_checking.IsTypeFlagSet(part, flags) {
			return false
		}
	}
	return true
}

// isNullOfItsCatch is whether given, which may give back `null`, ends in a `.catch` that does nothing, on a promise that
// has nothing to tell itself. So its `null` can only be what that `.catch` gives.
func isNullOfItsCatch(ruleContext rule.Context, given *ast.Node) bool {
	judgment := newPromiseJudgment(ruleContext)
	return judgment.isFunctionCaught(judgment.functionOf(given), atItsEnd) && judgment.beforeCatch != nil &&
		tellsOnly(ruleContext.TypeChecker, ruleContext.TypeChecker.GetTypeAtLocation(judgment.beforeCatch), nothing)
}
