package adamic

import (
	"errors"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// noTypePredicateName is the rule's name for what its own value can't name: predicateScopeOf, which its Run calls to
// ask whether its guards are as severe as it is. The registry reads the Name field as written, so it stays a literal,
// and every guarded fixture panics if the two differ.
const noTypePredicateName = "adamic/no-type-predicate"

// noTypePredicateText, unprovenPredicateText and unprovenInferredPredicateText are the rule's messages, whose
// wording lives in `policy/messages/typescript/no-type-predicate.json`.
var (
	noTypePredicateText           = policy.MessageOf("adamic/no-type-predicate", "typePredicate")
	unprovenPredicateText         = policy.MessageOf("adamic/no-type-predicate", "unprovenPredicate")
	unprovenInferredPredicateText = policy.MessageOf("adamic/no-type-predicate", "unprovenInferredPredicate")
)

/*
 * NoTypePredicate reports every type predicate a function's body makes and doesn't prove, written or inferred
 * (#drbrp8c, #wa4z2gf).
 *
 *     invalid: function isCat(pet: Pet): pet is Cat { return pet.kind === 'Dog'; }
 *     invalid: function check(condition: boolean, enabled: boolean): asserts condition {
 *                  if (enabled && !condition) { throw new Error('no'); } }
 *     invalid: const isText: GuardType<string> = (value) => looksLikeText(value);     tsc infers a claim
 *     invalid: declare function isCat(pet: Pet): pet is Cat;     no body proves it
 *     invalid: interface Tree { isLeaf(): this is Leaf; }
 *     valid:   function isCat(pet: Pet): pet is Cat { return pet.kind === 'Cat'; }
 *     valid:   function check(condition: boolean): asserts condition { if (!condition) { throw new Error('no'); } }
 *     valid:   pets.filter((pet) => pet.kind === 'Cat')     an inferred predicate, which the body proves
 *     valid:   type GuardType<Value> = (value: unknown) => value is Value;     a claim in a type position
 *
 * # The hole
 *
 * tsc narrows a value on a predicate's word and never checks the body against it, so the body can say
 * anything: adamic's refusal 4 returns `pet.kind === 'Dog'` from `isCat`, and `pet.meow()` is then a
 * TypeError on Node. A predicate tsc infers (5.5 and later) is no surer: from `return looksLikeText(value)`
 * tsc infers `value is string` on looksLikeText's word alone, so an inferred claim is only as true as the
 * claims it was read from.
 *
 * # A body that proves its claim
 *
 * Adamic admits a written predicate, `asserts x is T` and `asserts condition` whose body proves it
 * (Adamic.md#narrowing.proven-predicates), and so does this rule, by stage 0's own flow proof, ported in
 * no_type_predicate_flow_proof.go over the same pinned checker. The body is walked statement by statement,
 * and at each return the checker says what the parameter narrows to along the tests that path passed. A
 * predicate's true returns must make exactly its claim and its false returns none of it; an assertion's
 * every normal return must make exactly its claim. Exactly means identical once readonly is erased on both sides,
 * on arrays, tuples and properties, since readonly limits what a holder writes and never which values belong
 * (Adamic.md#narrowing.proven-predicates, amended on #m9vy9pw), so `value is readonly unknown[]` from
 * `Array.isArray(value)` is proven, while any other difference, a wider element type among them, refuses. The tests
 * that count are `typeof`, `===` and `!==` against a literal, a literal discriminant, `instanceof` a class or a
 * built-in and a call to `Array.isArray` or `ArrayBuffer.isView`, joined by `!`, `&&` and `||`. A call, a property
 * read or a write between a test and the return discards what it proved, and a written parameter, a default, rest
 * or pattern parameter, a loop, a `switch`, a `try` or an opaque helper refuses.
 *
 * Stage 0's second prover, its cell verifier, is ported too (no_type_predicate_cells.go), and a body either one
 * proves is accepted. It walks the body once per cell of possible inputs, so it proves two shapes the flow proof
 * can't: an `asserts value` over a parameter of any type, by its truthiness (`if (!value) { throw ... }`), and a
 * primitive claim built from this file's own predicates whose bodies prove them (`return isText(value)`), which
 * are proven together to a fixed point. A helper imported from another file is opaque and refuses.
 *
 *     valid:   function assert(value: unknown): asserts value { if (!value) { throw new Error('missing'); } }
 *     valid:   function isText(value: unknown): value is string { return isString(value); }     isString proven here
 *
 * Anything neither proves is reported as `unprovenPredicate`, naming what the body leaves unmet: the flow
 * proof's reason, as stage 0 gives it, or for an `asserts value` that isn't boolean, the cell verifier's.
 *
 * Where the port differs from stage 0 it accepts less (each file's comment lists each), so the rule accepts
 * nothing stage 0 refuses. testdata/no_type_predicate holds the programs, and stage0.md stage 0's verdict on
 * each as .a, which TestNoTypePredicateAgreesWithStageZero holds both ways at the same TypeScript commit.
 *
 * # A predicate tsc infers is judged as a written one
 *
 * A function with a body and no written return type carries the claim tsc infers from its one return
 * (getTypePredicateFromBody in the checker), and every caller narrows on it as on a written one. A function
 * that passes tsc's own syntactic preconditions for inferring (predicateInferenceCandidate, which is never
 * narrower than tsc's) is asked for its signature's predicate, and a claim on a parameter is held to the flow
 * proof against the inferred type, as stage 0's proveInferredPredicate holds it. One its body doesn't prove is
 * reported as `unprovenInferredPredicate` on the function, and the message names the fix: a written `: boolean`
 * return type, which removes the claim. Each one is judged wherever its value goes, even nowhere, where stage 0
 * judges one only when it is passed for a predicate parameter, so the rule is narrower there.
 *
 * An inferred claim's proof also takes what Adamic admits for it and stage 0 doesn't hold yet
 * (no_type_predicate_flow_proof_inferred.go): Adamic.md#narrowing.inferred-predicate-forms, `===` against a
 * `const` or an `as const` member, a discriminant against one, `p?.f === v`, a truthiness discriminant of a
 * boolean literal field and `in` on an `object`; and a call handing the unchanged parameter to a predicate whose
 * claim stands (Adamic.md#narrowing.proven-predicates), negated or not. The call is a trusted check inside the
 * proof, stage 0's helper semantics, so the proof's own obligations hold the callee's claim to the inferred one.
 * A claim stands when it is a function declaration of the program, in this file or another, whose body the gate
 * proves; or a `value is T` in a type position of the program's source, which stands as that position's silence
 * stands, a GuardType value's among them. A callee a disable silences is still refused by its proof, so its
 * forwarders keep reporting. The rule's setting for the callee's file doesn't enter: the gate computes the proof
 * itself, and a setting can't change what a body proves. A concrete method, an overload, and a library's, a third
 * party's or a declaration file's callee stand for nothing. A written claim takes none of this, and keeps units 1
 * and 2's proof.
 *
 *     valid:   keys.filter((key) => key === poolTableKey)     a `const` of one literal type, form (a)
 *     valid:   values.filter((value) => isText(value))     isText the program's own, and proven
 *     invalid: pets.filter((pet) => 'meow' in pet)     an `in` picking a union's member
 *     invalid: values.filter((value) => value instanceof Array)     a prototype of `any[]`
 *
 * # `instanceof` a built-in
 *
 * `instanceof` against a built-in the default library declares as an interface and a `var` with a construct
 * signature, such as `Date`, `File` or `Uint8Array`, counts as `instanceof` a class does
 * (Adamic.md#narrowing.builtin-instanceof), when every declaration of the name is a default library's, `prototype`
 * is typed as the interface at its widest instantiation, every type argument its parameter's constraint with no
 * `any` in it, and every construct signature, its own type parameters read at their constraints, returns the
 * interface assignable to that (predicateBuiltinInstance). A program's or a third party's `declare var`, `Image`,
 * whose construct signature returns HTMLImageElement, and `Array`, `Map` or `Promise`, whose prototypes hold `any`,
 * stay refused, and so does a claim narrower than the widest instantiation, `value is Uint8Array<ArrayBuffer>`.
 * Node answers `instanceof` by the prototype chain only while the program leaves it alone, so this is sound only
 * beside adamic/no-instanceof-redefinition, which reports each write to the global, each definition of
 * `Symbol.hasInstance` and each object made from a trusted constructor's prototype without it. A value from
 * another realm answers false, which narrows less and never misdescribes it. Stage 0 owes the trust as form (f) of
 * #xwkxcwh, so the rule is ahead of it here by the ruling alone.
 *
 *     valid:   const isDate = (value: unknown): value is Date => value instanceof Date;
 *     valid:   values.filter((value) => value instanceof Uint8Array)     narrowed to Uint8Array<ArrayBufferLike>
 *
 * # `Array.isArray` and `ArrayBuffer.isView`
 *
 * A call to one of these two on the unchanged parameter is a test, in both provers, as `instanceof` a built-in is
 * (Adamic.md#narrowing.builtin-predicates): the engine answers each from the argument's own kind, so the call proves
 * the claim lib declares for it both ways, true narrowing to what the checker narrows the argument to and false to
 * the rest. The list is closed (predicateBuiltinPredicates), and the call counts when the checker resolves its
 * receiver to the global every declaration of which is a default library's and its signature to lib's own
 * declaration (predicateBuiltinPredicateCall), never by the text written. A program's own `Array`, an overload it
 * merges into `ArrayConstructor`, a library forwarder whose claim is its callback's, `value.every(...)`, and a call on
 * another binding than the parameter stay refused. Lib writes `arg is any[]`, which the proof reads as `unknown[]`, so
 * `value is string[]` from `Array.isArray(value)` alone is refused and `value is unknown[]` proven; the `any` in a
 * claim of `any[]` is the array rules' to report. Like `instanceof`, this is sound only beside
 * adamic/no-instanceof-redefinition, which reports each write to either predicate, and stage 0 owes it as form (g) of
 * #xwkxcwh.
 *
 *     valid:   function isList(value: unknown): value is unknown[] { return Array.isArray(value); }
 *     valid:   function isText(value: string | unknown[]): value is string { return !Array.isArray(value); }
 *     invalid: function isTexts(value: unknown): value is string[] { return Array.isArray(value); }
 *
 * `Error.isError` is on the same closed list (#fx409cc), where the target's lib declares it, and proves
 * `value is Error`. A claim that adds optional fields to Error is proven by the brand joined by `&&` to one branch per
 * field, each testing its field absent, undefined or its type, together exactly the field's declared type
 * (no_type_predicate_flow_proof_error_fields.go).
 *
 *     valid:   function isCodedError(value: unknown): value is CodedErrorInterface {
 *                  return Error.isError(value) && (!('code' in value) || typeof value.code === 'string'); }
 *
 * # A recursive union proved by recursion
 *
 * `Array.isArray(value) && value.every(<this predicate>)` proves the claim's array member by induction on depth
 * (Adamic.md#narrowing.recursive-predicate), when the call is the predicate itself by symbol, `every` is lib's, and the
 * claim's one array member is `readonly` and holds the claim (no_type_predicate_flow_proof_recursive.go). Mutual
 * recursion stays reported. Like the built-in predicates, it is sound only beside adamic/no-instanceof-redefinition,
 * which reports an `every` written onto Array.prototype or an array, and one a class extending Array defines.
 *
 *     valid:   type LiteralType = string | number | boolean | null | readonly LiteralType[];
 *              function isLiteral(value: unknown): value is LiteralType {
 *                  if (value === null || typeof value === 'string' || typeof value === 'number' ||
 *                      typeof value === 'boolean') { return true; }
 *                  return Array.isArray(value) && value.every(isLiteral); }
 *     invalid: the same over `LiteralType[]`, a writable array member
 *
 * # `Object.hasOwn` on an exact const
 *
 * `Object.hasOwn(record, key)` on the unchanged parameter proves key is one of record's declared keys, both ways
 * (Adamic.md#narrowing.has-own-key), when record is an exact const (exactConst) whose every member is present and
 * keyed by an identifier or a string literal other than `__proto__`, and the call is the default library's. The
 * record is trusted as adamic/single-spread trusts a spread of one, only while adamic/no-optional-widening,
 * adamic/no-hidden-key-write and adamic/invariant-mutable are on for every file the program lints and as severe as this
 * rule in the predicate's (trustsExactConsts), so a repository that turns any of them off anywhere keeps the predicate
 * reported, and the finding names the guard, the first linted file it is off for and the override that does it, when
 * the record meets every other condition (#pcdwwnr). The call is taken as a return's value, alone or after a trusted
 * test joined by `&&` (no_type_predicate_flow_proof_has_own.go says how each side is read). Stage 0 owes it, so the
 * rule is ahead of it here by the ruling alone.
 *
 *     valid:   const Kinds = { Open: 1, Closed: 2 };
 *              function isKind(kind: string): kind is keyof typeof Kinds { return Object.hasOwn(Kinds, kind); }
 *     invalid: const Kinds = { 0: 'zero', Open: 1 };     a numeric key, whose keyof is a number
 *     invalid: function isVariant(value: unknown, variants: Variants): value is VariantType {
 *                  return typeof value === 'string' && Object.hasOwn(variants, value); }     no exact const
 *
 * # A claim in a type position makes none of its own
 *
 * A predicate (`value is T`) naming a parameter on a function type, on an interface's or a type literal's method
 * or call signature, or on an abstract method, has no body, and claims nothing until a function of that type is
 * called. The claim is made by each function that can be called through it: a class member implementing
 * it, an override, an object literal's method, and a function or arrow assigned, returned or passed as that
 * type. Each is judged where it is written, by its written predicate or by the one tsc infers, so the claim in
 * the type position is silent (Adamic.md#narrowing.claim-without-body). Stage 0 refuses such a claim in .a
 * until it holds the program's closed-world set of producers (#4jaf807), so stage0.md's rows for these programs
 * read that stage 0 refuses at the claim and the rule at the producer.
 *
 * A function of that type made any other way is no producer this rule sees, so the silence is sound only with
 * the adamic set's other rules beside it: a `declare`d value is adamic/no-ambient-declarations', a cast into
 * the type is adamic/no-unchecked-cast's, and `any` is the any rules'. A configuration that runs this rule
 * alone gets a weaker guarantee. A third party's function, a library's value handed back at the program's
 * type included, is outside every rule, as the named third-party exception. The rule takes a JavaScript file
 * whenever the program holds one (allowJs), so a JavaScript producer is judged as a TypeScript one is, by its
 * JSDoc predicate or the one tsc infers, and a JSDoc `@callback`'s claim is a type position; a JSDoc cast into
 * the type is no-unchecked-cast's there too. A JavaScript file the program leaves out is outside every rule,
 * and what the program imports from it has no type of its own, an error under strict and `any` otherwise.
 *
 * An `asserts` claim in a type position keeps reporting as `typePredicate`. tsc relates an assertion signature's
 * return as void, so it takes any function returning void where one is wanted, with no claim to judge:
 * `const check: (condition: unknown) => asserts condition = (condition) => {}` compiles and narrows every caller
 * on nothing. The type position is silent only for a predicate, `value is T`, which tsc lets no function without
 * a claim stand in for.
 *
 * A claim with no body anywhere else, a declared function, an overload signature or a bodyless method that
 * isn't abstract, `.d.ts` included, still promises the narrowing to every caller with nothing to judge, so it
 * is reported as `typePredicate`, and so is every `this` predicate, in a type position or not, which stage 0
 * refuses.
 *
 * # A member merging with a library's under its own name is left alone
 *
 * `declare global { function isFinite(number: unknown): number is number; }` is an overload of lib's own
 * `isFinite`, and `interface ArrayConstructor { isArray(arg: unknown): arg is readonly unknown[]; }` at a
 * script's top level, or inside `declare global`, one of lib's `isArray`, which is a predicate. The library
 * sets that shape and the overload has to keep it, or a call narrows by lib's `arg is any[]` alone. A
 * predicate in the signature of a member whose merged symbol has a declaration in a default library or an
 * installed package, or of a global function one also declares, is not reported
 * (rule.InsideMemberMergingWithLibrary). That holds for an overload the program adds under lib's name as
 * much as for one restating lib's, since removing the predicate defeats either. A member's own predicate is in
 * a type position and silent anyway, so this decides a declared global function, an assertion and a `this`
 * predicate. A
 * function the program declares under a name no library declares is ours and still reports, as does a
 * module's own function of a lib name.
 *
 * # Cost
 *
 * The inferred listener is offered every function the filter takes, most single-expression arrows among them,
 * and asks each for its signature's predicate, which the checker has usually resolved already. Measured with
 * `--lint --no-fix --no-cache --timing` on Dec 14 2026, this rule's CPU before inferred claims were judged and
 * after: 0.00 ms and 2.7 to 2.9 ms over a planted file of 2,000 single-return arrows (500 of them reported);
 * 9.1 ms and 150 ms over one project's 6,627 files with this rule turned on alone (75,300 functions offered),
 * where that project's own settings turn it off; and 1.4 ms and 10.2 ms over another project's 3,890, where
 * every rule's CPU together was 9.0 s and 9.5 s, so the whole run moved within its noise.
 *
 * # No fix
 *
 * Removing the predicate changes how every caller narrows, which can break their compile.
 */
var NoTypePredicate = rule.Rule[rule.NoOptions]{
	Name: "adamic/no-type-predicate",
	// The checker narrows the parameter along each path of the proof, and with the library reads answers
	// whether the member a predicate sits in merges with a library's under its own name.
	NeedsTypeChecker: true,
	ProgramReads:     rule.ReadsCompilerOptions | rule.ReadsDefaultLibrary | rule.ReadsModuleResolution,
	// An inferred claim forwarding to an imported function is proven on that function's body
	// (noTypePredicateInferredJudge.provenCallee), by its nodes and types, which that file's shape holds, body and
	// all. predicateScope is what keeps a proof there from that file's text.
	TypeReach: rule.TypeReachShapes,
	Guards:    exactConstGuards,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		scope := predicateScopeOf(ruleContext)
		trustsBuiltin := newPredicateBuiltinTrust(ruleContext.TypeChecker, ruleContext.Program)
		// The cell verifier's fixed point over this file's predicates, run the first time a predicate asks for it.
		var cellProofs *predicateCellProofs
		proofs := func() *predicateCellProofs {
			if cellProofs == nil {
				cellProofs = predicateCellFixedPoint(scope, trustsBuiltin)
			}
			return cellProofs
		}
		judge := newNoTypePredicateInferredJudge(scope, ruleContext.Program, proofs)
		inferred := func(node *ast.Node) {
			// With no checker there is no inferred claim to ask for.
			if ruleContext.TypeChecker == nil || !predicateInferenceCandidate(node) {
				return
			}
			signature := ruleContext.TypeChecker.GetSignatureFromDeclaration(node)
			if signature == nil {
				return
			}
			claim := ruleContext.TypeChecker.GetTypePredicateOfSignature(signature)
			if claim == nil || claim.Kind() != checker.TypePredicateKindIdentifier || claim.Type() == nil {
				return
			}
			if refusal := judge.refusal(node, claim); refusal != nil {
				ruleContext.ReportNode(node, rule.Message{
					Id: "unprovenInferredPredicate",
					Description: unprovenInferredPredicateText.Render(map[string]string{
						"claim":  claim.ParameterName() + " is " + ruleContext.TypeChecker.TypeToString(claim.Type()),
						"reason": refusal.Error(),
					}),
				})
			}
		}
		return rule.Listeners{
			ast.KindTypePredicate: func(node *ast.Node) {
				if rule.InsideMemberMergingWithLibrary(ruleContext, node) || predicateInTypePosition(node) {
					return
				}
				if !predicateHasBodyToProve(node) {
					ruleContext.ReportNode(
						node,
						rule.Message{Id: "typePredicate", Description: noTypePredicateText.Render(nil)},
					)
					return
				}
				refusal := predicateRefusal(scope, trustsBuiltin, node, proofs, judge.provenFunction)
				if refusal != nil {
					ruleContext.ReportNode(node, rule.Message{
						Id:          "unprovenPredicate",
						Description: unprovenPredicateText.Render(map[string]string{"reason": refusal.Error()}),
					})
				}
			},
			ast.KindFunctionDeclaration: inferred,
			ast.KindFunctionExpression:  inferred,
			ast.KindArrowFunction:       inferred,
			ast.KindMethodDeclaration:   inferred,
		}
	},
}

