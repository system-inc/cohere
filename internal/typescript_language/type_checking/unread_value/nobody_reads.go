package unread_value

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// NobodyReads is whether the type of the place function is written in says that nobody reads its value: `void` is
// written there, alone or beside something else. A promise's setup function is such a place, and so is a browser's
// `setTimeout` or `setInterval`, whose type says only that it takes a `Function`.
//
// The type is read as declared and not as the checker works it out for one call, since there the function itself has a
// say. `map((name) => log(name))` and `.catch((error) => log(error))` then look as if they wanted nothing, and both
// hand the value on.
func NobodyReads(ruleContext rule.Context, program rule.Program, function *ast.Node) bool {
	if IsPromiseSetup(ruleContext, function) || isGivenToTimer(ruleContext, program, function) {
		return true
	}
	return returnsVoid(ruleContext.TypeChecker, declaredTypeAt(ruleContext, function))
}

// declaredTypeAt is the type declared for the place expression is written in, and nil where nothing declares one.
func declaredTypeAt(ruleContext rule.Context, expression *ast.Node) *checker.Type {
	typeChecker := ruleContext.TypeChecker
	parent := expression.Parent
	switch parent.Kind {
	case ast.KindParenthesizedExpression, ast.KindConditionalExpression:
		return declaredTypeAt(ruleContext, parent)
	case ast.KindCallExpression, ast.KindNewExpression:
		return declaredParameterType(ruleContext, parent, expression)
	case ast.KindPropertyAssignment:
		object := declaredTypeAt(ruleContext, parent.Parent)
		if object == nil || parent.Parent.Kind != ast.KindObjectLiteralExpression {
			return nil
		}
		for part := range type_checking.UnionTypePartsSequence(object) {
			property := checker.CheckerGetPropertyOfType(typeChecker, part, parent.Name().Text())
			if property != nil {
				return typeChecker.GetTypeOfSymbolAtLocation(property, expression)
			}
		}
		return nil
	case ast.KindReturnStatement:
		return declaredReturnType(ruleContext, ast.GetContainingFunction(parent))
	case ast.KindArrowFunction:
		return declaredReturnType(ruleContext, parent)
	}
	return checker.CheckerGetContextualType(typeChecker, expression, checker.ContextFlagsNone)
}

// declaredReturnType is what function is declared to give back, by its own annotation or by the place it is written in.
func declaredReturnType(ruleContext rule.Context, function *ast.Node) *checker.Type {
	if function == nil {
		return nil
	}
	if annotation := function.Type(); annotation != nil {
		return checker.CheckerGetTypeFromTypeNode(ruleContext.TypeChecker, annotation)
	}
	if function.Kind != ast.KindArrowFunction && function.Kind != ast.KindFunctionExpression {
		return nil
	}
	wanted := declaredTypeAt(ruleContext, function)
	if wanted == nil {
		return nil
	}
	signatures := type_checking.CollectAllCallSignatures(ruleContext.TypeChecker, wanted)
	if len(signatures) != 1 {
		return nil
	}
	return ruleContext.TypeChecker.GetReturnTypeOfSignature(signatures[0])
}

// declaredParameterType is the type of the parameter argument is given to, in the signature call resolves to, before
// the call's own arguments fill in its type parameters.
func declaredParameterType(ruleContext rule.Context, call *ast.Node, argument *ast.Node) *checker.Type {
	typeChecker := ruleContext.TypeChecker
	resolved := typeChecker.GetResolvedSignature(call)
	if resolved == nil || resolved.Declaration() == nil {
		return nil
	}
	kind := checker.SignatureKindCall
	if call.Kind == ast.KindNewExpression {
		kind = checker.SignatureKindConstruct
	}
	position := -1
	for index, given := range call.Arguments() {
		if given == argument {
			position = index
		}
	}
	callee := call.Expression()
	for part := range type_checking.UnionTypePartsSequence(typeChecker.GetTypeAtLocation(callee)) {
		for _, signature := range typeChecker.GetSignaturesOfType(part, kind) {
			parameters := checker.ParametersOfSignature(signature)
			if signature.Declaration() != resolved.Declaration() || position < 0 || position >= len(parameters) {
				continue
			}
			return typeChecker.GetTypeOfSymbolAtLocation(parameters[position], callee)
		}
	}
	return nil
}

// returnsVoid is whether wanted is a function that gives back `void`, alone or beside something else.
func returnsVoid(typeChecker *checker.Checker, wanted *checker.Type) bool {
	if wanted == nil {
		return false
	}
	for _, signature := range type_checking.CollectAllCallSignatures(typeChecker, wanted) {
		for part := range type_checking.UnionTypePartsSequence(typeChecker.GetReturnTypeOfSignature(signature)) {
			if type_checking.IsTypeFlagSet(part, checker.TypeFlagsVoid) {
				return true
			}
		}
	}
	return false
}

// isGivenToTimer is whether function is the first argument of the global `setTimeout` or `setInterval`.
func isGivenToTimer(ruleContext rule.Context, program rule.Program, function *ast.Node) bool {
	call := function.Parent
	if !ast.IsCallExpression(call) || !ast.IsIdentifier(call.Expression()) || len(call.Arguments()) == 0 ||
		call.Arguments()[0] != function {
		return false
	}
	if name := call.Expression().Text(); name != "setTimeout" && name != "setInterval" {
		return false
	}
	return rule.IsSymbolFromDefaultLibrary(program, ruleContext.TypeChecker.GetSymbolAtLocation(call.Expression()))
}
