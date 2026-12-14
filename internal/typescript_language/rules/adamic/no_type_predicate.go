package adamic

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// noTypePredicateText and unprovenPredicateText are the rule's messages, whose wording lives in
// `policy/messages/no-type-predicate.json`.
var (
	noTypePredicateText   = policy.MessageOf("adamic/no-type-predicate", "typePredicate")
	unprovenPredicateText = policy.MessageOf("adamic/no-type-predicate", "unprovenPredicate")
)

/*
 * NoTypePredicate reports every written type predicate its body doesn't prove (#drbrp8c, #wa4z2gf).
 *
 *     invalid: function isCat(pet: Pet): pet is Cat { return pet.kind === 'Dog'; }
 *     invalid: function check(condition: boolean, enabled: boolean): asserts condition {
 *                  if (enabled && !condition) { throw new Error('no'); } }
 *     invalid: declare function isCat(pet: Pet): pet is Cat;     no body proves it
 *     invalid: class Node { isLeaf(): this is Leaf { ... } }
 *     valid:   function isCat(pet: Pet): pet is Cat { return pet.kind === 'Cat'; }
 *     valid:   function check(condition: boolean): asserts condition { if (!condition) { throw new Error('no'); } }
 *     valid:   pets.filter((pet) => pet.kind === 'Cat')     an inferred predicate, which the body proves
 *
 * # The hole
 *
 * tsc narrows a value on a predicate's word and never checks the body against it, so the body can say
 * anything: adamic's refusal 4 returns `pet.kind === 'Dog'` from `isCat`, and `pet.meow()` is then a
 * TypeError on Node. A predicate tsc infers (5.5 and later, from a body like `x !== undefined`) is proven
 * by the body, so it is never written and never reported.
 *
 * # A body that proves its claim
 *
 * Adamic admits a written predicate, `asserts x is T` and `asserts condition` whose body proves it
 * (Adamic.md#narrowing.proven-predicates), and so does this rule, by stage 0's own flow proof, ported in
 * no_type_predicate_flow_proof.go over the same pinned checker. The body is walked statement by statement,
 * and at each return the checker says what the parameter narrows to along the tests that path passed. A
 * predicate's true returns must make exactly its claim and its false returns none of it; an assertion's
 * every normal return must make exactly its claim. The tests that count are `typeof`, `===` and `!==`
 * against a literal, a literal discriminant and `instanceof` a class, joined by `!`, `&&` and `||`. A call,
 * a property read or a write between a test and the return discards what it proved, and a written
 * parameter, a default, rest or pattern parameter, a loop, a `switch`, a `try` or an opaque helper refuses.
 * Anything the proof doesn't take is reported as `unprovenPredicate`, naming what the body leaves unmet.
 *
 * Where the port differs from stage 0 it accepts less (the file's comment lists each), so the rule accepts
 * nothing stage 0 refuses. testdata/no_type_predicate holds the programs, and stage0.md stage 0's verdict on
 * each as .a, which TestNoTypePredicateAgreesWithStageZero holds both ways at the same TypeScript commit.
 *
 * A claim with no body to prove it, a declared function, an overload signature, a function type, an
 * interface's member or an abstract method, `.d.ts` included, still promises the narrowing to every caller,
 * so it is reported as `typePredicate`, and so is every `this` predicate, which stage 0 refuses.
 *
 * # A member merging with a library's under its own name is left alone
 *
 * `interface ArrayConstructor { isArray(arg: unknown): arg is readonly unknown[]; }` at a script's top
 * level, or inside `declare global`, is an overload of lib's own `isArray`, which is a predicate. The
 * library sets that shape and the overload has to keep it, or a call narrows by lib's `arg is any[]`
 * alone. A predicate in the signature of a member whose merged symbol has a declaration in a default
 * library or an installed package, or of a global function one also declares, is not reported
 * (rule.InsideMemberMergingWithLibrary). That holds for an overload the program adds under lib's name as
 * much as for one restating lib's, since removing the predicate defeats either. A member the program
 * adds under a name no library declares is ours and still reports, as does a module's own interface of a
 * lib name.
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
	// The proof reads the predicate's own body, and another body only when it is this file's own function
	// (rule.DeclarationsIn). The checker answers types and which files declare a member, never what an
	// imported body holds, so an edit inside an imported function leaves every verdict here alone.
	TypeReach: rule.TypeReachShapes,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		return rule.Listeners{
			ast.KindTypePredicate: func(node *ast.Node) {
				if rule.InsideMemberMergingWithLibrary(ruleContext, node) {
					return
				}
				if !predicateHasBodyToProve(node) {
					ruleContext.ReportNode(
						node,
						rule.Message{Id: "typePredicate", Description: noTypePredicateText.Render(nil)},
					)
					return
				}
				if refusal := predicateFlowRefusal(ruleContext, node); refusal != nil {
					ruleContext.ReportNode(node, rule.Message{
						Id:          "unprovenPredicate",
						Description: unprovenPredicateText.Render(map[string]string{"reason": refusal.Error()}),
					})
				}
			},
		}
	},
}
