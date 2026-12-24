package nexus

import (
	"crypto/sha256"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
	"github.com/system-inc/cohere/policy"
)

const correctnessNoNullishStrippingAssertionId = "nullishStrippedByAssertion"

// correctnessNoNullishStrippingAssertionText is the rule's message, whose wording lives in
// `policy/messages/correctness-no-nullish-stripping-assertion.json`. It gives the repairs in the
// order `no-non-null-assertion` does, since the two rules report the same claim in two spellings.
var correctnessNoNullishStrippingAssertionText = policy.MessageOf(
	"nexus/correctness-no-nullish-stripping-assertion",
	correctnessNoNullishStrippingAssertionId,
)

// The two ways the message says to state a proof: with nexus's Assert, and as a check that throws.
var (
	correctnessNoNullishStrippingAssertionLibraryProof = correctnessNoNullishStrippingAssertionText.
								Option("proof", "library")
	correctnessNoNullishStrippingAssertionPlainProof = correctnessNoNullishStrippingAssertionText.
								Option("proof", "plain")
)

// correctnessNoNullishStrippingAssertionMessage names nexus's Assert only to a program that can import it. `required`
// there rules out `null` and `undefined` alike, and a check rules out only what it names, so the plain proof checks for
// what the assertion strips, no more and no less.
func correctnessNoNullishStrippingAssertionMessage(program rule.Program, stripped checker.TypeFlags) rule.Message {
	proof := correctnessNoNullishStrippingAssertionLibraryProof
	var values map[string]string
	if !mapped_module.CanImport(program, consistencyRequireAssertReasonModule) {
		proof = correctnessNoNullishStrippingAssertionPlainProof
		var checks []string
		if stripped&checker.TypeFlagsUndefined != 0 {
			checks = append(checks, "value === undefined")
		}
		if stripped&checker.TypeFlagsNull != 0 {
			checks = append(checks, "value === null")
		}
		values = map[string]string{"isMissing": strings.Join(checks, " || ")}
	}
	return rule.Message{
		Id:          correctnessNoNullishStrippingAssertionId,
		Description: correctnessNoNullishStrippingAssertionText.Render(values, proof),
	}
}

// correctnessNoNullishStrippingAssertionFingerprint is the rule's program fingerprint: whether the program can import
// the module its message names.
func correctnessNoNullishStrippingAssertionFingerprint(
	program rule.Program,
	_ rule.Given[rule.NoOptions],
) [sha256.Size]byte {
	return mapped_module.CanImportFingerprint(program, []string{consistencyRequireAssertReasonModule})
}

