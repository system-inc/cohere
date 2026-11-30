package typescript

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/lint/testing"
)

// TestNoUnnecessaryTypeParametersStaysSilent runs upstream's valid list.
//
// These are the false positives upstream already thought about, and they are the half of the corpus
// that catches a port over-reporting. The mapped-type rows among them are the ones this port is
// most exposed on, because the walk cannot descend into a mapped type here; each is marked in the
// divergence test below rather than deleted.
func TestNoUnnecessaryTypeParametersStaysSilent(test *testing.T) {
	test.Parallel()

	for _, testCase := range noUnnecessaryTypeParametersValidCases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(
				test,
				NoUnnecessaryTypeParameters,
				noUnnecessaryTypeParametersFile,
				testCase.source,
			)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// TestNoUnnecessaryTypeParametersFires runs upstream's invalid list, asserting one message id per
// expected finding so a case reporting twice is distinguished from a case reporting once.
func TestNoUnnecessaryTypeParametersFires(test *testing.T) {
	test.Parallel()

	for _, testCase := range noUnnecessaryTypeParametersInvalidCases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(
				test,
				NoUnnecessaryTypeParameters,
				noUnnecessaryTypeParametersFile,
				testCase.source,
			)
			rule_testing.ExpectFindings(test, result, testCase.ids...)
		})
	}
}

// TestNoUnnecessaryTypeParametersMappedTypeDivergence records the one place this port knowingly
// disagrees with upstream, so the difference is a measured fact in the suite rather than four cases
// quietly deleted from the corpus.
//
// Upstream descends into a mapped type by reading four fields off it: its own type parameter, its
// constraint type, its name type and its template type. On checker.MappedType those four fields are
// unexported, carry no accessor method, and have no entry in shim/checker/extra-shim.json, so they
// cannot be reached without a shim change. Measured with a compiling probe rather than a grep:
// reaching MappedType.TypeParameter() fails to build while the same shape on
// ConditionalType.CheckType() and IndexedAccessType.ObjectType() compiles, which is what separates
// a real absence from a name nobody guessed.
//
// The walk therefore stops at a mapped type instead of counting the uses inside it. That can only
// lower a count, so the exposure is a false positive on a clean shape rather than a missed finding,
// which is the safe direction for a rule whose repair is a suggestion a human must choose.
//
// The blast radius is four cases. Twelve of upstream's sixteen mapped-type cases pass here already,
// including all four of its reporting ones, because the uses that decide them are visible before
// the walk reaches the mapped type. The four below need what is inside it.
func TestNoUnnecessaryTypeParametersMappedTypeDivergence(test *testing.T) {
	test.Parallel()

	cases := []noUnnecessaryTypeParametersCase{
		{name: "valid88", source: `
declare function mappedReturnType<T extends string>(
  x: T,
): { [K in T]: Capitalize<K> };

function inferredMappedReturnType<T extends string>(x: T) {
  return mappedReturnType(x);
}
    `},
		{name: "valid89", source: `
declare function mappedReturnType<T extends string>(
  x: T,
): { [K in T]: Capitalize<K> };

function inferredMappedReturnType<T extends string>(x: T) {
  return () => mappedReturnType(x);
}
    `},
		{name: "valid90", source: `
declare function mappedReturnType<T extends string>(
  x: T,
): { [K in T]: Capitalize<K> };

function inferredMappedReturnType<T extends string>(x: T) {
  return [{ value: () => mappedReturnType(x) }];
}
    `},
		{name: "valid95", source: `<T extends string>(t: T) => t as { [K in 'a' as T]: 0 };`},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(
				test,
				NoUnnecessaryTypeParameters,
				noUnnecessaryTypeParametersFile,
				testCase.source,
			)
			// Upstream is silent on each of these. This port reports once. Asserting the divergence
			// rather than the upstream verdict means closing the gap makes this test fail loudly,
			// which is the point: a divergence nobody is told about becomes permanent.
			if len(result.Diagnostics) != 1 {
				test.Fatalf("expected the documented divergence of exactly 1 finding, got %d", len(result.Diagnostics))
			}
		})
	}
}

