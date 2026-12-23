package adamic

import (
	"errors"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

/*
 * `Object.hasOwn(record, key)` as the flow proof's test that key is one of record's own keys
 * (Adamic.md#narrowing.has-own-key, ruled on #835xbe4).
 *
 *     valid:   const ButtonVariants = { Primary: 'primary', Secondary: 'secondary' };
 *              function isButtonVariant(value: unknown): value is keyof typeof ButtonVariants {
 *                  return typeof value === 'string' && Object.hasOwn(ButtonVariants, value);
 *              }
 *
 * tsc narrows nothing on the call, since lib declares it `hasOwn(o: object, v: PropertyKey): boolean`, so the proof
 * reads its answer itself, both ways. True means key is an own key of record, which is one of record's declared keys
 * when record is exact: its own keys are a subset of the ones its type names. False means key is not an own key,
 * which rules out every declared key only when each is present. So the record must be:
 *
 *   - exact, by exactConst (Adamic.md#shapes.exact-const-spread), and trusted as #m9vy9pw's spread trust is, only
 *     while adamic/no-optional-widening, adamic/no-hidden-key-write and adamic/invariant-mutable are on for every
 *     file the program lints and as severe there as this rule is here (trustsExactConsts). Neither a proof within the
 *     file nor `as const` holds: an exported const can be aliased anywhere it is imported, and readonly stops a write
 *     to a value, never a key added through an alias;
 *   - free of optional members, spread sources included, so every declared key is present. A required member
 *     can't be deleted under strict (TS2790);
 *   - keyed only by identifiers and string literals. A numeric key's `keyof` is a number, `0`, while hasOwn answers
 *     true for the string `'0'`, so the claim would call a string a number. A `__proto__` key sets the prototype in
 *     a literal and makes no own key, while tsc may list it.
 *
 * The call is the default library's `Object.hasOwn`, resolved by the checker as libraryFunction resolves a built-in,
 * with its signature declared in a default library, so a program's own `Object`, a look-alike `hasOwn` and an overload
 * a program merges into ObjectConstructor are refused. The key is the unchanged parameter, its second argument.
 *
 * It is taken as a return's whole value, or as the right of `&&` whose left the proof trusts (`typeof value ===
 * 'string' && Object.hasOwn(record, value)`), which is how every one written in the census reads. The true side is
 * what the left narrows the parameter to, cut to the record's keys: `string` reads as every key, a string literal is
 * kept only when it is one, and anything else refuses, since hasOwn turns a number into its text before it looks.
 * The false side, starting from the claim, is what the left's false side leaves, with what its true side leaves
 * after the record's keys are taken out, and must hold nothing. Anywhere else, an `if` or under `!` or `||`, the call
 * is not a test, and the predicate is refused as an opaque call's is.
 */

// objectHasOwn is the default library's function an `Object.hasOwn` call resolves to, as libraryFunction names it.
const objectHasOwn = "ObjectConstructor.hasOwn"

// hasOwnReturn is the record's keys as a union of string literal types, and the left of `&&` the proof must take
// first (nil for a call alone), when a return's value is a trusted `Object.hasOwn` on the parameter: the call alone,
// or the right of `&&` whose left the proof trusts. Nil keys when it is neither.
func (proof *noTypePredicateFlowProof) hasOwnReturn(expression *ast.Node) (*checker.Type, *ast.Node) {
	if expression.Kind == ast.KindCallExpression {
		return proof.hasOwnKeys(expression), nil
	}
	if expression.Kind != ast.KindBinaryExpression ||
		expression.AsBinaryExpression().OperatorToken.Kind != ast.KindAmpersandAmpersandToken {
		return nil, nil
	}
	binary := expression.AsBinaryExpression()
	right := ast.SkipParentheses(binary.Right)
	if right.Kind != ast.KindCallExpression {
		return nil, nil
	}
	keys := proof.hasOwnKeys(right)
	if keys == nil || !proof.check(binary.Left) {
		return nil, nil
	}
	return keys, binary.Left
}

// hasOwnKeys is the record's keys, a union of string literal types, when call is the default library's
// `Object.hasOwn` with the unchanged parameter as its key and a record the proof trusts, and nil otherwise. When the
// call is lib's on the parameter and the record falls short, lyingTest names how, for the refusal to say.
func (proof *noTypePredicateFlowProof) hasOwnKeys(call *ast.Node) *checker.Type {
	typeChecker := proof.scope.typeChecker
	arguments := call.AsCallExpression().Arguments.Nodes
	if len(arguments) != 2 ||
		!proof.reference(ast.SkipParentheses(arguments[1])) ||
		proof.trustsBuiltin.hasOwnCall == nil ||
		!proof.trustsBuiltin.hasOwnCall(call) {
		return nil
	}
	record := arguments[0]
	if !exactConst(typeChecker, record) {
		proof.lyingTest = "`Object.hasOwn` proves a key only on an exact const, an unannotated const bound to an " +
			"object literal, and this record isn't one"
		return nil
	}
	properties := typeChecker.GetPropertiesOfType(typeChecker.GetTypeAtLocation(record))
	keys := make([]*checker.Type, 0, len(properties))
	for _, property := range properties {
		if property.Flags()&ast.SymbolFlagsOptional != 0 {
			proof.lyingTest = "`Object.hasOwn` proves a key only on a record whose every key is present, and `" +
				property.Name() + "` is optional"
			return nil
		}
		if !hasOwnPlainKey(property) {
			proof.lyingTest = "`Object.hasOwn` proves a key only on a record keyed by identifiers and string " +
				"literals other than `__proto__`, and `" + property.Name() + "` isn't one"
			return nil
		}
		keys = append(keys, typeChecker.GetStringLiteralType(property.Name()))
	}
	// Asked last, so the refusal names the trust only when it alone stands between the record and the proof.
	if trust := proof.scope.trustsExact(); !trust.held {
		proof.lyingTest = "`Object.hasOwn` proves a key only on an exact const, trusted where " +
			"adamic/no-optional-widening, adamic/no-hidden-key-write and adamic/invariant-mutable are on for every " +
			"linted file and as severe there as this rule, and the settings " + trust.weakened.Said(trust.guard)
		return nil
	}
	return typeChecker.GetUnionType(keys)
}

// predicateLibraryHasOwnCall reports whether call, which isn't an optional call, is the default library's
// `Object.hasOwn`: the checker resolves its callee to lib's ObjectConstructor.hasOwn (libraryFunction), so a program's
// own `Object` and a `hasOwn` property of the program's object are refused, and the signature it resolves the call to
// is declared in a default library, so an overload the program merges into ObjectConstructor is refused too.
func predicateLibraryHasOwnCall(typeChecker *checker.Checker, program rule.Program, call *ast.Node) bool {
	if call.Kind != ast.KindCallExpression || call.Flags&ast.NodeFlagsOptionalChain != 0 ||
		libraryFunction(typeChecker, program, call.AsCallExpression().Expression, []string{"hasOwn"}) != objectHasOwn {
		return false
	}
	signature := typeChecker.GetResolvedSignature(call)
	if signature == nil || signature.Declaration() == nil {
		return false
	}
	declarationFile := ast.GetSourceFileOfNode(signature.Declaration())
	return declarationFile != nil && rule.IsSourceFileDefaultLibrary(program, declarationFile)
}

// hasOwnPlainKey reports whether every declaration of a record's property names it with an identifier or a string
// literal, other than `__proto__`, so its `keyof` is the string hasOwn compares. A property with no declaration, which
// no exact const's member makes, refuses.
func hasOwnPlainKey(property *ast.Symbol) bool {
	declarations := property.Declarations()
	if len(declarations) == 0 {
		return false
	}
	for _, declaration := range declarations {
		name := declaration.Name()
		if name == nil ||
			(name.Kind != ast.KindIdentifier && name.Kind != ast.KindStringLiteral) ||
			name.Text() == "__proto__" {
			return false
		}
	}
	return true
}

// returnedHasOwn proves a return whose value is a trusted `Object.hasOwn` (hasOwnReturn), alone or after guard, on
// each path both ways: the true side, guard's true narrowing cut to keys, joins the true returns that proveBody holds
// identical to the claim, which puts each inside it, since each is a union of string literals; the false side,
// starting from the claim, must hold nothing once guard's false side and its true side less keys are joined. A guard
// whose true side tsc can't narrow, `kind !== 'Open'` on a string, leaves every key on the true side, and its false
// side, holding `'Open'`, is what refuses it.
func (proof *noTypePredicateFlowProof) returnedHasOwn(
	guard *ast.Node,
	keys *checker.Type,
	paths []predicateFlowPath,
) error {
	typeChecker := proof.scope.typeChecker
	claimed := proof.mutableArrays(proof.target)
	for _, path := range paths {
		passed := path
		if guard != nil {
			passed = proof.branch(path, guard, true)
		}
		narrowed := proof.builtinReading(proof.narrowed(passed, proof.declared))
		owned := hasOwnKeysWithin(typeChecker, narrowed, keys)
		if owned == nil {
			return errors.New("`Object.hasOwn` is handed " + proof.parameter.Name().Text() + " as " +
				typeChecker.TypeToString(narrowed) + ", which holds a value that isn't a string, and hasOwn " +
				"matches a key by its text")
		}
		proof.trueTypes = append(proof.trueTypes, owned)

		remaining := []*checker.Type{hasOwnKeysRemoved(typeChecker, proof.narrowed(passed, claimed), keys)}
		if guard != nil {
			remaining = append(remaining, proof.narrowed(proof.branch(path, guard, false), claimed))
		}
		if proof.mayHold(typeChecker.GetUnionType(remaining)) {
			return errors.New("false return can still contain " + typeChecker.TypeToString(proof.target))
		}
	}
	return nil
}

// hasOwnKeysWithin is what a value of type narrowed is once hasOwn has found it among keys: `string` reads as every
// key, a string literal is kept when it is one, and never stays never. Nil when narrowed holds anything else, a
// number, an enum's string, a template literal or an object, whose text hasOwn compares rather than the value.
func hasOwnKeysWithin(typeChecker *checker.Checker, narrowed, keys *checker.Type) *checker.Type {
	owned := []*checker.Type{}
	for _, member := range hasOwnMembers(narrowed) {
		switch {
		case member.Flags()&checker.TypeFlagsNever != 0:
		case member.Flags()&checker.TypeFlagsEnumLiteral != 0:
			return nil
		case member.Flags()&checker.TypeFlagsString != 0:
			owned = append(owned, keys)
		case member.Flags()&checker.TypeFlagsStringLiteral != 0:
			if hasOwnIsKey(member, keys) {
				owned = append(owned, member)
			}
		default:
			return nil
		}
	}
	return typeChecker.GetUnionType(owned)
}

// hasOwnKeysRemoved is a narrowed type with each string literal among keys taken out, every other member kept: a value
// hasOwn found among none of the keys is none of them, since each is present.
func hasOwnKeysRemoved(typeChecker *checker.Checker, narrowed, keys *checker.Type) *checker.Type {
	kept := []*checker.Type{}
	for _, member := range hasOwnMembers(narrowed) {
		if member.Flags()&checker.TypeFlagsStringLiteral != 0 &&
			member.Flags()&checker.TypeFlagsEnumLiteral == 0 &&
			hasOwnIsKey(member, keys) {
			continue
		}
		kept = append(kept, member)
	}
	return typeChecker.GetUnionType(kept)
}

// hasOwnIsKey reports whether a string literal type is one of keys, which the checker interns, so the same text is
// the same type.
func hasOwnIsKey(literal, keys *checker.Type) bool {
	for _, key := range hasOwnMembers(keys) {
		if key == literal {
			return true
		}
	}
	return false
}

// hasOwnMembers is a type's union members, or the type alone.
func hasOwnMembers(subject *checker.Type) []*checker.Type {
	if subject.Flags()&checker.TypeFlagsUnion != 0 {
		return subject.Types()
	}
	return []*checker.Type{subject}
}
