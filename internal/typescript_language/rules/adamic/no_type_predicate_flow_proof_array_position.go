package adamic

import (
	"strconv"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
)

/*
 * `Array.isArray(parameter[N])` as the flow proof's test of which member of a union of tuples the parameter is
 * (Adamic.md#narrowing.array-position-discriminant, ruled on #fx409cc and amended there).
 *
 *     valid:   function hasRowsFirst(
 *                  parameters: readonly [body: () => void] | readonly [rows: readonly Row[], body: (row: Row) => void],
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
 *   - each member's item at N is wholly an array, every member of it an array or a tuple type, or wholly what no array
 *     can be (arrayItemUndecided): every member of it a primitive or a literal, `null` or `undefined`, or a type with a
 *     call or construct signature, since a function is never an array, even one given an array's members. Any object
 *     type is undecided, an options interface and `object`, `ArrayLike` and `Iterable` alike: an array can inhabit any
 *     of them, as `Object.assign(['a'], { timeout: 1 })` inhabits `{ timeout: number }`, so no assignability test of
 *     an array to it can rule one out. `any`, `unknown`, `void` and a type parameter are undecided too.
 *
 * When the type isn't decided the test narrows nothing, and the claim refuses as an untrusted test's would. The
 * position isn't written between the test and the return: a write to it is a statement that runs code, which restarts
 * every path with no tests (predicateKeepsFacts), so the test made before it no longer narrows. A readonly tuple can't
 * be written there at all. `Array.isArray` is the default library's own, resolved as every built-in predicate is
 * (predicateBuiltinPredicateCall), and adamic/no-instanceof-redefinition guards its redefinition.
 */

// predicateArrayPosition is one array-position test a path passed: the index it tested, and whether the item there
// was found to be an array.
type predicateArrayPosition struct {
	index int
	array bool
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
	index, isTest := proof.arrayPositionCall(node)
	if !isTest {
		return predicateArrayPosition{}, false
	}
	return predicateArrayPosition{index: index, array: array}, true
}

// arrayPositionCall is the index a call tests, when the call is the default library's `Array.isArray` with one
// argument, the unchanged parameter indexed by a non-negative integer literal and no optional chain.
func (proof *noTypePredicateFlowProof) arrayPositionCall(node *ast.Node) (int, bool) {
	if node.Kind != ast.KindCallExpression ||
		proof.trustsBuiltin.predicateCall == nil ||
		!proof.trustsBuiltin.predicateCall(node) {
		return 0, false
	}
	callee := ast.SkipParentheses(node.AsCallExpression().Expression)
	if callee.Kind != ast.KindPropertyAccessExpression || callee.Name().Text() != "isArray" {
		return 0, false
	}
	arguments := node.AsCallExpression().Arguments.Nodes
	if len(arguments) != 1 {
		return 0, false
	}
	access := ast.SkipParentheses(arguments[0])
	if access.Kind != ast.KindElementAccessExpression || access.Flags&ast.NodeFlagsOptionalChain != 0 ||
		!proof.reference(ast.SkipParentheses(access.AsElementAccessExpression().Expression)) {
		return 0, false
	}
	literal := ast.SkipParentheses(access.AsElementAccessExpression().ArgumentExpression)
	if literal.Kind != ast.KindNumericLiteral {
		return 0, false
	}
	index, parseError := strconv.Atoi(literal.Text())
	if parseError != nil || index < 0 {
		return 0, false
	}
	return index, true
}

// arrayPositionCheck reports whether node is an array-position test the proof trusts on the parameter as it arrives:
// the call is one (arrayPositionCall) and the declared type is decided at its index (arrayPositionUndecided). When the
// call is one and the type isn't decided, lyingTest says why, for the refusal to name.
func (proof *noTypePredicateFlowProof) arrayPositionCheck(node *ast.Node) bool {
	index, isTest := proof.arrayPositionCall(node)
	if !isTest {
		return false
	}
	if reason := proof.arrayPositionUndecided(proof.declared, index); reason != "" {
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
	if proof.arrayPositionUndecided(subject, position.index) != "" {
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
// whose elements through index are required, and each member's item there is wholly an array or wholly what no array
// can be (arrayItemUndecided).
func (proof *noTypePredicateFlowProof) arrayPositionUndecided(subject *checker.Type, index int) string {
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
		if reason := proof.arrayItemUndecided(arguments[index]); reason != "" {
			return reason
		}
	}
	return ""
}

// arrayItemUndecided is why an item can't be read as wholly an array or wholly what no array can be, or "" when it
// can: every member of it an array or a tuple type, or every member of it a primitive or a literal, `null` or
// `undefined`, or callable (arrayItemNeverArray). Any other member, an object type of any shape, `any`, `unknown`,
// `void` or a type parameter, is one an array can inhabit.
func (proof *noTypePredicateFlowProof) arrayItemUndecided(item *checker.Type) string {
	typeChecker := proof.ruleContext.TypeChecker
	if proof.arrayItem(item) {
		return ""
	}
	written := "`" + typeChecker.TypeToString(item) + "`"
	for _, member := range hasOwnMembers(item) {
		switch {
		case member.Flags()&checker.TypeFlagsNever != 0:
		case checker.CheckerIsArrayOrTupleType(typeChecker, member):
			return written + " holds an array beside something else"
		case !proof.arrayItemNeverArray(member):
			return written + " can hold an array: only a primitive, a literal, null, undefined or a function can't"
		}
	}
	return ""
}

// arrayItemNeverArray reports whether a member of an item is one no array can be: a primitive or a literal of one,
// `null` or `undefined`, but not `void`, whose value is whatever a function returned; or a type with a call or
// construct signature, intersections included, since a function is never an array even when it is given an array's
// members.
func (proof *noTypePredicateFlowProof) arrayItemNeverArray(member *checker.Type) bool {
	if member.Flags()&checker.TypeFlagsPrimitive != 0 && member.Flags()&checker.TypeFlagsVoid == 0 {
		return true
	}
	if member.Flags()&(checker.TypeFlagsObject|checker.TypeFlagsIntersection) == 0 {
		return false
	}
	typeChecker := proof.ruleContext.TypeChecker
	return len(typeChecker.GetSignaturesOfType(member, checker.SignatureKindCall)) > 0 ||
		len(typeChecker.GetSignaturesOfType(member, checker.SignatureKindConstruct)) > 0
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
