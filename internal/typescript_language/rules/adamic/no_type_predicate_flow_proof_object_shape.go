package adamic

import (
	"errors"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
)

/*
 * An object shape proven field by field (Adamic.md#narrowing.object-shape, ruled on #tv4mket).
 *
 *     valid:   interface GroupInterface { id?: string; operator: 'And' | 'Or'; filters?: readonly GroupInterface[] }
 *              function isGroup(value: unknown): value is GroupInterface {
 *                  return typeof value === 'object' && value !== null &&
 *                      (!('id' in value) || value.id === undefined || typeof value.id === 'string') &&
 *                      'operator' in value && (value.operator === 'And' || value.operator === 'Or') &&
 *                      (!('filters' in value) || value.filters === undefined ||
 *                          (Array.isArray(value.filters) && value.filters.every(isGroup)));
 *              }
 *
 * tsc narrows `value.operator` on its test and not `value`, so the proof composes the claim itself. A return whose
 * value is `typeof value === 'object' && value !== null` on the unchanged parameter, joined by `&&` to one test per
 * member of the claim I, proves `value is I` when:
 *
 *   - I is one object type, not a union and not a class's instance, with no index signature, no call or construct
 *     signature, and no method or function-typed member: `typeof === 'function'` proves Function, never a signature;
 *   - every member of I is tested once, reading `value.member` directly, and nothing else is tested. A test is a `||`
 *     of tests on that member alone, read as the types of the present values it answers true for: `typeof` with a
 *     primitive's name, a literal `===`, `=== undefined` and `=== null`, `Array.isArray` (`unknown[]`), a call of a
 *     program function the gate proves with the member as its claimed argument (the forwarder rule), or
 *     `Array.isArray(value.m) && value.m.every(p)`. The last proves `readonly P[]` where `p` is a predicate of this
 *     file the gate proves, under #1178's conditions: lib's `every` read off the member, and I's member readonly; or,
 *     in an optional member, `p` the predicate itself by symbol, never written (recursiveSelf), proving
 *     `readonly I[]` by induction on depth. An opaque check, a schema's `check` among them, proves nothing per element;
 *   - the types a member's test accepts make exactly its declared type. A required member's test implies presence,
 *     or a `'k' in value` beside it says so. An optional member's test accepts it absent, by `!('k' in value)` or by
 *     `=== undefined`, and its declared type is read as checker.CheckerGetNonMissingTypeOfSymbol reads it: with
 *     undefined under exactOptionalPropertyTypes off, and without it under the option, where present-and-undefined
 *     isn't the type, so there `!('k' in value) || test` is the spelling.
 *
 * A literal compare proves that member's value only, never another member's layout, so it isn't the tag that can lie.
 * `value` may carry keys I doesn't name: the claim is width, not exact. The premise, as Adamic names it, is that a
 * member read returns what the next read of it returns until something writes it, the premise every narrowing here
 * stands on, discriminants and hasOwn included; stage 0 holds it stricter and owes this form as #xwkxcwh (i).
 *
 * A test that reads a copy, the record a helper such as objectRecordOf returns, is not on the parameter and refuses:
 * a proof about the copy is about a snapshot of the value's keys, not the value.
 */

// objectShapeTest is what one member's test answers true for: the member's name, whether it accepts the member
// absent, the types of the present values it accepts, and whether one of them is an array proven by `every`, whose
// readonly element type must match the declared one exactly, or the predicate's own array.
type objectShapeTest struct {
	key       string
	absent    bool
	types     []*checker.Type
	every     bool
	recursive bool

	// bareArray is whether the test is `Array.isArray(value.k)` and nothing else, which an `every` conjunct after it
	// may complete.
	bareArray bool
}

// objectShapeMember is what the conjunction says of one member: whether a `'k' in value` conjunct says it is present,
// and its one test. A bare `Array.isArray(value.m)` conjunct waits for a `value.m.every(p)` conjunct after it.
type objectShapeMember struct {
	present  bool
	tests    int
	test     objectShapeTest
	arrayAt  bool
	everyHit bool
}

