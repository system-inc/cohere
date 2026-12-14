package adamic

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
)

/*
 * The proof of a predicate tsc infers. It is the flow proof a written predicate gets, stage 0's proveInferredPredicate,
 * with what Adamic admits for an inferred claim on top, and nothing for a written claim, whose proof units 1 and 2
 * keep as it is:
 *
 *   - Adamic.md#narrowing.inferred-predicate-forms, each a shape that reduces to one the proof already takes:
 *     (a) `===` and `!==` against a value of one literal type that isn't literal syntax: a `const` binding whose type
 *         is one literal, a member of an `as const` object literal bound to a `const`, or an enum member
 *         (unitValue);
 *     (b) a discriminant against such a value, under the discriminant rule as it stands (tagCanLie), so over a
 *         closed type only and never an enum tag, since this port has no kind mode;
 *     (c) `p?.f === v`, read as `p != null && p.f === v`, when `v` can't be undefined (optionalField);
 *     (d) a truthiness discriminant, `p.f` or `!p.f`, when `f` is one boolean literal in every arm of a union of
 *         object types (booleanTag);
 *     (e) `'k' in p` where `p` is already `object`, the presence claim `in` makes true; an `in` that picks members of
 *         a union stays refused (objectPresence).
 *   - A call to a predicate that is itself proven counts as proof (Adamic.md#narrowing.proven-predicates, ruled for
 *     inferred claims Dec 14). The callee is this file's own function declaration, found as unit 2 finds a helper
 *     (predicateSameFileFunction, through rule.DeclarationsIn), and proven by the gate's own proof of its written or
 *     inferred claim. The call hands it the unchanged parameter at its claim's parameter index, and the flow proof's
 *     own obligations, the true narrowing identical to the inferred claim and the false side empty, hold the
 *     callee's claim to it, so a negated helper is proven through the callee's false side. A callee in another
 *     file, a method, a value of a predicate function type, a library's and a third party's stay refused.
 *
 * Stage 0 admits none of these on the inferred path yet: its proveInferredPredicate refuses any call, and the forms
 * are owed to it as #xwkxcwh. So here the gate is ahead of stage 0 by Adamic's rulings alone, and stage0.md's rows say
 * so.
 */

// provenCall reports whether written, past parentheses, calls this file's own proven predicate with the unchanged
// parameter at the callee's claim's parameter index, with no spread at or before it.
func (proof *noTypePredicateFlowProof) provenCall(written *ast.Node) bool {
	node := ast.SkipParentheses(written)
	if node.Kind != ast.KindCallExpression || proof.provenCallee == nil {
		return false
	}
	call := node.AsCallExpression()
	callee := predicateSameFileFunction(proof.ruleContext, ast.SkipParentheses(call.Expression))
	if callee == nil {
		return false
	}
	signature := proof.ruleContext.TypeChecker.GetResolvedSignature(node)
	if signature == nil {
		return false
	}
	claim := proof.ruleContext.TypeChecker.GetTypePredicateOfSignature(signature)
	if claim == nil || claim.Kind() != checker.TypePredicateKindIdentifier || claim.Type() == nil {
		return false
	}
	index := int(claim.ParameterIndex())
	if index < 0 || index >= len(call.Arguments.Nodes) {
		return false
	}
	for _, argument := range call.Arguments.Nodes[:index+1] {
		if argument.Kind == ast.KindSpreadElement {
			return false
		}
	}
	return proof.reference(ast.SkipParentheses(call.Arguments.Nodes[index])) && proof.provenCallee(callee)
}

// unitValue reports whether written, past parentheses, is a value of one literal type that isn't literal syntax,
// form (a): a `const` binding whose type is one literal, a member of an `as const` object literal bound to a
// `const`, or an enum member. The checker answers each from types and symbol flags, so no declaration is read: a
// `const` is the block-scoped variable the checker calls read-only, and an `as const` member a read-only property,
// not an accessor, of a `const` whose type's symbol is an object literal's, never an annotation's type literal. A
// `let`, a mutable or accessor property,
// and a value whose type is wider than one literal are refused.
func (proof *noTypePredicateFlowProof) unitValue(written *ast.Node) bool {
	typeChecker := proof.ruleContext.TypeChecker
	node := ast.SkipParentheses(written)
	switch node.Kind {
	case ast.KindIdentifier:
		symbol := predicateSymbol(typeChecker, node)
		return proof.constBinding(symbol) && predicateUnitLiteral(typeChecker.GetTypeOfSymbol(symbol))
	case ast.KindPropertyAccessExpression:
		if node.Flags&ast.NodeFlagsOptionalChain != 0 {
			return false
		}
		member := predicateSymbol(typeChecker, node.AsPropertyAccessExpression().Name())
		if member == nil || !predicateUnitLiteral(typeChecker.GetTypeOfSymbol(member)) {
			return false
		}
		if member.Flags()&ast.SymbolFlagsEnumMember != 0 {
			return true
		}
		object := ast.SkipParentheses(node.AsPropertyAccessExpression().Expression)
		if object.Kind != ast.KindIdentifier {
			return false
		}
		binding := predicateSymbol(typeChecker, object)
		if !proof.constBinding(binding) {
			return false
		}
		literal := typeChecker.GetTypeOfSymbol(binding).Symbol()
		return literal != nil &&
			literal.Flags()&ast.SymbolFlagsObjectLiteral != 0 &&
			member.Flags()&ast.SymbolFlagsProperty != 0 &&
			typeChecker.IsReadonlySymbol(member)
	}
	return false
}

