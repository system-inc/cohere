package structure

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/text"
)

// eachWrittenValue hands visit every string a JSX property's initializer can give the property and writes out itself,
// with the node that writes it: the string of `variant="Ghost"`, and in braces a string, a template with no hole, both
// arms of a condition and both sides of `||` and `??`, through parentheses, `as` and `satisfies` and through each
// other.
//
// Anything else would take evaluating, and guessing is how a boundary rule starts reporting on correct code. That goes
// for `isOn && 'Ghost'` too, whose string is only half of what the property can be given.
//
// An empty text on the left of `||` never gets through, however deep it stands there, so it isn't handed on. On the
// right of `||`, and on either side of `??` alone, it does get through.
func eachWrittenValue(initializer *ast.Node, visit func(written *ast.Node, value string)) {
	if initializer == nil {
		return
	}
	switch initializer.Kind {
	case ast.KindStringLiteral:
		if initializer.Parent.Kind == ast.KindJsxAttribute {
			// Decoded as ESLint's parser decodes it, which is the value the ESLint twin reads.
			visit(initializer, text.UnescapeStringLiteralText(initializer.Text()))
			return
		}
		visit(initializer, initializer.Text())
	case ast.KindNoSubstitutionTemplateLiteral:
		visit(initializer, initializer.Text())
	case ast.KindJsxExpression, ast.KindParenthesizedExpression, ast.KindAsExpression, ast.KindSatisfiesExpression:
		eachWrittenValue(initializer.Expression(), visit)
	case ast.KindConditionalExpression:
		choice := initializer.AsConditionalExpression()
		eachWrittenValue(choice.WhenTrue, visit)
		eachWrittenValue(choice.WhenFalse, visit)
	case ast.KindBinaryExpression:
		choice := initializer.AsBinaryExpression()
		switch choice.OperatorToken.Kind {
		case ast.KindBarBarToken:
			eachWrittenValue(choice.Left, func(written *ast.Node, value string) {
				if value != "" {
					visit(written, value)
				}
			})
			eachWrittenValue(choice.Right, visit)
		case ast.KindQuestionQuestionToken:
			eachWrittenValue(choice.Left, visit)
			eachWrittenValue(choice.Right, visit)
		}
	}
}
