package typescript

import (
	"sort"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

const nonNullAssertionFile = "/repository/source/Thing.ts"

func TestNoNonNullAssertionFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		count      int
	}{
		{"a bare assertion", "declare const foo: any;\nexport const r = foo!;\n", 1},
		{"an assertion before a member", "declare const foo: any;\nexport const r = foo!.bar;\n", 1},
		{
			"an assertion before a computed member",
			"declare const foo: any;\ndeclare const k: any;\nexport const r = foo![k];\n",
			1,
		},
		{"an assertion before a call", "declare const foo: any;\nexport const r = foo!();\n", 1},
		{"an assertion before an optional member", "declare const foo: any;\nexport const r = foo!?.bar;\n", 1},
		{"an assertion before an optional call", "declare const foo: any;\nexport const r = foo!?.();\n", 1},
		{
			"an assertion in an argument",
			"declare const foo: any;\ndeclare const x: any;\nexport const r = foo(x!);\n",
			1,
		},
		{
			"an assertion in a computed index",
			"declare const foo: any;\ndeclare const k: any;\nexport const r = foo[k!];\n",
			1,
		},
		// Every assertion is its own finding, including redundant ones. This rule reports the
		// construct; whether one duplicates another is a different rule's judgment.
		{"two assertions", "declare const foo: any;\nexport const r = foo!!;\n", 2},
		{"three assertions", "declare const foo: any;\nexport const r = foo!!!;\n", 3},
		// The assignment shapes still report. Only the suggestion is withheld, which the suggestion
		// test below pins separately, so a rule that suppressed the finding rather than the repair
		// fails here.
		{"an assertion on an assignment target", "declare const foo: any;\nfoo!.bar = 1;\nexport const r = foo;\n", 1},
		{"an assertion under delete", "declare const foo: any;\ndelete foo!.bar;\nexport const r = foo;\n", 1},
		{"an assertion under increment", "declare const foo: any;\nfoo!.bar++;\nexport const r = foo;\n", 1},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, NoNonNullAssertion, nonNullAssertionFile, testCase.sourceText)
			expected := make([]string, testCase.count)
			for index := range expected {
				expected[index] = "noNonNull"
			}
			rule_testing.ExpectFindings(test, result, expected...)
		})
	}
}

func TestNoNonNullAssertionStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
	}{
		// Definite assignment. The same character, a different construct, and the one shape most
		// likely to be caught by a rule that reached for the token rather than the node.
		{"a definite assignment on a variable", "export let value!: number;\n"},
		{"a definite assignment on a property", "export class Thing {\n    value!: number;\n}\n"},
		// Type positions. `NonNullable<T>` is the type-level spelling of the same intent and is not
		// this rule's business.
		{
			"a NonNullable type",
			"declare const thing: string | null;\nexport const r: NonNullable<typeof thing> = 'x';\n",
		},
		{"a non-null type operator in a generic", "export type Thing<T> = NonNullable<T>;\n"},
		// An optional chain is the repair this rule suggests, so it must not itself report.
		{"an optional chain", "declare const foo: any;\nexport const r = foo?.bar;\n"},
		{"an optional call", "declare const foo: any;\nexport const r = foo?.();\n"},
		// Negation and inequality also spell the character, in quantity, and are the noise a
		// text-based detector drowns in. A count over this tree once returned 376 from a regex and
		// zero from a parser.
		{"a logical negation", "declare const foo: boolean;\nexport const r = !foo;\n"},
		{"a double negation", "declare const foo: any;\nexport const r = !!foo;\n"},
		{"an inequality", "declare const a: number;\ndeclare const b: number;\nexport const r = a !== b;\n"},
		{"an exclamation in a string", "export const r = 'hello!';\n"},
		{"an exclamation in a template", "export const r = `hello!${1}`;\n"},
		// A GraphQL non-null marker inside a string literal, which is what the tree this gates is
		// actually full of.
		{
			"a graphql non-null marker",
			"export const query = 'mutation M($input: Thing!) { m(input: $input) { id } }';\n",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(
				test,
				rule_testing.Run(test, NoNonNullAssertion, nonNullAssertionFile, testCase.sourceText),
			)
		})
	}
}

