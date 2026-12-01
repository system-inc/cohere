package typescript

import (
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

const arrayTypeFile = "/repository/source/Thing.ts"

// arrayTypeCaseName numbers a row so a failure names which one, since many rows differ only in an
// option or in one character of the type.
func arrayTypeCaseName(index int) string {
	return "case" + strconv.Itoa(index)
}

// decodeArrayTypeOptions runs a configuration through the real decoder rather than building the
// options struct directly.
//
// The decoder holds two defaults, neither of which is a Go zero value, and a fallback of `readonly`
// onto the resolved value of `default`. A fixture constructing ArrayTypeOptions by hand would leave
// both untested, and those are the two lines with no upstream counterpart. An empty configuration
// is the bare `"error"` case, which the config layer turns into no options, and it reaches the rule
// the same way here.
func decodeArrayTypeOptions(test *testing.T, configuration string) rule.Given[ArrayTypeOptions] {
	test.Helper()

	if configuration == "" {
		// A rule configured as a bare `"error"` is handed no options, not an empty struct. Handing
		// it none here is what puts the rule's own fallback under test rather than the decoder's.
		return rule.Given[ArrayTypeOptions]{}
	}
	options, decodeArrayTypeOptionsError := DecodeArrayTypeOptions([]byte(configuration))
	if decodeArrayTypeOptionsError != nil {
		test.Fatalf("could not decode %s: %v", configuration, decodeArrayTypeOptionsError)
	}
	return rule.Configured(options)
}

// TestArrayTypeRendersTheMessageUpstreamRenders pins all six texts and their three interpolations.
//
// Upstream interpolates `className`, `type` and `readonlyPrefix` into six message strings, and the
// `type` slot is the one that hides a decision: a simple element is rendered as its own source text
// and everything else collapses to the single letter `T`. A message-id assertion cannot see that,
// nor can a span, nor can the applied fix, since the repair writes the real type either way.
//
// Every expectation here is the triple the installed build produced for that exact input, recovered
// from its message text rather than predicted.
func TestArrayTypeRendersTheMessageUpstreamRenders(test *testing.T) {
	test.Parallel()

	cases := []struct {
		configuration string
		sourceText    string
		wantId        string
		wantClassName string
		wantType      string
		wantReadonly  string
	}{
		{
			configuration: "{\"default\":\"array\"}",
			sourceText:    "let x: Array<string>;",
			wantId:        "errorStringArray",
			wantClassName: "Array",
			wantType:      "string",
			wantReadonly:  "",
		},
		{
			configuration: "{\"default\":\"array\"}",
			sourceText:    "let x: Array<string|number>;",
			wantId:        "errorStringArray",
			wantClassName: "Array",
			wantType:      "T",
			wantReadonly:  "",
		},
		{
			configuration: "{\"default\":\"array\"}",
			sourceText:    "let x: ReadonlyArray<string>;",
			wantId:        "errorStringArray",
			wantClassName: "ReadonlyArray",
			wantType:      "string",
			wantReadonly:  "readonly ",
		},
		{
			configuration: "{\"default\":\"array\"}",
			sourceText:    "let x: ReadonlyArray<string|number>;",
			wantId:        "errorStringArray",
			wantClassName: "ReadonlyArray",
			wantType:      "T",
			wantReadonly:  "readonly ",
		},
		{
			configuration: "{\"default\":\"array\"}",
			sourceText:    "let x: Readonly<string[]>;",
			wantId:        "errorStringArrayReadonly",
			wantClassName: "Readonly",
			wantType:      "string[]",
			wantReadonly:  "readonly ",
		},
		{
			configuration: "{\"default\":\"array\"}",
			sourceText:    "let x: Readonly<(string|number)[]>;",
			wantId:        "errorStringArrayReadonly",
			wantClassName: "Readonly",
			wantType:      "(string|number)[]",
			wantReadonly:  "readonly ",
		},
		{
			configuration: "{\"default\":\"array-simple\"}",
			sourceText:    "let x: Array<string>;",
			wantId:        "errorStringArraySimple",
			wantClassName: "Array",
			wantType:      "string",
			wantReadonly:  "",
		},
		{
			configuration: "{\"default\":\"array-simple\"}",
			sourceText:    "let x: ReadonlyArray<string>;",
			wantId:        "errorStringArraySimple",
			wantClassName: "ReadonlyArray",
			wantType:      "string",
			wantReadonly:  "readonly ",
		},
		{
			configuration: "{\"default\":\"array-simple\"}",
			sourceText:    "let x: Readonly<string[]>;",
			wantId:        "errorStringArraySimpleReadonly",
			wantClassName: "Readonly",
			wantType:      "string[]",
			wantReadonly:  "readonly ",
		},
		{
			configuration: "{\"default\":\"generic\"}",
			sourceText:    "let x: string[];",
			wantId:        "errorStringGeneric",
			wantClassName: "Array",
			wantType:      "string",
			wantReadonly:  "",
		},
		{
			configuration: "{\"default\":\"generic\"}",
			sourceText:    "let x: readonly string[];",
			wantId:        "errorStringGeneric",
			wantClassName: "ReadonlyArray",
			wantType:      "string",
			wantReadonly:  "readonly ",
		},
		{
			configuration: "{\"default\":\"array-simple\"}",
			sourceText:    "let x: (string|number)[];",
			wantId:        "errorStringGenericSimple",
			wantClassName: "Array",
			wantType:      "T",
			wantReadonly:  "",
		},
		{
			configuration: "{\"default\":\"array-simple\"}",
			sourceText:    "let x: readonly (string|number)[];",
			wantId:        "errorStringGenericSimple",
			wantClassName: "ReadonlyArray",
			wantType:      "T",
			wantReadonly:  "readonly ",
		},
		{
			configuration: "{\"default\":\"generic\"}",
			sourceText:    "let x: Foo[];",
			wantId:        "errorStringGeneric",
			wantClassName: "Array",
			wantType:      "Foo",
			wantReadonly:  "",
		},
		{
			configuration: "{\"default\":\"array\"}",
			sourceText:    "let x: Array<Foo.Bar>;",
			wantId:        "errorStringArray",
			wantClassName: "Array",
			wantType:      "Foo.Bar",
			wantReadonly:  "",
		},
	}
	for index, testCase := range cases {
		test.Run(arrayTypeCaseName(index), func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunGiven(test, ArrayType, arrayTypeFile,
				testCase.sourceText, decodeArrayTypeOptions(test, testCase.configuration))
			rule_testing.ExpectFindings(test, result, testCase.wantId)

			want := arrayTypeMessageForTest(testCase.wantId, testCase.wantClassName,
				testCase.wantType, testCase.wantReadonly)
			if result.Diagnostics[0].Message.Description != want.Description {
				test.Errorf("the description is %q, want %q",
					result.Diagnostics[0].Message.Description, want.Description)
			}
		})
	}
}

