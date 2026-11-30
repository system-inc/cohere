package typescript

import (
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/lint/rule"
	"github.com/system-inc/cohere/internal/lint/testing"
)

// consistentTypeAssertionsFile names the fixture file.
//
// A .ts file, because upstream writes angle-bracket assertions throughout and those are not
// parseable in .tsx at all. The three cases that genuinely need JSX carry their own file name.
const consistentTypeAssertionsFile = "/repository/source/Assertions.ts"

// consistentTypeAssertionsJsxFile is for the three cases whose subject is a JSX attribute.
const consistentTypeAssertionsJsxFile = "/repository/source/Assertions.tsx"

// consistentTypeAssertionsCaseName numbers a row so a failure names which one.
func consistentTypeAssertionsCaseName(index int) string {
	return "case" + strconv.Itoa(index)
}

// asTheAssertionsHarnessWroteIt transforms a fixture the way the harness transforms its input.
//
// rule_testing writes each typed fixture as strings.TrimSpace(contents)+"\n", so both a span
// sliced from the Go literal and an expected fix output are offset from what the rule saw.
func asTheAssertionsHarnessWroteIt(text string) string {
	return strings.TrimSpace(text) + "\n"
}

// applyConsistentTypeAssertionsSuggestion rewrites source with one suggestion's fixes.
//
// The harness has no suggestion support: ExpectFixedSource covers fixes, and a rule offering
// suggestions has nothing that applies them. Thirty-nine of upstream's findings carry two
// suggestions each and the corpus records the exact output of both, so asserting only message ids
// would leave the entire suggestion surface unchecked.
//
// Back to front so an earlier edit cannot move a later one's offsets, which is what the fix pass
// does. These suggestions carry two fixes each, so the ordering is load-bearing here rather than
// incidental.
func applyConsistentTypeAssertionsSuggestion(test *testing.T, source string, suggestion rule.Suggestion) string {
	test.Helper()
	fixes := append([]rule.Fix(nil), suggestion.Fixes...)
	sort.Slice(fixes, func(first, second int) bool {
		return fixes[first].Range.Pos() > fixes[second].Range.Pos()
	})
	edited := source
	for _, fix := range fixes {
		start, end := fix.Range.Pos(), fix.Range.End()
		if start < 0 || end > len(edited) || start > end {
			test.Fatalf("the suggestion proposes an out-of-range edit [%d,%d) over %d bytes",
				start, end, len(edited))
		}
		edited = edited[:start] + fix.Text + edited[end:]
	}
	return edited
}

// decodeConsistentTypeAssertionsOptionsForTest routes a fixture through the rule's own decoder.
//
// The option surface is a discriminated union upstream: `{assertionStyle: "never"}` admits no other
// key, while the two style values that are not never carry two independent literal-assertion
// settings. Nothing but the decoder can tell a port that reads that shape from one that guesses.
func decodeConsistentTypeAssertionsOptionsForTest(test *testing.T, raw string) ConsistentTypeAssertionsOptions {
	test.Helper()
	decoded, decodeConsistentTypeAssertionsOptionsError := DecodeConsistentTypeAssertionsOptions(json.RawMessage(raw))
	if decodeConsistentTypeAssertionsOptionsError != nil {
		test.Fatalf("the decoder refused %s: %v", raw, decodeConsistentTypeAssertionsOptionsError)
	}
	return decoded
}

// runConsistentTypeAssertions runs one case, with or without options.
func runConsistentTypeAssertions(
	test *testing.T,
	fileName string,
	sourceText string,
	options string,
) rule_testing.Result {
	test.Helper()
	if options == "" {
		return rule_testing.RunTyped(test, ConsistentTypeAssertions, fileName, sourceText)
	}
	return rule_testing.RunTypedWithOptions(test, ConsistentTypeAssertions, fileName, sourceText,
		decodeConsistentTypeAssertionsOptionsForTest(test, options))
}