// CorrectnessNoNullishStrippingAssertion reports a type assertion that removes `undefined` or `null`
// from a value's type and also changes the rest of it, which is the non-null assertion we ban, written as a cast.
//
//	invalid: const hours = parseInt(options.hours as string, 10);  // string | boolean | Deferred | undefined
//	invalid: const element = event.target as HTMLElement;          // EventTarget | null
//	invalid: const state = cache.get(key) as 'Ready' | 'Stale';    // string | undefined
//	valid:   const hours = numberFlag(options, 'hours', 24);
//	valid:   const name = maybe as string;                        // the pure removal, the style rule's
//	valid:   const state = maybe as 'Ready' | undefined;
//	valid:   const rainfall = row.rainfall as number;              // unknown, no nullish constituent
//	valid:   if(options.from) { use(options.from as string); }     // narrowed, the undefined is gone
//
// # Where it came from
//
// The cross-language pass of the new-rules sweep (`#tevhg3f`, after rust clippy's `unwrap_used` and
// Kotlin's `!!`), built as task `#c3afxe9`. ahra bans `!` at error through
// `@typescript-eslint/no-non-null-assertion`, and `x as T` where `x` is `T | undefined` makes the same
// unchecked claim in the other spelling. The cited site read a report command's day-count flag with
// `parseInt(flag as string, 10)`, where a flag's type is a string, a boolean, a deferred-value object
// or `undefined`: the cast silences a bare flag (a boolean) and a deferred value (an object) along
// with the missing one, and each reaches `parseInt` as NaN.
//
// # The partition with `@typescript-eslint/non-nullable-type-assertion-style`
//
// An assertion whose only effect is removing null and undefined (`maybe as string` where `maybe` is
// `string | undefined`) is that rule's finding, and this one declines it. The two must never report
// the same cast, so the decline is that rule's own predicate, copied here verbatim
// (`isSameTypeWithoutNullish` in `rules/typescript/non_nullable_type_assertion_style.go`, which is
// unexported): every asserted constituent is a non-nullish constituent of the original by type
// identity, and every non-nullish original constituent is asserted. Anything this rule reports fails
// that predicate, so the style rule declines it; anything the style rule reports passes it, so this
// rule declines it. The fixtures assert both directions by running both rules on the same cast.
//
// The style rule is `off` in ahra's live configuration (enabled for a measurement on 2026-10-03, it
// found 0: the pure removals were cleaned up before this rule was built). Its fix rewrites the cast to
// `!`, which `no-non-null-assertion` then bans, so turning it on would need its message, not its
// predicate, changed. Either way the partition holds, because it is decided by the predicate.
//
// # A fallback right after the assertion does not excuse it
//
// `(flags.size as PosterSizeType) || 'auto'` and `(properties.binding as BindingType) ?? 'Cloth'`
// report, though the missing value is caught on the next token. That is the same contract we
// already enforce for `!`: `maybe! ?? fallback` is an error under
// `no-non-null-asserted-nullish-coalescing`. The assertion makes the fallback look unreachable to the
// compiler and to the next reader, and the narrowing it carries (`string` to a literal union, a bare
// `--flag`'s `true` to `string`) is unchecked either way. Declining the shape would be exact too; it is
// left reporting so the `as` spelling and the `!` spelling are held to the same line.
//
// # What counts as stripping
//
// The original (the expression's type at the assertion, after narrowing) must be a union holding at
// least one constituent flagged Null or Undefined and at least one that is not. The asserted type must
// have no constituent that could be nullish:
//
//   - **`any`, `unknown` on either side decline.** Asserting from `unknown` is a parse at a boundary,
//     `no-unsafe-type-assertion`'s concern; asserting to either keeps the absence representable.
//     `row.rainfall as number` on a `Record<string, unknown>` row is therefore silent. A column read
//     the research cited, `row.rainfall === null ? null : (row.rainfall as number)` in its shape,
//     reports all the same, and correctly: ruling out `null` narrows `unknown` to `{} | undefined`, so
//     the assertion removes the `undefined` the check left in.
//   - **An all-nullish original declines.** `null as ResponseType` (a client's branch for a response
//     with no body) and `undefined as never` manufacture a placeholder rather than strip a value, and
//     neither has a present case to lie about.
//   - **`as never` declines.** It erases the whole type to get past an assignment, the escape hatch
//     `as any` is, and says nothing about presence in particular. `no-unsafe-type-assertion` owns it.
//     ahra's three are left to that rule.
//   - **`void` is not counted, on either side.** A `void` constituent says the result is to be ignored,
//     not that it is absent, and `fn() as Promise<void>` over `void | Promise<void>` is a different
//     question. On the asserted side `void` is treated as possibly nullish, so an assertion to it declines.
//   - **A generic asserted type answers through its constraint.** A type parameter, indexed access or
//     conditional type with no constraint could be instantiated with `undefined`, so `cache.get(key) as
//     T` declines; one constrained to `string` reports. This is upstream's `couldBeNullish`, widened from
//     type parameters to every instantiable type, because `M[K]` can carry `undefined` exactly as `T` can.
//   - **`as const` declines with no guard of its own.** The type the checker answers for the `const`
//     type node is the expression's own, so a nullable original asserts a nullable type and the
//     asserted-side test declines it; a non-nullable one has nothing to strip. The style rule keeps a
//     syntactic guard for this and records it as subsumed; this rule does not carry one.
//   - **An assignment target declines.** `(maybe as string) = 'x'` writes a value rather than reading
//     one, so nothing missing is passed on.
//
// # Cost
//
// Two type lookups per assertion, and the asserted side only once the original is known to hold a
// nullish constituent, which most assertions in real code do not.
//
// # No fix
//
// Whether a missing value should throw, default, return early, or stay in the type is the author's
// call, and a fixer choosing one would be wrong for most sites.
var CorrectnessNoNullishStrippingAssertion = rule.Rule[rule.NoOptions]{
	Name: "nexus/correctness-no-nullish-stripping-assertion",

	// Every finding is decided by the types on both sides of the assertion; there is no syntactic
	// subset of this rule that could run without the checker.
	NeedsTypeChecker: true,
	// Whether the program can import what the message names reads its `paths` and whether a file is there.
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsOtherFiles,
	ProgramFingerprint: correctnessNoNullishStrippingAssertionFingerprint,
	// The rule asks only for the types at the assertion itself, never into an imported body.
	TypeReach: rule.TypeReachShapes,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil {
			return nil
		}
		check := func(node *ast.Node, expression *ast.Node, typeNode *ast.Node) {
			stripped := correctnessNoNullishStrippingAssertionStrips(
				ruleContext.TypeChecker, node, expression, typeNode)
			if stripped != 0 {
				ruleContext.ReportNode(node,
					correctnessNoNullishStrippingAssertionMessage(ruleContext.Program, stripped))
			}
		}
		return rule.Listeners{
			ast.KindAsExpression: func(node *ast.Node) {
				check(node, node.AsAsExpression().Expression, node.AsAsExpression().Type)
			},
			ast.KindTypeAssertionExpression: func(node *ast.Node) {
				check(node, node.AsTypeAssertion().Expression, node.AsTypeAssertion().Type)
			},
		}
	},
}

