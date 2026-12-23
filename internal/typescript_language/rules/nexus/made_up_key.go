package nexus

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/test_material"
)

// isMadeUpTestKey reports a key, node, of a value a test makes up for a parameter that declares nothing of it,
// `extra` in `frame.isValid({ kind: 'tick', extra: true })`. No type can name such a key, so its name is the test's
// data. A key of an object or a list nested in the value is the value's own. Outside a test file an object sent off as
// `unknown` is one nobody typed, and is judged.
func isMadeUpTestKey(ruleContext rule.Context, node *ast.Node) bool {
	member := objectLiteralMember(node)
	if member == nil || !test_material.IsTestFile(ruleContext.SourceFile.FileName().AsString()) {
		return false
	}
	value := member.Parent
	for {
		switch value.Parent.Kind {
		case ast.KindParenthesizedExpression, ast.KindArrayLiteralExpression, ast.KindObjectLiteralExpression,
			ast.KindPropertyAssignment:
			value = value.Parent
			continue
		}
		return isHandedToUndeclared(ruleContext.TypeChecker, value)
	}
}

// isHandedToUndeclared reports an expression that is an argument whose parameter, as the function it is handed to
// writes it, is `unknown` or a type parameter with no constraint.
func isHandedToUndeclared(typeChecker *checker.Checker, value *ast.Node) bool {
	call := value.Parent
	if call.Kind != ast.KindCallExpression && call.Kind != ast.KindNewExpression {
		return false
	}
	position := slices.Index(call.Arguments(), value)
	signature := typeChecker.GetResolvedSignature(call)
	if position < 0 || signature == nil || signature.Declaration() == nil {
		return false
	}
	parameters := signature.Declaration().Parameters()
	if len(parameters) > 0 && ast.IsThisParameter(parameters[0]) {
		parameters = parameters[1:]
	}
	if len(parameters) == 0 {
		return false
	}
	annotation := parameters[min(position, len(parameters)-1)].Type()
	if parameters[min(position, len(parameters)-1)].AsParameterDeclaration().DotDotDotToken != nil {
		// A rest parameter's list says what each argument is.
		if annotation == nil || annotation.Kind != ast.KindArrayType {
			return false
		}
		annotation = annotation.AsArrayTypeNode().ElementType
	}
	if annotation == nil {
		return false
	}
	declared := typeChecker.GetTypeFromTypeNode(annotation)
	if declared.Flags()&checker.TypeFlagsTypeParameter == 0 {
		return declared.Flags()&checker.TypeFlagsUnknown != 0
	}
	return slices.ContainsFunc(declared.Symbol().Declarations(), func(declaration *ast.Node) bool {
		return declaration.Kind == ast.KindTypeParameter && declaration.AsTypeParameterDeclaration().Constraint == nil
	})
}
