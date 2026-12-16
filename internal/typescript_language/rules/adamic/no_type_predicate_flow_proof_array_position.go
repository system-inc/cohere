package adamic

import (
	"strconv"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
)

/*
 * `Array.isArray(parameter[N])` as the flow proof's test of which member of a union of tuples the parameter is
 * (Adamic.md#narrowing.array-position-discriminant, ruled on #fx409cc).
 *
 *     valid:   function hasRowsFirst(
 *                  parameters: readonly [options: OptionsInterface, body: () => void]
 *                      | readonly [rows: readonly Row[], body: (row: Row) => void],
 *              ): parameters is readonly [rows: readonly Row[], body: (row: Row) => void] {
 *                  return Array.isArray(parameters[0]);
 *              }
 *
 * tsc narrows `parameters[0]` on the call and not `parameters`, so the proof reads the answer itself, in narrowed:
 * each path keeps the array-position tests it passed, and the parameter's narrowing along the path keeps only the
 * members whose item at N is an array when the test was true, and only the others when it was false. The proof's
 * existing checks then hold the true side inside the claim and the claim's false side empty, which is the claim being
 * exactly the members whose item is an array, both ways. A test is read when it is an `if`'s whole condition or a
 * return's whole value, under any number of `!`. Anywhere else, inside `&&` or `||`, it narrows nothing, so it can
 * only make the proof refuse.
 *
 * The narrowing holds only when, at the point it is applied, the type being cut is decided:
 *
 *   - every member is a tuple whose elements up to and including N are required, so N is a literal index each member
 *     has at that position (a rest, variadic or optional element before it moves or removes it);
 *   - each member's item at N is wholly an array, every member of it an array or a tuple type, or wholly not one: no
 *     member is `any`, `unknown`, a type parameter or an intersection, and neither `readonly unknown[]` (the ruling's
 *     probe) nor lib's widest array, `Array.isArray`'s own claim `any[]`, is assignable to it under the checker's
 *     relation, weak-type detection included. `object`, `{ length: number }` and `Iterable<unknown>` can hold an array
 *     and refuse. So does an object type naming `length` or a numeric key or carrying a number index signature, such
 *     as `ArrayLike<string>` or `{ 0: string }`: a tuple or a typed array can be one, though neither probe is
 *     assignable to it. Those refusals, the `any[]` probe and the intersection are narrower than the ruling's wording,
 *     which only accepts less.
 *
 * When the type isn't decided the test narrows nothing, and the claim refuses as an untrusted test's would. The
 * position isn't written between the test and the return: a write to it is a statement that runs code, which restarts
 * every path with no tests (predicateKeepsFacts), so the test made before it no longer narrows. A readonly tuple can't
 * be written there at all. `Array.isArray` is the default library's own, resolved as every built-in predicate is
 * (predicateBuiltinPredicateCall), and adamic/no-instanceof-redefinition guards its redefinition.
 */

// predicateArrayPosition is one array-position test a path passed: the index it tested, whether the item there was
// found to be an array, and the probe, lib's `any[]` as `Array.isArray` claims it, that an item which could hold an
// array accepts.
type predicateArrayPosition struct {
	index int
	array bool
	probe *checker.Type
}

// arrayPositionTest is the test expression makes of the parameter once it is found truth: `Array.isArray(p[N])` on
// the unchanged parameter with a literal index, past parentheses and any number of `!`, each of which turns truth
// over. False when expression is anything else.
func (proof *noTypePredicateFlowProof) arrayPositionTest(
	expression *ast.Node,
	truth bool,
) (predicateArrayPosition, bool) {
	node := ast.SkipParentheses(expression)
	array := truth
	for node.Kind == ast.KindPrefixUnaryExpression &&
		node.AsPrefixUnaryExpression().Operator == ast.KindExclamationToken {
		array = !array
		node = ast.SkipParentheses(node.AsPrefixUnaryExpression().Operand)
	}
	index, probe, isTest := proof.arrayPositionCall(node)
	if !isTest {
		return predicateArrayPosition{}, false
	}
	return predicateArrayPosition{index: index, array: array, probe: probe}, true
}