// TestArrayTypeDeclinesAHeritageClause pins the false-positive class the corpus cannot see.
//
// A heritage clause is not a type position upstream's visitor can reach: TSESTree gives an
// interface's `extends` and a class's `implements` their own node types, so `TSTypeReference` never
// fires on them. typescript-go reuses `KindTypeReference` under a heritage clause, so the listener
// does fire and the rule would propose a rewrite that does not even parse.
//
// This shipped in the first draft and no fixture could see it. It was found by running the rule
// against the real tree and diffing: cohere reported 713 findings where ESLint reported 711, and
// both extra were `extends Array<...>` in one file. All five rows below are the installed 8.67.0
// build's verdict, and the last is the control that separates "declined the heritage clause" from
// "never reached the shape".
func TestArrayTypeDeclinesAHeritageClause(test *testing.T) {
	test.Parallel()

	cases := []struct {
		sourceText string
		wantCount  int
		reason     string
	}{
		{"interface I extends Array<string> {}", 0, "an interface extends clause is not a type position"},
		{"interface I extends ReadonlyArray<string> {}", 0, "nor is a readonly one"},
		{"class C implements Array<string> {}", 0, "nor is a class implements clause"},
		{
			"class C extends Array<string> {}",
			0,
			"a class extends clause is a different node kind and was already declined",
		},
		{"let x: Array<string>;", 1, "the control: an ordinary type position does report"},
	}
	for index, testCase := range cases {
		test.Run(arrayTypeCaseName(index), func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunGiven(test, ArrayType, arrayTypeFile,
				testCase.sourceText, decodeArrayTypeOptions(test, "{\"default\": \"array\"}"))
			wantIds := make([]string, testCase.wantCount)
			for index := range wantIds {
				wantIds[index] = "errorStringArray"
			}
			rule_testing.ExpectFindings(test, result, wantIds...)
		})
	}
}

// TestArrayTypeDeclinesAGenericWithTheWrongArgumentCount pins an exact-count guard.
//
// A rewrite from `Array<A, B>` to a suffix form has no meaning, so upstream declines anything that
// does not take exactly one type argument. The guard reads as a defensive count and is a real
// verdict: `Array<string, number>` is illegal TypeScript that the parser still produces a node for,
// and a rule reporting it would propose a repair that loses an argument.
//
// A mutant relaxing the test from "exactly one" to "at least one" survived the imported corpus,
// which writes no two-argument case at all. All four rows were run through the installed 8.67.0
// build.
func TestArrayTypeDeclinesAGenericWithTheWrongArgumentCount(test *testing.T) {
	test.Parallel()

	cases := []struct {
		sourceText string
		wantCount  int
		reason     string
	}{
		{"let x: Array<string, number>;", 0, "two arguments have no suffix spelling"},
		{"let x: ReadonlyArray<string, number>;", 0, "and neither does a readonly one"},
		{"let x: Readonly<string[], number>;", 0, "nor the Readonly form"},
		{"let x: Array<string>;", 1, "the control: exactly one argument does report"},
	}
	for index, testCase := range cases {
		test.Run(arrayTypeCaseName(index), func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunGiven(test, ArrayType, arrayTypeFile,
				testCase.sourceText, decodeArrayTypeOptions(test, "{\"default\": \"array\"}"))
			wantIds := make([]string, testCase.wantCount)
			for index := range wantIds {
				wantIds[index] = "errorStringArray"
			}
			rule_testing.ExpectFindings(test, result, wantIds...)
		})
	}
}

