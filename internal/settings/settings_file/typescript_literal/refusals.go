package typescript_literal

import "github.com/microsoft/TypeScript/tsc/shim/ast"

// valueRefusal is why an expression of this kind is not a plain value, and what to write instead.
func valueRefusal(kind ast.Kind) string {
	const unrun = "cohere reads its settings without running them, so write the value itself"
	switch kind {
	case ast.KindAsExpression, ast.KindTypeAssertionExpression, ast.KindSatisfiesExpression:
		return "a cast: it bypasses the type check, so remove it and write the value itself"
	case ast.KindParenthesizedExpression:
		return "a parenthesized expression: remove the parentheses and write the value itself"
	case ast.KindNonNullExpression:
		return "a non-null assertion: it bypasses the type check, so remove the `!`"
	case ast.KindSpreadElement:
		return "a spread element: " + unrun
	case ast.KindIdentifier:
		return "an identifier: " + unrun
	case ast.KindCallExpression:
		return "a call: " + unrun
	case ast.KindNewExpression:
		return "a `new` expression: " + unrun
	case ast.KindConditionalExpression:
		return "a conditional: " + unrun
	case ast.KindBinaryExpression:
		return "a binary expression: " + unrun
	case ast.KindTemplateExpression:
		return "a template with substitutions: write a plain string instead"
	case ast.KindRegularExpressionLiteral:
		return "a regular expression: write it as a string"
	case ast.KindArrowFunction, ast.KindFunctionExpression:
		return "a function: " + unrun
	}
	return "a value that is not plain data: write a string, number, true, false, null, array or object"
}

// propertyRefusal is why an object member of this kind is not a `name: value` pair.
func propertyRefusal(kind ast.Kind) string {
	switch kind {
	case ast.KindSpreadAssignment:
		return "a spread property: cohere reads its settings without running them, so write the properties themselves"
	case ast.KindShorthandPropertyAssignment:
		return "a shorthand property: write `name: value` with the value itself"
	case ast.KindMethodDeclaration:
		return "a method: write `name: value` with a plain value"
	case ast.KindGetAccessor, ast.KindSetAccessor:
		return "an accessor: write `name: value` with a plain value"
	}
	return "a member that is not `name: value`: write `name: value` with a plain value"
}