// correctnessNoNullishStrippingAssertionStrips is the whole decision for one assertion, in the order
// the doc comment gives it: the syntactic declines, the original side, the asserted side, then the
// partition with the style rule. It answers which of Null and Undefined the assertion strips, or none for
// one the rule leaves alone.
func correctnessNoNullishStrippingAssertionStrips(
	typeChecker *checker.Checker,
	node *ast.Node,
	expression *ast.Node,
	typeNode *ast.Node,
) checker.TypeFlags {
	if expression == nil || typeNode == nil {
		return 0
	}
	// The cast is the target here, not a name inside one, so the compiler's own answer is the whole of it.
	if ast.IsAssignmentTarget(node) {
		return 0
	}

	// `any` and `unknown` need no decline of their own: neither is a union, neither carries the Null or
	// Undefined flag, so the nothing-to-strip test below declines both.
	originalType := typeChecker.GetTypeAtLocation(expression)
	if originalType == nil {
		return 0
	}
	originalTypes := type_checking.UnionTypeParts(originalType)
	var stripped checker.TypeFlags
	nonNullishOriginalTypes := make([]*checker.Type, 0, len(originalTypes))
	for _, originalType := range originalTypes {
		if nullish := originalType.Flags() & (checker.TypeFlagsNull | checker.TypeFlagsUndefined); nullish != 0 {
			stripped |= nullish
			continue
		}
		nonNullishOriginalTypes = append(nonNullishOriginalTypes, originalType)
	}
	// Nothing nullish to strip, or nothing but nullish.
	if len(nonNullishOriginalTypes) == len(originalTypes) || len(nonNullishOriginalTypes) == 0 {
		return 0
	}

	assertedType := typeChecker.GetTypeAtLocation(typeNode)
	if assertedType == nil || type_checking.IsTypeFlagSet(assertedType, checker.TypeFlagsNever) {
		return 0
	}
	assertedTypes := type_checking.UnionTypeParts(assertedType)
	for _, assertedPart := range assertedTypes {
		if correctnessNoNullishStrippingAssertionCouldBeNullish(typeChecker, assertedPart, 0) {
			return 0
		}
	}

	// The style rule's finding: the assertion removes the nullish constituents and nothing else.
	if correctnessNoNullishStrippingAssertionIsPureRemoval(assertedTypes, nonNullishOriginalTypes) {
		return 0
	}
	return stripped
}

// correctnessNoNullishStrippingAssertionCouldBeNullish answers whether one asserted constituent can
// hold `undefined` or `null`, so that asserting to it keeps the absence representable.
//
// `any`, `unknown` and `void` can. An instantiable type (a type parameter, `M[K]`, a conditional)
// answers for its base constraint, and one with no constraint answers yes, because a caller can
// instantiate it with `undefined`. The depth bound is a guard against a constraint chain that
// refers back to itself; a chain that deep answers yes, which declines.
func correctnessNoNullishStrippingAssertionCouldBeNullish(
	typeChecker *checker.Checker,
	candidate *checker.Type,
	depth int,
) bool {
	if candidate == nil || depth > 8 {
		return true
	}
	if type_checking.IsTypeFlagSet(candidate, checker.TypeFlagsNull|checker.TypeFlagsUndefined|checker.TypeFlagsVoid|
		checker.TypeFlagsAny|checker.TypeFlagsUnknown) {
		return true
	}
	if type_checking.IsTypeFlagSet(candidate, checker.TypeFlagsInstantiable) {
		constraint := checker.CheckerGetBaseConstraintOfType(typeChecker, candidate)
		if constraint == nil || constraint == candidate {
			return true
		}
		for constraintPart := range type_checking.UnionTypePartsSequence(constraint) {
			if correctnessNoNullishStrippingAssertionCouldBeNullish(typeChecker, constraintPart, depth+1) {
				return true
			}
		}
	}
	return false
}

// correctnessNoNullishStrippingAssertionIsPureRemoval is `isSameTypeWithoutNullish` from
// `rules/typescript/non_nullable_type_assertion_style.go`, minus the two checks this rule has already
// made by the time it is asked (something nullish was dropped, and no asserted constituent could be
// nullish, which is a strictly wider test than the style rule's). What remains is the identity
// comparison both ways, by pointer, because the checker interns a type and hands back the same object
// for it from anywhere in one program.
func correctnessNoNullishStrippingAssertionIsPureRemoval(
	assertedTypes []*checker.Type,
	nonNullishOriginalTypes []*checker.Type,
) bool {
	for _, assertedPart := range assertedTypes {
		if !correctnessNoNullishStrippingAssertionContains(nonNullishOriginalTypes, assertedPart) {
			return false
		}
	}
	for _, originalPart := range nonNullishOriginalTypes {
		if !correctnessNoNullishStrippingAssertionContains(assertedTypes, originalPart) {
			return false
		}
	}
	return true
}

func correctnessNoNullishStrippingAssertionContains(types []*checker.Type, wanted *checker.Type) bool {
	for _, candidate := range types {
		if candidate == wanted {
			return true
		}
	}
	return false
}