// TestArrayTypeWrapsAReadonlyRewriteOnlyWhenItHasTo pins the outer-parenthesis decision.
//
// A `readonly` rewrite sitting directly inside another suffix array needs its own parentheses,
// because `readonly string[][]` would read as an array of readonly arrays only by accident. When the
// element is already parenthesized the rewrite must not add a second pair, and the reason it does
// not is subtle: the node's own range starts inside the existing parentheses, so the fix that
// replaces it never sees them.
//
// A mutant forcing the wrap on survived the whole imported corpus, which writes no parenthesized
// element in this position. These rows separate the two, and each asserts the applied source rather
// than the fix text, because a fix writing the right string over the wrong span passes a text
// comparison.
//
// All four outputs are what the installed 8.67.0 build's `cohereAndFix` wrote.
func TestArrayTypeWrapsAReadonlyRewriteOnlyWhenItHasTo(test *testing.T) {
	test.Parallel()

	cases := []struct {
		sourceText string
		wantId     string
		wantFixed  string
		reason     string
	}{
		{
			sourceText: "let x: ReadonlyArray<string>[];",
			wantId:     "errorStringArray",
			wantFixed:  "let x: (readonly string[])[];",
			reason:     "an unparenthesized element gets parentheses from the rewrite",
		},
		{
			sourceText: "let x: (ReadonlyArray<string>)[];",
			wantId:     "errorStringArray",
			wantFixed:  "let x: (readonly string[])[];",
			reason:     "an already-parenthesized one does not, and the two agree on the result",
		},
		{
			sourceText: "let x: readonly ReadonlyArray<string>[];",
			wantId:     "errorStringArray",
			wantFixed:  "let x: readonly (readonly string[])[];",
			reason:     "the outer readonly changes nothing about the inner decision",
		},
		{
			// A different arm, and the id says so: `Readonly<T[]>` already ends in brackets, so its
			// repair does not append another pair and upstream gives it its own message.
			sourceText: "let x: (Readonly<string[]>)[];",
			wantId:     "errorStringArrayReadonly",
			wantFixed:  "let x: (readonly string[])[];",
			reason:     "and the Readonly spelling reaches the same place by a different arm",
		},
	}
	for index, testCase := range cases {
		test.Run(arrayTypeCaseName(index), func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunGiven(test, ArrayType, arrayTypeFile,
				testCase.sourceText, decodeArrayTypeOptions(test, "{\"default\": \"array\"}"))
			rule_testing.ExpectFindings(test, result, testCase.wantId)
			rule_testing.ExpectFixedSource(test, result, testCase.wantFixed)
		})
	}
}

// TestArrayTypeWrapsABareReadonlyArrayArgument pins `typeNeedsParentheses`' one arm that reads a name.
//
// A reference to `ReadonlyArray` as the argument is wrapped by the repair, `(ReadonlyArray)[]`, while
// any other bare name is not. The imported corpus never writes `ReadonlyArray` as an argument, so a
// mutant answering false for the name survived every row and wrote `ReadonlyArray[]`. The last row is
// the control that separates "wrapped this name" from "wrapped every reference".
//
// Every output is what the installed 8.73.0 build's fix wrote for that exact input.
func TestArrayTypeWrapsABareReadonlyArrayArgument(test *testing.T) {
	test.Parallel()

	cases := []struct {
		configuration string
		sourceText    string
		wantId        string
		wantFixed     string
		reason        string
	}{
		{
			configuration: "{\"default\": \"array\"}",
			sourceText:    "let x: Array<ReadonlyArray>;",
			wantId:        "errorStringArray",
			wantFixed:     "let x: (ReadonlyArray)[];",
			reason:        "the name ReadonlyArray as the argument is wrapped",
		},
		{
			configuration: "{\"default\": \"array\"}",
			sourceText:    "let x: ReadonlyArray<ReadonlyArray>;",
			wantId:        "errorStringArray",
			wantFixed:     "let x: readonly (ReadonlyArray)[];",
			reason:        "and inside a readonly rewrite too",
		},
		{
			configuration: "{\"default\": \"array-simple\"}",
			sourceText:    "let x: Array<ReadonlyArray>;",
			wantId:        "errorStringArraySimple",
			wantFixed:     "let x: (ReadonlyArray)[];",
			reason:        "and under array-simple, where the bare name counts as simple",
		},
		{
			configuration: "{\"default\": \"array\"}",
			sourceText:    "let x: Array<Foo>;",
			wantId:        "errorStringArray",
			wantFixed:     "let x: Foo[];",
			reason:        "the control: any other bare name is not wrapped",
		},
	}
	for index, testCase := range cases {
		test.Run(arrayTypeCaseName(index), func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunGiven(test, ArrayType, arrayTypeFile,
				testCase.sourceText, decodeArrayTypeOptions(test, testCase.configuration))
			rule_testing.ExpectFindings(test, result, testCase.wantId)
			rule_testing.ExpectFixedSource(test, result, testCase.wantFixed)
		})
	}
}

