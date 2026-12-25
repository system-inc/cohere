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

// productIdentifiers is Structure's augmentation target, the shape `@augmentationTarget` was written for: an interface
// each project fills from its own `declare module` block, empty where it is declared.
const productIdentifiers = "export interface ProductIdentifiersInterface {}\n" +
	"export type ProductIdentifierType = keyof ProductIdentifiersInterface;\n"

// TestNoEmptyObjectTypeRefusesTheAugmentationTargetTag is the tag the AugmentationTargetInterface marker replaced: it
// is reported wherever a doc comment carries it, reason and all, and exempts nothing, so the empty interface it once
// let stay empty reports beside it, extending nothing or one type. It is reported on an interface with members, on a
// type alias of `{}` and on a module `let`, which the rule never read, and under `allowInterfaces: always`, which turns
// the interface check off. The tag in a comment that isn't a doc comment, in backticks, and a tag of another name are
// no tag. The marker alone keeping its interface quiet is TestNoEmptyObjectTypeReadsTheAugmentationTargetMarker's
// (#6bjfem3).
func TestNoEmptyObjectTypeRefusesTheAugmentationTargetTag(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		options    NoEmptyObjectTypeOptions
		wantIds    []string
	}{
		{
			"Structure's product identifiers, reason and all",
			"/**\n * Projects add their product identifiers by module augmentation.\n" +
				" * @augmentationTarget each project adds its products by `declare module`,\n" +
				" * and Structure knows none\n */\n" +
				productIdentifiers,
			DefaultNoEmptyObjectTypeOptions(),
			[]string{"contractTag", "noEmptyInterface"},
		},
		{
			"a reason running onto the next line",
			"/**\n * @augmentationTarget projects merge\n *   their members into it\n */\nexport interface Registry {}\n",
			DefaultNoEmptyObjectTypeOptions(),
			[]string{"contractTag", "noEmptyInterface"},
		},
		{
			"extending one type",
			"/** @augmentationTarget projects merge their members into it */\n" +
				"export interface Registry extends Array<string> {}\n",
			DefaultNoEmptyObjectTypeOptions(),
			[]string{"contractTag", "noEmptyInterfaceWithSuper"},
		},
		{
			"on an interface with members",
			"/** @augmentationTarget projects merge their members into it */\n" +
				"export interface Registry {\n    name: string;\n}\n",
			DefaultNoEmptyObjectTypeOptions(),
			[]string{"contractTag"},
		},
		{
			"on a type alias of {}",
			"/** @augmentationTarget projects merge their members into it */\nexport type Registry = {};\n",
			DefaultNoEmptyObjectTypeOptions(),
			[]string{"contractTag", "noEmptyObject"},
		},
		{
			"on a module let",
			"/** @augmentationTarget projects merge their members into it */\nexport let registry = 0;\n",
			DefaultNoEmptyObjectTypeOptions(),
			[]string{"contractTag"},
		},
		{
			"with interfaces allowed",
			"/** @augmentationTarget projects merge their members into it */\nexport interface Registry {}\n",
			NoEmptyObjectTypeOptions{AllowInterfaces: "always", AllowObjectTypes: "never"},
			[]string{"contractTag"},
		},
		{
			"in a block comment",
			"/* @augmentationTarget projects merge their members into it */\nexport interface Registry {}\n",
			DefaultNoEmptyObjectTypeOptions(),
			[]string{"noEmptyInterface"},
		},
		{
			"in a line comment",
			"// @augmentationTarget projects merge their members into it\nexport interface Registry {}\n",
			DefaultNoEmptyObjectTypeOptions(),
			[]string{"noEmptyInterface"},
		},
		{
			"in backticks",
			"/** Says what the `@augmentationTarget` tag said. */\nexport interface Registry {}\n",
			DefaultNoEmptyObjectTypeOptions(),
			[]string{"noEmptyInterface"},
		},
		{
			"a tag of another name",
			"/** @processState projects merge their members into it */\nexport interface Registry {}\n",
			DefaultNoEmptyObjectTypeOptions(),
			[]string{"noEmptyInterface"},
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(test, NoEmptyObjectType, emptyObjectFile, testCase.sourceText,
				testCase.options)
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)
			if len(result.Notes) != 0 {
				test.Errorf("noted %v, want nothing exempted", result.Notes)
			}
			if testCase.wantIds[0] != "contractTag" {
				return
			}
			reported := result.Diagnostics[0]
			if got := testCase.sourceText[reported.Range.Pos():reported.Range.End()]; !strings.HasPrefix(got,
				"@augmentationTarget") {
				test.Errorf("the tag is reported at %q, want the tag", got)
			}
			for _, want := range []string{"`@augmentationTarget` tag is no longer read",
				"`extends AugmentationTargetInterface` on the interface",
				"keep the tag's reason as an ordinary comment beside the declaration"} {
				if !strings.Contains(reported.Message.Description, want) {
					test.Errorf("the refusal reads %q, want it to hold %q", reported.Message.Description, want)
				}
			}
		})
	}
}