// TestNoUnnecessaryTypeParametersUnresolvedImportIsAHarnessLimit pins the one upstream clean case
// this harness cannot express, so it is not mistaken for a rule defect.
//
// Upstream's case imports AST_NODE_TYPES and TSESTree from '@typescript-eslint/types', which the
// rule_testing tsconfig cannot resolve, so both names become error types and the walk cannot count
// through them. The control below is the same shape with those two names declared locally: it is
// clean, which is upstream's verdict, and that is what establishes the rule is right and the
// instrument is what differs.
func TestNoUnnecessaryTypeParametersUnresolvedImportIsAHarnessLimit(test *testing.T) {
	test.Parallel()

	withUnresolvableImport := `

const isNodeOfType =
  <NodeType extends AST_NODE_TYPES>(nodeType: NodeType) =>
  (
    node: TSESTree.Node | null,
  ): node is Extract<TSESTree.Node, { type: NodeType }> =>
    node?.type === nodeType;
    `

	// Same shape, nothing unresolved.
	withLocalDeclarations := `
type AST_NODE_TYPES = 'a' | 'b';
declare namespace TSESTree {
  type Node = { type: AST_NODE_TYPES };
}

const isNodeOfType =
  <NodeType extends AST_NODE_TYPES>(nodeType: NodeType) =>
  (
    node: TSESTree.Node | null,
  ): node is Extract<TSESTree.Node, { type: NodeType }> =>
    node?.type === nodeType;
`

	unresolved := rule_testing.RunTyped(
		test,
		NoUnnecessaryTypeParameters,
		noUnnecessaryTypeParametersFile,
		withUnresolvableImport,
	)
	if len(unresolved.Diagnostics) != 1 {
		test.Fatalf(
			"expected the documented harness divergence of exactly 1 finding, got %d",
			len(unresolved.Diagnostics),
		)
	}

	// The control. If this ever reports, the cause is the rule rather than the unresolved import,
	// and the comment above is wrong.
	resolved := rule_testing.RunTyped(
		test,
		NoUnnecessaryTypeParameters,
		noUnnecessaryTypeParametersFile,
		withLocalDeclarations,
	)
	rule_testing.ExpectClean(test, resolved)
}

// TestNoUnnecessaryTypeParametersReportsAtTheTypeParameter asserts where each finding points and
// what its message says, neither of which ExpectFindings can see.
//
// The span matters here because the natural wrong answer is defensible: a reader could reasonably
// expect the finding on the declaration that owns the parameter, or on the parameter's name rather
// than the whole parameter. Upstream reports the esTypeParameter node, which is the parameter
// including its constraint, so `K extends keyof T` reports across the whole of `K extends keyof T`
// and not across `K`. An id-only fixture is green over either choice.
//
// The message text is asserted by equality on a literal typed here, not against the rule's own
// message constant: comparing a finding to the constant it was built from moves both sides together
// under mutation and proves nothing.
func TestNoUnnecessaryTypeParametersReportsAtTheTypeParameter(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name        string
		source      string
		wantSpans   []string
		wantMessage string
	}{
		{
			name:        "the whole parameter including its constraint",
			source:      "function printProperty<T, K extends keyof T>(obj: T, key: K) {\n  console.log(obj[key]);\n}\n",
			wantSpans:   []string{"K extends keyof T"},
			wantMessage: "Type parameter K is used only once in the function signature.",
		},
		{
			name:        "a parameter that is never used at all",
			source:      "declare class C<V> {}\n",
			wantSpans:   []string{"V"},
			wantMessage: "Type parameter V is never used in the class signature.",
		},
		{
			name:      "two findings report at their own parameters",
			source:    "declare class C<T, U> {\n  method(param: T): U;\n}\n",
			wantSpans: []string{"T", "U"},
			// The message is asserted on the first finding only; the second is covered by the
			// single-finding rows above.
			wantMessage: "Type parameter T is used only once in the class signature.",
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(
				test,
				NoUnnecessaryTypeParameters,
				noUnnecessaryTypeParametersFile,
				testCase.source,
			)
			if len(result.Diagnostics) != len(testCase.wantSpans) {
				test.Fatalf("expected %d findings, got %d", len(testCase.wantSpans), len(result.Diagnostics))
			}

			// Slice the source the harness wrote rather than the literal above: RunTyped trims the
			// fixture and appends a newline, so a span sliced from the Go literal is off by one on
			// any case carrying a leading newline.
			written := strings.TrimSpace(testCase.source) + "\n"
			for index, wantSpan := range testCase.wantSpans {
				diagnostic := result.Diagnostics[index]
				gotSpan := written[diagnostic.Range.Pos():diagnostic.Range.End()]
				if gotSpan != wantSpan {
					test.Errorf("finding %d: expected span %q, got %q", index, wantSpan, gotSpan)
				}
			}

			if got := result.Diagnostics[0].Message.Description; got != testCase.wantMessage {
				test.Errorf("expected message %q, got %q", testCase.wantMessage, got)
			}
		})
	}
}