// TestArrayTypeJudgesSimplicityTheWayUpstreamDoes pins the two arms the corpus cannot reach.
//
// `isSimpleType` has one arm that treats `Array` unlike every other name, and one behavior that
// exists only because our parser keeps parentheses. Mutants removing each survived the whole
// imported corpus, which writes neither shape under `array-simple`.
//
// The `Array` arm: a reference is simple only when it takes no type arguments, except that `Array`
// is simple when its single argument is. So `Array<Array<string>>` is simple all the way down and
// reports twice under `array-simple`, once per level, while `Foo<string>` is not simple at all.
//
// The parenthesis behavior: TSESTree has no parenthesized-type node, so `(string)[]`'s element type
// is the string keyword and is simple. Ours produces a real node that would answer false without
// the skip, turning a clean case into a reported one.
//
// The simple list: `object` is a keyword on it and `null` is reached through its literal-type arm,
// and the imported corpus writes neither under `array-simple`. Dropping `object` survived every row,
// and `null` was a missed finding: typescript-go wraps a type-position null in a literal type, so a
// bare-keyword arm never matched it. `Array<null>` and `Array<object>` report only while their
// element counts as simple.
//
// Every field is what the installed 8.67.0 build produced for that exact input; the `null` and
// `object` rows were replayed through the installed 8.73.0 build, which reports each with the
// suffix repair written here.
func TestArrayTypeJudgesSimplicityTheWayUpstreamDoes(test *testing.T) {
	test.Parallel()

	cases := []struct {
		configuration string
		sourceText    string
		wantIds       []string
		wantFixed     string
		reason        string
	}{
		{
			configuration: "{\"default\": \"array-simple\"}",
			sourceText:    "let x: Array<Array<string>>;",
			wantIds:       []string{"errorStringArraySimple", "errorStringArraySimple"},
			wantFixed:     "let x: string[][];",
			reason:        "Array recurses into its argument, so both levels are simple and both report",
		},
		{
			configuration: "{\"default\": \"array-simple\"}",
			sourceText:    "let x: Array<Array>;",
			wantIds:       []string{"errorStringArraySimple"},
			wantFixed:     "let x: Array[];",
			reason:        "and a bare Array is simple with no arguments to recurse into",
		},
		{
			configuration: "{\"default\": \"array-simple\"}",
			sourceText:    "let x: (string)[];",
			wantIds:       nil,
			wantFixed:     "",
			reason:        "a parenthesized simple element is still simple, so this is clean",
		},
		{
			configuration: "{\"default\": \"array-simple\"}",
			sourceText:    "let x: (string|number)[];",
			wantIds:       []string{"errorStringGenericSimple"},
			wantFixed:     "let x: Array<string|number>;",
			reason:        "the control: a parenthesized union is not simple and does report",
		},
		{
			configuration: "{\"default\": \"generic\"}",
			sourceText:    "let x: (string)[];",
			wantIds:       []string{"errorStringGeneric"},
			wantFixed:     "let x: Array<string>;",
			reason:        "and the repair drops the parentheses, anchoring inside them rather than around",
		},
		{
			configuration: "{\"default\": \"array-simple\"}",
			sourceText:    "let x: Array<null>;",
			wantIds:       []string{"errorStringArraySimple"},
			wantFixed:     "let x: null[];",
			reason:        "null is a simple keyword, so its generic spelling reports",
		},
		{
			configuration: "{\"default\": \"array-simple\"}",
			sourceText:    "let x: Array<object>;",
			wantIds:       []string{"errorStringArraySimple"},
			wantFixed:     "let x: object[];",
			reason:        "and so is object",
		},
	}
	for index, testCase := range cases {
		test.Run(arrayTypeCaseName(index), func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunGiven(test, ArrayType, arrayTypeFile,
				testCase.sourceText, decodeArrayTypeOptions(test, testCase.configuration))
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)
			if len(testCase.wantIds) > 0 {
				rule_testing.ExpectFixedSource(test, result, testCase.wantFixed)
			}
		})
	}
}