// objectShapeReturn is the conjuncts after the object test when a return's value is the unchanged parameter tested
// an object, `typeof value === 'object' && value !== null` in either order, joined by `&&` to at least one more
// conjunct. Its second answer is false for anything else, which leaves the return to the trusted checks.
func (proof *noTypePredicateFlowProof) objectShapeReturn(expression *ast.Node) ([]*ast.Node, bool) {
	var conjuncts []*ast.Node
	var flatten func(node *ast.Node)
	flatten = func(written *ast.Node) {
		node := ast.SkipParentheses(written)
		if node.Kind == ast.KindBinaryExpression &&
			node.AsBinaryExpression().OperatorToken.Kind == ast.KindAmpersandAmpersandToken {
			flatten(node.AsBinaryExpression().Left)
			flatten(node.AsBinaryExpression().Right)
			return
		}
		conjuncts = append(conjuncts, node)
	}
	flatten(expression)
	if len(conjuncts) < 3 {
		return nil, false
	}
	typed, nonNull := false, false
	for _, conjunct := range conjuncts[:2] {
		typed = typed || proof.objectShapeTypeofObject(conjunct)
		nonNull = nonNull || proof.objectShapeNotNull(conjunct)
	}
	if !typed || !nonNull {
		return nil, false
	}
	return conjuncts[2:], true
}

// objectShapeTypeofObject reports whether node is `typeof value === 'object'`, either way round, on the unchanged
// parameter.
func (proof *noTypePredicateFlowProof) objectShapeTypeofObject(node *ast.Node) bool {
	if node.Kind != ast.KindBinaryExpression ||
		node.AsBinaryExpression().OperatorToken.Kind != ast.KindEqualsEqualsEqualsToken {
		return false
	}
	binary := node.AsBinaryExpression()
	for _, sides := range [][2]*ast.Node{{binary.Left, binary.Right}, {binary.Right, binary.Left}} {
		value, far := ast.SkipParentheses(sides[0]), ast.SkipParentheses(sides[1])
		if value.Kind == ast.KindTypeOfExpression &&
			proof.reference(ast.SkipParentheses(value.AsTypeOfExpression().Expression)) &&
			far.Kind == ast.KindStringLiteral && far.Text() == "object" {
			return true
		}
	}
	return false
}

// objectShapeNotNull reports whether node is `value !== null`, either way round, on the unchanged parameter.
func (proof *noTypePredicateFlowProof) objectShapeNotNull(node *ast.Node) bool {
	if node.Kind != ast.KindBinaryExpression ||
		node.AsBinaryExpression().OperatorToken.Kind != ast.KindExclamationEqualsEqualsToken {
		return false
	}
	binary := node.AsBinaryExpression()
	left, right := ast.SkipParentheses(binary.Left), ast.SkipParentheses(binary.Right)
	return proof.reference(left) && right.Kind == ast.KindNullKeyword ||
		proof.reference(right) && left.Kind == ast.KindNullKeyword
}

// objectShapePresence is the member a conjunct says is present, `'k' in value`, or "".
func (proof *noTypePredicateFlowProof) objectShapePresence(node *ast.Node) string {
	if node.Kind != ast.KindBinaryExpression || node.AsBinaryExpression().OperatorToken.Kind != ast.KindInKeyword {
		return ""
	}
	key := ast.SkipParentheses(node.AsBinaryExpression().Left)
	if key.Kind != ast.KindStringLiteral || !proof.reference(ast.SkipParentheses(node.AsBinaryExpression().Right)) {
		return ""
	}
	return key.Text()
}

// returnedObjectShape proves a return whose value is the object test joined to member tests (objectShapeReturn), on
// each path: the true side is the claim, once objectShapeRefusal holds, and the false side holds nothing, since a
// conjunct answering false rules its member's value, or its presence, out of the claim.
func (proof *noTypePredicateFlowProof) returnedObjectShape(conjuncts []*ast.Node, paths []predicateFlowPath) error {
	if refusal := proof.objectShapeRefusal(conjuncts); refusal != nil {
		return refusal
	}
	for range paths {
		proof.trueTypes = append(proof.trueTypes, proof.target)
	}
	return nil
}

