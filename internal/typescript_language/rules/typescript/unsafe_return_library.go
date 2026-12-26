package typescript

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/wanted_signature"
)

// isUnsafeReturnAskedForByLibrary is whether function stands where a library writes `any` as what it wants back, as in
// `router.get('/count', (context) => context.count)` against `handler: (context: any) => any` (#e48t363). Nobody is
// told of a type by that, and whoever writes the function has no better one to give. One that writes a type of its own
// is left to the rest of the rule.
//
// A library may hand the result on under a type of its own, as `column<number>('postage', { from: (value) => value })`
// does. Somebody is told of a type then, and the rule is quiet of it. Its page says so.
//
// What the place wants is read as somebody wrote it (wanted_signature), and never from what TypeScript works out. In
// `give(() => (flag ? (context: any) => context.count : theirs))` that is the type of `theirs`, a library's function
// that stands beside ours, and the library asked for nothing.
//
// Where a place wants one of several functions, each has to want `any`. A library may call it as any of them. One that
// is only held to a type, under `satisfies` or by `keep<T extends Handler>(handler: T): T`, keeps its own, and whoever
// calls it gets the `any`.
//
// A function is asked about once, and the answer kept for its other returns while the file is judged.
func isUnsafeReturnAskedForByLibrary(ruleContext rule.Context, program rule.Program, function *ast.Node) bool {
	if unsafeReturnTypeAnnotation(function) != nil {
		return false
	}
	kept := rule.Cached(ruleContext.FileCache, "typescript.unsafeReturnAskedForByLibrary", func() map[*ast.Node]bool {
		return map[*ast.Node]bool{}
	})
	isAsked, isKept := kept[function]
	if !isKept {
		wanted := wanted_signature.Of(ruleContext.TypeChecker, function)
		isAsked = len(wanted.Declarations) != 0 && !wanted.IsHeld &&
			!slices.ContainsFunc(wanted.Declarations, func(declaration *ast.Node) bool {
				return !isAnyWrittenByLibrary(ruleContext.TypeChecker, program, declaration,
					unsafeReturnIsAsync(function))
			}) && !isOverloadLostToUnsafeReturn(ruleContext, function, wanted.Call)
		kept[function] = isAsked
	}
	return isAsked
}

// isOverloadLostToUnsafeReturn is whether call, which wants function, may have taken another overload, one that wants a
// type back of it, had function not returned `any`. It's nil where a written type wants function.
//
//	over(event: 'text', handler: (context: any) => string): void;
//	over(event: string, handler: (context: any) => any): void;
//
// TypeScript first looks for an overload whose types the arguments fit without an `any` to help them. So it passes over
// the first one here for `over('text', (context) => context.count)`, and takes it where the arrow says `: string`.
//
// Whether the other arguments fit that overload isn't asked, and neither is what an overload wants of a function that
// isn't an argument itself, but in an object or a list, say. Where it may be so, the return is reported.
func isOverloadLostToUnsafeReturn(ruleContext rule.Context, function *ast.Node, call *ast.Node) bool {
	if call == nil {
		return false
	}
	var called *ast.Node
	index := -1
	if ast.IsCallOrNewExpression(call) {
		called = call.Expression()
		index = slices.IndexFunc(call.Arguments(), func(argument *ast.Node) bool {
			return ast.SkipParentheses(argument) == function
		})
	} else {
		called = call.TagName()
	}
	calledType := ruleContext.TypeChecker.GetTypeAtLocation(called)
	overloads := type_checking.CollectAllCallSignatures(ruleContext.TypeChecker, calledType)
	if ast.IsNewExpression(call) {
		overloads = type_checking.GetConstructSignatures(ruleContext.TypeChecker, calledType)
	}
	return len(overloads) > 1 && (index < 0 ||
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
		}))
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
	if declaration.Type() == nil {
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