// TestArrayTypeCountsOnlyTheNullLiteralAsSimple pins both sides of `isSimpleType`'s literal arm.
//
// typescript-go wraps every type-position literal in a literal type, null included, so the one arm
// that sees them has to let null through and nothing else. Upstream lists `TSNullKeyword` and no
// `TSLiteralType`, so `null` is simple while `'a'` and `1` are not.
//
// The `null[]` row was a false positive before the arm existed: null read as not simple, so the
// suffix form reported under `array-simple` where upstream is clean. The string and number rows kill
// a mutant that counts every literal as simple, which no other row separates: each flips both the
// generic spelling, which would start reporting, and the suffix spelling, which would go silent.
//
// Every field is what the installed 8.73.0 build produced for that exact input.
func TestArrayTypeCountsOnlyTheNullLiteralAsSimple(test *testing.T) {
	test.Parallel()

	cases := []struct {
		sourceText string
		wantIds    []string
		wantFixed  string
		reason     string
	}{
		{
			sourceText: "let x: null[];",
			wantIds:    nil,
			wantFixed:  "",
			reason:     "null is simple, so its suffix spelling is clean",
		},
		{
			sourceText: "let x: Array<'a'>;",
			wantIds:    nil,
			wantFixed:  "",
			reason:     "a string literal is not simple, so its generic spelling is clean",
		},
		{
			sourceText: "let x: 'a'[];",
			wantIds:    []string{"errorStringGenericSimple"},
			wantFixed:  "let x: Array<'a'>;",
			reason:     "and its suffix spelling reports",
		},
		{
			sourceText: "let x: Array<1>;",
			wantIds:    nil,
			wantFixed:  "",
			reason:     "a number literal is not simple either, so its generic spelling is clean",
		},
		{
			sourceText: "let x: 1[];",
			wantIds:    []string{"errorStringGenericSimple"},
			wantFixed:  "let x: Array<1>;",
			reason:     "and its suffix spelling reports",
		},
	}
	for index, testCase := range cases {
		test.Run(arrayTypeCaseName(index), func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunGiven(test, ArrayType, arrayTypeFile,
				testCase.sourceText, decodeArrayTypeOptions(test, "{\"default\": \"array-simple\"}"))
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)
			if len(testCase.wantIds) > 0 {
				rule_testing.ExpectFixedSource(test, result, testCase.wantFixed)
			}
		})
	}
}

// TestArrayTypeReadsOnlyTheReadonlyOperator separates `readonly` from the other type operators.
//
// `readonly T[]` is a type operator wrapping an array, and so are `keyof T[]` and `unique symbol[]`.
// Only the first makes the array readonly, so only the first is judged on the `readonly` axis, is
// reported on the operator rather than on the array, and repairs to `ReadonlyArray`. A mutant
// dropping the token test survived the whole imported corpus, which writes no `keyof` over an array
// at all; these rows are what it takes to see it.
//
// Every field is what the installed 8.67.0 build produced for that exact input.
func TestArrayTypeReadsOnlyTheReadonlyOperator(test *testing.T) {
	test.Parallel()

	cases := []struct {
		configuration string
		sourceText    string
		wantIds       []string
		wantSpans     []string
		wantFixed     string
		reason        string
	}{
		{
			configuration: "{\"default\": \"generic\"}",
			sourceText:    "let x: keyof string[];",
			wantIds:       []string{"errorStringGeneric"},
			wantSpans:     []string{"string[]"},
			wantFixed:     "let x: keyof Array<string>;",
			reason:        "keyof is not readonly, so the span is the array and the repair keeps keyof",
		},
		{
			configuration: "{\"default\": \"generic\"}",
			sourceText:    "let x: unique symbol[];",
			wantIds:       []string{"errorStringGeneric"},
			wantSpans:     []string{"symbol[]"},
			wantFixed:     "let x: unique Array<symbol>;",
			reason:        "nor is unique",
		},
		{
			configuration: "{\"default\": \"generic\"}",
			sourceText:    "let x: readonly string[];",
			wantIds:       []string{"errorStringGeneric"},
			wantSpans:     []string{"readonly string[]"},
			wantFixed:     "let x: ReadonlyArray<string>;",
			reason:        "the control: readonly IS, so the span is the operator and the repair replaces it",
		},
		{
			configuration: "{\"default\": \"array\", \"readonly\": \"generic\"}",
			sourceText:    "let x: keyof string[];",
			wantIds:       nil,
			wantSpans:     nil,
			wantFixed:     "",
			reason:        "and keyof is judged on the default axis, so a readonly-only setting misses it",
		},
	}
	for index, testCase := range cases {
		test.Run(arrayTypeCaseName(index), func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunGiven(test, ArrayType, arrayTypeFile,
				testCase.sourceText, decodeArrayTypeOptions(test, testCase.configuration))
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)

			for index, wantSpan := range testCase.wantSpans {
				reported :=
					testCase.sourceText[result.Diagnostics[index].Range.Pos():result.Diagnostics[index].Range.End()]
				if reported != wantSpan {
					test.Errorf("finding %d covers %q, want %q", index, reported, wantSpan)
				}
			}

			if len(testCase.wantIds) > 0 {
				rule_testing.ExpectFixedSource(test, result, testCase.wantFixed)
			}
		})
	}
}

