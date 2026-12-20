package adamic

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/flow"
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
 *    key counts as the key it names when the checker types its expression as exactly one string or number
 *    literal (singleKeyName), the same fact as writing the key out. Any other computed key, a setter and a
 *    `__proto__` field make it inexact: the field sets the prototype and writes no key, where a computed
 *    `['__proto__']` writes an own key of that name.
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
 * keys. Only property access counts; `X['types']` and a shorthand member are not followed. An unannotated const
 * whose initializer is such a path, `const parts = X.types`, is the same object, and is exact as the path is
 * (Adamic's ruling on #wj299b1). A cast (`as T`, `<T>`) anywhere on the way holds nothing exact.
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
	return newExactReading(typeChecker, false, nil).value(expression)
}

// exactHeld is exactConst widened by what an ExactType contract holds exact (exactParameterHeld in
// exact_parameter.go): a fresh object literal, a conditional whose branches are both exact, a parameter its
// declaration marks, a readonly field assigned only exact values, a read of a property its holder's type
// marks (exact_property.go), a call to a function or method declaring its result exact through a receiver it
// trusts (exact_result.go, nominalClasses answering whether adamic/nominal-class makes every class nominal), and an
// unannotated const whose initializer is any of these.
func exactHeld(typeChecker *checker.Checker, nominalClasses func() bool, expression *ast.Node) bool {
	return newExactReading(typeChecker, true, nominalClasses).value(expression)
}

// exactPartOf is whether the part of an exact value that a path of steps reaches is exact too, as the member path
// naming it would be (Adamic's ruling on #wj299b1): each step a property of the type before it, read from valueType,
// the exact value's own type, that readonlyMember holds exact. Any other step, an element or a type argument, reaches
// nothing a member path names. The caller has judged the value itself exact.
func exactPartOf(typeChecker *checker.Checker, valueType *checker.Type, path []flow.Step) bool {
	reading := newExactReading(typeChecker, false, nil)
	current := valueType
	for _, step := range path {
		if step.Kind != flow.StepProperty || current == nil {
			return false
		}
		property := checker.CheckerGetPropertyOfType(typeChecker, current, step.Name)
		if !reading.readonlyMember(property) {
			return false
		}
		current = checker.CheckerGetTypeOfSymbol(typeChecker, property)
	}
	return true
}

// exactThroughMember is whether an expression exactConst judges is reached through a member of an exact value, so its
// exactness rests on that member staying readonly: a member path, `X.types`, or a const bound to one, `const parts =
// X.types`. `NS.First` through a namespace import names a binding, no member.
func exactThroughMember(typeChecker *checker.Checker, expression *ast.Node) bool {
	node := ast.SkipParentheses(expression)
	if node.Kind == ast.KindIdentifier {
		symbol := typeChecker.GetSymbolAtLocation(node)
		if symbol == nil {
			return false
		}
		declaration := checker.SkipAlias(symbol, typeChecker).ValueDeclaration()
		if declaration == nil || declaration.Kind != ast.KindVariableDeclaration ||
			declaration.AsVariableDeclaration().Initializer == nil {
			return false
		}
		node = ast.SkipParentheses(declaration.AsVariableDeclaration().Initializer)
	}
	return node.Kind == ast.KindPropertyAccessExpression &&
		!isNamespaceImport(typeChecker, node.AsPropertyAccessExpression().Expression)
}

// namesOneKey is whether a member's key is one known key, so the key it writes is the one its type names: an
// identifier, a string literal or a number literal, or a computed name whose expression the checker types as
// exactly one key (singleKeyName).
func namesOneKey(typeChecker *checker.Checker, key *ast.Node) bool {
	if key == nil {
		return false
	}
	switch key.Kind {
	case ast.KindIdentifier, ast.KindStringLiteral, ast.KindNumericLiteral:
		return true
	case ast.KindComputedPropertyName:
		_, named := singleKeyName(typeChecker.GetTypeAtLocation(key.Expression()))
		return named
	}
	return false
}

// singleKeyName is the one key a computed name of keyType names, and whether it names one (Adamic's ruling on
// #08f9hp2, amending Adamic.md#shapes.exact-contract-views): a single string or number literal type, keyed by the
// checker's own property name for it, so `[-0]`, `[1e21]` and `[0x10]` name "0", "1e+21" and "16" as the
// language does. `string`, a union, a template literal type and a `unique symbol` name no one key: stage 0's keying
// of a symbol member isn't settled. The checker's type is trusted, as everywhere in the contract; a literal type
// reached through a cast is no-unchecked-cast's to judge.
func singleKeyName(keyType *checker.Type) (string, bool) {
	if keyType == nil || keyType.Flags()&checker.TypeFlagsStringOrNumberLiteral == 0 {
		return "", false
	}
	return checker.GetPropertyNameFromType(keyType), true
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