// TestNoUnnecessaryTypeParametersOffersTheConstraintSuggestion asserts the repair surface.
//
// Upstream ships `replaceUsagesWithConstraint` as a suggestion rather than a fix, and that
// distinction is part of what is being ported: rewriting every use of a parameter to its constraint
// and deleting the parameter changes what the signature means to callers, so a human chooses it and
// the fix pass never applies it unattended. A rule that shipped this as a fix would pass every
// message-id fixture while rewriting code upstream would only have offered to rewrite.
func TestNoUnnecessaryTypeParametersOffersTheConstraintSuggestion(test *testing.T) {
	test.Parallel()

	result := rule_testing.RunTyped(test, NoUnnecessaryTypeParameters, noUnnecessaryTypeParametersFile,
		"declare class C<V> {}\n")

	if len(result.Diagnostics) != 1 {
		test.Fatalf("expected 1 finding, got %d", len(result.Diagnostics))
	}
	diagnostic := result.Diagnostics[0]

	if len(diagnostic.Fixes) != 0 {
		test.Errorf("expected no unattended fixes, got %d", len(diagnostic.Fixes))
	}
	if len(diagnostic.Suggestions) != 1 {
		test.Fatalf("expected 1 suggestion, got %d", len(diagnostic.Suggestions))
	}
	if got := diagnostic.Suggestions[0].Message.Id; got != "replaceUsagesWithConstraint" {
		test.Errorf("expected suggestion id replaceUsagesWithConstraint, got %q", got)
	}
	if got := diagnostic.Suggestions[0].Message.Description; got != "Replace all usages of type parameter "+
		"with its constraint." {
		test.Errorf("unexpected suggestion text %q", got)
	}
}

// TestNoUnnecessaryTypeParametersDeclinesWithoutATypeChecker pins the nil guard in Run.
//
// NeedsTypeChecker governs the registration path only; the harness builds a rule.Context by hand,
// which is how a typed rule panics with a nil receiver while its declaration reads as correct. The
// assertion is here so a later revert fails loudly rather than going vacuously green.
func TestNoUnnecessaryTypeParametersDeclinesWithoutATypeChecker(test *testing.T) {
	test.Parallel()

	if !NoUnnecessaryTypeParameters.NeedsTypeChecker {
		test.Fatal("the rule reads the checker, so it must declare NeedsTypeChecker")
	}

	// The untyped harness hands the rule a nil checker. Run must decline rather than panic.
	result := rule_testing.Run(test, NoUnnecessaryTypeParameters, noUnnecessaryTypeParametersFile,
		"declare class C<V> {}\n")
	rule_testing.ExpectClean(test, result)
}

// TestNoUnnecessaryTypeParametersArrayCarveOut covers the one discrimination upstream's corpus
// leaves untested, found by a mutation that survived all 158 imported cases.
//
// The syntactic fast path treats a type parameter passed as a type argument as repeated on sight,
// because it cannot see inside the alias to count the uses. Array and ReadonlyArray are carved out
// of that and deferred to the type phase, where `T[]` is correctly counted as a single use.
//
// Upstream's corpus writes the carve-out only in its shorthand form, `T[]`, which the fast path
// never classifies as a type argument in the first place. So the carve-out is dead against every
// imported case, and deleting it leaves all 158 green. The spelled-out forms are what reach it, and
// they are exactly the shapes upstream had no reason to write.
//
// Every verdict below was measured against the installed 8.67.0 build rather than reasoned about,
// with a harness that refuses to report unless a firing control fires and a clean control stays
// clean.
func TestNoUnnecessaryTypeParametersArrayCarveOut(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name         string
		source       string
		wantFindings int
	}{
		// The carve-out's own subjects. Without it these go silent while upstream reports.
		{name: "Array spelled out", source: "declare function e<T>(param: Array<T>): void;\n", wantFindings: 1},
		{
			name:         "ReadonlyArray spelled out",
			source:       "declare function f<T>(param: ReadonlyArray<T>): void;\n",
			wantFindings: 1,
		},

		// The shorthand forms, which upstream's corpus does cover, kept here so the pair reads
		// together and a future edit cannot move one without the other being visible.
		{name: "array shorthand", source: "declare function d<T>(param: T[]): void;\n", wantFindings: 1},
		{
			name:         "readonly array shorthand",
			source:       "declare function g<T>(param: readonly T[]): void;\n",
			wantFindings: 1,
		},

		// The other side of the same branch: a generic that is not an array stays exempt, so these
		// are silent. Without them a mutation deleting the whole type-argument test would be
		// indistinguishable from one deleting only the carve-out.
		{name: "Partial is exempt", source: "declare function a<T>(param: Partial<T>): void;\n", wantFindings: 0},
		{name: "Set is exempt", source: "declare function b<T>(param: Set<T>): void;\n", wantFindings: 0},
		{name: "Map is exempt", source: "declare function c<T>(param: Map<T, string>): void;\n", wantFindings: 0},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(
				test,
				NoUnnecessaryTypeParameters,
				noUnnecessaryTypeParametersFile,
				testCase.source,
			)
			if len(result.Diagnostics) != testCase.wantFindings {
				test.Fatalf("expected %d findings, got %d", testCase.wantFindings, len(result.Diagnostics))
			}
		})
	}
}