// TestArrayTypeDeclinesAShadowedName is the scope walk, which has no shelf to lean on.
//
// Upstream asks eslint-scope; this tree has no scope layer, so the walk is written in the rule and
// is the largest thing in the port that is not a transcription. Every row was run through the
// installed 8.67.0 build and carries the verdict that build produced.
//
// The rows come in pairs on purpose. A silence that is not paired with a control is not a
// measurement: it reads identically whether the shadow was seen or the rule simply never reached
// the shape.
func TestArrayTypeDeclinesAShadowedName(test *testing.T) {
	test.Parallel()

	cases := []struct {
		sourceText string
		wantCount  int
		reason     string
	}{
		{
			sourceText: "type Array<Y> = Y; const y: Array<2>;",
			wantCount:  0,
			reason:     "a file-scope type alias shadows",
		},
		{
			sourceText: "const y: Array<2>;",
			wantCount:  1,
			reason:     "the control for the row above",
		},
		{
			sourceText: "interface Array<Y> { z: Y } const y: Array<2>;",
			wantCount:  0,
			reason:     "an interface shadows",
		},
		{
			sourceText: "class Array<Y> { z: Y } const y: Array<2>;",
			wantCount:  0,
			reason:     "a class shadows",
		},
		{
			sourceText: "enum Array { A } const y: Array<2>;",
			wantCount:  0,
			reason:     "an enum shadows",
		},
		{
			sourceText: "declare const Array: unknown; const y: Array<2>;",
			wantCount:  0,
			reason:     "a value declaration shadows a type position",
		},
		{
			sourceText: "declare let Array: unknown; const y: Array<2>;",
			wantCount:  0,
			reason:     "and so does a let",
		},
		{
			sourceText: "declare function Array(): void; const y: Array<2>;",
			wantCount:  0,
			reason:     "and a function declaration",
		},
		{
			sourceText: "import { Array } from \"m\"; const y: Array<2>;",
			wantCount:  0,
			reason:     "and a named import",
		},
		{
			sourceText: "import Array from \"m\"; const y: Array<2>;",
			wantCount:  0,
			reason:     "and a default import",
		},
		{
			sourceText: "import * as Array from \"m\"; const y: Array<2>;",
			wantCount:  0,
			reason:     "and a namespace import",
		},
		{
			sourceText: "namespace Array { export const z = 1; } const y: Array<2>;",
			wantCount:  0,
			reason:     "and a namespace",
		},
		{
			sourceText: "type G<Array> = { a: Array<string> };",
			wantCount:  0,
			reason:     "a type parameter shadows",
		},
		{
			sourceText: "type G<T> = { a: Array<string> };",
			wantCount:  1,
			reason:     "the control for the row above",
		},
		{
			sourceText: "declare module \"2\" { type Array<Y> = Y; const y: Array<2>; }",
			wantCount:  0,
			reason:     "a module-scope alias shadows inside it",
		},
		{
			sourceText: "declare module \"2\" { const y: Array<2>; }",
			wantCount:  1,
			reason:     "the control for the row above",
		},
		{
			sourceText: "function f() { type Array<Y> = Y; const y: Array<2> = 1 as any; }",
			wantCount:  0,
			reason:     "a function-scope alias shadows inside it",
		},
		{
			sourceText: "function f() { const y: Array<2> = [] as any; }",
			wantCount:  1,
			reason:     "the control for the row above",
		},
		{
			sourceText: "{ type Array<Y> = Y; } const y: Array<2>;",
			wantCount:  1,
			reason:     "a SIBLING block does not shadow, so this reports",
		},
		{
			sourceText: "const y: Array<2>; type Array<Y> = Y;",
			wantCount:  0,
			reason:     "a later declaration in the same scope still binds",
		},
		{
			sourceText: "class C { Array: unknown; m(): Array<2> { return null as any; } }",
			wantCount:  1,
			reason:     "a class member is not a variable",
		},
		{
			sourceText: "interface I { Array: unknown; m(): Array<2>; }",
			wantCount:  1,
			reason:     "nor is an interface member",
		},
		{
			sourceText: "type T = { Array: unknown; m(): Array<2> };",
			wantCount:  1,
			reason:     "nor a type literal member",
		},
		{
			sourceText: "try {} catch (Array) { const y: Array<2> = 1 as any; }",
			wantCount:  0,
			reason:     "a catch parameter shadows",
		},
		{
			sourceText: "for (let Array = 0; ; ) { const y: Array<2> = 1 as any; }",
			wantCount:  0,
			reason:     "a for-statement binding shadows",
		},
		{
			sourceText: "function f(Array: unknown) { const y: Array<2> = 1 as any; }",
			wantCount:  0,
			reason:     "a parameter shadows",
		},
		{
			sourceText: "declare const x: any; function f() { const { Array } = x; const y: Array<2> = 1 as any; }",
			wantCount:  0,
			reason:     "an object destructuring binding shadows",
		},
		{
			sourceText: "declare const x: any; function f() { const [Array] = x; const y: Array<2> = 1 as any; }",
			wantCount:  0,
			reason:     "an array destructuring binding shadows",
		},
		{
			sourceText: "declare const x: any; function f() { const y: Array<2> = 1 as any; }",
			wantCount:  1,
			reason:     "the control for the two rows above",
		},
		{
			sourceText: "type ReadonlyArray<Y> = Y; const y: ReadonlyArray<2>;",
			wantCount:  0,
			reason:     "the walk keys on the name, so ReadonlyArray shadows too",
		},
	}
	for index, testCase := range cases {
		test.Run(arrayTypeCaseName(index), func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunGiven(test, ArrayType, arrayTypeFile,
				testCase.sourceText, decodeArrayTypeOptions(test, "{\"default\": \"array\"}"))
			wantIds := make([]string, testCase.wantCount)
			for index := range wantIds {
				wantIds[index] = "errorStringArray"
			}
			rule_testing.ExpectFindings(test, result, wantIds...)
		})
	}
}

