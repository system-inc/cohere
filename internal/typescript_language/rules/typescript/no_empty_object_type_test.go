package typescript

import (
	"strings"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

const emptyObjectFile = "/repository/source/Thing.ts"

// Upstream's own rows, all of them, replay in no_empty_object_type_corpus_test.go, suggestions and the
// shapes a rewrite keeps or drops included. These were the oxc port's vectors, kept for the shapes the
// replay does not write: values that look like `{}` and are not types.

func TestNoEmptyObjectTypeFiresOnInterfaces(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		id         string
	}{
		{"an empty interface", "export interface Base {}\n", "noEmptyInterface"},
		// Extending exactly one name is the supertype under a second name, flagged under the default
		// `allowInterfaces: never` with its own message.
		{
			"extending a single name",
			"interface Base {\n    name: string;\n}\nexport interface Derived extends Base {}\n",
			"noEmptyInterfaceWithSuper",
		},
		{"extending a generic", "export interface Base extends Array<number> {}\n", "noEmptyInterfaceWithSuper"},
		{
			"a generic extending a generic",
			"interface Derived<T> {\n    value: T;\n}\nexport interface Base<T> extends Derived<T> {}\n",
			"noEmptyInterfaceWithSuper",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(
				test,
				rule_testing.Run(test, NoEmptyObjectType, emptyObjectFile, testCase.sourceText),
				testCase.id,
			)
		})
	}
}

func TestNoEmptyObjectTypeFiresOnObjectTypes(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
	}{
		{"a type alias", "export type Base = {};\n"},
		{"an annotation", "export let value: {};\n"},
		{"inside a union", "export type MyUnion<T> = T | {};\n"},
		{"unioned with null", "export type Base = {} | null;\n"},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(
				test,
				rule_testing.Run(test, NoEmptyObjectType, emptyObjectFile, testCase.sourceText),
				"noEmptyObject",
			)
		})
	}
}

// TestNoEmptyObjectTypeOffersTwoSuggestions pins that the repair is a choice rather than a fix.
//
// `object` and `unknown` mean different things and only the author knows which was meant, so a rule
// that applied one unattended would be changing the type rather than repairing a spelling. Asserting
// the count is what keeps a later change from quietly collapsing them into one automatic fix.
func TestNoEmptyObjectTypeOffersTwoSuggestions(test *testing.T) {
	test.Parallel()

	result := rule_testing.Run(test, NoEmptyObjectType, emptyObjectFile, "export let value: {};\n")
	if len(result.Diagnostics) != 1 {
		test.Fatalf("expected one finding, got %d", len(result.Diagnostics))
	}
	if got := len(result.Diagnostics[0].Suggestions); got != 2 {
		test.Fatalf("expected two suggestions, got %d", got)
	}
	if got := len(result.Diagnostics[0].Fixes); got != 0 {
		test.Fatalf("expected no automatic fix, got %d", got)
	}

	// What each suggestion would write, which counting them cannot see.
	//
	// A mutation making both suggestions produce `unknown` compiled and changed nothing here, because
	// this test asserted how many were offered and never what they said. The two are not
	// interchangeable: `object` means any non-primitive and `unknown` means any value at all, so a
	// reader choosing between them is choosing between different types, and a suggestion offering
	// the same one twice is a menu with one item wearing two labels.
	//
	// Asserted by applying each fix to the source rather than by comparing its text, so the span is
	// pinned at the same time: a suggestion writing the right word over the wrong range is the other
	// half of this defect and reads identically from the text alone.
	const source = "export let value: {};\n"
	wanted := []string{"export let value: object;\n", "export let value: unknown;\n"}
	for index, suggestion := range result.Diagnostics[0].Suggestions {
		if len(suggestion.Fixes) != 1 {
			test.Fatalf("suggestion %d carries %d fixes, wanted one", index, len(suggestion.Fixes))
		}
		fix := suggestion.Fixes[0]
		rewritten := source[:fix.Range.Pos()] + fix.Text + source[fix.Range.End():]
		if rewritten != wanted[index] {
			test.Fatalf("applying suggestion %d gave %q, wanted %q", index, rewritten, wanted[index])
		}
	}
}

func TestNoEmptyObjectTypeStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
	}{
		{"an interface with members", "export interface Base {\n    name: string;\n}\n"},
		// The case the whole rule turns on: extending multiple interfaces is how a reader expresses an
		// intersection of named types where a union would be wrong. Two or more is allowed; exactly one
		// is not.
		{
			"extending two names",
			"interface Base {\n    name: string;\n}\ninterface Derived {\n    age: number;\n}\nexport interface Both extends Base, Derived {}\n",
		},
		{
			"extending three names",
			"interface A {\n    a: string;\n}\ninterface B {\n    b: string;\n}\ninterface C {\n    c: string;\n}\nexport interface All extends A, B, C {}\n",
		},
		// `Base & {}` inside an intersection is exempt: the empty half is doing real work there.
		{"inside an intersection", "interface Base {\n    name: string;\n}\nexport type Expanded = Base & {};\n"},
		// A non-empty object type is not this rule's concern in either position.
		{"a populated type literal", "export type Base = { name: string };\n"},
		{"a populated annotation", "export let value: { name: string };\n"},
		// An empty *object literal* is a value, not a type. A rule keyed to braces rather than to
		// type nodes would fire on every one of these.
		{"an empty object value", "export const Value = {};\n"},
		{"an empty object argument", "export const Result = JSON.stringify({});\n"},
		{"an empty destructuring default", "export function run({ a } = { a: 1 }) {\n    return a;\n}\n"},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(
				test,
				rule_testing.Run(test, NoEmptyObjectType, emptyObjectFile, testCase.sourceText),
			)
		})
	}
}

// TestNoEmptyObjectTypeAllowsWhereItsPatternTimedOut is allowWithName overrunning the time bound: the name is
// allowed, as a match would allow it, since no answer here is a report, and the overrun is noted as the run's gap,
// for an interface and for a type alias. The control is the same pattern settling on a name it does not match,
// which reports and notes nothing. The bound is pulled in on the compiled pattern, so the pathological pattern
// stops at regexp2's first tick rather than after esregexp.MatchTimeout (#s4dy4e0).
func TestNoEmptyObjectTypeAllowsWhereItsPatternTimedOut(test *testing.T) {
	test.Parallel()
	const pathological = `^(?:(a+)+b|a+)$`
	timedOut := rule.PatternTimedOutNotePrefix + "/" + pathological + "/u"
	overrunning := strings.Repeat("a", 200)

	cases := []struct {
		name       string
		sourceText string
		bound      time.Duration
		wantIds    []string
		wantNotes  int
	}{
		{"an interface it timed out on", "export interface " + overrunning + " {}\n", time.Nanosecond, nil, 1},
		{"a type alias it timed out on", "export type " + overrunning + " = {};\n", time.Nanosecond, nil, 1},
		{"a name it settles on and does not match", "export interface Thing {}\n", 0, []string{"noEmptyInterface"}, 0},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			options, decodeError := DecodeNoEmptyObjectTypeOptions([]byte(`{"allowWithName":"` + pathological + `"}`))
			if decodeError != nil {
				test.Fatal(decodeError)
			}
			if testCase.bound > 0 {
				options.allowWithNameTester.Unwrap().MatchTimeout = testCase.bound
			}
			result := rule_testing.RunWithOptions(
				test,
				NoEmptyObjectType,
				emptyObjectFile,
				testCase.sourceText,
				options,
			)
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)
			if got := result.Notes[timedOut]; got != testCase.wantNotes {
				test.Errorf(
					"noted %q %d times, want %d; every note: %v",
					timedOut,
					got,
					testCase.wantNotes,
					result.Notes,
				)
			}
		})
	}
}

// productIdentifiers is Structure's augmentation target, the shape `@augmentationTarget` exists for: an interface
// each project fills from its own `declare module` block, empty where it is declared.
const productIdentifiers = "export interface ProductIdentifiersInterface {}\n" +
	"export type ProductIdentifierType = keyof ProductIdentifiersInterface;\n"