// TestConsistentTypeAssertionsStaysSilentOnUpstreamPassCases is the imported clean corpus, verbatim.
//
// All eighty-five of upstream's passing inputs, extracted from the clone's test file by parsing it
// with the TypeScript compiler rather than by reading it, then byte verified. Every one was replayed
// through the installed 8.x build, one program per case, and all eighty-five reported nothing.
//
// The options travel with each row rather than being set once, because this rule's corpus is mostly
// an option matrix: the same source is valid under one assertion style and invalid under another,
// and the two literal-assertion settings cross that independently.
func TestConsistentTypeAssertionsStaysSilentOnUpstreamPassCases(test *testing.T) {
	test.Parallel()

	cases := []struct {
		sourceText string
		options    string
		fileName   string
	}{
		{
			sourceText: "const x = new Generic<int>() as Foo;",
			options:    "{\"assertionStyle\": \"as\", \"objectLiteralTypeAssertions\": \"allow\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "const x = b as A;",
			options:    "{\"assertionStyle\": \"as\", \"objectLiteralTypeAssertions\": \"allow\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "const x = [1] as readonly number[];",
			options:    "{\"assertionStyle\": \"as\", \"objectLiteralTypeAssertions\": \"allow\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "const x = 'string' as a | b;",
			options:    "{\"assertionStyle\": \"as\", \"objectLiteralTypeAssertions\": \"allow\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "const x = !'string' as A;",
			options:    "{\"assertionStyle\": \"as\", \"objectLiteralTypeAssertions\": \"allow\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "const x = (a as A) + b;",
			options:    "{\"assertionStyle\": \"as\", \"objectLiteralTypeAssertions\": \"allow\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "const x = new Generic<string>() as Foo;",
			options:    "{\"assertionStyle\": \"as\", \"objectLiteralTypeAssertions\": \"allow\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "const x = new (Generic<string> as Foo)();",
			options:    "{\"assertionStyle\": \"as\", \"objectLiteralTypeAssertions\": \"allow\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "const x = new (Generic<string> as Foo)('string');",
			options:    "{\"assertionStyle\": \"as\", \"objectLiteralTypeAssertions\": \"allow\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "const x = () => ({ bar: 5 }) as Foo;",
			options:    "{\"assertionStyle\": \"as\", \"objectLiteralTypeAssertions\": \"allow\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "const x = () => bar as Foo;",
			options:    "{\"assertionStyle\": \"as\", \"objectLiteralTypeAssertions\": \"allow\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "const x = bar<string>`${'baz'}` as Foo;",
			options:    "{\"assertionStyle\": \"as\", \"objectLiteralTypeAssertions\": \"allow\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "const x = { key: 'value' } as const;",
			options:    "{\"assertionStyle\": \"as\", \"objectLiteralTypeAssertions\": \"allow\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "const x = <Foo>new Generic<int>();",
			options:    "{\"assertionStyle\": \"angle-bracket\", \"objectLiteralTypeAssertions\": \"allow\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "const x = <A>b;",
			options:    "{\"assertionStyle\": \"angle-bracket\", \"objectLiteralTypeAssertions\": \"allow\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "const x = <readonly number[]>[1];",
			options:    "{\"assertionStyle\": \"angle-bracket\", \"objectLiteralTypeAssertions\": \"allow\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "const x = <a | b>'string';",
			options:    "{\"assertionStyle\": \"angle-bracket\", \"objectLiteralTypeAssertions\": \"allow\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "const x = <A>!'string';",
			options:    "{\"assertionStyle\": \"angle-bracket\", \"objectLiteralTypeAssertions\": \"allow\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "const x = <A>a + b;",
			options:    "{\"assertionStyle\": \"angle-bracket\", \"objectLiteralTypeAssertions\": \"allow\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "const x = <Foo>new Generic<string>();",
			options:    "{\"assertionStyle\": \"angle-bracket\", \"objectLiteralTypeAssertions\": \"allow\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "const x = new (<Foo>Generic<string>)();",
			options:    "{\"assertionStyle\": \"angle-bracket\", \"objectLiteralTypeAssertions\": \"allow\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "const x = new (<Foo>Generic<string>)('string');",
			options:    "{\"assertionStyle\": \"angle-bracket\", \"objectLiteralTypeAssertions\": \"allow\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "const x = () => <Foo>{ bar: 5 };",
			options:    "{\"assertionStyle\": \"angle-bracket\", \"objectLiteralTypeAssertions\": \"allow\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "const x = () => <Foo>bar;",
			options:    "{\"assertionStyle\": \"angle-bracket\", \"objectLiteralTypeAssertions\": \"allow\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "const x = <Foo>bar<string>`${'baz'}`;",
			options:    "{\"assertionStyle\": \"angle-bracket\", \"objectLiteralTypeAssertions\": \"allow\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "const x = <const>{ key: 'value' };",
			options:    "{\"assertionStyle\": \"angle-bracket\", \"objectLiteralTypeAssertions\": \"allow\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "const x = {} as Foo<int>;",
			options:    "{\"assertionStyle\": \"as\", \"objectLiteralTypeAssertions\": \"allow\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "const x = {} as a | b;",
			options:    "{\"assertionStyle\": \"as\", \"objectLiteralTypeAssertions\": \"allow\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "const x = ({} as A) + b;",
			options:    "{\"assertionStyle\": \"as\", \"objectLiteralTypeAssertions\": \"allow\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "print({ bar: 5 } as Foo);",
			options:    "{\"assertionStyle\": \"as\", \"objectLiteralTypeAssertions\": \"allow\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "new print({ bar: 5 } as Foo);",
			options:    "{\"assertionStyle\": \"as\", \"objectLiteralTypeAssertions\": \"allow\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "\nfunction foo() {\n  throw { bar: 5 } as Foo;\n}\n      ",
			options:    "{\"assertionStyle\": \"as\", \"objectLiteralTypeAssertions\": \"allow\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "function b(x = {} as Foo.Bar) {}",
			options:    "{\"assertionStyle\": \"as\", \"objectLiteralTypeAssertions\": \"allow\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "function c(x = {} as Foo) {}",
			options:    "{\"assertionStyle\": \"as\", \"objectLiteralTypeAssertions\": \"allow\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "print?.({ bar: 5 } as Foo);",
			options:    "{\"assertionStyle\": \"as\", \"objectLiteralTypeAssertions\": \"allow\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "print?.call({ bar: 5 } as Foo);",
			options:    "{\"assertionStyle\": \"as\", \"objectLiteralTypeAssertions\": \"allow\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "print`${{ bar: 5 } as Foo}`;",
			options:    "{\"assertionStyle\": \"as\", \"objectLiteralTypeAssertions\": \"allow\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "const x = <Foo<int>>{};",
			options:    "{\"assertionStyle\": \"angle-bracket\", \"objectLiteralTypeAssertions\": \"allow\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "const x = <a | b>{};",
			options:    "{\"assertionStyle\": \"angle-bracket\", \"objectLiteralTypeAssertions\": \"allow\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "const x = <A>{} + b;",
			options:    "{\"assertionStyle\": \"angle-bracket\", \"objectLiteralTypeAssertions\": \"allow\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "print(<Foo>{ bar: 5 });",
			options:    "{\"assertionStyle\": \"angle-bracket\", \"objectLiteralTypeAssertions\": \"allow\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "new print(<Foo>{ bar: 5 });",
			options:    "{\"assertionStyle\": \"angle-bracket\", \"objectLiteralTypeAssertions\": \"allow\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "\nfunction foo() {\n  throw <Foo>{ bar: 5 };\n}\n      ",
			options:    "{\"assertionStyle\": \"angle-bracket\", \"objectLiteralTypeAssertions\": \"allow\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "print?.(<Foo>{ bar: 5 });",
			options:    "{\"assertionStyle\": \"angle-bracket\", \"objectLiteralTypeAssertions\": \"allow\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "print?.call(<Foo>{ bar: 5 });",
			options:    "{\"assertionStyle\": \"angle-bracket\", \"objectLiteralTypeAssertions\": \"allow\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "print`${<Foo>{ bar: 5 }}`;",
			options:    "{\"assertionStyle\": \"angle-bracket\", \"objectLiteralTypeAssertions\": \"allow\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "print({ bar: 5 } as Foo);",
			options:    "{\"assertionStyle\": \"as\", \"objectLiteralTypeAssertions\": \"allow-as-parameter\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "new print({ bar: 5 } as Foo);",
			options:    "{\"assertionStyle\": \"as\", \"objectLiteralTypeAssertions\": \"allow-as-parameter\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "\nfunction foo() {\n  throw { bar: 5 } as Foo;\n}\n      ",
			options:    "{\"assertionStyle\": \"as\", \"objectLiteralTypeAssertions\": \"allow-as-parameter\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "function b(x = {} as Foo.Bar) {}",
			options:    "{\"assertionStyle\": \"as\", \"objectLiteralTypeAssertions\": \"allow-as-parameter\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "function c(x = {} as Foo) {}",
			options:    "{\"assertionStyle\": \"as\", \"objectLiteralTypeAssertions\": \"allow-as-parameter\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "print?.({ bar: 5 } as Foo);",
			options:    "{\"assertionStyle\": \"as\", \"objectLiteralTypeAssertions\": \"allow-as-parameter\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "print?.call({ bar: 5 } as Foo);",
			options:    "{\"assertionStyle\": \"as\", \"objectLiteralTypeAssertions\": \"allow-as-parameter\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "print`${{ bar: 5 } as Foo}`;",
			options:    "{\"assertionStyle\": \"as\", \"objectLiteralTypeAssertions\": \"allow-as-parameter\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "print(<Foo>{ bar: 5 });",
			options:    "{\"assertionStyle\": \"angle-bracket\", \"objectLiteralTypeAssertions\": \"allow-as-parameter\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "new print(<Foo>{ bar: 5 });",
			options:    "{\"assertionStyle\": \"angle-bracket\", \"objectLiteralTypeAssertions\": \"allow-as-parameter\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "\nfunction foo() {\n  throw <Foo>{ bar: 5 };\n}\n      ",
			options:    "{\"assertionStyle\": \"angle-bracket\", \"objectLiteralTypeAssertions\": \"allow-as-parameter\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "print?.(<Foo>{ bar: 5 });",
			options:    "{\"assertionStyle\": \"angle-bracket\", \"objectLiteralTypeAssertions\": \"allow-as-parameter\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "print?.call(<Foo>{ bar: 5 });",
			options:    "{\"assertionStyle\": \"angle-bracket\", \"objectLiteralTypeAssertions\": \"allow-as-parameter\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "print`${<Foo>{ bar: 5 }}`;",
			options:    "{\"assertionStyle\": \"angle-bracket\", \"objectLiteralTypeAssertions\": \"allow-as-parameter\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "const x = [] as string[];",
			options:    "{\"assertionStyle\": \"as\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "const x = ['a'] as Array<string>;",
			options:    "{\"assertionStyle\": \"as\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "const x = <string[]>[];",
			options:    "{\"assertionStyle\": \"angle-bracket\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "const x = <Array<string>>[];",
			options:    "{\"assertionStyle\": \"angle-bracket\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "print([5] as Foo);",
			options:    "{\"arrayLiteralTypeAssertions\": \"allow-as-parameter\", \"assertionStyle\": \"as\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "\nfunction foo() {\n  throw [5] as Foo;\n}\n      ",
			options:    "{\"arrayLiteralTypeAssertions\": \"allow-as-parameter\", \"assertionStyle\": \"as\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "function b(x = [5] as Foo.Bar) {}",
			options:    "{\"arrayLiteralTypeAssertions\": \"allow-as-parameter\", \"assertionStyle\": \"as\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "print?.([5] as Foo);",
			options:    "{\"arrayLiteralTypeAssertions\": \"allow-as-parameter\", \"assertionStyle\": \"as\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "print?.call([5] as Foo);",
			options:    "{\"arrayLiteralTypeAssertions\": \"allow-as-parameter\", \"assertionStyle\": \"as\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "print`${[5] as Foo}`;",
			options:    "{\"arrayLiteralTypeAssertions\": \"allow-as-parameter\", \"assertionStyle\": \"as\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "new Print([5] as Foo);",
			options:    "{\"arrayLiteralTypeAssertions\": \"allow-as-parameter\", \"assertionStyle\": \"as\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "const bar = <Foo style={[5] as Bar} />;",
			options:    "{\"arrayLiteralTypeAssertions\": \"allow-as-parameter\", \"assertionStyle\": \"as\"}",
			fileName:   consistentTypeAssertionsJsxFile,
		},
		{
			sourceText: "print(<Foo>[5]);",
			options:    "{\"arrayLiteralTypeAssertions\": \"allow-as-parameter\", \"assertionStyle\": \"angle-bracket\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "\nfunction foo() {\n  throw <Foo>[5];\n}\n      ",
			options:    "{\"arrayLiteralTypeAssertions\": \"allow-as-parameter\", \"assertionStyle\": \"angle-bracket\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "function b(x = <Foo.Bar>[5]) {}",
			options:    "{\"arrayLiteralTypeAssertions\": \"allow-as-parameter\", \"assertionStyle\": \"angle-bracket\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "print?.(<Foo>[5]);",
			options:    "{\"arrayLiteralTypeAssertions\": \"allow-as-parameter\", \"assertionStyle\": \"angle-bracket\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "print?.call(<Foo>[5]);",
			options:    "{\"arrayLiteralTypeAssertions\": \"allow-as-parameter\", \"assertionStyle\": \"angle-bracket\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "print`${<Foo>[5]}`;",
			options:    "{\"arrayLiteralTypeAssertions\": \"allow-as-parameter\", \"assertionStyle\": \"angle-bracket\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "new Print(<Foo>[5]);",
			options:    "{\"arrayLiteralTypeAssertions\": \"allow-as-parameter\", \"assertionStyle\": \"angle-bracket\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "const x = <const>[1];",
			options:    "{\"assertionStyle\": \"never\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "const x = [1] as const;",
			options:    "{\"assertionStyle\": \"never\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "const bar = <Foo style={{ bar: 5 } as Bar} />;",
			options:    "{\"assertionStyle\": \"as\", \"objectLiteralTypeAssertions\": \"allow-as-parameter\"}",
			fileName:   consistentTypeAssertionsJsxFile,
		},
		{sourceText: "123;", options: "", fileName: consistentTypeAssertionsFile},
		{
			sourceText: "\nconst x = { key: 'value' } as any;\n      ",
			options:    "{\"assertionStyle\": \"as\", \"objectLiteralTypeAssertions\": \"never\"}",
			fileName:   consistentTypeAssertionsFile,
		},
		{
			sourceText: "\nconst x = { key: 'value' } as unknown;\n      ",
			options:    "{\"assertionStyle\": \"as\", \"objectLiteralTypeAssertions\": \"never\"}",
			fileName:   consistentTypeAssertionsFile,
		},
	}
	for index, testCase := range cases {
		test.Run(consistentTypeAssertionsCaseName(index), func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runConsistentTypeAssertions(test, testCase.fileName,
				testCase.sourceText, testCase.options))
		})
	}
}