// TestNoUnnecessaryTypeParametersConstraintRecursion covers the constraint recursion inside the
// type walk, found by a mutation that survived all 158 imported cases plus every fixture above.
//
// When the walk arrives at a type parameter it also visits that parameter's constraint, so a
// parameter mentioned only in a sibling's constraint still accumulates a count. Deleting the
// recursion leaves every verdict unchanged and changes the message, from "used only once" to
// "never used", because the count falls from 2 to 1 while staying under the report threshold.
//
// That is why this test asserts the rendered text rather than the count. A message-id fixture and a
// findings-count fixture are both satisfied by a finding that says the wrong thing about the code,
// and this is the only shape in the corpus where the difference shows.
//
// Every expectation below was measured against the installed 8.67.0 build, through a harness that
// refuses to report unless a firing control fires and a clean control stays clean.
func TestNoUnnecessaryTypeParametersConstraintRecursion(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name         string
		source       string
		wantMessages []string
	}{
		{
			name:   "a parameter used only in a sibling constraint is used once, not never",
			source: "declare function a<T, U extends T>(param: U): void;\n",
			wantMessages: []string{
				"Type parameter T is used only once in the function signature.",
				"Type parameter U is used only once in the function signature.",
			},
		},
		{
			name:         "the same with the sibling also returned",
			source:       "declare function b<T, U extends T>(param: U): U;\n",
			wantMessages: []string{"Type parameter T is used only once in the function signature."},
		},
		{
			name:   "the constraint reaches through an array",
			source: "declare function c<T, U extends T[]>(param: U): void;\n",
			wantMessages: []string{
				"Type parameter T is used only once in the function signature.",
				"Type parameter U is used only once in the function signature.",
			},
		},
		{
			name:         "a constraint naming no type parameter is unaffected",
			source:       "declare function d<T extends string>(param: T): void;\n",
			wantMessages: []string{"Type parameter T is used only once in the function signature."},
		},
		{
			name:         "the constraint reaches through a generic",
			source:       "declare function e<T, U extends Set<T>>(param: U): void;\n",
			wantMessages: []string{"Type parameter U is used only once in the function signature."},
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(
				test,
				NoUnnecessaryTypeParameters,
				noUnnecessaryTypeParametersFile,
				testCase.source,
			)
			if len(result.Diagnostics) != len(testCase.wantMessages) {
				test.Fatalf("expected %d findings, got %d", len(testCase.wantMessages), len(result.Diagnostics))
			}
			for index, wantMessage := range testCase.wantMessages {
				if got := result.Diagnostics[index].Message.Description; got != wantMessage {
					test.Errorf("finding %d: expected %q, got %q", index, wantMessage, got)
				}
			}
		})
	}
}