// TestNoNonNullAssertionSuggestions pins which positions get a repair and what it rewrites to.
//
// The finding is unconditional, so a defect in the suggestion logic is invisible to the fixture pair
// above: every case there passes whether or not a suggestion is attached, and whether or not the
// suggestion would parse. This is the guard for the half that ships silently.
func TestNoNonNullAssertionSuggestions(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		want       string
	}{
		{"a dot access", "declare const foo: any;\nexport const r = foo!.bar;\n", "foo?.bar"},
		{
			"a computed access",
			"declare const foo: any;\ndeclare const k: any;\nexport const r = foo![k];\n",
			"foo?.[k]",
		},
		{"a call", "declare const foo: any;\nexport const r = foo!();\n", "foo?.()"},
		{"an already-optional access", "declare const foo: any;\nexport const r = foo!?.bar;\n", "foo?.bar"},
		{"an already-optional call", "declare const foo: any;\nexport const r = foo!?.();\n", "foo?.()"},
		// A comment between the assertion and the dot. The repair edits the two tokens separately,
		// so whatever sits between them survives. Rewriting the span would eat the comment.
		{
			"a comment between the tokens",
			"declare const foo: any;\nexport const r = foo!\n    // why\n    .bar;\n",
			"foo\n    // why\n    ?.bar",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, NoNonNullAssertion, nonNullAssertionFile, testCase.sourceText)
			if len(result.Diagnostics) != 1 {
				test.Fatalf("want 1 finding, got %d", len(result.Diagnostics))
			}
			suggestions := result.Diagnostics[0].Suggestions
			if len(suggestions) != 1 {
				test.Fatalf("want 1 suggestion, got %d", len(suggestions))
			}
			got := applyFixes(testCase.sourceText, suggestions[0].Fixes)
			if !containsLine(got, testCase.want) {
				test.Fatalf("want repaired source to contain %q, got:\n%s", testCase.want, got)
			}
		})
	}
}

// TestNoNonNullAssertionWithholdsSuggestionsThatWouldNotParse is the reason isAssignee was ported
// whole rather than by its common case.
//
// Each of these is a position where `?.` is a syntax error: an optional chain may not be assigned
// to, deleted, or incremented. A rule that offered a repair here would produce source that does not
// parse, which is worse than offering nothing because the suggestion reads as checked.
//
// The reference implementation consulted for this port recognizes only the first of these.
func TestNoNonNullAssertionWithholdsSuggestionsThatWouldNotParse(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
	}{
		{"an assignment target", "declare const foo: any;\nfoo!.bar = 1;\nexport const r = foo;\n"},
		{"a compound assignment target", "declare const foo: any;\nfoo!.bar += 1;\nexport const r = foo;\n"},
		{"a delete argument", "declare const foo: any;\ndelete foo!.bar;\nexport const r = foo;\n"},
		{"a postfix increment", "declare const foo: any;\nfoo!.bar++;\nexport const r = foo;\n"},
		{"a prefix decrement", "declare const foo: any;\n--foo!.bar;\nexport const r = foo;\n"},
		{"an array destructuring target", "declare const foo: any;\n[foo!.bar] = [0];\nexport const r = foo;\n"},
		{"a rest destructuring target", "declare const foo: any;\n[...foo!.bar] = [0];\nexport const r = foo;\n"},
		{
			"an object destructuring target",
			"declare const foo: any;\n({ k: foo!.bar } = { k: 0 });\nexport const r = foo;\n",
		},
		{
			"a target behind a type assertion",
			"declare const foo: any;\n(foo!.bar as number)++;\nexport const r = foo;\n",
		},
		{
			"a target behind a further assertion",
			"declare const foo: any;\n[...foo!.bar!] = [0];\nexport const r = foo;\n",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, NoNonNullAssertion, nonNullAssertionFile, testCase.sourceText)
			if len(result.Diagnostics) == 0 {
				test.Fatalf("want a finding, got none")
			}
			// The assertion nearest the target is the one whose suggestion would not parse. Later
			// assertions in the same statement are a different position and may carry one.
			if suggestions := result.Diagnostics[0].Suggestions; len(suggestions) != 0 {
				test.Fatalf("want no suggestion on an assignment target, got %d", len(suggestions))
			}
		})
	}
}

