package typescript

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

/*
 * noUnsafeAssignmentCheckThenParameter reports a type written over the `any` a promise resolves to, and answers whether
 * it did (#99wss7f):
 *
 *	reply.json().then((data: Person) => show(data.name));
 *	                   ^^^^^^^^^^^^
 *
 * It is `const data: Person = await reply.json()` in another form, and is judged by the same comparison. A written
 * `any` claims nothing, so it is quiet, as `unknown` is, and `no-explicit-any` speaks of it. `void` and `undefined` say
 * there is nothing to use. The promise has to be the library's own `Promise` or one that extends it, since only there
 * is it known that `then` hands its first argument what was resolved to.
 */
func noUnsafeAssignmentCheckThenParameter(ruleContext rule.Context, program rule.Program, parameter *ast.Node) bool {
	written := parameter.Type()
	promise := noUnsafeAssignmentPromiseGivenTo(parameter)
	if written == nil || promise == nil {
		return false
	}
	typeChecker := ruleContext.TypeChecker
	promiseType := typeChecker.GetTypeAtLocation(promise)
	if promiseType == nil {
		return false
	}
	// `reply?.json().then(...)` calls back only where there is a promise.
	promiseType = typeChecker.GetNonNullableType(promiseType)
	if !type_checking.IsPromiseLike(program, typeChecker, promiseType) {
		return false
	}
	resolved := checker.CheckerGetAwaitedType(typeChecker, promiseType)
	if resolved == nil || !type_checking.CanBeUnsafeAssignment(typeChecker, resolved) {
		return false
	}
	claimed := checker.CheckerGetTypeFromTypeNode(typeChecker, written)
	if claimed == nil || unsafeReturnIsNothing(claimed) ||
		type_checking.IsTypeFlagSet(claimed, checker.TypeFlagsAny|checker.TypeFlagsUnknown) {
		return false
	}

	message := messageNoUnsafeAssignmentAny(noUnsafeAssignmentSenderText(ruleContext, resolved))
	if !type_checking.IsTypeAnyType(resolved) {
		receiver, sender, isUnsafe := type_checking.IsUnsafeAssignment(resolved, claimed, typeChecker, promise)
		if !isUnsafe {
			return false
		}
		message = messageNoUnsafeAssignmentUnsafe(
			"`"+typeChecker.TypeToString(sender)+"`", "`"+typeChecker.TypeToString(receiver)+"`")
	}
	message.Description += " TypeScript can't check what the promise resolves to, and takes your word that it's `" +
		typeChecker.TypeToString(claimed) + "`. Take it as `unknown` and check it before you use it."
	ruleContext.ReportRange(rule.TokenRange(ruleContext.SourceFile, parameter).WithEnd(written.End()), message)
	return true
}

// noUnsafeAssignmentPromiseGivenTo is what `.then` is called on where parameter is the first of a function written in
// place as its first argument, and nil anywhere else. A `this` parameter is given nothing, so the one after it is the
// first, and a rest parameter is written as the list and not as what was resolved to.
func noUnsafeAssignmentPromiseGivenTo(parameter *ast.Node) *ast.Node {
	callback := parameter.Parent
	if !unsafeReturnIsWrittenInPlace(callback) || parameter.AsParameterDeclaration().DotDotDotToken != nil {
		return nil
	}
	parameters := callback.Parameters()
	if len(parameters) > 1 && ast.IsThisParameter(parameters[0]) {
		parameters = parameters[1:]
	}
	if parameters[0] != parameter || ast.IsThisParameter(parameter) {
		return nil
	}
	call := ast.WalkUpParenthesizedExpressions(callback.Parent)
	if !ast.IsCallExpression(call) || !ast.IsPropertyAccessExpression(call.Expression()) ||
		call.Expression().Name().Text() != "then" {
		return nil
	}
	if len(call.Arguments()) == 0 || ast.SkipParentheses(call.Arguments()[0]) != callback {
		return nil
	}
	return call.Expression().Expression()
}
