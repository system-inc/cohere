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
// answer is what gets lost.
func HasNothingToTell(ruleContext rule.Context, given *ast.Node) bool {
	typeChecker := ruleContext.TypeChecker
	signatures := type_checking.CollectAllCallSignatures(typeChecker, typeChecker.GetTypeAtLocation(given))
	for _, signature := range signatures {
		told := checker.CheckerGetAwaitedType(typeChecker, typeChecker.GetReturnTypeOfSignature(signature))
		for part := range type_checking.UnionTypePartsSequence(told) {
			if !type_checking.IsTypeFlagSet(part,
				checker.TypeFlagsVoid|checker.TypeFlagsUndefined|checker.TypeFlagsNever) {
				return false
			}
		}
	}
	return len(signatures) > 0
}