// TestArrayTypeDecoderResolvesBothAxes puts the two lines with no upstream counterpart under test.
//
// `default` defaults to `array` rather than to the empty string a Go zero value would give, and
// `readonly` falls back to the resolved `default` rather than to a constant. Both are invisible to
// any fixture that builds the options struct directly, which is why every other test in this file
// routes through the decoder and why this one asserts the decoder's output.
func TestArrayTypeDecoderResolvesBothAxes(test *testing.T) {
	test.Parallel()

	cases := []struct {
		configuration string
		wantDefault   ArrayTypeSetting
		wantReadonly  ArrayTypeSetting
	}{
		{"{}", ArrayTypeArray, ArrayTypeArray},
		{"{\"default\": \"generic\"}", ArrayTypeGeneric, ArrayTypeGeneric},
		{"{\"default\": \"array-simple\"}", ArrayTypeArraySimple, ArrayTypeArraySimple},
		{"{\"default\": \"generic\", \"readonly\": \"array\"}", ArrayTypeGeneric, ArrayTypeArray},
		{"{\"readonly\": \"generic\"}", ArrayTypeArray, ArrayTypeGeneric},
	}
	for index, testCase := range cases {
		test.Run(arrayTypeCaseName(index), func(test *testing.T) {
			test.Parallel()
			decoded, decodeArrayTypeOptionsError := DecodeArrayTypeOptions([]byte(testCase.configuration))
			if decodeArrayTypeOptionsError != nil {
				test.Fatalf("decoding %s: %v", testCase.configuration, decodeArrayTypeOptionsError)
			}
			if decoded.Default != testCase.wantDefault {
				test.Errorf("default resolved to %q, want %q", decoded.Default, testCase.wantDefault)
			}
			if decoded.Readonly != testCase.wantReadonly {
				test.Errorf("readonly resolved to %q, want %q", decoded.Readonly, testCase.wantReadonly)
			}
		})
	}
}

// TestArrayTypeNilOptionsFallsBackToUpstreamDefaults bypasses the decoder entirely.
//
// A rule configured as a bare `"error"` is handed nil, and a bare type assertion on nil yields the
// zero value, which for this rule is two empty settings matching no arm. That shape registers on
// every file and reports nothing while every decoder-routed fixture stays green, which is the exact
// failure this project has shipped before. So the nil path gets its own row rather than being
// covered by implication.
func TestArrayTypeNilOptionsFallsBackToUpstreamDefaults(test *testing.T) {
	test.Parallel()

	// `array` is the default, so the generic spelling reports and the suffix one does not.
	rule_testing.ExpectFindings(test, rule_testing.Run(test, ArrayType, arrayTypeFile,
		"let x: Array<string>;"), "errorStringArray")
	rule_testing.ExpectClean(test, rule_testing.Run(test, ArrayType, arrayTypeFile,
		"let x: string[];"))
}

