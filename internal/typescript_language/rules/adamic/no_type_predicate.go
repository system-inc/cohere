package adamic

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// noTypePredicateText is the rule's message, whose wording lives in `policy/messages/no-type-predicate.json`.
var noTypePredicateText = policy.MessageOf("adamic/no-type-predicate", "typePredicate")

/*
 * NoTypePredicate reports every written type predicate (#drbrp8c).
 *
 *     invalid: function isCat(pet: Pet): pet is Cat { return pet.kind === 'Dog'; }
 *     invalid: function assertCat(pet: Pet): asserts pet is Cat { ... }
 *     invalid: function assertPresent(value: unknown): asserts value { ... }
 *     invalid: class Node { isLeaf(): this is Leaf { ... } }
 *     valid:   pets.filter((pet) => pet.kind === 'Cat')     an inferred predicate, which the body proves
 *
 * # The hole
 *
 * tsc narrows a value on a predicate's word and never checks the body against it, so the body can say
 * anything: adamic's refusal 4 returns `pet.kind === 'Dog'` from `isCat`, and `pet.meow()` is then a
 * TypeError on Node. A predicate tsc infers (5.5 and later, from a body like `x !== undefined`) is proven
 * by the body, so it is never written and never reported.
 *
 * Every written one is reported wherever it is written: a function, a method, an overload, a declared
 * function, a function type or an interface's member, `.d.ts` included. A declaration without a body
 * still promises the narrowing to every caller, so the trust is extended there.
 *
 * Adamic may bring back a predicate whose body the compiler can verify is exactly the narrowing; until
 * then, none.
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
	// The checker and the library reads answer one question, whether the member a predicate sits in
	// merges with a library's under its own name.
	NeedsTypeChecker: true,
	ProgramReads:     rule.ReadsCompilerOptions | rule.ReadsDefaultLibrary | rule.ReadsModuleResolution,
	// The checker answers only which files declare a member, never what an imported body holds, so an
	// edit inside an imported function leaves every verdict here alone.
	TypeReach: rule.TypeReachShapes,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		return rule.Listeners{
			ast.KindTypePredicate: func(node *ast.Node) {
				if rule.InsideMemberMergingWithLibrary(ruleContext, node) {
					return
				}
				ruleContext.ReportNode(
					node,
					rule.Message{Id: "typePredicate", Description: noTypePredicateText.Render(nil)},
				)
			},
		}
	},
}