// objectShapeRefusal is why the conjuncts don't prove the claim member by member, or nil when they do.
func (proof *noTypePredicateFlowProof) objectShapeRefusal(conjuncts []*ast.Node) error {
	typeChecker := proof.ruleContext.TypeChecker
	if refusal := proof.objectShapeClaimRefusal(); refusal != nil {
		return refusal
	}
	members := map[string]*objectShapeMember{}
	member := func(key string) *objectShapeMember {
		if members[key] == nil {
			members[key] = &objectShapeMember{}
		}
		return members[key]
	}
	for _, conjunct := range conjuncts {
		if key := proof.objectShapePresence(conjunct); key != "" {
			if member(key).present {
				return errors.New("`" + key + "` is said present twice")
			}
			member(key).present = true
			continue
		}
		if key, element, recursive, refusal := proof.objectShapeEvery(conjunct); key != "" {
			if refusal != nil {
				return refusal
			}
			entry := member(key)
			if !entry.arrayAt || entry.everyHit {
				return errors.New("`" + key + "`'s `every` isn't joined to one `Array.isArray` of it before it")
			}
			if recursive {
				return errors.New("`" + key + "` recurses into the predicate itself while required, and the form " +
					"takes recursion only through an optional member")
			}
			entry.everyHit = true
			entry.test.types = []*checker.Type{proof.objectShapeReadonlyArrayOf(element)}
			entry.test.every = true
			continue
		}
		test, refusal := proof.objectShapeBranch(conjunct)
		if refusal != nil {
			return refusal
		}
		entry := member(test.key)
		entry.tests++
		entry.test = test
		entry.arrayAt = test.bareArray
	}

	for _, property := range typeChecker.GetPropertiesOfType(proof.target) {
		name := property.Name()
		entry, tested := members[name]
		delete(members, name)
		if !tested || entry.tests == 0 {
			return errors.New("`" + name + "` is a member of the claim that no test reads")
		}
		if entry.tests > 1 {
			return errors.New("`" + name + "` is tested more than once")
		}
		if refusal := proof.objectShapeMemberRefusal(property, entry); refusal != nil {
			return refusal
		}
	}
	for name := range members {
		return errors.New("`" + name + "` is tested, and the claim has no such member")
	}
	return nil
}

// objectShapeClaimRefusal is why the claim can't be proven field by field, or nil: it must be one object type, an
// object or an intersection and so never a union, not a class's instance, with no index, call or construct signature,
// and no function-typed member, a method among them, since a method's type has a call signature. No trusted test
// proves a signature, so a function-typed member is refused here by name rather than left to its test's refusal.
func (proof *noTypePredicateFlowProof) objectShapeClaimRefusal() error {
	typeChecker := proof.ruleContext.TypeChecker
	target := proof.target
	if target.Flags()&(checker.TypeFlagsObject|checker.TypeFlagsIntersection) == 0 {
		return errors.New("the claim isn't one object type to prove field by field")
	}
	if symbol := target.Symbol(); symbol != nil && symbol.Flags()&ast.SymbolFlagsClass != 0 {
		return errors.New("the claim is a class's instance, which a plain object with its fields isn't")
	}
	if len(typeChecker.GetIndexInfosOfType(target)) != 0 ||
		len(typeChecker.GetSignaturesOfType(target, checker.SignatureKindCall)) != 0 ||
		len(typeChecker.GetSignaturesOfType(target, checker.SignatureKindConstruct)) != 0 {
		return errors.New("the claim has an index, call or construct signature, which no field test proves")
	}
	for _, property := range typeChecker.GetPropertiesOfType(target) {
		for _, part := range hasOwnMembers(typeChecker.GetTypeOfSymbol(property)) {
			if len(typeChecker.GetSignaturesOfType(part, checker.SignatureKindCall)) != 0 ||
				len(typeChecker.GetSignaturesOfType(part, checker.SignatureKindConstruct)) != 0 {
				return errors.New("`" + property.Name() + "` is a method or function-typed, and " +
					"`typeof === 'function'` proves Function, never a signature")
			}
		}
	}
	return nil
}