// TestNoUnnecessaryTypeParametersIndexSignaturesCountTwice covers the two index-signature visits in
// the object arm, each found by a mutation that survived every fixture above.
//
// A type reached through an index signature is counted as two uses rather than one, because the
// walk cannot tell how many values the index stands for. Counting it once instead makes each of
// these shapes report while upstream is silent, which is a false positive rather than a missed
// finding, and no imported case covers it.
//
// Upstream's corpus does carry index-signature cases, and they pass either way: they place the
// parameter somewhere else in the signature as well, so the count clears the threshold without help
// from this arm. The shapes below put the parameter only behind the index, which is what separates
// the two versions.
//
// The number-index and string-index visits are separate lines and were mutated separately, because
// a mutation of one cannot see a defect in the other.
func TestNoUnnecessaryTypeParametersIndexSignaturesCountTwice(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name   string
		source string
	}{
		{
			name:   "number index in parameter position",
			source: "declare function f<T>(param: { [key: number]: T }): void;\n",
		},
		{
			name:   "string index in parameter position",
			source: "declare function g<T>(param: { [key: string]: T }): void;\n",
		},
		{
			name:   "number index in return position",
			source: "declare function h<T>(param: string): { [key: number]: T };\n",
		},
		{
			name:   "string index in return position",
			source: "declare function i<T>(param: string): { [key: string]: T };\n",
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(
				test,
				NoUnnecessaryTypeParameters,
				noUnnecessaryTypeParametersFile,
				testCase.source,
			)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// TestNoUnnecessaryTypeParametersRecognizesTheExactEqualityIdiom is where cohere is deliberately
// quieter than ESLint.
//
// `(<T>() => T extends L ? 1 : 2) extends <T>() => T extends R ? 1 : 2` asks whether L and R are
// identical, not merely mutually assignable: the checker defers a conditional type whose check type
// is an unresolved type parameter, and relates two deferred conditionals only when their extends
// types are identical. `T` used once is the whole point, and the rule's suggestion, replacing it
// with its constraint, makes both conditionals resolve eagerly and destroys the comparison. Neither
// function type is ever the type of a value, so no cast can hide in it.
//
// The first silent row is the shape the exemption was built on, written fresh: two findings in ESLint
// and in cohere before this, one for each `T`. The second is upstream's own invalid57,
// which typescript-eslint pins as reporting twice; it is the same idiom and moved here from the
// reporting table.
//
// The idiom is silenced by the type-witness principle (isTypeWitnessParameter), not by a recognizer
// of its own, so the five rows after the first four, once controls that reported, are silent for the
// same reason. The one reporting row is what still separates the idiom from a cast: the conditional
// reached through a value parameter rather than the return.
func TestNoUnnecessaryTypeParametersRecognizesTheExactEqualityIdiom(test *testing.T) {
	test.Parallel()

	silent := []struct {
		name   string
		source string
	}{
		{
			name:   "an identical-type alias comparing two deferred conditionals",
			source: "type IsIdenticalType<TExpected, TActual> =\n    (<T>() => T extends TExpected ? 1 : 2) extends <T>() => T extends TActual ? 1 : 2 ? true : false;\n",
		},
		{name: "upstream invalid57, the same idiom", source: `
type Compute<A> = A extends Function ? A : { [K in keyof A]: Compute<A[K]> };
type Equal<X, Y> =
  (<T1>() => T1 extends Compute<X> ? 1 : 2) extends
    (<T2>() => T2 extends Compute<Y> ? 1 : 2)
  ? true
  : false;
      `},
		{
			name:   "parenthesized check type inside the witness",
			source: "type Same<L, R> = (<T>() => (T) extends L ? 1 : 2) extends (<T>() => T extends R ? 1 : 2) ? true : false;\n",
		},
		{
			name:   "the constructor-type spelling of the idiom",
			source: "type Same<L, R> = (new <T>() => T extends L ? 1 : 2) extends (new <T>() => T extends R ? 1 : 2) ? true : false;\n",
		},
		// These five reported while the idiom had its own recognizer, as controls for how narrowly it
		// matched the comparison. Each has no value parameter and uses `T` only in its return, so the
		// witness principle that replaced the recognizer is silent on all five.
		{name: "the witness shape outside a comparison", source: "type Witness = <T>() => T extends string ? 1 : 2;\n"},
		{
			name:   "an operand whose return is not a conditional",
			source: "type Same<L, R> = (<T>() => T) extends (<T>() => T) ? true : false;\n",
		},
		{
			name:   "an operand whose conditional checks another type",
			source: "type Same<L, R> = (<T>() => L extends T ? 1 : 2) extends (<T>() => R extends T ? 1 : 2) ? true : false;\n",
		},
		{
			name:   "a declaration returning the conditional",
			source: "declare function witness<T>(): T extends string ? 1 : 2;\n",
		},
	}
	for _, testCase := range silent {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(
				test,
				NoUnnecessaryTypeParameters,
				noUnnecessaryTypeParametersFile,
				testCase.source,
			)
			rule_testing.ExpectClean(test, result)
		})
	}

	reporting := []struct {
		name   string
		source string
		ids    []string
	}{
		{
			name:   "the conditional in a parameter of an operand",
			source: "type Same<L> = (<T>(input: T extends L ? 1 : 2) => void) extends (() => void) ? true : false;\n",
			ids:    []string{"sole"},
		},
		// A method signature has a receiver to cast from, so the witness principle no longer silences it
		// (#gtgw3av), and it reports as it did when the idiom had its own recognizer and as upstream does.
		{
			name:   "a method signature inside a compared type literal",
			source: "type Same<L> = { m<T>(): T extends L ? 1 : 2 } extends {} ? true : false;\n",
			ids:    []string{"sole"},
		},
	}
	for _, testCase := range reporting {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(
				test,
				NoUnnecessaryTypeParameters,
				noUnnecessaryTypeParametersFile,
				testCase.source,
			)
			rule_testing.ExpectFindings(test, result, testCase.ids...)
		})
	}
}