// TestConsistentTypeAssertionsOnPrecedenceShapesUpstreamsCorpusDoesNotWrite covers the fixer
// decisions the imported corpus cannot separate.
//
// This rule's repair is applied unattended and it decides parenthesization by comparing operator
// precedences, so a wrong comparison writes code that means something else. Upstream's 186 cases
// exercise the fixer well but never nest two assertions, so the strict greater-than can be relaxed
// to greater-or-equal and every one of them still passes.
//
// Every verdict and every repair below was measured against the installed 8.x build on that exact
// source, one program per case.
//
// The nested-assertion case is asserted separately, in the test below this one, because two
// assertions on one expression produce two overlapping fixes and the harness refuses to apply
// overlapping edits rather than guessing which wins. That refusal is right: the fix pass has an
// overlap policy and a fixture reimplementing it would assert a result the real pipeline never
// produces. So that case is pinned on the fix text it proposes instead.
func TestConsistentTypeAssertionsOnPrecedenceShapesUpstreamsCorpusDoesNotWrite(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		why        string
		sourceText string
		wantIds    []string
		wantFixed  string
	}{
		{
			name:       "angle-bracket-inside-an-as",
			why:        "an angle-bracket assertion whose PARENT is an `as` assertion, so the fix's own precedence equals its parent's. Upstream wraps, which is what makes the comparison a strict greater-than rather than greater-or-equal: at equal precedence associativity decides and the fixer cannot know it is safe. Nothing in upstream's 186 cases puts one assertion directly inside another, so relaxing the comparison survives all of them",
			sourceText: "declare const foo: any;\ndeclare const bar: any;\nconst x = <Foo>foo as Bar;\n",
			wantIds:    []string{"as"},
			wantFixed:  "declare const foo: any;\ndeclare const bar: any;\nconst x = (foo as Foo) as Bar;\n",
		},
		{
			name:       "satisfies-operand",
			why:        "a satisfies expression as the operand, which sits at the same precedence and wraps for the same reason",
			sourceText: "declare const foo: any;\ndeclare const bar: any;\ndeclare const Generic: any;\nconst x = <Foo>(foo satisfies Bar);\n",
			wantIds:    []string{"as"},
			wantFixed:  "declare const foo: any;\ndeclare const bar: any;\ndeclare const Generic: any;\nconst x = (foo satisfies Bar) as Foo;\n",
		},
		{
			name:       "new-without-arguments",
			why:        "a `new` parent written WITHOUT arguments, which binds differently from one with them and is the reason the fixer passes a flag rather than defaulting it",
			sourceText: "declare const foo: any;\ndeclare const bar: any;\ndeclare const Generic: any;\nconst x = new (<Foo>Generic)();\n",
			wantIds:    []string{"as"},
			wantFixed:  "declare const foo: any;\ndeclare const bar: any;\ndeclare const Generic: any;\nconst x = new (Generic as Foo)();\n",
		},
		{
			name:       "new-with-arguments",
			why:        "the same parent WITH an argument, kept beside the row above so the flag is measured in both directions",
			sourceText: "declare const foo: any;\ndeclare const bar: any;\ndeclare const Generic: any;\nconst x = new (<Foo>Generic)('s');\n",
			wantIds:    []string{"as"},
			wantFixed:  "declare const foo: any;\ndeclare const bar: any;\ndeclare const Generic: any;\nconst x = new (Generic as Foo)('s');\n",
		},
	}
	const options = `{"assertionStyle": "as"}`
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runConsistentTypeAssertions(test, consistentTypeAssertionsFile,
				testCase.sourceText, options)
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)
			rule_testing.ExpectFixedSource(test, result,
				asTheAssertionsHarnessWroteIt(testCase.wantFixed))
		})
	}
}