// TestNoNonNullAssertionWithholdsSuggestionsOutsideTheObjectPosition pins the check that an
// assertion must occupy the position the access reaches *through* before a repair is offered.
//
// An assertion inside a computed index or an argument sits under a member access or a call, so a
// guard that looked only at the parent's kind would offer to rewrite it. The rewrite is nonsense:
// `foo[k!]` does not become `foo?.[k]`, it becomes a different expression that indexes something
// else. Mutation testing found this check unpinned by every other fixture here, which is why it has
// its own.
func TestNoNonNullAssertionWithholdsSuggestionsOutsideTheObjectPosition(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
	}{
		{
			"an assertion in a computed index",
			"declare const foo: any;\ndeclare const k: any;\nexport const r = foo[k!];\n",
		},
		{
			"an assertion in an optional computed index",
			"declare const foo: any;\ndeclare const k: any;\nexport const r = foo?.[k!];\n",
		},
		{
			"an assertion in a call argument",
			"declare const foo: any;\ndeclare const x: any;\nexport const r = foo(x!);\n",
		},
		{
			"an assertion in an optional call argument",
			"declare const foo: any;\ndeclare const x: any;\nexport const r = foo?.(x!);\n",
		},
		// A bare assertion with nothing after it. There is no `?.` that means the same thing, so
		// the original attaches no suggestion either.
		{"a bare assertion", "declare const foo: any;\nexport const r = foo!;\n"},
		{
			"an assertion in a return position",
			"declare const foo: any;\nexport function get() {\n    return foo!;\n}\n",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, NoNonNullAssertion, nonNullAssertionFile, testCase.sourceText)
			if len(result.Diagnostics) == 0 {
				test.Fatalf("want a finding, got none")
			}
			if suggestions := result.Diagnostics[0].Suggestions; len(suggestions) != 0 {
				test.Fatalf("want no suggestion outside the object position, got %d", len(suggestions))
			}
		})
	}
}

// applyFixes rewrites source with a set of proposed fixes, applying them back to front so that an
// earlier edit does not shift the offsets a later one was computed against.
func applyFixes(sourceText string, fixes []rule.Fix) string {
	ordered := make([]rule.Fix, len(fixes))
	copy(ordered, fixes)
	sort.Slice(ordered, func(left, right int) bool { return ordered[left].Range.Pos() > ordered[right].Range.Pos() })
	edited := sourceText
	for _, fix := range ordered {
		edited = edited[:fix.Range.Pos()] + fix.Text + edited[fix.Range.End():]
	}
	return edited
}

func containsLine(haystack string, needle string) bool {
	return strings.Contains(haystack, needle)
}

// TestNoNonNullAssertionMessageGivesTheRepairsInOrder pins the wording's shape rather than its every
// word: the finding names the four repairs in the order our migration waves ranked them, and
// the suggestion offers `?.` only with its condition attached. Upstream's text recommended `?.` as a
// repair outright, and a reworded message that drifted back to that would pass an id-only test.
func TestNoNonNullAssertionMessageGivesTheRepairsInOrder(test *testing.T) {
	test.Parallel()

	result := rule_testing.Run(
		test,
		NoNonNullAssertion,
		nonNullAssertionFile,
		"declare const foo: any;\nexport const r = foo!.bar;\n",
	)
	if len(result.Diagnostics) != 1 || len(result.Diagnostics[0].Suggestions) != 1 {
		test.Fatalf("want 1 finding with 1 suggestion, got %d findings", len(result.Diagnostics))
	}
	noNonNullAssertionExpectInOrder(
		test,
		result.Diagnostics[0].Message.Description,
		"guard it",
		"fix the type",
		"restructure so the index goes away",
		"`if(value === undefined) { throw new Error('why it holds'); }`",
	)
	noNonNullAssertionExpectInOrder(test, result.Diagnostics[0].Suggestions[0].Message.Description,
		"`?.`", "only where a missing value is really possible")
}

