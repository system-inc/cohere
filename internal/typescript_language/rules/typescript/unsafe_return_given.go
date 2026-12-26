package typescript

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// isUnsafeReturnGivenWhatIsWanted is whether whoever calls function gets the type wanted of it, which an annotation of
// its own gives them, or the type of the place it stands in: a variable, a parameter, an `as` (#emes4g6).
//
// Some places say what they want of a function and don't give it that type, so its callers get the `any` it returns:
//
//   - `satisfies` checks what stands before it and leaves its type alone. A place around it may give the type all the
//     same, `const loaders: Loaders = { ... } satisfies Loaders`, which counts where that's the very type satisfied.
//   - the right side of a `??` or a `||` is held to the type of the left one where nothing else is wanted, and what
//     comes out is either of the two;
//   - so is a default in a pattern, `const { load = () => rows } = options`, and what a pattern takes apart, where no
//     type is written on it.
//
// Followed from the function outwards, through what it's put in and the functions that give it back.
func isUnsafeReturnGivenWhatIsWanted(ruleContext rule.Context, function *ast.Node) bool {
	wantedAt := func(expression *ast.Node) *checker.Type {
		return checker.CheckerGetContextualType(ruleContext.TypeChecker, expression, checker.ContextFlagsNone)
	}
	node := function
	for node != nil && node.Parent != nil {
		if ast.IsFunctionLike(node) && unsafeReturnTypeAnnotation(node) != nil {
			return true
		}
		place := node.Parent
		switch place.Kind {
		case ast.KindYieldExpression:
			// What is yielded goes to whoever runs the generator, and not to what the `yield` stands in.
			node = ast.GetContainingFunction(place)
			continue
		case ast.KindSatisfiesExpression:
			if wantedAt(place) != checker.CheckerGetTypeFromTypeNode(ruleContext.TypeChecker, place.Type()) {
				return false
			}
		case ast.KindBinaryExpression:
			switch place.AsBinaryExpression().OperatorToken.Kind {
			case ast.KindBarBarToken, ast.KindQuestionQuestionToken:
				if wantedAt(place) == nil {
					return false
				}
			case ast.KindAmpersandAmpersandToken, ast.KindCommaToken:
			default:
				// What is assigned has the type of what it's assigned to.
				return true
			}
		case ast.KindBindingElement:
			return ast.GetRootDeclaration(place).Type() != nil
		case ast.KindAsExpression, ast.KindTypeAssertionExpression:
			if !ast.IsConstAssertion(place) {
				return true
			}
		case ast.KindCallExpression, ast.KindNewExpression:
			if place.Expression() != node {
				return true
			}
		case ast.KindVariableDeclaration:
			return place.Type() != nil
		case ast.KindParameter:
			// One with a name of its own has the type of the place its function stands in.
			return place.Type() != nil || !ast.IsBindingPattern(place.Name())
		case ast.KindJsxExpression:
			return true
		case ast.KindPropertyDeclaration:
			if place.Type() != nil {
				return true
			}
		}
		node = place
	}
	return true
}
