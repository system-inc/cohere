package adamic

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// trustsExactConsts is whether a rule may trust an exact const to carry exactly the keys its type names: the
// checker is there to judge one, and both rules that keep it exact, adamic/no-optional-widening and
// adamic/no-hidden-key-write, are on for every file the program lints. Any file that reaches the const can give it
// a key its type hides, so the trust is the whole program's, and a repository that turns either rule off anywhere
// gets none until that override goes. adamic/single-spread trusts a spread of one with it, and
// adamic/no-type-predicate an `Object.hasOwn` on one.
func trustsExactConsts(ruleContext rule.Context) bool {
	return ruleContext.TypeChecker != nil &&
		ruleContext.RuleOnEverywhere(NoOptionalWidening.Name) &&
		ruleContext.RuleOnEverywhere(NoHiddenKeyWrite.Name)
}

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
	return exactValue(typeChecker, expression, map[*ast.Node]bool{})
}

// exactValue is exactConst with judging, the declarations being judged further out: a variable
// declaration or a member's property assignment is added while its value is judged and taken back out
// after, so a value two paths reach (a diamond) is judged twice and only a true cycle ends as not exact.
//
// Mutates: judging gains a declaration while its value is judged, deleted again before it returns
func exactValue(typeChecker *checker.Checker, expression *ast.Node, judging map[*ast.Node]bool) bool {
	node := ast.SkipParentheses(expression)
	switch node.Kind {
	case ast.KindIdentifier:
		return exactBinding(typeChecker, typeChecker.GetSymbolAtLocation(node), judging)
	case ast.KindPropertyAccessExpression:
		access := node.AsPropertyAccessExpression()
		if isNamespaceImport(typeChecker, access.Expression) {
			return exactBinding(typeChecker, typeChecker.GetSymbolAtLocation(access.Name()), judging)
		}
		if !exactValue(typeChecker, access.Expression, judging) {
			return false
		}
		property := typeChecker.GetSymbolAtLocation(access.Name())
		if property == nil || !checker.CheckerIsReadonlySymbol(typeChecker, property) {
			return false
		}
		declaration := property.ValueDeclaration()
		if declaration == nil || declaration.Kind != ast.KindPropertyAssignment || judging[declaration] {
			return false
		}
		judging[declaration] = true
		defer delete(judging, declaration)
		initializer := declaration.AsPropertyAssignment().Initializer
		if literal := objectLiteralPastWrappers(initializer); literal != nil {
			return exactLiteral(typeChecker, literal, judging)
		}
		return exactValue(typeChecker, initializer, judging)
	}
	return false
}

// exactBinding is a symbol, followed through any import or re-export, that is an exact const.
//
// Mutates: judging gains a declaration while its value is judged, deleted again before it returns
func exactBinding(typeChecker *checker.Checker, symbol *ast.Symbol, judging map[*ast.Node]bool) bool {
	if symbol == nil {
		return false
	}
	declaration := checker.SkipAlias(symbol, typeChecker).ValueDeclaration()
	// IsVarConst refuses `let`, `var`, `using` and `await using`, whose flags share const's bit.
	if declaration == nil || declaration.Kind != ast.KindVariableDeclaration || !ast.IsVarConst(declaration) ||
		judging[declaration] {
		return false
	}
	variable := declaration.AsVariableDeclaration()
	if variable.Name().Kind != ast.KindIdentifier || variable.Type != nil || variable.Initializer == nil {
		return false
	}
	literal := objectLiteralPastWrappers(variable.Initializer)
	if literal == nil {
		return false
	}
	judging[declaration] = true
	defer delete(judging, declaration)
	return exactLiteral(typeChecker, literal, judging)
}

// exactLiteral is an object literal each of whose members writes a key its type names, and nothing else.
//
// Mutates: judging gains a declaration while its value is judged, deleted again before it returns
func exactLiteral(typeChecker *checker.Checker, literal *ast.Node, judging map[*ast.Node]bool) bool {
	for _, member := range literal.AsObjectLiteralExpression().Properties.Nodes {
		switch member.Kind {
		case ast.KindShorthandPropertyAssignment:
		case ast.KindPropertyAssignment:
			if !isLiteralKey(member.Name()) {
				return false
			}
			// `__proto__: value` sets the prototype and writes no key, so the type names a key the value
			// never holds.
			if member.Name().Kind != ast.KindNumericLiteral && member.Name().Text() == "__proto__" {
				return false
			}
		case ast.KindGetAccessor, ast.KindMethodDeclaration:
			if !isLiteralKey(member.Name()) {
				return false
			}
		case ast.KindSpreadAssignment:
			if inner := objectLiteralPastWrappers(member.Expression()); inner != nil {
				if !exactLiteral(typeChecker, inner, judging) {
					return false
				}
				continue
			}
			if !exactValue(typeChecker, member.Expression(), judging) {
				return false
			}
		default:
			return false
		}
	}
	return true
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
