package typescript

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/reference"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

/*
 * unsafeReturnPromisedType is what whoever awaits functionNode's result is told they get, `Person` where the function
 * is to return a `Promise<Person>`, and nil where it promises nothing of the kind (#yc7pnyb).
 *
 * The promise is the function's own annotation, read as the rest of the rule reads it (callSignatures), or the type
 * wanted where the function is handed over: an argument, a property, an object's method, a variable. With neither, the
 * caller gets the `any` itself and hears about it there. So it is where one of several signatures promises `any` or
 * `unknown`. A promise of nothing, `Promise<void>`, has nobody reading what it resolves to.
 */
func unsafeReturnPromisedType(
	ruleContext rule.Context,
	functionNode *ast.Node,
	callSignatures []*checker.Signature,
) *checker.Type {
	var promised *checker.Type
	for _, returnType := range unsafeReturnPromisedReturns(ruleContext, functionNode, callSignatures) {
		if returnType == nil {
			continue
		}
		awaited := checker.CheckerGetAwaitedType(ruleContext.TypeChecker, returnType)
		if awaited == nil {
			continue
		}
		if type_checking.IsTypeFlagSet(awaited, checker.TypeFlagsAny|checker.TypeFlagsUnknown) {
			return nil
		}
		if promised == nil && !unsafeReturnIsNothing(awaited) &&
			type_checking.IsThenableType(ruleContext.TypeChecker, functionNode, returnType) {
			promised = awaited
		}
	}
	return promised
}

// unsafeReturnPromisedReturns is each type functionNode is to return: a getter's annotation, which no call signature
// holds, the return of each signature its annotation gives it, or of each one wanted where it is handed over.
func unsafeReturnPromisedReturns(
	ruleContext rule.Context,
	functionNode *ast.Node,
	callSignatures []*checker.Signature,
) []*checker.Type {
	annotation := unsafeReturnTypeAnnotation(functionNode)
	if annotation != nil && functionNode.Kind == ast.KindGetAccessor {
		return []*checker.Type{checker.CheckerGetTypeFromTypeNode(ruleContext.TypeChecker, annotation)}
	}
	promising := callSignatures
	if annotation == nil {
		wanted := unsafeReturnWantedType(ruleContext, functionNode)
		if wanted == nil {
			return nil
		}
		promising = type_checking.CollectAllCallSignatures(ruleContext.TypeChecker, wanted)
	}
	returnTypes := make([]*checker.Type, 0, len(promising))
	for _, signature := range promising {
		returnTypes = append(returnTypes, checker.CheckerGetReturnTypeOfSignature(ruleContext.TypeChecker, signature))
	}
	return returnTypes
}

// unsafeReturnWantedType is the type wanted where a function with no return annotation is handed over, or nil where
// nothing is. The checker is asked itself, and not type_checking.GetContextualType, which answers as upstream's helper
// does and says nothing of a function in a property or behind a return.
func unsafeReturnWantedType(ruleContext rule.Context, functionNode *ast.Node) *checker.Type {
	switch {
	case functionNode.Kind == ast.KindFunctionExpression, functionNode.Kind == ast.KindArrowFunction:
		return checker.CheckerGetContextualType(ruleContext.TypeChecker, functionNode, checker.ContextFlagsNone)
	case ast.IsObjectLiteralMethod(functionNode):
		return ruleContext.TypeChecker.GetContextualTypeForObjectLiteralElement(functionNode, checker.ContextFlagsNone)
	}
	return nil
}

// unsafeReturnIsNothing is whether awaited is `void` or `undefined`, alone or together.
func unsafeReturnIsNothing(awaited *checker.Type) bool {
	return !type_checking.TypeRecurser(awaited, func(part *checker.Type) bool {
		return !type_checking.IsTypeFlagSet(part, checker.TypeFlagsVoidLike)
	})
}

/*
 * unsafeReturnIsSaidInCallback is whether the `any` a returned chain resolves to is already reported at the callback
 * it comes from, so one loss is one finding:
 *
 *	return fetch(url).then((response) => response.json()).then((data) => data.person);
 *	                                                                     ^ reported here
 *
 * The callback of the last `then` or `catch` gives the chain its value, and a `finally` passes on what came before it.
 * A chain kept in a constant of this file first is the same chain. A callback that returns `response.json()` itself is
 * not reported, since nothing is promised there, and neither is a function given by name, so for those the return
 * speaks.
 */
func unsafeReturnIsSaidInCallback(ruleContext rule.Context, returnNode *ast.Node) bool {
	var followed []*ast.Symbol
	for chain := ast.SkipParentheses(returnNode); ; chain = ast.SkipParentheses(chain) {
		if chain.Kind == ast.KindIdentifier {
			initializer, symbol := reference.ConstantInitializer(ruleContext, chain)
			if initializer == nil || slices.Contains(followed, symbol) {
				return false
			}
			chain, followed = initializer, append(followed, symbol)
			continue
		}
		if !ast.IsCallExpression(chain) || !ast.IsPropertyAccessExpression(chain.Expression()) {
			return false
		}
		link := chain.Expression()
		switch link.Name().Text() {
		case "then":
			return unsafeReturnReportsACallback(ruleContext, chain)
		case "catch":
			if unsafeReturnReportsACallback(ruleContext, chain) {
				return true
			}
		case "finally":
		default:
			return false
		}
		chain = link.Expression()
	}
}

// unsafeReturnReportsACallback is whether the rule reports a return of a function written among call's arguments.
func unsafeReturnReportsACallback(ruleContext rule.Context, call *ast.Node) bool {
	isReported := func(returned *ast.Node) bool {
		_, isUnsafe := judgeUnsafeReturn(ruleContext, returned)
		return isUnsafe
	}
	return slices.ContainsFunc(call.Arguments(), func(argument *ast.Node) bool {
		callback := ast.SkipParentheses(argument)
		if callback.Kind != ast.KindArrowFunction && callback.Kind != ast.KindFunctionExpression {
			return false
		}
		body := callback.Body()
		if body == nil {
			return false
		}
		if body.Kind != ast.KindBlock {
			return isReported(body)
		}
		return ast.ForEachReturnStatement(body, func(statement *ast.Node) bool {
			returned := statement.AsReturnStatement().Expression
			return returned != nil && isReported(returned)
		})
	})
}