// TestNoEmptyObjectTypeLetsAnAugmentationTargetStayEmpty is the tag with its reason: an empty interface whose doc
// comment carries `@augmentationTarget <why>` is not reported, with the reason on the tag's line or running onto
// the next, beside other prose, and on an interface extending one type under the default. Each row's first case
// is the same interface untagged, which reports, so the silence is the tag's.
func TestNoEmptyObjectTypeLetsAnAugmentationTargetStayEmpty(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name        string
		doc         string
		declaration string
		untagged    string
	}{
		{
			"Structure's product identifiers",
			"/**\n * Projects add their product identifiers by module augmentation.\n" +
				" * @augmentationTarget each project adds its products by `declare module`, and Structure knows none\n */\n",
			productIdentifiers,
			"noEmptyInterface",
		},
		{
			"a reason on one line",
			"/** @augmentationTarget projects merge their members into it */\n",
			"export interface Registry {}\n",
			"noEmptyInterface",
		},
		{
			"a reason running onto the next line",
			"/**\n * @augmentationTarget projects merge\n *   their members into it\n */\n",
			"export interface Registry {}\n",
			"noEmptyInterface",
		},
		{
			"extending one type",
			"/** @augmentationTarget projects merge their members into it */\n",
			"export interface Registry extends Array<string> {}\n",
			"noEmptyInterfaceWithSuper",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(
				test,
				rule_testing.Run(test, NoEmptyObjectType, emptyObjectFile, testCase.declaration),
				testCase.untagged,
			)
			tagged := rule_testing.Run(test, NoEmptyObjectType, emptyObjectFile, testCase.doc+testCase.declaration)
			rule_testing.ExpectClean(test, tagged)
			if len(tagged.Notes) != 1 {
				test.Errorf("noted %v, want the one exemption the tag made", tagged.Notes)
			}
		})
	}
}

// TestNoEmptyObjectTypeReportsABareAugmentationTarget is the tag without a reason: reported at the tag, on an empty
// interface and on one with members, and exempting nothing, so the empty interface reports too. A tag naming only
// itself before another tag is bare as well.
func TestNoEmptyObjectTypeReportsABareAugmentationTarget(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		wantIds    []string
	}{
		{
			"on an empty interface",
			"/** @augmentationTarget */\nexport interface Registry {}\n",
			[]string{"augmentationTargetWithoutReason", "noEmptyInterface"},
		},
		{
			"before another tag",
			"/**\n * @augmentationTarget\n * @see Registry\n */\nexport interface Registry {}\n",
			[]string{"augmentationTargetWithoutReason", "noEmptyInterface"},
		},
		{
			"on an interface with members",
			"/** @augmentationTarget */\nexport interface Registry {\n    name: string;\n}\n",
			[]string{"augmentationTargetWithoutReason"},
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, NoEmptyObjectType, emptyObjectFile, testCase.sourceText)
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)
			reported := result.Diagnostics[0].Range
			got := testCase.sourceText[reported.Pos():reported.End()]
			if !strings.HasPrefix(got, "@augmentationTarget") {
				test.Errorf("the bare tag is reported at %q, want the tag", got)
			}
			if len(result.Notes) != 0 {
				test.Errorf("noted %v, want nothing exempted", result.Notes)
			}
		})
	}
}

// TestNoEmptyObjectTypeReadsTheTagOnlyWhereItIsWritten holds the shapes beside the tag that still report: the tag
// in a comment that is not a doc comment (Products.ts's header today is a `/*` block), a tag of another name, a
// type alias of `{}` (which no file can merge into), and a second declaration of the tagged interface's name that
// does not carry the tag itself.
func TestNoEmptyObjectTypeReadsTheTagOnlyWhereItIsWritten(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		wantIds    []string
	}{
		{
			"in a block comment",
			"/* @augmentationTarget projects merge their members into it */\nexport interface Registry {}\n",
			[]string{"noEmptyInterface"},
		},
		{
			"in a line comment",
			"// @augmentationTarget projects merge their members into it\nexport interface Registry {}\n",
			[]string{"noEmptyInterface"},
		},
		{
			"a tag of another name",
			"/** @processState projects merge their members into it */\nexport interface Registry {}\n",
			[]string{"noEmptyInterface"},
		},
		{
			"on a type alias of {}",
			"/** @augmentationTarget projects merge their members into it */\nexport type Registry = {};\n",
			[]string{"noEmptyObject"},
		},
		{
			"another declaration of the name",
			"/** @augmentationTarget projects merge their members into it */\nexport interface Registry {}\n" +
				"export interface Registry {}\n",
			[]string{"noEmptyInterface"},
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(
				test,
				rule_testing.Run(test, NoEmptyObjectType, emptyObjectFile, testCase.sourceText),
				testCase.wantIds...,
			)
		})
	}
}