// TestNoNonNullAssertionNamesNexusOnlyWhereItIs: the proof is nexus's `required` in a project that can import it,
// imported yet or not, and names nothing of nexus's in one whose nexus has no Assert or that has no nexus.
func TestNoNonNullAssertionNamesNexusOnlyWhereItIs(test *testing.T) {
	test.Parallel()
	const subject = "source/Case.ts"
	const library = "`required(value, 'why it holds')` from `@nexus/source/errors/Assert`"
	mapped := `{ "compilerOptions": { "strict": true, "target": "ES2022", "lib": ["ES2022"], "types": [], "noEmit": true,
		"paths": { "@nexus/*": ["./libraries/nexus/*"] } }, "include": ["source/**/*.ts"] }`
	source := "declare const foo: string | undefined;\nexport const r = foo!;\n"
	for name, row := range map[string]struct {
		files map[string]string
		named bool
	}{
		"nexus with Assert": {map[string]string{"tsconfig.json": mapped, subject: source,
			"libraries/nexus/source/errors/Assert.ts": "export {};\n"}, true},
		"nexus with no Assert":  {map[string]string{"tsconfig.json": mapped, subject: source}, false},
		"a project of no nexus": {map[string]string{subject: source}, false},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(test, NoNonNullAssertion, row.files, subject)
			rule_testing.ExpectFindings(test, result, "noNonNull")
			said := result.Diagnostics[0].Message.Description
			if strings.Contains(said, library) != row.named || strings.Contains(said, "@nexus") != row.named ||
				strings.Contains(said, "throw new Error") == row.named {
				test.Errorf("nexus is named %t, want %t: %s", !row.named, row.named, said)
			}
		})
	}
}

// TestNoNonNullAssertionPlainProofHoldsToTheLetter: the rule reads no types, so its plain proof spells the check for
// `undefined` and says what to write for `null` and for both. Each, followed to the letter, compiles with the `!` gone.
func TestNoNonNullAssertionPlainProofHoldsToTheLetter(test *testing.T) {
	test.Parallel()
	const subject = "source/Case.ts"
	const spelled = "if(value === undefined) { throw new Error('why it holds'); }"
	const both = "value === undefined || value === null"
	configuration := `{ "compilerOptions": { "strict": true, "target": "ES2022", "lib": ["ES2022"], "types": [],
		"noEmit": true }, "include": ["source/**/*.ts"] }`
	for missing, row := range map[string]struct {
		says  string
		check string
	}{
		"undefined": {"`" + spelled + "`", spelled},
		"null": {"Write `null` in place of `undefined` where the type says `null`",
			strings.Replace(spelled, "undefined", "null", 1)},
		"null | undefined": {"`" + both + "` where it says both",
			strings.Replace(spelled, "value === undefined", both, 1)},
	} {
		test.Run(missing, func(test *testing.T) {
			test.Parallel()
			project := func(lines string) map[string]string {
				return map[string]string{"tsconfig.json": configuration,
					subject: "declare const value: string | " + missing + ";\n" + lines}
			}
			reported := rule_testing.RunTypedFiles(test, NoNonNullAssertion,
				project("export const size = value!.length;\n"), subject)
			rule_testing.ExpectFindings(test, reported, "noNonNull")
			if said := reported.Diagnostics[0].Message.Description; !strings.Contains(said, row.says) {
				test.Fatalf("the message doesn't say %q:\n%s", row.says, said)
			}
			if len(rule_testing.TypeErrors(test, project("export const size = value.length;\n"))) == 0 {
				test.Fatal("the value compiles unchecked, so the check below would prove nothing")
			}
			repaired := project(row.check + "\nexport const size = value.length;\n")
			rule_testing.ExpectClean(test, rule_testing.RunTypedFiles(test, NoNonNullAssertion, repaired, subject))
			if errors := rule_testing.TypeErrors(test, repaired); len(errors) != 0 {
				test.Errorf("the check as the message says to write it leaves %q", errors)
			}
		})
	}
}

// noNonNullAssertionExpectInOrder fails unless each part appears in text after the one before it.
func noNonNullAssertionExpectInOrder(test *testing.T, text string, parts ...string) {
	test.Helper()
	rest := text
	for _, part := range parts {
		index := strings.Index(rest, part)
		if index < 0 {
			test.Fatalf("message lacks %q after the parts before it:\n%s", part, text)
		}
		rest = rest[index+len(part):]
	}
}