// arrayPositionCall is the index a call tests and lib's claim for it, when the call is the default library's
// `Array.isArray` with one argument, the unchanged parameter indexed by a non-negative integer literal and no optional
// chain.
func (proof *noTypePredicateFlowProof) arrayPositionCall(node *ast.Node) (int, *checker.Type, bool) {
	if node.Kind != ast.KindCallExpression ||
		proof.trustsBuiltin.predicateCall == nil ||
		!proof.trustsBuiltin.predicateCall(node) {
		return 0, nil, false
	}
	callee := ast.SkipParentheses(node.AsCallExpression().Expression)
	if callee.Kind != ast.KindPropertyAccessExpression || callee.Name().Text() != "isArray" {
		return 0, nil, false
	}
	arguments := node.AsCallExpression().Arguments.Nodes
	if len(arguments) != 1 {
		return 0, nil, false
	}
	access := ast.SkipParentheses(arguments[0])
	if access.Kind != ast.KindElementAccessExpression || access.Flags&ast.NodeFlagsOptionalChain != 0 ||
		!proof.reference(ast.SkipParentheses(access.AsElementAccessExpression().Expression)) {
		return 0, nil, false
	}
	literal := ast.SkipParentheses(access.AsElementAccessExpression().ArgumentExpression)
	if literal.Kind != ast.KindNumericLiteral {
		return 0, nil, false
	}
	index, parseError := strconv.Atoi(literal.Text())
	if parseError != nil || index < 0 {
		return 0, nil, false
	}
	typeChecker := proof.ruleContext.TypeChecker
	claim := typeChecker.GetTypePredicateOfSignature(typeChecker.GetResolvedSignature(node))
	if claim == nil || claim.Type() == nil {
		return 0, nil, false
	}
	return index, claim.Type(), true
}

// arrayPositionCheck reports whether node is an array-position test the proof trusts on the parameter as it arrives:
// the call is one (arrayPositionCall) and the declared type is decided at its index (arrayPositionNarrowing). When the
// call is one and the type isn't decided, lyingTest says why, for the refusal to name.
func (proof *noTypePredicateFlowProof) arrayPositionCheck(node *ast.Node) bool {
	index, probe, isTest := proof.arrayPositionCall(node)
	if !isTest {
		return false
	}
	if reason := proof.arrayPositionUndecided(proof.declared, index, probe); reason != "" {
		proof.lyingTest = "`Array.isArray` on " + proof.parameter.Name().Text() + "[" + strconv.Itoa(index) +
			"] proves which tuple it is only on a union of tuples whose item there is decided, and " + reason
		return false
	}
	return true
}

// arrayPositionNarrowing is subject with the members whose item at the test's index is an array kept when the test was
// true, and the others when it was false. A subject that isn't decided at the index (arrayPositionUndecided) is left
// as it is, which narrows nothing and so can only make the proof refuse.
func (proof *noTypePredicateFlowProof) arrayPositionNarrowing(
	subject *checker.Type,
	position predicateArrayPosition,
) *checker.Type {
	if proof.arrayPositionUndecided(subject, position.index, position.probe) != "" {
		return subject
	}
	typeChecker := proof.ruleContext.TypeChecker
	kept := []*checker.Type{}
	for _, member := range hasOwnMembers(subject) {
		if member.Flags()&checker.TypeFlagsNever != 0 {
			continue
		}
		if proof.arrayItem(typeChecker.GetTypeArguments(member)[position.index]) == position.array {
			kept = append(kept, member)
		}
	}
	return typeChecker.GetUnionType(kept)
}

// arrayPositionUndecided is why subject isn't decided at index, or "" when it is: every member but never is a tuple
// whose elements through index are required, and each member's item there is wholly an array or wholly not one
// (arrayItemUndecided).
func (proof *noTypePredicateFlowProof) arrayPositionUndecided(
	subject *checker.Type,
	index int,
	probe *checker.Type,
) string {
	typeChecker := proof.ruleContext.TypeChecker
	for _, member := range hasOwnMembers(subject) {
		if member.Flags()&checker.TypeFlagsNever != 0 {
			continue
		}
		if !checker.IsTupleType(member) {
			return "`" + typeChecker.TypeToString(member) + "` isn't a tuple"
		}
		flags := member.TargetTupleType().ElementFlags()
		arguments := typeChecker.GetTypeArguments(member)
		if index >= len(flags) || index >= len(arguments) {
			return "`" + typeChecker.TypeToString(member) + "` has no element at that index"
		}
		for _, flag := range flags[:index+1] {
			if flag&checker.ElementFlagsRequired == 0 {
				return "`" + typeChecker.TypeToString(member) + "` has an optional, rest or variadic element " +
					"at or before that index"
			}
		}
		if reason := proof.arrayItemUndecided(arguments[index], probe); reason != "" {
			return reason
		}
	}
	return ""
}