// An interface cut off inside its type parameters ends where the file does. The names are long because the rule's page
// shows its shortest failing case, which should be code that parses.
func TestNoEmptyObjectTypeReadsTypeParametersNotClosedYet(test *testing.T) {
	test.Parallel()
	for _, source := range []string{"interface DerivedFromNothing<", "interface DerivedFromNothing<Element"} {
		test.Run(source, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test,
				rule_testing.Run(test, NoEmptyObjectType, emptyObjectFile, source), "noEmptyInterface")
		})
	}
}

// TestNoEmptyObjectTypeSuggestsCodeThatParses covers what upstream's suggestions get wrong: `object` beside another
// word, an alias with more code behind it on its line, and type arguments on a line of their own.
func TestNoEmptyObjectTypeSuggestsCodeThatParses(test *testing.T) {
	test.Parallel()
	for _, row := range []struct{ source, want string }{
		{"export const shelf = given as{};", "export const shelf = given as object;"},
		{"export type Shelf<Item> = Item extends{} ? 1 : 2;", "export type Shelf<Item> = Item extends object ? 1 : 2;"},
		{"export const shelf = given as {}instanceof Box;", "export const shelf = given as object instanceof Box;"},
		{"export let shelf:{}=given;", "export let shelf:object=given;"},
		{"interface Shelf {} read(given);", "type Shelf = object; read(given);"},
		{"interface Shelf extends Box {} read(given);", "type Shelf = Box; read(given);"},
		{"interface Shelf {} // why\nread(given);", "type Shelf = object // why\nread(given);"},
		{"interface Shelf {}\n(read)(given);", "type Shelf = object\n(read)(given);"},
		{"interface Shelf {}; read(given);", "type Shelf = object; read(given);"},
		{"namespace Room { interface Shelf {} }", "namespace Room { type Shelf = object }"},
		{"interface Shelf extends Array\n<number> {}", "type Shelf = Array<number>"},
		{"interface Shelf extends Array<\nnumber> {}", "type Shelf = Array<\nnumber>"},
		{"interface Shelf extends Room\n.Box {}", "type Shelf = Room\n.Box"},
	} {
		result := rule_testing.Run(test, NoEmptyObjectType, emptyObjectFile, row.source)
		if len(result.Diagnostics) != 1 || len(result.Diagnostics[0].Suggestions) == 0 {
			test.Fatalf("%q: want one finding with a suggestion, got %+v", row.source, result.Diagnostics)
		}
		for index, word := range []string{"object", "unknown"}[:len(result.Diagnostics[0].Suggestions)] {
			fix := result.Diagnostics[0].Suggestions[index].Fixes[0]
			want := strings.Replace(row.want, "object", word, 1)
			if got := row.source[:fix.Range.Pos()] + fix.Text + row.source[fix.Range.End():]; got != want {
				test.Errorf("%q becomes\n%s\nwant\n%s", row.source, got, want)
			}
		}
	}
}