// TestConsistentTypeAssertionsDecoderReadsUpstreamsUnion pins the three defaults that are not zero
// values.
//
// Every one of this rule's defaults is a non-zero value, so a decoder handing back a zero struct
// gives an assertion style matching no branch and the rule reports nothing at all. That is the
// failure mode this whole file would otherwise pass through silently, since every fixture above
// names its options explicitly.
func TestConsistentTypeAssertionsDecoderReadsUpstreamsUnion(test *testing.T) {
	test.Parallel()

	cases := []struct {
		raw  string
		want ConsistentTypeAssertionsOptions
	}{
		{raw: `{}`, want: DefaultConsistentTypeAssertionsSettings()},
		{
			raw: `{"assertionStyle": "never"}`,
			want: ConsistentTypeAssertionsOptions{
				AssertionStyle:             ConsistentTypeAssertionsNever,
				ObjectLiteralTypeAssertion: ConsistentTypeAssertionsAllow,
				ArrayLiteralTypeAssertion:  ConsistentTypeAssertionsAllow,
			},
		},
		{
			raw: `{"assertionStyle": "angle-bracket", "objectLiteralTypeAssertions": "never"}`,
			want: ConsistentTypeAssertionsOptions{
				AssertionStyle:             ConsistentTypeAssertionsAngleBracket,
				ObjectLiteralTypeAssertion: ConsistentTypeAssertionsNeverLiteral,
				ArrayLiteralTypeAssertion:  ConsistentTypeAssertionsAllow,
			},
		},
		{
			// A value outside upstream's enum is a configuration error ESLint refuses before the
			// rule runs, so it falls back to the default rather than to a zero value, which would
			// silently turn the rule off.
			raw:  `{"assertionStyle": "bogus"}`,
			want: DefaultConsistentTypeAssertionsSettings(),
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.raw, func(test *testing.T) {
			test.Parallel()
			decoded := decodeConsistentTypeAssertionsOptionsForTest(test, testCase.raw)
			if decoded != testCase.want {
				test.Errorf("decoded to %+v, wanted %+v", decoded, testCase.want)
			}
		})
	}
}

