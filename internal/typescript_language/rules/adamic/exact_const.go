package adamic

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
)

/*
 * exactConst is an expression whose value carries exactly the keys its type names
 * (Adamic.md#shapes.exact-const-spread, loosened and extended by Adamic's rulings on #m9vy9pw): an exact
 * const, or a member path into one.
 *
 * # An exact const
 *
 *  - a `const` binding of a plain name, never `let`, `var`, `using`, `await using` or a destructured name;
 *  - with no annotation, since an annotated const is its annotation, a type that may hide keys;
 *  - whose initializer, past parentheses, `as const` and `satisfies` (which keep the literal's own type),
 *    is an object literal;
 *  - whose members are each a field, a getter or a method with an identifier, string or number key, a
 *    shorthand, or a spread of a fresh object literal or of another exact value, recursively. A getter keeps
 *    the key set exact, since a spread reads it into a data property under its declared type. A computed
 *    key, a setter and a `__proto__` field make it inexact: the field sets the prototype and writes no key.
 *
 * The const is named directly, through parentheses, through an import or a re-export followed to its
 * declaration in the other file, or as `NS.First` through a namespace import, since a module namespace
 * object is frozen and names the same binding. A cycle of consts or members reaching each other is not exact.
 *
 * # A member path
 *
 * `X.types` and `X.query.fields`, where X is exact, every step is a `readonly` property (from `as const`, or
 * declared readonly), and the step's own value is exact: an object literal by the same definition, or an
 * exact value it names. Readonly is what holds it: without it `X.types = wide` swaps in a value with hidden
 * keys. Only property access counts; `X['types']` and a shorthand member are not followed.
 *
 * # Type reach
 *
 * Judging an imported const reads its initializer in the file that declares it, which no shape of that
 * file promises to the reader of another, so any rule calling this stays on TypeReachContents.
 * TestRulesClaimShapesOnlyWhereTheScanAllowsIt does not see this read: it reaches the declaration through
 * ValueDeclaration, and then only Initializer and a literal's Properties, none of which the scan counts as a
 * descent outside a trusted reader. So the guard would admit a wrong Shapes claim here, and the rule keeps
 * Contents by its own choice.
 */
func exactConst(typeChecker *checker.Checker, expression *ast.Node) bool {
	return newExactReading(typeChecker, false).value(expression)
}

// exactHeld is exactConst widened by what an `@exact` contract holds exact (exactParameterHeld in
// exact_parameter.go): a fresh object literal, a conditional whose branches are both exact, a parameter its
// declaration tags `@exact`, a readonly field assigned only exact values, a read of a property its holder's type
// tags `@exact` (exact_property.go), and an unannotated const whose initializer is any of these.
func exactHeld(typeChecker *checker.Checker, expression *ast.Node) bool {
	return newExactReading(typeChecker, true).value(expression)
}

// isLiteralKey is a member's key written as an identifier, a string literal or a number literal, so the
// key it writes is the one its type names.
func isLiteralKey(key *ast.Node) bool {
	return key != nil &&
		(key.Kind == ast.KindIdentifier || key.Kind == ast.KindStringLiteral || key.Kind == ast.KindNumericLiteral)
}

// objectLiteralPastWrappers is the object literal an expression is past parentheses, `as const` and
// `satisfies`, which keep the literal's own type, or nil when it is something else.
func objectLiteralPastWrappers(expression *ast.Node) *ast.Node {
	current := expression
	for current != nil {
		current = ast.SkipParentheses(current)
		if !ast.IsConstAssertion(current) && !ast.IsSatisfiesExpression(current) {
			break
		}
		current = current.Expression()
	}
	if current == nil || current.Kind != ast.KindObjectLiteralExpression {
		return nil
	}
	return current
}

// isNamespaceImport is an identifier bound by `import * as NS`, whose value is a module's namespace object:
// frozen, so `NS.First` names the binding First itself. A TypeScript `namespace` is a plain object, and is
// not one.
func isNamespaceImport(typeChecker *checker.Checker, expression *ast.Node) bool {
	node := ast.SkipParentheses(expression)
	if node.Kind != ast.KindIdentifier {
		return false
	}
	symbol := typeChecker.GetSymbolAtLocation(node)
	if symbol == nil || symbol.Flags()&ast.SymbolFlagsAlias == 0 {
		return false
	}
	for _, declaration := range symbol.Declarations() {
		if declaration.Kind != ast.KindNamespaceImport {
			return false
		}
	}
	return len(symbol.Declarations()) > 0
}