// TestNoUnnecessaryTypeParametersTypeWitnesses pins the type-witness principle (isTypeWitnessParameter):
// a function with no value parameters whose type parameter appears only in its return type cannot be
// a hidden cast, because there is nothing to cast from. The maintainer's ruling of 2026-10-01.
//
// typescript-eslint reports every silent row. The first is the shape the ruling was made on, a
// parameterless witness that returns null; the rest are upstream's invalid cases of exactly this
// shape, moved here unchanged from the invalid table (fourteen of its 66),
// so the corpus still holds them and closing the divergence makes this test fail rather than
// silently changing a count. `declare function get<T>(): T` (invalid24) is upstream's canonical
// return-only generic, and it is silent here by the same principle as `shapeOf`: syntax cannot tell
// the two apart, which is why the ruling is a principle rather than a name.
func TestNoUnnecessaryTypeParametersTypeWitnesses(test *testing.T) {
	test.Parallel()

	silent := []noUnnecessaryTypeParametersCase{
		{
			name:   "shapeOf, a parameterless witness returning null",
			source: "export function shapeOf<Shape>(): Shape {\n    return null as unknown as Shape;\n}\n",
		},
		{name: "invalid3", source: `const f1 = <T,>(): T => {};`},
		{name: "invalid10", source: `
declare class C {
  prop: <P>() => P;
}
      `},
		// A witness body hands back nothing, however it spells it (the maintainer's ruling of 2026-10-02).
		{
			name:   "shapeOf returning undefined",
			source: "export function shapeOf<Shape>(): Shape {\n    return undefined as unknown as Shape;\n}\n",
		},
		{
			name:   "shapeOf returning void 0 through a non-null assertion",
			source: "export function shapeOf<Shape>(): Shape {\n    return (void 0)!;\n}\n",
		},
		{
			name:   "an arrow whose expression body is null",
			source: "export const shapeOf = <Shape,>(): Shape => null as unknown as Shape;\n",
		},
		{
			name:   "a body that only throws",
			source: "export function unreachable<Shape>(): Shape {\n    throw new Error('never called');\n}\n",
		},
		{
			name:   "a nested function's value return is not the witness's",
			source: "export function shapeOf<Shape>(): Shape {\n    const unused = () => 1;\n    unused();\n    return null as unknown as Shape;\n}\n",
		},
		{name: "invalid24", source: `declare function get<T>(): T;`},
		{name: "invalid25", source: `declare function get<T extends object>(): T;`},
		{name: "invalid36", source: `declare function makeReadonlyArray<T>(): readonly T[];`},
		{name: "invalid37", source: `declare function makeReadonlyTuple<T>(): readonly [T];`},
		{name: "invalid38", source: `declare function makeReadonlyTupleNullish<T>(): readonly [T | null];`},
		{name: "invalid44", source: `type Fn = <T>() => T;`},
		{name: "invalid49", source: `type Ctr = new <T>() => T;`},
		{name: "invalid50", source: `type Fn = <T>() => { [K in keyof T]: K };`},
		{name: "invalid51", source: `type Fn = <T>() => { [K in 'a']: T };`},
		{name: "invalid53", source: "type Fn = <T extends string>() => `a${T}b`;"},
		{name: "invalid65", source: `
type A = string;
type B = string;
type C = string;
declare function f<T extends A | B>(): T & C;
      `},
		{name: "invalid66", source: `
type A = string;
type B = string;
type C = string;
type D = string;
declare function f<T extends (A extends B ? C : D)>(): T | null;
      `},
	}
	for _, testCase := range silent {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(
				test,
				NoUnnecessaryTypeParameters,
				noUnnecessaryTypeParametersFile,
				testCase.source,
			)
			rule_testing.ExpectClean(test, result)
		})
	}

	// Each control differs from a witness in one property the principle reads, and reports.
	reporting := []noUnnecessaryTypeParametersCase{
		{
			name:   "a value parameter is something to cast from",
			source: "declare function parse<T>(input: string): T;\n",
			ids:    []string{"sole"},
		},
		{
			name:   "shapeOf with a parameter",
			source: "export function shapeOf<Shape>(seed: unknown): Shape {\n    return seed as Shape;\n}\n",
			ids:    []string{"sole"},
		},
		{
			name:   "a this parameter is a receiver to cast from",
			source: "declare function fromThis<T>(this: Window): T;\n",
			ids:    []string{"sole"},
		},
		{
			name:   "a parameter with a default is still a parameter",
			source: "declare function make<T>(seed?: number): T;\n",
			ids:    []string{"sole"},
		},
		{name: "never used is not a witness", source: "declare function nothing<T>(): void;\n", ids: []string{"sole"}},
		{
			name:   "used in another parameter's constraint, outside the return",
			source: "declare function pair<T, U extends T>(): U;\n",
			ids:    []string{"sole"},
		},
		{
			name:   "a method with a parameter",
			source: "interface Store { read<T>(key: string): T }\n",
			ids:    []string{"sole"},
		},
		// A method's receiver is something to cast from, as a this parameter is (#gtgw3av). The three are
		// the shapes a parity sweep found: a field handed back as the type parameter, the receiver cloned
		// as it, and a field widened by it.
		{
			name:   "a method returning a field as its type parameter",
			source: "export class Courier {\n    private parcel: unknown;\n    nextParcel<ParcelType = unknown>(): ParcelType {\n        return this.parcel as ParcelType;\n    }\n}\n",
			ids:    []string{"sole"},
		},
		{
			name:   "a method cloning its receiver as its type parameter",
			source: "export class Shelf {\n    duplicate<T extends this>(): T {\n        return Object.create(this) as T;\n    }\n}\n",
			ids:    []string{"sole"},
		},
		{
			name:   "a method widening a field with its type parameter",
			source: "interface StationDefaults { unit: string }\nexport class WeatherStation {\n    private settings: StationDefaults = { unit: '' };\n    readSettings<T>(): StationDefaults & T {\n        return this.settings as StationDefaults & T;\n    }\n}\n",
			ids:    []string{"sole"},
		},
		{
			name:   "a parameterless method signature",
			source: "interface Store { current<T>(): T }\n",
			ids:    []string{"sole"},
		},
		// The default spelling of the row above. A use inside a parameter's own constraint has no control:
		// the type walk counts every self-constrained shape (`<T extends Array<T>>(): T`) three times,
		// past the threshold, so it is silent before the witness test is ever asked.
		{
			name:   "used in another parameter's default, outside the return",
			source: "declare function pick<T, U = T>(): U;\n",
			ids:    []string{"sole"},
		},
		{
			name:   "no return annotation to witness through",
			source: "export function inferred<T>() { return null as unknown as T; }\n",
			ids:    []string{"sole"},
		},
		// A body that returns a real value cast to the caller's type is a cast from the world, not a
		// witness (the maintainer's ruling of 2026-10-02). The first row is the shape that ruling was
		// made on, a parameterless reader that parses an environment variable, which ESLint reports.
		{
			name:   "a free function returning what it reads from the environment",
			source: "declare const process: { env: Record<string, string | undefined> };\nexport function forecastFromEnvironment<ForecastType>(): ForecastType {\n    return JSON.parse(process.env.FORECAST ?? '{}') as ForecastType;\n}\n",
			ids:    []string{"sole"},
		},
		{
			name:   "an arrow whose expression body is a real value",
			source: "export const fromStorage = <Shape,>(): Shape => JSON.parse('{}') as Shape;\n",
			ids:    []string{"sole"},
		},
		{
			name:   "one null return beside one real return",
			source: "export function maybe<Shape>(): Shape {\n    if(Math.random() > 0.5) {\n        return null as unknown as Shape;\n    }\n    return {} as Shape;\n}\n",
			ids:    []string{"sole"},
		},
	}
	for _, testCase := range reporting {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(
				test,
				NoUnnecessaryTypeParameters,
				noUnnecessaryTypeParametersFile,
				testCase.source,
			)
			rule_testing.ExpectFindings(test, result, testCase.ids...)
		})
	}
}