// TestConsistentTypeAssertionsFallsBackWhenHandedNilOptions covers a bare severity configuration.
//
// A rule named as "error" with no object is handed nil, and the fallback is the only thing between
// that and an empty assertion style that matches no branch.
func TestConsistentTypeAssertionsFallsBackWhenHandedNilOptions(test *testing.T) {
	test.Parallel()

	result := rule_testing.RunTyped(test, ConsistentTypeAssertions,
		consistentTypeAssertionsFile, "declare const foo: any;\nconst x = <Foo>foo;\n")
	rule_testing.ExpectFindings(test, result, "as")
}

// TestConsistentTypeAssertionsWrapsAnOperandOfEqualPrecedence pins the one comparison the imported
// corpus cannot separate, at the layer that decides it.
//
// An assertion whose operand is another assertion puts the two at equal precedence, and upstream
// wraps: measured, `<Foo><Bar>foo` fixes to `(foo as Bar) as Foo`. That is what makes the comparison
// a strict greater-than rather than greater-or-equal, and relaxing it survives all 186 imported
// cases because none of them nests two assertions.
//
// It cannot go through ExpectFixedSource: the two findings propose overlapping edits, and the
// harness refuses those rather than guessing which wins. That refusal is right, and upstream reaches
// its final text by running the fixer repeatedly rather than by resolving the overlap in one pass.
//
// So the assertion is on what each finding proposes, which is the layer this rule decides. The inner
// assertion is wrapped because its parent is the outer one, at equal precedence: that is the
// comparison under test. The outer one is not wrapped, because its own parent is a declarator.
func TestConsistentTypeAssertionsWrapsAnOperandOfEqualPrecedence(test *testing.T) {
	test.Parallel()

	const sourceText = "declare const foo: any;\nconst x = <Foo><Bar>foo;\n"
	result := runConsistentTypeAssertions(test, consistentTypeAssertionsFile, sourceText,
		`{"assertionStyle": "as"}`)
	rule_testing.ExpectFindings(test, result, "as", "as")

	written := asTheAssertionsHarnessWroteIt(sourceText)
	wanted := map[string]string{
		// The outer assertion, whose operand text is the inner assertion as still written.
		"<Foo><Bar>foo": "<Bar>foo as Foo",
		// The inner one, wrapped because its parent is an assertion of equal precedence. Relaxing
		// the comparison to greater-or-equal drops these parentheses, and nothing else notices.
		"<Bar>foo": "(foo as Bar)",
	}
	if len(result.Diagnostics) != 2 {
		test.Fatalf("wanted two findings, got %d", len(result.Diagnostics))
	}
	for _, diagnostic := range result.Diagnostics {
		span := written[diagnostic.Range.Pos():diagnostic.Range.End()]
		wantText, known := wanted[span]
		if !known {
			test.Fatalf("a finding points at %q, which is neither assertion", span)
		}
		if len(diagnostic.Fixes) != 1 {
			test.Fatalf("the finding at %q proposes %d fixes, wanted one", span, len(diagnostic.Fixes))
		}
		if diagnostic.Fixes[0].Text != wantText {
			test.Errorf("the fix for %q writes %q, wanted %q", span, diagnostic.Fixes[0].Text, wantText)
		}
	}
}