// arrayItemUndecided is why an item can't be read as wholly an array or wholly not one, or "" when it can: every
// member of it an array or a tuple type, or none of them `any`, `unknown`, a type parameter or an intersection, no
// object member shaped like an array (arrayLikeShape), and neither `readonly unknown[]` nor probe, lib's `any[]`,
// assignable to it.
func (proof *noTypePredicateFlowProof) arrayItemUndecided(item *checker.Type, probe *checker.Type) string {
	typeChecker := proof.ruleContext.TypeChecker
	written := "`" + typeChecker.TypeToString(item) + "`"
	if proof.arrayItem(item) {
		return ""
	}
	for _, member := range hasOwnMembers(item) {
		switch {
		case member.Flags()&checker.TypeFlagsNever != 0:
		case checker.CheckerIsArrayOrTupleType(typeChecker, member):
			return written + " holds an array beside something else"
		case member.Flags()&(checker.TypeFlagsAnyOrUnknown|checker.TypeFlagsInstantiable|
			checker.TypeFlagsIntersection) != 0:
			return written + " could hold an array"
		case member.Flags()&checker.TypeFlagsObject != 0 && proof.arrayLikeShape(member):
			return written + " names what an array has, a length, a numeric key or a number index"
		}
	}
	if readonlyUnknownArray := proof.readonlyUnknownArray(); readonlyUnknownArray == nil ||
		typeChecker.IsTypeAssignableTo(readonlyUnknownArray, item) ||
		typeChecker.IsTypeAssignableTo(probe, item) {
		return written + " could hold an array"
	}
	return ""
}

// arrayItem reports whether an item is wholly an array: it has a member that isn't never, and every such member is an
// array or a tuple type, readonly or not.
func (proof *noTypePredicateFlowProof) arrayItem(item *checker.Type) bool {
	found := false
	for _, member := range hasOwnMembers(item) {
		if member.Flags()&checker.TypeFlagsNever != 0 {
			continue
		}
		if !checker.CheckerIsArrayOrTupleType(proof.ruleContext.TypeChecker, member) {
			return false
		}
		found = true
	}
	return found
}

// arrayLikeShape reports whether an object type names something an array has: a property called `length`, a property
// whose name is a non-negative integer, or a number index signature. A tuple or a typed array can be such a value
// though neither probe is assignable to it, `{ length: 1 }`, `{ 0: string }` or `ArrayLike<string>`.
func (proof *noTypePredicateFlowProof) arrayLikeShape(member *checker.Type) bool {
	typeChecker := proof.ruleContext.TypeChecker
	for _, property := range typeChecker.GetPropertiesOfType(member) {
		if property.Name() == "length" {
			return true
		}
		if index, parseError := strconv.Atoi(property.Name()); parseError == nil && index >= 0 {
			return true
		}
	}
	for _, index := range typeChecker.GetIndexInfosOfType(member) {
		if index.KeyType().Flags()&checker.TypeFlagsNumberLike != 0 {
			return true
		}
	}
	return false
}

// readonlyUnknownArray is `readonly unknown[]`, the ruling's probe for an item that could hold an array, made from
// lib's ReadonlyArray as mutableArrays makes an array, or nil when lib's ReadonlyArray isn't the generic it declares.
func (proof *noTypePredicateFlowProof) readonlyUnknownArray() *checker.Type {
	typeChecker := proof.ruleContext.TypeChecker
	readonlyArray := checker.GlobalsOfChecker(typeChecker).Get("ReadonlyArray")
	if readonlyArray == nil {
		return nil
	}
	declared := checker.CheckerGetDeclaredTypeOfSymbol(typeChecker, readonlyArray)
	parameters := typeChecker.GetTypeArguments(declared)
	if len(parameters) != 1 {
		return nil
	}
	return checker.CheckerInstantiateType(typeChecker, declared, checker.NewTypeMapper(
		parameters,
		[]*checker.Type{typeChecker.GetUnknownType()},
	))
}
