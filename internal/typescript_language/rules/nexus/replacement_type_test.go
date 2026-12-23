package nexus

import (
	"maps"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// instantTestSubject is a test file of the product, judged as instantSubject is.
const instantTestSubject = "source/orders/Orders.Test.ts"

// instantFunctionsReturning is nexus's Instant as a module of functions: an object whose two makers return made and
// whose toMillisecondsSinceUnixEpoch returns milliseconds, each a type written out.
func instantFunctionsReturning(made string, milliseconds string) string {
	return "export type InstantType = bigint & { readonly Instant: undefined };\n" +
		"export declare const Instant: {\n" +
		"    fromRfc3339DateTime(text: string): " + made + ";\n" +
		"    fromMillisecondsSinceUnixEpoch(milliseconds: number): " + made + ";\n" +
		"    toMillisecondsSinceUnixEpoch(instant: " + made + "): " + milliseconds + ";\n" +
		"};\n"
}

// instantStaticMakersFixture is nexus's Instant as a class with static makers, whose milliseconds are read off the
// instant itself.
const instantStaticMakersFixture = `
export declare class Instant {
    private readonly nanosecondsSinceUnixEpoch: bigint;
    private constructor(nanosecondsSinceUnixEpoch: bigint);
    static fromRfc3339DateTime(text: string): Instant;
    static fromMillisecondsSinceUnixEpoch(milliseconds: number): Instant;
    toMillisecondsSinceUnixEpoch(): number;
}
`

// instantProgram is a program whose Instant module is instant, with source as the subject at subject.
func instantProgram(instant string, subject string, source string) map[string]string {
	return instantFiles(subject, source, map[string]string{instantCapabilityFile: instant})
}

// expectNoRewrite holds findings to offering no rewrite at all, neither a fix nor a suggestion. A rewrite that changes
// a value's type is a suggestion (reportReplacement), so a finding with no fix may still write what a test says it
// must not.
func expectNoRewrite(test *testing.T, findings []rule.Diagnostic) {
	test.Helper()
	for index, finding := range findings {
		if len(finding.Fixes) != 0 || len(finding.Suggestions) != 0 {
			test.Errorf("finding %d, %s, offers a rewrite: fixes %+v, suggestions %+v", index, finding.Message.Id,
				finding.Fixes, finding.Suggestions)
		}
	}
}

// expectSuggestedAlone runs the rule over files and holds its one finding, `instant`, to no fix and one suggestion,
// which is returned with the source it writes. The fix pass, driven as a run with fixes on drives it, must leave the
// subject as it was.
func expectSuggestedAlone(test *testing.T, files map[string]string, subject string) (rule.Suggestion, string) {
	test.Helper()
	result := rule_testing.RunTypedFiles(test, CorrectnessRequireInstant, files, subject)
	rule_testing.ExpectFindings(test, result, "instant")
	found := result.Diagnostics[0]
	if len(found.Fixes) != 0 || len(found.Suggestions) != 1 {
		test.Fatalf("want no fix and one suggestion, got %d and %d", len(found.Fixes), len(found.Suggestions))
	}
	source := result.SourceFile.Text()
	if fixed := fixedThroughTheFixPass(test, CorrectnessRequireInstant, files, subject); fixed != source {
		test.Fatalf("the fix pass changed the file to:\n%s", fixed)
	}
	suggestion := found.Suggestions[0]
	chosen := found
	chosen.Fixes = suggestion.Fixes
	written, plan := edit.Apply(source, edit.ProposalsFrom([]rule.Diagnostic{chosen}))
	if len(plan.Rejected) != 0 {
		test.Fatalf("the suggestion's edit doesn't apply: %+v", plan.Rejected)
	}
	return suggestion, written
}

// TestCorrectnessRequireInstantSuggestsWhatChangesTheType: where Instant's makers return an instant, on both shapes of
// nexus and in a test as in source, every `new Date` the rule rewrites is reported with the rewrite as a suggestion
// whose message names the type the value had and the one it takes, and the fix pass leaves the file alone.
func TestCorrectnessRequireInstantSuggestsWhatChangesTheType(test *testing.T) {
	test.Parallel()
	shapes := []struct {
		name    string
		instant string
		after   string
	}{
		{"a module of functions", instantFunctionsReturning("InstantType", "number"), "InstantType"},
		{"a class with static makers", instantStaticMakersFixture, "Instant"},
	}
	cases := []instantFixedCase{
		{"text in a test", instantTestSubject, "new Date('2026-01-16T09:00:00Z')",
			"Instant.fromRfc3339DateTime('2026-01-16T09:00:00Z')"},
		{"milliseconds in a test", instantTestSubject, "new Date(1736985600000)",
			"Instant.fromMillisecondsSinceUnixEpoch(1736985600000)"},
		{"Date.UTC in a test", instantTestSubject, "new Date(Date.UTC(2026, 0, 16, 9))",
			"Instant.fromRfc3339DateTime('2026-01-16T09:00:00.000Z')"},
	}
	for _, fixedCase := range instantFixedCases() {
		if !strings.Contains(fixedCase.made, "Date.parse") {
			cases = append(cases, fixedCase)
		}
	}
	for _, shape := range shapes {
		for _, suggestedCase := range cases {
			test.Run(shape.name+"/"+suggestedCase.name, func(test *testing.T) {
				test.Parallel()
				files := instantProgram(shape.instant, suggestedCase.subject,
					"export const suggestedAt = "+suggestedCase.made+";\n")
				suggestion, written := expectSuggestedAlone(test, files, suggestedCase.subject)
				want := instantImport + "export const suggestedAt = " + suggestedCase.fixed + ";\n"
				if written != want {
					test.Fatalf("the suggestion writes:\n%s\nwant:\n%s", written, want)
				}
				expectFixedProgramTypeChecks(test, files, suggestedCase.subject, want)
				call, _, _ := strings.Cut(suggestedCase.fixed, "(")
				wantMessage := "Write `" + call + "` here. The value becomes `" + shape.after +
					"` where it was `Date`, so what reads it must change too."
				if suggestion.Message.Id != "typeChange" || suggestion.Message.Description != wantMessage {
					test.Fatalf("the suggestion reads %+v, want %q", suggestion.Message, wantMessage)
				}
			})
		}
	}
}

// TestCorrectnessRequireInstantFixesANumberForANumber: `Date.parse` returns a number, and so does the member its
// rewrite calls, on Instant where it is an object of functions and on the instant itself where it is a class, so the
// rewrite is a fix in a test as in source, though the makers beside it return an instant.
func TestCorrectnessRequireInstantFixesANumberForANumber(test *testing.T) {
	test.Parallel()
	source := "export const madeAt = Date.parse('2026-01-16T09:00:00Z');\n"
	for _, shape := range []struct {
		instant string
		call    string
	}{
		{instantFunctionsReturning("InstantType", "number"),
			"Instant.toMillisecondsSinceUnixEpoch(Instant.fromRfc3339DateTime('2026-01-16T09:00:00Z'))"},
		{instantStaticMakersFixture,
			"Instant.fromRfc3339DateTime('2026-01-16T09:00:00Z').toMillisecondsSinceUnixEpoch()"},
	} {
		want := instantImport + "export const madeAt = " + shape.call + ";\n"
		for _, subject := range []string{instantSubject, instantTestSubject} {
			files := instantProgram(shape.instant, subject, source)
			result := rule_testing.RunTypedFiles(test, CorrectnessRequireInstant, files, subject)
			rule_testing.ExpectFindings(test, result, "instant")
			rule_testing.ExpectFixedSource(test, result, want)
			if len(result.Diagnostics[0].Suggestions) != 0 {
				test.Fatalf("a fix is suggested too: %+v", result.Diagnostics[0].Suggestions)
			}
			if fixed := fixedThroughTheFixPass(test, CorrectnessRequireInstant, files, subject); fixed != want {
				test.Fatalf("the fix pass produced:\n%s\nwant:\n%s", fixed, want)
			}
			expectFixedProgramTypeChecks(test, files, subject, want)
		}
	}
}

// TestCorrectnessRequireInstantSuggestsAChainOfAnotherType: a `Date.parse` rewritten through the class is judged by
// what the whole chain returns, never by the maker's own type, so an instant whose milliseconds aren't a plain number
// has a suggestion that names the chain and both types.
func TestCorrectnessRequireInstantSuggestsAChainOfAnotherType(test *testing.T) {
	test.Parallel()
	for _, milliseconds := range []string{"bigint", "any", "number | undefined"} {
		instant := strings.Replace(instantStaticMakersFixture, "toMillisecondsSinceUnixEpoch(): number",
			"toMillisecondsSinceUnixEpoch(): "+milliseconds, 1)
		suggestion, _ := expectSuggestedAlone(test, instantProgram(instant, instantSubject,
			"export const madeAt = Date.parse('2026-01-16T09:00:00Z');\n"), instantSubject)
		expectMessage(test, suggestion.Message.Description, []string{
			"Write `Instant.fromRfc3339DateTime(...).toMillisecondsSinceUnixEpoch` here.",
			"The value becomes `" + milliseconds + "` where it was `number`",
		}, nil)
	}
}

// TestCorrectnessRequireInstantFixesOnlyWhereTheCheckerProvesTheType: a rewrite whose type the checker doesn't prove
// the same both ways is a suggestion, never a fix: a type assignable one way alone, in either direction, `any`,
// `unknown` or an unresolved type on either side, one signature of several, and a member that can't be called.
func TestCorrectnessRequireInstantFixesOnlyWhereTheCheckerProvesTheType(test *testing.T) {
	test.Parallel()
	milliseconds := "new Date(0)"
	parsed := "Date.parse('2026-01-16T09:00:00Z')"
	// The globals of a program that declares its own, whose `new Date` makes a value of type made.
	globalsMaking := func(made string) map[string]string {
		files := maps.Clone(instantOwnGlobalsFiles)
		files["source/globals.d.ts"] = strings.Replace(instantOwnGlobals,
			"new (value: number): Date;", "new (value: number): "+made+";", 1)
		return files
	}
	rows := []struct {
		name    string
		made    string
		instant string
		globals map[string]string
		says    string
	}{
		{name: "a number becoming any", made: parsed, instant: instantFunctionsReturning("InstantType", "any"),
			says: "The value becomes `any` where it was `number`"},
		{name: "a Date becoming any", made: milliseconds, instant: instantFunctionsReturning("any", "number"),
			says: "The value becomes `any` where it was `Date`"},
		{name: "a Date becoming unknown", made: milliseconds, instant: instantFunctionsReturning("unknown", "number"),
			says: "The value becomes `unknown` where it was `Date`"},
		{name: "a Date becoming a type that doesn't resolve", made: milliseconds,
			instant: instantFunctionsReturning("MissingType", "number"), says: "where it was `Date`"},
		{name: "any held inside the type", made: milliseconds,
			instant: instantFunctionsReturning("{ readonly at: any }", "number"),
			globals: globalsMaking("{ readonly at: number }"),
			says:    "The value becomes `{ readonly at: any; }` where it was `{ readonly at: number; }`"},
		{name: "any becoming a Date", made: milliseconds, instant: instantFunctionsReturning("Date", "number"),
			globals: globalsMaking("any"), says: "The value becomes `Date` where it was `any`"},
		{name: "unknown staying unknown", made: milliseconds,
			instant: instantFunctionsReturning("unknown", "number"), globals: globalsMaking("unknown"),
			says: "The value becomes `unknown` where it was `unknown`"},
		{name: "a type a Date is assignable to, and not the reverse", made: milliseconds,
			instant: instantFunctionsReturning("Date | null", "number"),
			says:    "The value becomes `Date | null` where it was `Date`"},
		{name: "a type assignable to a Date, and not the reverse", made: milliseconds,
			instant: "export declare class Instant extends Date {\n    readonly nanoseconds: bigint;\n" +
				"    static fromMillisecondsSinceUnixEpoch(milliseconds: number): Instant;\n}\n",
			says: "The value becomes `Instant` where it was `Date`"},
		{name: "one signature of two that returns no Date", made: milliseconds,
			instant: "export declare const Instant: {\n" +
				"    fromMillisecondsSinceUnixEpoch(milliseconds: number): Date;\n" +
				"    fromMillisecondsSinceUnixEpoch(milliseconds: string): string;\n};\n",
			says: "The value becomes `string` where it was `Date`"},
		{name: "a member that can't be called", made: milliseconds,
			instant: "export declare const Instant: { readonly fromMillisecondsSinceUnixEpoch: Date };\n",
			says:    "What type it returns can't be read, so check that what reads this value, a `Date` until now,"},
	}
	for _, row := range rows {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			files := instantProgram(row.instant, instantSubject, "export const unprovenAt = "+row.made+";\n")
			maps.Copy(files, row.globals)
			suggestion, _ := expectSuggestedAlone(test, files, instantSubject)
			if !strings.Contains(suggestion.Message.Description, row.says) {
				test.Fatalf("the suggestion reads %q, want it to say %q", suggestion.Message.Description, row.says)
			}
		})
	}
}