// predicateInTypePosition reports whether a written predicate makes no claim of its own: it names a parameter and
// is the return type of a function type, of an interface's or a type literal's method or call signature, or of an
// abstract method, none of which has a body. Each function callable through it makes the claim, and is judged
// where it is written. A `this` predicate is never in one, since stage 0 refuses every `this` claim. Nor is an
// assertion: tsc takes any function returning void where an assertion signature is wanted, never asking it for a
// claim (the relater's compareSignaturesRelated returns early on a void target), so a function claiming nothing
// is a producer no listener here judges.
func predicateInTypePosition(node *ast.Node) bool {
	signature := node.Parent
	if node.AsTypePredicateNode().ParameterName.Kind != ast.KindIdentifier ||
		node.AsTypePredicateNode().AssertsModifier != nil ||
		signature.Type() != node {
		return false
	}
	switch signature.Kind {
	case ast.KindFunctionType, ast.KindMethodSignature, ast.KindCallSignature:
		return true
	case ast.KindMethodDeclaration:
		return signature.Body() == nil && ast.HasSyntacticModifier(signature, ast.ModifierFlagsAbstract)
	}
	return false
}

// predicateInferenceCandidate reports whether tsc may infer a predicate for a function: getTypePredicateFromBody's
// syntactic preconditions, and getTypePredicateOfSignature's that lead to it, copied so that the checker is asked
// only where it can answer one. The function is a declaration, an expression, an arrow or a method, not a
// constructor or an accessor; it has a body and no written return type, at least one parameter, and is neither
// async nor a generator; and its body is an expression, or a block whose one return has a value. Every other
// condition, a boolean return, no implicit return, a parameter its return narrows and the false side's proof, is
// the checker's, so this is never narrower than tsc and a function it refuses has no inferred claim.
func predicateInferenceCandidate(function *ast.Node) bool {
	switch function.Kind {
	case ast.KindFunctionDeclaration, ast.KindFunctionExpression, ast.KindArrowFunction, ast.KindMethodDeclaration:
	default:
		return false
	}
	if function.Type() != nil ||
		len(function.Parameters()) == 0 ||
		ast.GetFunctionFlags(function) != ast.FunctionFlagsNormal {
		return false
	}
	body := function.Body()
	if body.Kind != ast.KindBlock {
		return true
	}
	var single *ast.Node
	bailed := ast.ForEachReturnStatement(body, func(statement *ast.Node) bool {
		if single != nil || statement.Expression() == nil {
			return true
		}
		single = statement.Expression()
		return false
	})
	return !bailed && single != nil
}

// predicateRefusal is why neither of stage 0's provers proves a predicate predicateHasBodyToProve takes, or nil
// when either does, as stage 0's predicateRefusal admits. When both refuse it is the flow proof's reason, as stage
// 0 gives it, unless the flow proof can't take the shape at all, an `asserts condition` over a parameter that
// isn't boolean, where the cell verifier's reason names what the body leaves unmet. provenFunction is the judge's
// answer to which callees an object shape may lean on (noTypePredicateInferredJudge.provenFunction).
func predicateRefusal(
	scope predicateScope,
	trustsBuiltin predicateBuiltinTrust,
	node *ast.Node,
	proofs func() *predicateCellProofs,
	provenFunction func(callee *ast.Node) *ast.Node,
) error {
	flowRefusal := predicateFlowRefusal(scope, trustsBuiltin, node, provenFunction)
	if flowRefusal == nil {
		return nil
	}
	cellRefusal := predicateCellRefusal(scope, trustsBuiltin, node, proofs)
	if cellRefusal == nil {
		return nil
	}
	if errors.Is(flowRefusal, errorConditionNeedsBoolean) {
		return cellRefusal
	}
	return flowRefusal
}