// objectShapeMemberRefusal is why a member's test doesn't make exactly its declared type, or nil when it does.
func (proof *noTypePredicateFlowProof) objectShapeMemberRefusal(property *ast.Symbol, entry *objectShapeMember) error {
	typeChecker := proof.ruleContext.TypeChecker
	name := property.Name()
	accepted := typeChecker.GetUnionType(entry.test.types)
	absent := entry.test.absent
	for _, each := range entry.test.types {
		absent = absent || each == typeChecker.GetUndefinedType()
	}
	optional := property.Flags()&ast.SymbolFlagsOptional != 0
	if entry.test.recursive && !optional {
		return errors.New("`" + name + "` recurses into the predicate itself while required, and the form takes " +
			"recursion only through an optional member")
	}
	var declared *checker.Type
	if optional {
		if entry.present {
			return errors.New("`" + name + "` is optional, and `'" + name + "' in value` refuses it absent")
		}
		if !absent {
			return errors.New("`" + name + "` is optional, and its test refuses it absent")
		}
		declared = checker.CheckerGetNonMissingTypeOfSymbol(typeChecker, property)
	} else {
		// A test answering true for the member absent, or for undefined, which an absent member reads as, proves it
		// present only beside `'k' in value`.
		if !entry.present && absent {
			return errors.New("`" + name + "` is required, and its test accepts it absent or undefined with no " +
				"`'" + name + "' in value` saying it is present")
		}
		declared = typeChecker.GetTypeOfSymbol(property)
	}
	same := checker.CheckerIsTypeIdenticalTo(typeChecker, accepted, declared)
	if !same && !entry.test.every {
		// A bare `Array.isArray` proves `unknown[]`, which a readonly array of unknown holds as well.
		same = proof.sameWithoutReadonly(accepted, declared, map[[2]*checker.Type]bool{})
	}
	if !same {
		return errors.New("`" + name + "` is tested as " + typeChecker.TypeToString(accepted) +
			", which isn't its declared " + typeChecker.TypeToString(declared))
	}
	return nil
}

// objectShapeBranch reads one member's test: a `||` of tests on that member alone (objectShapeDisjunct).
func (proof *noTypePredicateFlowProof) objectShapeBranch(written *ast.Node) (objectShapeTest, error) {
	test := objectShapeTest{}
	disjuncts := 0
	var read func(node *ast.Node) error
	read = func(written *ast.Node) error {
		node := ast.SkipParentheses(written)
		if node.Kind == ast.KindBinaryExpression &&
			node.AsBinaryExpression().OperatorToken.Kind == ast.KindBarBarToken {
			if refusal := read(node.AsBinaryExpression().Left); refusal != nil {
				return refusal
			}
			return read(node.AsBinaryExpression().Right)
		}
		disjunct, refusal := proof.objectShapeDisjunct(node)
		if refusal != nil {
			return refusal
		}
		if test.key != "" && disjunct.key != test.key {
			return errors.New("one test reads both `" + test.key + "` and `" + disjunct.key + "`")
		}
		test.key = disjunct.key
		test.absent = test.absent || disjunct.absent
		test.types = append(test.types, disjunct.types...)
		test.every = test.every || disjunct.every
		test.recursive = test.recursive || disjunct.recursive
		test.bareArray = disjunct.bareArray
		disjuncts++
		return nil
	}
	if refusal := read(written); refusal != nil {
		return objectShapeTest{}, refusal
	}
	test.bareArray = test.bareArray && disjuncts == 1
	return test, nil
}