// TestConsistentTypeAssertionsOnSuggestionAndTemplateShapes covers two guards the imported corpus
// tests only on one side.
//
// The annotation suggestion is offered only when the declarator has no annotation of its own, and
// every one of upstream's suggestion-bearing cases has an unannotated declarator, so dropping that
// guard survives all 186 and then offers a repair that writes two types onto one binding.
//
// The parameter-position exemption treats a tagged template as a parameter and an untagged one as
// an ordinary expression, and upstream writes only the tagged form.
//
// Measured against the installed 8.x build, one program per case, suggestions included.
func TestConsistentTypeAssertionsOnSuggestionAndTemplateShapes(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name            string
		why             string
		sourceText      string
		options         string
		wantIds         []string
		wantSuggestions []string
	}{
		{
			name:            "declarator-with-annotation",
			why:             "a declarator that ALREADY carries an annotation, which is offered only the satisfies suggestion. Adding the annotation one would produce two types on the same binding, and upstream guards on exactly that; every case in its corpus with suggestions has an unannotated declarator, so dropping the guard survives all 186",
			sourceText:      "declare type Foo = {};\nconst x: Foo = {} as Foo;\n",
			options:         "{\"assertionStyle\": \"as\", \"objectLiteralTypeAssertions\": \"never\"}",
			wantIds:         []string{"unexpectedObjectTypeAssertion"},
			wantSuggestions: []string{"replaceObjectTypeAssertionWithSatisfies"},
		},
		{
			name:       "declarator-without-annotation",
			why:        "the unannotated half, offered both suggestions, kept beside the row above so the guard is measured in both directions",
			sourceText: "declare type Foo = {};\nconst x = {} as Foo;\n",
			options:    "{\"assertionStyle\": \"as\", \"objectLiteralTypeAssertions\": \"never\"}",
			wantIds:    []string{"unexpectedObjectTypeAssertion"},
			wantSuggestions: []string{
				"replaceObjectTypeAssertionWithAnnotation",
				"replaceObjectTypeAssertionWithSatisfies",
			},
		},
		{
			name:            "untagged-template",
			why:             "an assertion inside an UNTAGGED template, which reports under allow-as-parameter: an untagged template coerces its interpolation, so an annotation would still be checkable there and the position is not a parameter",
			sourceText:      "declare type Foo = {};\nconst x = `${{} as Foo}`;\n",
			options:         "{\"assertionStyle\": \"as\", \"objectLiteralTypeAssertions\": \"allow-as-parameter\"}",
			wantIds:         []string{"unexpectedObjectTypeAssertion"},
			wantSuggestions: []string{"replaceObjectTypeAssertionWithSatisfies"},
		},
		{
			name:            "tagged-template",
			why:             "the tagged form, which is exempt. The pair is what pins the tagged requirement, and upstream's corpus writes only one of the two",
			sourceText:      "declare type Foo = {};\ndeclare function tag(s: any, ...v: any[]): string;\nconst x = tag`${{} as Foo}`;\n",
			options:         "{\"assertionStyle\": \"as\", \"objectLiteralTypeAssertions\": \"allow-as-parameter\"}",
			wantIds:         []string{},
			wantSuggestions: []string{},
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runConsistentTypeAssertions(test, consistentTypeAssertionsFile,
				testCase.sourceText, testCase.options)
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)
			var offered []string
			for _, diagnostic := range result.Diagnostics {
				for _, suggestion := range diagnostic.Suggestions {
					offered = append(offered, suggestion.Message.Id)
				}
			}
			if len(offered) != len(testCase.wantSuggestions) {
				test.Fatalf("offered %v suggestions, wanted %v (%s)",
					offered, testCase.wantSuggestions, testCase.why)
			}
			for index, wanted := range testCase.wantSuggestions {
				if offered[index] != wanted {
					test.Errorf("suggestion %d is %q, wanted %q (%s)",
						index, offered[index], wanted, testCase.why)
				}
			}
		})
	}
}