// TestNoUnnecessaryTypeParametersPhantomBrands pins the phantom-brand exemption
// (isPhantomBrandParameter): a class type parameter whose use is the type of a `declare` property is a
// brand, since the property emits nothing. @system_cohere's ruling of 2026-10-02 (#ye9s2jx).
//
// typescript-eslint reports every row, silent and reporting alike (measured on the installed 8.67.0
// build), so the silent rows are the divergence. The first two are the shape the ruling was made on,
// written fresh: a private brand with a defaulted parameter, and one with a constrained one. The reporting
// rows are what keep the exemption from being "any class": an ordinary property is a real slot, an
// ambient class's members carry no `declare` modifier of their own, and a brand that names something
// else does not cover a parameter used once in a method.
func TestNoUnnecessaryTypeParametersPhantomBrands(test *testing.T) {
	test.Parallel()

	const warehouseChannel = "abstract class WarehouseChannel {\n  constructor(public readonly name: string) {}\n}\n"
	silent := []noUnnecessaryTypeParametersCase{
		{name: "a private brand with a defaulted parameter", source: warehouseChannel +
			"export class ShipmentChannel<ParcelType = unknown> extends WarehouseChannel {\n  declare private readonly __shipment: ParcelType;\n}\n"},
		{name: "a private brand with a constrained parameter", source: warehouseChannel +
			"export class StockQueryChannel<QueryInterface extends object = object> extends WarehouseChannel {\n  declare private readonly __stockQuery: QueryInterface;\n}\n"},
		{name: "a public brand", source: "export class PublicBrand<M> {\n  declare readonly brand: M;\n}\n"},
		{
			name:   "a brand under a union",
			source: "export class UnionBrand<M> {\n  declare readonly brand: M | undefined;\n}\n",
		},
	}
	for _, testCase := range silent {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(
				test,
				NoUnnecessaryTypeParameters,
				noUnnecessaryTypeParametersFile,
				testCase.source,
			)
			rule_testing.ExpectClean(test, result)
		})
	}

	reporting := []noUnnecessaryTypeParametersCase{
		{
			name:   "an ordinary property",
			source: "export class Holder<M> {\n  readonly value: M | undefined = undefined;\n}\n",
			ids:    []string{"sole"},
		},
		{
			name:   "a member of an ambient class",
			source: "export declare class Ambient<M> {\n  brand: M;\n}\n",
			ids:    []string{"sole"},
		},
		{
			name:   "a brand naming something else",
			source: "export class BrandElsewhere<M> {\n  declare readonly brand: string;\n  take(message: M): void {\n    void message;\n  }\n}\n",
			ids:    []string{"sole"},
		},
		// The brand names a type this time, so only resolving the identifier, not spotting one, tells it
		// apart from a brand carrying M.
		{
			name:   "a brand naming another type",
			source: "export class BrandOther<M> {\n  declare readonly brand: Date;\n  take(message: M): void {\n    void message;\n  }\n}\n",
			ids:    []string{"sole"},
		},
	}
	for _, testCase := range reporting {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(
				test,
				NoUnnecessaryTypeParameters,
				noUnnecessaryTypeParametersFile,
				testCase.source,
			)
			rule_testing.ExpectFindings(test, result, testCase.ids...)
		})
	}
}