// objectShapeDisjunct reads one test on a member of the parameter: `!('k' in value)`, answering true for it absent;
// `typeof value.k` with a primitive's name; `value.k ===` a literal, `undefined` or `null`; `Array.isArray(value.k)`;
// a proven predicate's call on it; or `(Array.isArray(value.k) && value.k.every(p))`. A refusal for anything else.
func (proof *noTypePredicateFlowProof) objectShapeDisjunct(node *ast.Node) (objectShapeTest, error) {
	typeChecker := proof.ruleContext.TypeChecker
	// `!('k' in value)`, `=== undefined`, `=== null` and `typeof` read as the Error fields proof reads them.
	if key, absent, accepted := proof.errorFieldDisjunct(node); key != "" {
		if absent {
			return objectShapeTest{key: key, absent: true}, nil
		}
		return objectShapeTest{key: key, types: []*checker.Type{accepted}}, nil
	}
	switch node.Kind {
	case ast.KindBinaryExpression:
		binary := node.AsBinaryExpression()
		switch binary.OperatorToken.Kind {
		case ast.KindEqualsEqualsEqualsToken:
			for _, sides := range [][2]*ast.Node{{binary.Left, binary.Right}, {binary.Right, binary.Left}} {
				key := proof.errorFieldRead(ast.SkipParentheses(sides[0]))
				far := ast.SkipParentheses(sides[1])
				if key != "" && proof.literal(far) {
					return objectShapeTest{key: key, types: []*checker.Type{typeChecker.GetTypeAtLocation(far)}}, nil
				}
			}
		case ast.KindAmpersandAmpersandToken:
			left := ast.SkipParentheses(binary.Left)
			right := ast.SkipParentheses(binary.Right)
			key := proof.objectShapeArrayOf(left)
			everyKey, element, recursive, refusal := proof.objectShapeEvery(right)
			if key != "" && everyKey == key {
				if refusal != nil {
					return objectShapeTest{}, refusal
				}
				return objectShapeTest{
					key:       key,
					types:     []*checker.Type{proof.objectShapeReadonlyArrayOf(element)},
					every:     true,
					recursive: recursive,
				}, nil
			}
		}
	case ast.KindCallExpression:
		if key := proof.objectShapeArrayOf(node); key != "" {
			return objectShapeTest{
				key:       key,
				types:     []*checker.Type{proof.objectShapeUnknownArray()},
				bareArray: true,
			}, nil
		}
		if key, claim := proof.objectShapeProvenCall(node); key != "" {
			return objectShapeTest{key: key, types: []*checker.Type{claim}}, nil
		}
	}
	return objectShapeTest{}, errors.New("`" + proof.ruleContext.SourceFile.Text()[node.Pos():node.End()] +
		"` is no trusted test of one member of " + proof.parameter.Name().Text())
}

// objectShapeArrayOf is the member `Array.isArray(value.k)` tests, as the default library's built-in predicate the
// proof trusts (predicateBuiltinPredicateCall), or "".
func (proof *noTypePredicateFlowProof) objectShapeArrayOf(node *ast.Node) string {
	if node.Kind != ast.KindCallExpression ||
		proof.trustsBuiltin.predicateCall == nil ||
		!proof.trustsBuiltin.predicateCall(node) {
		return ""
	}
	callee := ast.SkipParentheses(node.AsCallExpression().Expression)
	arguments := node.AsCallExpression().Arguments.Nodes
	if callee.Kind != ast.KindPropertyAccessExpression || callee.Name().Text() != "isArray" || len(arguments) != 1 {
		return ""
	}
	return proof.errorFieldRead(ast.SkipParentheses(arguments[0]))
}

// objectShapeEvery reads `value.k.every(p)`: lib's `every` read off a member of the unchanged parameter with no
// optional chain, handed one predicate. Its answers are the member, the element type `p` proves, and whether `p` is the
// predicate itself (recursiveSelf), the element type then being the claim. A refusal when `p` is anything but the
// predicate itself or a function of this file the gate proves, an opaque check among them. "" when node isn't such a
// call at all.
func (proof *noTypePredicateFlowProof) objectShapeEvery(node *ast.Node) (string, *checker.Type, bool, error) {
	typeChecker := proof.ruleContext.TypeChecker
	if node.Kind != ast.KindCallExpression || node.Flags&ast.NodeFlagsOptionalChain != 0 {
		return "", nil, false, nil
	}
	callee := ast.SkipParentheses(node.AsCallExpression().Expression)
	arguments := node.AsCallExpression().Arguments.Nodes
	if callee.Kind != ast.KindPropertyAccessExpression || len(arguments) != 1 {
		return "", nil, false, nil
	}
	key := proof.errorFieldRead(ast.SkipParentheses(callee.Expression()))
	if key == "" || proof.trustsBuiltin.arrayEvery == nil ||
		!proof.trustsBuiltin.arrayEvery(typeChecker.GetSymbolAtLocation(callee.Name())) {
		return "", nil, false, nil
	}
	element := ast.SkipParentheses(arguments[0])
	if proof.recursiveSelf(element) {
		return key, proof.target, true, nil
	}
	opaque := errors.New("`" + key + "`'s elements are checked by `" +
		proof.ruleContext.SourceFile.Text()[element.Pos():element.End()] +
		"`, which is neither this predicate nor a predicate of this file the gate proves")
	if element.Kind != ast.KindIdentifier || proof.provenFunction == nil {
		return key, nil, false, opaque
	}
	declaration := proof.provenFunction(element)
	if declaration == nil || ast.GetSourceFileOfNode(declaration) != proof.ruleContext.SourceFile {
		return key, nil, false, opaque
	}
	signature := typeChecker.GetSignatureFromDeclaration(declaration)
	if signature == nil {
		return key, nil, false, opaque
	}
	claim := typeChecker.GetTypePredicateOfSignature(signature)
	if claim == nil || claim.Kind() != checker.TypePredicateKindIdentifier || claim.Type() == nil ||
		claim.ParameterIndex() != 0 {
		return key, nil, false, opaque
	}
	return key, claim.Type(), false, nil
}

