package typescript

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// isUnsafeReturnAskedForByLibrary is whether function stands where a library writes `any` as what it wants back, as in
// `router.get('/count', (context) => context.count)` against `handler: (context: any) => any` (#e48t363). Nobody is
// told of a type by that, and whoever writes the function has no better one to give. One that writes a type of its own
// is left to the rest of the rule.
//
// A library may hand the result on under a type of its own, as `column<number>('postage', { from: (value) => value })`
// does. Somebody is told of a type then, and the rule is quiet of it. Its page says so.
//
// Where a place wants one of several functions, each has to want `any`. A library may call it as any of them.
//
// It counts only where callers get the type of the place (isUnsafeReturnGivenWhatIsWanted). That is `any` as well, so
// what differs is who can mend it: in a table under `satisfies` the function keeps its own type, and one written on it
// reaches whoever calls it.
func isUnsafeReturnAskedForByLibrary(ruleContext rule.Context, program rule.Program, function *ast.Node) bool {
	if unsafeReturnTypeAnnotation(function) != nil {
		return false
	}
	wanted := unsafeReturnWantedType(ruleContext, function)
	if wanted == nil {
		return false
	}
	signatures := type_checking.CollectAllCallSignatures(ruleContext.TypeChecker, wanted)
	return len(signatures) != 0 && !slices.ContainsFunc(signatures, func(signature *checker.Signature) bool {
		return !isAnyWrittenByLibrary(ruleContext.TypeChecker, program, signature.Declaration(),
			unsafeReturnIsAsync(function))
	}) && isUnsafeReturnGivenWhatIsWanted(ruleContext, function) && !isOverloadLostToUnsafeReturn(ruleContext, function)
}

// isOverloadLostToUnsafeReturn is whether function goes to a call that may have taken another overload, one that wants
// a type back of it, had it not returned `any`:
//
//	over(event: 'text', handler: (context: any) => string): void;
//	over(event: string, handler: (context: any) => any): void;
//
// TypeScript first looks for an overload whose types the arguments fit without an `any` to help them. So it passes over
// the first one here for `over('text', (context) => context.count)`, and takes it where the arrow says `: string`.
//
// Whether the other arguments fit that overload isn't asked, and neither is what an overload wants of a function inside
// an object or a list. Where it may be so, the return is reported.
func isOverloadLostToUnsafeReturn(ruleContext rule.Context, function *ast.Node) bool {
	argument := function
	for !ast.IsCallOrNewExpression(argument.Parent) {
		switch argument.Parent.Kind {
		case ast.KindParenthesizedExpression, ast.KindPropertyAssignment, ast.KindObjectLiteralExpression,
			ast.KindArrayLiteralExpression, ast.KindConditionalExpression, ast.KindBinaryExpression:
			argument = argument.Parent
		default:
			return false
		}
	}
	index := slices.Index(argument.Parent.Arguments(), argument)
	called := ruleContext.TypeChecker.GetTypeAtLocation(argument.Parent.Expression())
	overloads := type_checking.CollectAllCallSignatures(ruleContext.TypeChecker, called)
	if ast.IsNewExpression(argument.Parent) {
		overloads = type_checking.GetConstructSignatures(ruleContext.TypeChecker, called)
	}
	if index < 0 || len(overloads) < 2 {
		return false
	}
	return ast.SkipParentheses(argument) != function ||
		slices.ContainsFunc(overloads, func(overload *checker.Signature) bool {
			taken := ruleContext.TypeChecker.GetTypeAtPosition(overload, index)
			return slices.ContainsFunc(type_checking.CollectAllCallSignatures(ruleContext.TypeChecker, taken),
				func(signature *checker.Signature) bool {
					returned := checker.CheckerGetReturnTypeOfSignature(ruleContext.TypeChecker, signature)
					return !type_checking.TypeRecurser(returned, func(part *checker.Type) bool {
						return type_checking.IsTypeFlagSet(part, checker.TypeFlagsAny|checker.TypeFlagsUnknown|
							checker.TypeFlagsVoid|checker.TypeFlagsInstantiable)
					})
				})
		})
}

// isAnyWrittenByLibrary is whether declaration, a wanted function's, is in a library's declaration file and says there
// that it gives back `any`, or for an `async` function a promise of it. A declaration file of the project's own is no
// library's, and neither is that of a package the project links into node_modules: their authors can write a type.
//
// It's the type as declared that is read, and not the one wanted. In `map<Result>(change: (item: Item) => Result)` the
// one wanted is `any` too where the function gives that, and then whoever uses the list gets it. A type that isn't
// found is an `any` nobody wrote.
func isAnyWrittenByLibrary(
	typeChecker *checker.Checker,
	program rule.Program,
	declaration *ast.Node,
	isAsync bool,
) bool {
	if declaration == nil || declaration.Type() == nil {
		return false
	}
	file := ast.GetSourceFileOfNode(declaration)
	_, _, isInstalled := rule.InstalledPackageOf(program, file)
	if !file.IsDeclarationFile || !isInstalled && !rule.IsSourceFileDefaultLibrary(program, file) {
		return false
	}
	written := checker.CheckerGetTypeFromTypeNode(typeChecker, declaration.Type())
	if isAsync {
		written = checker.CheckerGetAwaitedType(typeChecker, written)
	}
	return written != nil && type_checking.IsTypeAnyType(written) && !type_checking.IsIntrinsicErrorType(written)
}