// TestNoUnnecessaryTypeParametersCountsAnObjectTypesPropertiesOnce is upstream's list guard (#vn5vpfs).
//
// `Extract<ComponentType, { type: Kind }>` distributes over the union, and each constituent's
// conditional carries the same `{ type: Kind }` object. Upstream walks that object's properties once,
// so `Kind` counts once and the function reports. The shape here is a weather station's display
// lookup, which ESLint reported and cohere did not before this. Narrowing the map to
// `Pick<DisplaysType, Kind>` uses `Kind` a second time, which is the silent half. The shape was
// replayed through the installed typescript-eslint 8.67.0: the first reports `sole` on the type
// parameter `Kind` (7:28 in this text), the second is silent.
func TestNoUnnecessaryTypeParametersCountsAnObjectTypesPropertiesOnce(test *testing.T) {
	test.Parallel()

	fires := rule_testing.RunTyped(
		test,
		NoUnnecessaryTypeParameters,
		noUnnecessaryTypeParametersFile,
		`interface ThermometerInterface { type: 'Thermometer'; unit: string }
interface BarometerInterface { type: 'Barometer'; maximum: number }
type SensorType = ThermometerInterface | BarometerInterface;
type DisplayType<Kind extends SensorType['type']> = (sensor: Extract<SensorType, { type: Kind }>) => string;
type DisplaysType = { [Kind in SensorType['type']]?: DisplayType<Kind> };

export function displayFor<Kind extends SensorType['type']>(
    displays: DisplaysType,
    sensor: Extract<SensorType, { type: Kind }>,
): (() => string) | undefined {
    const display = displays[sensor.type];
    if(!display) {
        return undefined;
    }
    return function() {
        return display(sensor);
    };
}
`,
	)
	rule_testing.ExpectFindings(test, fires, "sole")
	if !strings.HasPrefix(
		fires.Diagnostics[0].Message.Description,
		"Type parameter Kind is used only once in the function signature.",
	) {
		test.Errorf("expected upstream's sentence first, got %q", fires.Diagnostics[0].Message.Description)
	}

	silent := rule_testing.RunTyped(
		test,
		NoUnnecessaryTypeParameters,
		noUnnecessaryTypeParametersFile,
		`interface ThermometerInterface { type: 'Thermometer'; unit: string }
interface BarometerInterface { type: 'Barometer'; maximum: number }
type SensorType = ThermometerInterface | BarometerInterface;
type DisplayType<Kind extends SensorType['type']> = (sensor: Extract<SensorType, { type: Kind }>) => string;
type DisplaysType = { [Kind in SensorType['type']]?: DisplayType<Kind> };

export function displayFor<Kind extends SensorType['type']>(
    displays: Pick<DisplaysType, Kind>,
    sensor: Extract<SensorType, { type: Kind }>,
): (() => string) | undefined {
    const display = displays[sensor.type];
    if(!display) {
        return undefined;
    }
    return function() {
        return display(sensor);
    };
}
`,
	)
	rule_testing.ExpectClean(test, silent)
}