// objectShapeProvenCall is the member a call hands, at its claimed parameter with no spread before it, to a program
// function the gate proves (provenFunction), and that function's claim, under the forwarder rule; "" otherwise.
func (proof *noTypePredicateFlowProof) objectShapeProvenCall(node *ast.Node) (string, *checker.Type) {
	typeChecker := proof.ruleContext.TypeChecker
	if proof.provenFunction == nil || node.Flags&ast.NodeFlagsOptionalChain != 0 {
		return "", nil
	}
	call := node.AsCallExpression()
	signature := typeChecker.GetResolvedSignature(node)
	if signature == nil {
		return "", nil
	}
	claim := typeChecker.GetTypePredicateOfSignature(signature)
	if claim == nil || claim.Kind() != checker.TypePredicateKindIdentifier || claim.Type() == nil {
		return "", nil
	}
	index := int(claim.ParameterIndex())
	if index < 0 || index >= len(call.Arguments.Nodes) {
		return "", nil
	}
	for _, argument := range call.Arguments.Nodes[:index+1] {
		if argument.Kind == ast.KindSpreadElement {
			return "", nil
		}
	}
	key := proof.errorFieldRead(ast.SkipParentheses(call.Arguments.Nodes[index]))
	if key == "" || proof.provenFunction(ast.SkipParentheses(call.Expression)) == nil {
		return "", nil
	}
	return key, claim.Type()
}

// objectShapeUnknownArray is `unknown[]`, what `Array.isArray` alone proves of a member, read as builtinReading reads
// lib's `any[]`: the checker's array of unknown, interned, so every bare test reads the same type.
func (proof *noTypePredicateFlowProof) objectShapeUnknownArray() *checker.Type {
	return proof.objectShapeArrayOfType("Array", proof.ruleContext.TypeChecker.GetUnknownType())
}

// objectShapeReadonlyArrayOf is `readonly element[]`, what an `every` with a proven predicate proves of a member.
func (proof *noTypePredicateFlowProof) objectShapeReadonlyArrayOf(element *checker.Type) *checker.Type {
	return proof.objectShapeArrayOfType("ReadonlyArray", element)
}

// objectShapeArrayOfType is lib's generic global, Array or ReadonlyArray, of element, or unknown when lib doesn't
// declare it as the generic it is, which then matches no member's type.
func (proof *noTypePredicateFlowProof) objectShapeArrayOfType(global string, element *checker.Type) *checker.Type {
	typeChecker := proof.ruleContext.TypeChecker
	symbol := checker.GlobalsOfChecker(typeChecker).Get(global)
	if symbol == nil {
		return typeChecker.GetUnknownType()
	}
	declared := checker.CheckerGetDeclaredTypeOfSymbol(typeChecker, symbol)
	parameters := typeChecker.GetTypeArguments(declared)
	if len(parameters) != 1 {
		return typeChecker.GetUnknownType()
	}
	return checker.CheckerInstantiateType(typeChecker, declared, checker.NewTypeMapper(
		parameters,
		[]*checker.Type{element},
	))
}