// TestArrayTypeSurvivesMalformedTypes is a crash fixture.
//
// `ast.SkipTypeParentheses` dereferences its argument on the first loop test, so a nil element type
// reaches it as a panic rather than as a nil result, and error recovery is where a nil element type
// comes from. The walk recovers per file rather than per rule, so one such panic would cost every
// rule that file rather than one finding.
//
// There is no finding to assert; the assertion is that the run completes. Upstream cannot reach
// most of these at all, since its parser rejects what ours recovers from, so asserting a verdict
// would be inventing one.
func TestArrayTypeSurvivesMalformedTypes(test *testing.T) {
	test.Parallel()

	for name, sourceText := range map[string]string{
		"emptyBrackets":   "let x: [];",
		"unclosedGeneric": "let x: Array<;",
		"emptyGeneric":    "let x: Array<>;",
		"strayBracket":    "let x: [;",
		"readonlyNothing": "let x: readonly;",
		"readonlyGeneric": "let x: readonly Array<>;",
		"nestedUnclosed":  "let x: Array<Array<;",
		"parenNothing":    "let x: ()[];",
		"onlyReadonly":    "type T = readonly;",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.RunGiven(test, ArrayType, arrayTypeFile, sourceText,
				decodeArrayTypeOptions(test, "{\"default\": \"generic\"}"))
		})
	}
}

// arrayTypeMessageForTest rebuilds one message from its id and its three interpolations.
//
// The switch exists so a fixture can name the arm it expects by upstream's own id rather than by
// calling one of six Go constructors, which keeps the fixture table readable as the upstream table
// it came from. It is deliberately not a function the rule uses: a test that reached into the rule
// for its expectation would move both sides together under mutation and assert nothing.
func arrayTypeMessageForTest(id string, className string, elementType string, readonlyPrefix string) rule.Message {
	switch id {
	case "errorStringArray":
		return messageArrayTypeArray(className, elementType, readonlyPrefix)
	case "errorStringArrayReadonly":
		return messageArrayTypeArrayReadonly(className, elementType, readonlyPrefix)
	case "errorStringArraySimple":
		return messageArrayTypeArraySimple(className, elementType, readonlyPrefix)
	case "errorStringArraySimpleReadonly":
		return messageArrayTypeArraySimpleReadonly(className, elementType, readonlyPrefix)
	case "errorStringGeneric":
		return messageArrayTypeGeneric(className, elementType, readonlyPrefix)
	case "errorStringGenericSimple":
		return messageArrayTypeGenericSimple(className, elementType, readonlyPrefix)
	}
	return rule.Message{Id: "unknown", Description: "no such message id: " + id}
}

// The decoder reads empty input and `null` as upstream's defaults and each of upstream's three
// spellings as itself, under either key, and refuses a spelling outside them, naming the key and the
// value (#rfbha44). Each refused value used to fall back to the default, so a config naming one loaded
// clean and ran a setting nobody wrote; upstream's schema is an enum and refuses every one at load.
func TestArrayTypeDecoderRefusesWhatUpstreamRefuses(test *testing.T) {
	test.Parallel()

	for _, accepted := range []struct {
		wire               string
		default_, readonly ArrayTypeSetting
	}{
		{"", ArrayTypeArray, ArrayTypeArray},
		{"null", ArrayTypeArray, ArrayTypeArray},
		{`{}`, ArrayTypeArray, ArrayTypeArray},
		{`{"default": "generic"}`, ArrayTypeGeneric, ArrayTypeGeneric},
		{`{"default": "array-simple", "readonly": "array"}`, ArrayTypeArraySimple, ArrayTypeArray},
	} {
		decoded, decodeArrayTypeOptionsError := DecodeArrayTypeOptions([]byte(accepted.wire))
		if decodeArrayTypeOptionsError != nil {
			test.Errorf("%s was refused: %v", accepted.wire, decodeArrayTypeOptionsError)
			continue
		}
		if decoded.Default != accepted.default_ || decoded.Readonly != accepted.readonly {
			test.Errorf(
				"%s decoded to %+v, want %s and %s",
				accepted.wire,
				decoded,
				accepted.default_,
				accepted.readonly,
			)
		}
	}
	for _, refused := range []struct{ wire, named string }{
		{`{"default": "generics"}`, "generics"},
		{`{"default": "array", "readonly": "Array"}`, "Array"},
		{`{"readonly": "simple"}`, "simple"},
		{`"generic"`, "generic"},
	} {
		_, decodeArrayTypeOptionsError := DecodeArrayTypeOptions([]byte(refused.wire))
		if decodeArrayTypeOptionsError == nil {
			test.Errorf("%s decoded; it must be refused", refused.wire)
			continue
		}
		if !strings.Contains(decodeArrayTypeOptionsError.Error(), refused.named) {
			test.Errorf(
				"%s was refused without naming %s: %v",
				refused.wire,
				refused.named,
				decodeArrayTypeOptionsError,
			)
		}
	}
}