// constBinding reports whether symbol is a `const` variable: block-scoped, and read-only to the checker.
func (proof *noTypePredicateFlowProof) constBinding(symbol *ast.Symbol) bool {
	return symbol != nil &&
		symbol.Flags()&ast.SymbolFlagsBlockScopedVariable != 0 &&
		proof.ruleContext.TypeChecker.IsReadonlySymbol(symbol)
}

// predicateUnitLiteral reports whether a type is one string, number, bigint, boolean or enum literal.
func predicateUnitLiteral(unit *checker.Type) bool {
	return unit.Flags()&checker.TypeFlagsUnion == 0 &&
		unit.Flags()&(checker.TypeFlagsStringLiteral|checker.TypeFlagsNumberLiteral|checker.TypeFlagsBigIntLiteral|
			checker.TypeFlagsBooleanLiteral|checker.TypeFlagsEnumLiteral) != 0
}

// optionalField reports whether written, past parentheses, reads a field off the parameter through an optional chain,
// `p?.f`, form (c). It counts only beside a value that can't be undefined, since `p?.f === undefined` is true for a
// nullish `p` (mayBeUndefined).
func (proof *noTypePredicateFlowProof) optionalField(written *ast.Node) bool {
	node := ast.SkipParentheses(written)
	return node.Kind == ast.KindPropertyAccessExpression &&
		node.AsPropertyAccessExpression().QuestionDotToken != nil &&
		proof.reference(ast.SkipParentheses(node.AsPropertyAccessExpression().Expression))
}

// mayBeUndefined reports whether the value an optional chain is compared with can be undefined: the global
// `undefined`, or a value whose type holds undefined, void, any or unknown.
func (proof *noTypePredicateFlowProof) mayBeUndefined(written *ast.Node) bool {
	node := ast.SkipParentheses(written)
	if node.Kind == ast.KindIdentifier && node.Text() == "undefined" {
		return true
	}
	if node.Kind == ast.KindStringLiteral ||
		node.Kind == ast.KindNumericLiteral ||
		node.Kind == ast.KindNullKeyword ||
		node.Kind == ast.KindTrueKeyword ||
		node.Kind == ast.KindFalseKeyword {
		return false
	}
	far := proof.ruleContext.TypeChecker.GetTypeAtLocation(node)
	members := []*checker.Type{far}
	if far.Flags()&checker.TypeFlagsUnion != 0 {
		members = far.Types()
	}
	for _, member := range members {
		if member.Flags()&(checker.TypeFlagsUndefined|checker.TypeFlagsVoid|checker.TypeFlagsAny|
			checker.TypeFlagsUnknown) != 0 {
			return true
		}
	}
	return false
}

// booleanTag reports whether written, past parentheses, is a truthiness discriminant, `p.f`, form (d): the parameter
// arrives as a union of object types, and `f` is one boolean literal in every arm, so its truthiness is `=== true`. A
// `boolean`-typed field, a primitive arm and a type that isn't a union are refused. `!p.f` is check's `!` over this.
func (proof *noTypePredicateFlowProof) booleanTag(written *ast.Node) bool {
	node := ast.SkipParentheses(written)
	if node.Kind != ast.KindPropertyAccessExpression ||
		node.Flags&ast.NodeFlagsOptionalChain != 0 ||
		!proof.reference(ast.SkipParentheses(node.AsPropertyAccessExpression().Expression)) ||
		!ast.IsIdentifier(node.AsPropertyAccessExpression().Name()) ||
		proof.declared.Flags()&checker.TypeFlagsUnion == 0 {
		return false
	}
	field := node.AsPropertyAccessExpression().Name().Text()
	for _, member := range proof.declared.Types() {
		if member.Flags()&checker.TypeFlagsObject == 0 {
			return false
		}
		property := proof.ruleContext.TypeChecker.GetPropertyOfType(member, field)
		if property == nil ||
			proof.ruleContext.TypeChecker.GetTypeOfSymbol(property).Flags()&checker.TypeFlagsBooleanLiteral == 0 ||
			proof.ruleContext.TypeChecker.GetTypeOfSymbol(property).Flags()&checker.TypeFlagsUnion != 0 {
			return false
		}
	}
	return true
}

// objectPresence reports whether `'k' in p` adds a property to an `object`, form (e): the key is literal syntax and
// the parameter is already `object` where the test reads it, alone or with what earlier `in`s added, so the test
// narrows to `object & Record<'k', unknown>`, a presence `in` makes true. An `in` over a union picks its members by a
// key a value of another member can carry too, and stays refused.
func (proof *noTypePredicateFlowProof) objectPresence(binary *ast.BinaryExpression) bool {
	if ast.SkipParentheses(binary.Left).Kind != ast.KindStringLiteral ||
		!proof.reference(ast.SkipParentheses(binary.Right)) {
		return false
	}
	tested := proof.ruleContext.TypeChecker.GetTypeAtLocation(ast.SkipParentheses(binary.Right))
	if tested.Flags()&checker.TypeFlagsNonPrimitive != 0 {
		return true
	}
	if tested.Flags()&checker.TypeFlagsIntersection == 0 {
		return false
	}
	for _, member := range tested.Types() {
		if member.Flags()&checker.TypeFlagsNonPrimitive != 0 {
			return true
		}
	}
	return false
}
