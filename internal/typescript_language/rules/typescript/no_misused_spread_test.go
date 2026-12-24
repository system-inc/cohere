package typescript

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// The corpus for no-misused-spread, taken verbatim from upstream's own tester.
//
// Extracted by parsing the upstream test file with the TypeScript compiler and serialising each
// string through a JSON encoder, so nothing was retyped or passed through a shell, then byte-compared
// against the source with a control asserted absent: all 131 cases match, one of them under the
// backtick escaping a template literal requires.
//
// The whole corpus was driven through the installed rule at 8.67.0 on a real type graph, honouring
// each case's own options and giving the nine JSX cases a .tsx filename. It agreed with upstream's
// recorded expectations on all 131 inputs and reproduced all 21 recorded suggestion outputs, so the
// oracle used to settle the questions below is pinned against the corpus rather than trusted.
//
// One upstream case is absent below and it is a harness fact rather than a rule fact. See
// TestNoMisusedSpreadCaseThatCannotBeExpressedHere.
const (
	noMisusedSpreadFile    = "file.ts"
	noMisusedSpreadJsxFile = "file.tsx"
)

// TestNoMisusedSpreadStaysSilent is upstream's valid list, each under its own options.
func TestNoMisusedSpreadStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		fileName   string
		sourceText string
		options    rule.Given[NoMisusedSpreadOptions]
	}{
		{"upstream valid 0", "file.ts", "const a = [...[1, 2, 3]];", rule.Given[NoMisusedSpreadOptions]{}},
		{"upstream valid 1", "file.ts", "const a = [...([1, 2, 3] as const)];", rule.Given[NoMisusedSpreadOptions]{}},
		{
			"upstream valid 2",
			"file.ts",
			"\ndeclare const data: any;\nconst a = [...data];\n    ",
			rule.Given[NoMisusedSpreadOptions]{},
		},
		{
			"upstream valid 3",
			"file.ts",
			"\ndeclare const data: unknown;\nconst a = [...data];\n    ",
			rule.Given[NoMisusedSpreadOptions]{},
		},
		{
			"upstream valid 4",
			"file.ts",
			"\nconst a = [1, 2, 3];\nconst b = [...a];\n    ",
			rule.Given[NoMisusedSpreadOptions]{},
		},
		{
			"upstream valid 5",
			"file.ts",
			"\nconst a = [1, 2, 3] as const;\nconst b = [...a];\n    ",
			rule.Given[NoMisusedSpreadOptions]{},
		},
		{
			"upstream valid 6",
			"file.ts",
			"\ndeclare function getArray(): number[];\nconst a = [...getArray()];\n    ",
			rule.Given[NoMisusedSpreadOptions]{},
		},
		{
			"upstream valid 7",
			"file.ts",
			"\ndeclare function getTuple(): readonly number[];\nconst a = [...getTuple()];\n    ",
			rule.Given[NoMisusedSpreadOptions]{},
		},
		{
			"upstream valid 8",
			"file.ts",
			"\nconst iterator = {\n  *[Symbol.iterator]() {\n    yield 1;\n    yield 2;\n    yield 3;\n  },\n};\n\nconst a = [...iterator];\n    ",
			rule.Given[NoMisusedSpreadOptions]{},
		},
		{
			"upstream valid 9",
			"file.ts",
			"\ndeclare const data: Iterable<number> | number[];\n\nconst a = [...data];\n    ",
			rule.Given[NoMisusedSpreadOptions]{},
		},
		{
			"upstream valid 10",
			"file.ts",
			"\ndeclare const data: Iterable<number> & number[];\n\nconst a = [...data];\n    ",
			rule.Given[NoMisusedSpreadOptions]{},
		},
		{
			"upstream valid 11",
			"file.ts",
			"\ndeclare function getIterable(): Iterable<number>;\n\nconst a = [...getIterable()];\n    ",
			rule.Given[NoMisusedSpreadOptions]{},
		},
		{
			"upstream valid 12",
			"file.ts",
			"\ndeclare const data: Uint8Array;\n\nconst a = [...data];\n    ",
			rule.Given[NoMisusedSpreadOptions]{},
		},
		{
			"upstream valid 13",
			"file.ts",
			"\ndeclare const data: TypedArray;\n\nconst a = [...data];\n    ",
			rule.Given[NoMisusedSpreadOptions]{},
		},
		{"upstream valid 14", "file.ts", "const o = { ...{ a: 1, b: 2 } };", rule.Given[NoMisusedSpreadOptions]{}},
		{
			"upstream valid 15",
			"file.ts",
			"const o = { ...({ a: 1, b: 2 } as const) };",
			rule.Given[NoMisusedSpreadOptions]{},
		},
		{
			"upstream valid 16",
			"file.ts",
			"\ndeclare const obj: any;\n\nconst o = { ...obj };\n    ",
			rule.Given[NoMisusedSpreadOptions]{},
		},
		{
			"upstream valid 17",
			"file.ts",
			"\ndeclare const obj: { a: number; b: number } | any;\n\nconst o = { ...obj };\n    ",
			rule.Given[NoMisusedSpreadOptions]{},
		},
		{
			"upstream valid 18",
			"file.ts",
			"\ndeclare const obj: { a: number; b: number } & any;\n\nconst o = { ...obj };\n    ",
			rule.Given[NoMisusedSpreadOptions]{},
		},
		{
			"upstream valid 19",
			"file.ts",
			"\nconst obj = { a: 1, b: 2 };\nconst o = { ...obj };\n    ",
			rule.Given[NoMisusedSpreadOptions]{},
		},
		{
			"upstream valid 20",
			"file.ts",
			"\ndeclare const obj: { a: number; b: number };\nconst o = { ...obj };\n    ",
			rule.Given[NoMisusedSpreadOptions]{},
		},
		{
			"upstream valid 21",
			"file.ts",
			"\ndeclare function getObject(): { a: number; b: number };\nconst o = { ...getObject() };\n    ",
			rule.Given[NoMisusedSpreadOptions]{},
		},
		{
			"upstream valid 22",
			"file.ts",
			"\nfunction f() {}\n\nf.prop = 1;\n\nconst o = { ...f };\n    ",
			rule.Given[NoMisusedSpreadOptions]{},
		},
		{
			"upstream valid 23",
			"file.ts",
			"\nconst f = () => {};\n\nf.prop = 1;\n\nconst o = { ...f };\n    ",
			rule.Given[NoMisusedSpreadOptions]{},
		},
		{
			"upstream valid 24",
			"file.ts",
			"\nfunction* generator() {}\n\ngenerator.prop = 1;\n\nconst o = { ...generator };\n    ",
			rule.Given[NoMisusedSpreadOptions]{},
		},
		{
			"upstream valid 25",
			"file.ts",
			"\ndeclare const promiseLike: PromiseLike<number>;\n\nconst o = { ...promiseLike };\n    ",
			rule.Given[NoMisusedSpreadOptions]{},
		},
		{
			"upstream valid 26",
			"file.tsx",
			"\nconst obj = { a: 1, b: 2 };\nconst o = <div {...x} />;\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
		},
		{
			"upstream valid 27",
			"file.tsx",
			"\ndeclare const obj: { a: number; b: number } | any;\nconst o = <div {...x} />;\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
		},
		{
			"upstream valid 28",
			"file.ts",
			"\nconst promise = new Promise(() => {});\nconst o = { ...promise };\n      ",
			rule.Configured(NoMisusedSpreadOptions{AllowInline: []string{"Promise"}}),
		},
		{
			"upstream valid 29",
			"file.ts",
			"\ninterface A {}\n\ndeclare const a: A;\n\nconst o = { ...a };\n    ",
			rule.Given[NoMisusedSpreadOptions]{},
		},
		{"upstream valid 30", "file.ts", "\nconst o = { ...'test' };\n    ", rule.Given[NoMisusedSpreadOptions]{}},
		{
			"upstream valid 31",
			"file.ts",
			"\nconst str: string = 'test';\nconst a = [...str];\n      ",
			rule.Configured(NoMisusedSpreadOptions{AllowInline: []string{"string"}}),
		},
		{
			"upstream valid 32",
			"file.ts",
			"\nfunction f() {}\n\nconst a = { ...f };\n      ",
			rule.Configured(NoMisusedSpreadOptions{AllowInline: []string{"f"}}),
		},
		{
			"upstream valid 33",
			"file.ts",
			"\ndeclare const iterator: Iterable<string>;\n\nconst a = { ...iterator };\n      ",
			rule.Configured(NoMisusedSpreadOptions{
				Allow: []type_checking.TypeOrValueSpecifier{
					{From: type_checking.TypeOrValueSpecifierFromLib, Name: []string{"Iterable"}},
				},
			}),
		},
		{
			"upstream valid 34",
			"file.ts",
			"\ntype BrandedString = string & { __brand: 'safe' };\n\ndeclare const brandedString: BrandedString;\n\nconst spreadBrandedString = [...brandedString];\n      ",
			rule.Configured(NoMisusedSpreadOptions{Allow: []type_checking.TypeOrValueSpecifier{
				{From: type_checking.TypeOrValueSpecifierFromFile, Name: []string{"BrandedString"}},
			}}),
		},
		{
			"upstream valid 35",
			"file.ts",
			"\ntype CustomIterable = {\n  [Symbol.iterator]: () => Generator<string>;\n};\n\ndeclare const iterator: CustomIterable;\n\nconst a = { ...iterator };\n      ",
			rule.Configured(NoMisusedSpreadOptions{AllowInline: []string{"CustomIterable"}}),
		},
		{
			"upstream valid 36",
			"file.ts",
			"\ntype CustomIterable = {\n  [Symbol.iterator]: () => string;\n};\n\ndeclare const iterator: CustomIterable;\n\nconst a = { ...iterator };\n      ",
			rule.Configured(NoMisusedSpreadOptions{Allow: []type_checking.TypeOrValueSpecifier{
				{From: type_checking.TypeOrValueSpecifierFromFile, Name: []string{"CustomIterable"}},
			}}),
		},
		{
			"upstream valid 37",
			"file.ts",
			"\ndeclare module 'module' {\n  export type CustomIterable = {\n    [Symbol.iterator]: () => string;\n  };\n}\n\nimport { CustomIterable } from 'module';\n\ndeclare const iterator: CustomIterable;\n\nconst a = { ...iterator };\n      ",
			rule.Configured(NoMisusedSpreadOptions{Allow: []type_checking.TypeOrValueSpecifier{{
				From:    type_checking.TypeOrValueSpecifierFromPackage,
				Name:    []string{"CustomIterable"},
				Package: "module",
			}}}),
		},
		{
			"upstream valid 38",
			"file.ts",
			"\nclass A {\n  a = 1;\n}\n\nconst a = new A();\n\nconst o = { ...a };\n      ",
			rule.Configured(NoMisusedSpreadOptions{AllowInline: []string{"A"}}),
		},
		{
			"upstream valid 39",
			"file.ts",
			"\nconst a = {\n  ...class A {\n    static value = 1;\n  },\n};\n      ",
			rule.Configured(NoMisusedSpreadOptions{AllowInline: []string{"A"}}),
		}}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedGiven(
				test,
				NoMisusedSpread,
				testCase.fileName,
				testCase.sourceText,
				testCase.options,
			)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// TestNoMisusedSpreadFires is upstream's invalid list, with the ids it records per case and, where
// upstream records them, the span a finding covers and the output of a suggested repair. The last
// row is not upstream's and says why at its line.
//
// Upstream invalid 0 through 13 are absent: they are the string branch, which cohere drops on
// purpose, and they sit in TestNoMisusedSpreadLeavesStringSpreadAlone as must-stay-silent rows.
//
// Seven of the rule's nine message ids are finding ids; the other two are the suggestion ids, which
// no finding carries and which wantSuggestionId asserts instead.
//
// The ordering of the object cascade is what most of these rows really pin. A Map is iterable, an
// array is iterable, and a class instance can be, so several of these inputs satisfy two arms at
// once and the id recorded is the one the earlier arm produces.
//
// wantSpans says where each finding points, which no id assertion can see. The span is the whole
// spread, including the three dots, rather than the argument. The JSX rows are the sharper half:
// there the span includes the surrounding braces, so `{...A}` and not `...A` and not `A`, which pins
// that a JSX spread attribute is reported as its own node rather than being routed through the
// object-literal shape it otherwise behaves like. Ten of upstream's rows carry one, taken from its
// recorded columns, and TestCohereAgreesWithEsLintsCorpora holds every other row's span by offset.
//
// wantSuggestionId and wantOutput apply a suggested repair and compare the whole rewritten file
// against the output upstream records for it. Every repair this rule offers is a suggestion, which
// the fix pass never applies unattended, so ExpectFixedSource cannot be used and the applier is the
// one await-thenable already needed. TestCohereAgreesWithEsLintsCorpora holds upstream's suggestion
// rows to their ids and outputs, both fixers and both their splits, so one row carries one here:
// upstream invalid 38, where cohere offers the `Object.fromEntries` rewrite of a `WeakMap` spread that
// 8.67.0 recorded and typescript-eslint 8.71.0 no longer offers, a suggestion gap the corpus lists.
func TestNoMisusedSpreadFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name             string
		fileName         string
		sourceText       string
		options          rule.Given[NoMisusedSpreadOptions]
		wantIds          []string
		wantSpans        []string
		wantSuggestionId string
		wantOutput       string
	}{
		{
			name:       "upstream invalid 14",
			fileName:   "file.ts",
			sourceText: "const o = { ...[1, 2, 3] };",
			wantIds:    []string{"noArraySpreadInObject"},
			wantSpans:  []string{"...[1, 2, 3]"},
		},
		{
			name:       "upstream invalid 15",
			fileName:   "file.ts",
			sourceText: "\nconst arr = [1, 2, 3];\nconst o = { ...arr };\n      ",
			wantIds:    []string{"noArraySpreadInObject"},
		},
		{
			name:       "upstream invalid 16",
			fileName:   "file.ts",
			sourceText: "\nconst arr = [1, 2, 3] as const;\nconst o = { ...arr };\n      ",
			wantIds:    []string{"noArraySpreadInObject"},
		},
		{
			name:       "upstream invalid 17",
			fileName:   "file.ts",
			sourceText: "\ndeclare const arr: number[];\nconst o = { ...arr };\n      ",
			wantIds:    []string{"noArraySpreadInObject"},
		},
		{
			name:       "upstream invalid 18",
			fileName:   "file.ts",
			sourceText: "\ndeclare const arr: readonly number[];\nconst o = { ...arr };\n      ",
			wantIds:    []string{"noArraySpreadInObject"},
		},
		{
			name:       "upstream invalid 19",
			fileName:   "file.ts",
			sourceText: "\ndeclare const arr: number[] | string[];\nconst o = { ...arr };\n      ",
			wantIds:    []string{"noArraySpreadInObject"},
		},
		{
			name:       "upstream invalid 20",
			fileName:   "file.ts",
			sourceText: "\ndeclare const arr: number[] & string[];\nconst o = { ...arr };\n      ",
			wantIds:    []string{"noArraySpreadInObject"},
		},
		{
			name:       "upstream invalid 21",
			fileName:   "file.ts",
			sourceText: "\ndeclare function getArray(): number[];\nconst o = { ...getArray() };\n      ",
			wantIds:    []string{"noArraySpreadInObject"},
		},
		{
			name:       "upstream invalid 22",
			fileName:   "file.ts",
			sourceText: "\ndeclare function getArray(): readonly number[];\nconst o = { ...getArray() };\n      ",
			wantIds:    []string{"noArraySpreadInObject"},
		},
		{
			name:       "upstream invalid 23",
			fileName:   "file.ts",
			sourceText: "const o = { ...new Set([1, 2, 3]) };",
			wantIds:    []string{"noIterableSpreadInObject"},
			wantSpans:  []string{"...new Set([1, 2, 3])"},
		},
		{
			name:       "upstream invalid 24",
			fileName:   "file.ts",
			sourceText: "\nconst set = new Set([1, 2, 3]);\nconst o = { ...set };\n      ",
			wantIds:    []string{"noIterableSpreadInObject"},
		},
		{
			name:       "upstream invalid 25",
			fileName:   "file.ts",
			sourceText: "\ndeclare const set: Set<number>;\nconst o = { ...set };\n      ",
			wantIds:    []string{"noIterableSpreadInObject"},
		},
		{
			name:       "upstream invalid 26",
			fileName:   "file.ts",
			sourceText: "\ndeclare const set: WeakSet<object>;\nconst o = { ...set };\n      ",
			wantIds:    []string{"noClassInstanceSpreadInObject"},
			wantSpans:  []string{"...set"},
		},
		{
			name:       "upstream invalid 27",
			fileName:   "file.ts",
			sourceText: "\ndeclare const set: ReadonlySet<number>;\nconst o = { ...set };\n      ",
			wantIds:    []string{"noIterableSpreadInObject"},
		},
		{
			name:       "upstream invalid 28",
			fileName:   "file.ts",
			sourceText: "\ndeclare const set: Set<number> | { a: number };\nconst o = { ...set };\n      ",
			wantIds:    []string{"noIterableSpreadInObject"},
		},
		{
			name:       "upstream invalid 29",
			fileName:   "file.ts",
			sourceText: "\ndeclare function getSet(): Set<number>;\nconst o = { ...getSet() };\n      ",
			wantIds:    []string{"noIterableSpreadInObject"},
		},
		{
			name:             "upstream invalid 38",
			fileName:         "file.ts",
			sourceText:       "\ndeclare const map: WeakMap<{ a: number }, string>;\nconst o = { ...map };\n      ",
			wantIds:          []string{"noMapSpreadInObject"},
			wantSuggestionId: "replaceMapSpreadInObject",
			wantOutput:       "\ndeclare const map: WeakMap<{ a: number }, string>;\nconst o = Object.fromEntries(map);\n      ",
		},
		{
			name:       "upstream invalid 39",
			fileName:   "file.ts",
			sourceText: "\ndeclare const map: Map<string, number> | { a: number };\nconst o = { ...map };\n      ",
			wantIds:    []string{"noMapSpreadInObject"},
		},
		{
			name:       "upstream invalid 42",
			fileName:   "file.ts",
			sourceText: "\nconst ref = new WeakRef({ a: 1 });\nconst o = { ...ref };\n      ",
			wantIds:    []string{"noClassInstanceSpreadInObject"},
		},
		{
			name:       "upstream invalid 51",
			fileName:   "file.ts",
			sourceText: "\nfunction f() {}\n\nconst o = { ...f };\n      ",
			wantIds:    []string{"noFunctionSpreadInObject"},
			wantSpans:  []string{"...f"},
		},
		{
			name:       "upstream invalid 52",
			fileName:   "file.ts",
			sourceText: "\ninterface FunctionWithProps {\n  (): string;\n  prop: boolean;\n}\n\ntype FunctionWithoutProps = () => string;\n\ndeclare const obj: FunctionWithProps | FunctionWithoutProps | object;\n\nconst o = { ...obj };\n      ",
			wantIds:    []string{"noFunctionSpreadInObject"},
		},
		{
			name:       "upstream invalid 53",
			fileName:   "file.ts",
			sourceText: "\nconst f = () => {};\n\nconst o = { ...f };\n      ",
			wantIds:    []string{"noFunctionSpreadInObject"},
		},
		{
			name:       "upstream invalid 54",
			fileName:   "file.ts",
			sourceText: "\ndeclare function f(): void;\n\nconst o = { ...f };\n      ",
			wantIds:    []string{"noFunctionSpreadInObject"},
		},
		{
			name:       "upstream invalid 55",
			fileName:   "file.ts",
			sourceText: "\ndeclare function getFunction(): () => void;\n\nconst o = { ...getFunction() };\n      ",
			wantIds:    []string{"noFunctionSpreadInObject"},
		},
		{
			name:       "upstream invalid 56",
			fileName:   "file.ts",
			sourceText: "\ndeclare const f: () => void;\n\nconst o = { ...f };\n      ",
			wantIds:    []string{"noFunctionSpreadInObject"},
		},
		{
			name:       "upstream invalid 57",
			fileName:   "file.ts",
			sourceText: "\ndeclare const f: () => void | { a: number };\n\nconst o = { ...f };\n      ",
			wantIds:    []string{"noFunctionSpreadInObject"},
		},
		{
			name:       "upstream invalid 58",
			fileName:   "file.ts",
			sourceText: "\nfunction* generator() {}\n\nconst o = { ...generator };\n      ",
			wantIds:    []string{"noFunctionSpreadInObject"},
		},
		{
			name:       "upstream invalid 59",
			fileName:   "file.ts",
			sourceText: "\nconst iterator = {\n  *[Symbol.iterator]() {\n    yield 'test';\n  },\n};\n\nconst o = { ...iterator };\n      ",
			wantIds:    []string{"noIterableSpreadInObject"},
		},
		{
			name:       "upstream invalid 60",
			fileName:   "file.ts",
			sourceText: "\ntype CustomIterable = {\n  [Symbol.iterator]: () => Generator<string>;\n};\n\nconst iterator: CustomIterable = {\n  *[Symbol.iterator]() {\n    yield 'test';\n  },\n};\n\nconst a = { ...iterator };\n      ",
			options:    rule.Configured(NoMisusedSpreadOptions{AllowInline: []string{"AnotherIterable"}}),
			wantIds:    []string{"noIterableSpreadInObject"},
		},
		{
			name:       "upstream invalid 62",
			fileName:   "file.ts",
			sourceText: "\ndeclare const iterator: Iterable<string>;\n\nconst o = { ...iterator };\n      ",
			wantIds:    []string{"noIterableSpreadInObject"},
		},
		{
			name:       "upstream invalid 63",
			fileName:   "file.ts",
			sourceText: "\ndeclare const iterator: Iterable<string> | { a: number };\n\nconst o = { ...iterator };\n      ",
			wantIds:    []string{"noIterableSpreadInObject"},
		},
		{
			name:       "upstream invalid 64",
			fileName:   "file.ts",
			sourceText: "\ndeclare function getIterable(): Iterable<string>;\n\nconst o = { ...getIterable() };\n      ",
			wantIds:    []string{"noIterableSpreadInObject"},
		},
		{
			name:       "upstream invalid 65",
			fileName:   "file.ts",
			sourceText: "\nclass A {\n  [Symbol.iterator]() {\n    return {\n      next() {\n        return { done: true, value: undefined };\n      },\n    };\n  }\n}\n\nconst a = { ...new A() };\n      ",
			wantIds:    []string{"noIterableSpreadInObject"},
		},
		{
			name:       "upstream invalid 66",
			fileName:   "file.ts",
			sourceText: "\nconst o = { ...new Date() };\n      ",
			wantIds:    []string{"noClassInstanceSpreadInObject"},
		},
		{
			name:       "upstream invalid 67",
			fileName:   "file.ts",
			sourceText: "\ndeclare class HTMLElementLike {}\ndeclare const element: HTMLElementLike;\nconst o = { ...element };\n      ",
			wantIds:    []string{"noClassInstanceSpreadInObject"},
		},
		{
			name:       "upstream invalid 68",
			fileName:   "file.ts",
			sourceText: "\ndeclare const regex: RegExp;\nconst o = { ...regex };\n      ",
			wantIds:    []string{"noClassInstanceSpreadInObject"},
		},
		{
			name:       "upstream invalid 77",
			fileName:   "file.ts",
			sourceText: "\nclass A {}\n\nconst o = { ...A };\n      ",
			wantIds:    []string{"noClassDeclarationSpreadInObject"},
			wantSpans:  []string{"...A"},
		},
		{
			name:       "upstream invalid 78",
			fileName:   "file.ts",
			sourceText: "\nconst A = class {};\n\nconst o = { ...A };\n      ",
			wantIds:    []string{"noClassDeclarationSpreadInObject"},
		},
		{
			name:       "upstream invalid 79",
			fileName:   "file.ts",
			sourceText: "\nclass Declaration {\n  declaration?: boolean;\n}\nconst Expression = class {\n  expression?: boolean;\n};\n\ndeclare const either: typeof Declaration | typeof Expression;\n\nconst o = { ...either };\n      ",
			wantIds:    []string{"noClassDeclarationSpreadInObject"},
		},
		{
			name:       "upstream invalid 80",
			fileName:   "file.ts",
			sourceText: "\nconst A = Set<number>;\n\nconst o = { ...A };\n      ",
			wantIds:    []string{"noClassDeclarationSpreadInObject"},
		},
		{
			name:       "upstream invalid 81",
			fileName:   "file.ts",
			sourceText: "\nconst a = {\n  ...class A {\n    static value = 1;\n    nonStatic = 2;\n  },\n};\n      ",
			wantIds:    []string{"noClassDeclarationSpreadInObject"},
		},
		{
			name:       "upstream invalid 82",
			fileName:   "file.ts",
			sourceText: "\n        const a = { ...(class A { static value = 1 }) }\n      ",
			wantIds:    []string{"noClassDeclarationSpreadInObject"},
		},
		{
			name:       "upstream invalid 84",
			fileName:   "file.tsx",
			sourceText: "\nconst o = <div {...[1, 2, 3]} />;\n      ",
			wantIds:    []string{"noArraySpreadInObject"},
			wantSpans:  []string{"{...[1, 2, 3]}"},
		},
		{
			name:       "upstream invalid 85",
			fileName:   "file.tsx",
			sourceText: "\nclass A {}\n\nconst o = <div {...A} />;\n      ",
			wantIds:    []string{"noClassDeclarationSpreadInObject"},
			wantSpans:  []string{"{...A}"},
		},
		{
			name:       "upstream invalid 86",
			fileName:   "file.tsx",
			sourceText: "\nconst o = <div {...new Date()} />;\n      ",
			wantIds:    []string{"noClassInstanceSpreadInObject"},
			wantSpans:  []string{"{...new Date()}"},
		},
		{
			name:       "upstream invalid 87",
			fileName:   "file.tsx",
			sourceText: "\nfunction f() {}\n\nconst o = <div {...f} />;\n      ",
			wantIds:    []string{"noFunctionSpreadInObject"},
			wantSpans:  []string{"{...f}"},
		},
		{
			name:       "upstream invalid 88",
			fileName:   "file.tsx",
			sourceText: "\nconst o = <div {...new Set([1, 2, 3])} />;\n      ",
			wantIds:    []string{"noIterableSpreadInObject"},
			wantSpans:  []string{"{...new Set([1, 2, 3])}"},
		},
		{
			// Not upstream's: its corpus spreads a type parameter into an object only where it is
			// constrained to a Promise, which reading the parameter and reading its constraint judge
			// alike. Constrained to number[], the cascade must read the constraint, as upstream's
			// getConstrainedTypeAtLocation does, or the array arm misses it and the iterable arm
			// answers noIterableSpreadInObject instead. Replayed through the installed 8.73.0 build.
			name:       "a type parameter read through its constraint",
			fileName:   "file.ts",
			sourceText: "function f<T extends number[]>(t: T) {\n  return { ...t };\n}",
			wantIds:    []string{"noArraySpreadInObject"},
			wantSpans:  []string{"...t"},
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedGiven(
				test,
				NoMisusedSpread,
				testCase.fileName,
				testCase.sourceText,
				testCase.options,
			)
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)

			// The harness trims the fixture before building the program, so the offsets a finding or a
			// fix carries are against the trimmed text rather than against the literal written above.
			source := strings.TrimSpace(testCase.sourceText) + "\n"

			if testCase.wantSpans != nil {
				if len(result.Diagnostics) != len(testCase.wantSpans) {
					test.Fatalf("want %d findings, got %d", len(testCase.wantSpans), len(result.Diagnostics))
				}
				for index, want := range testCase.wantSpans {
					reported := source[result.Diagnostics[index].Range.Pos():result.Diagnostics[index].Range.End()]
					if reported != want {
						test.Errorf("finding %d points at %q, want %q", index, reported, want)
					}
				}
			}

			if testCase.wantSuggestionId == "" {
				return
			}
			want := strings.TrimSpace(testCase.wantOutput) + "\n"
			matchedTheId := false
			for _, diagnostic := range result.Diagnostics {
				for _, candidate := range diagnostic.Suggestions {
					if candidate.Message.Id != testCase.wantSuggestionId {
						continue
					}
					matchedTheId = true
					if applySuggestion(test, source, candidate) == want {
						return
					}
				}
			}
			if !matchedTheId {
				test.Fatalf("no suggestion with id %q among the findings", testCase.wantSuggestionId)
			}
			test.Errorf("no suggestion with id %q produced\n%q", testCase.wantSuggestionId, want)
		})
	}
}

// TestNoMisusedSpreadLeavesStringSpreadAlone pins cohere's one deliberate divergence from upstream:
// the string branch is gone, so a string spread into an array, a call or a constructor is silent.
//
// Upstream's `noStringSpread` asks for `Intl.Segmenter` because `[...text]` yields code points
// rather than graphemes. That is a preference about intent the rule cannot see. Spread is the
// correct way to walk a string by code point (it is what the `.split("")` the message lumps it with
// gets wrong), and every string spread in ahra wants code points on purpose: ISO letters mapped to
// regional indicators, a Latin-1 filter, quote-mark scanning. Each of those findings was
// intent-false, and the only repair upstream offers is `Array.from(text)`, the same iteration in a
// different hat, which launders the finding rather than fixing anything. Kirk's ruling, 2026-10-01.
//
// The rows are upstream's invalid 0 through 13 verbatim, then the four ahra sites the gate reports
// (Countries.ts, PngTextMetadata.ts, two in PensieveDailies.ts), then the constructor shape the old
// arm deliberately skipped. The last group is the control: the object cascade in the same harness
// still reports, so silence above is the dropped branch and not a rule that stopped running.
func TestNoMisusedSpreadLeavesStringSpreadAlone(test *testing.T) {
	test.Parallel()

	silent := []struct {
		name       string
		sourceText string
	}{
		{"upstream invalid 0", "const a = [...'test'];"},
		{
			"upstream invalid 1",
			"\nfunction withText<Text extends string>(text: Text) {\n  return [...text];\n}\n      ",
		},
		{"upstream invalid 2", "\nconst test = 'hello';\nconst a = [...test];\n      "},
		{"upstream invalid 3", "\nconst test = `he${'ll'}o`;\nconst a = [...test];\n      "},
		{"upstream invalid 4", "\ndeclare const test: string;\nconst a = [...test];\n      "},
		{"upstream invalid 5", "\ndeclare const test: string | number[];\nconst a = [...test];\n      "},
		{"upstream invalid 6", "\ndeclare const test: string & { __brand: 'test' };\nconst a = [...test];\n      "},
		{
			"upstream invalid 7",
			"\ndeclare const test: number | (boolean | (string & { __brand: true }));\nconst a = [...test];\n      ",
		},
		{"upstream invalid 8", "\ndeclare function getString(): string;\nconst a = [...getString()];\n      "},
		{
			"upstream invalid 9",
			"\ndeclare function textIdentity(...args: string[]);\n\ndeclare const text: string;\n\ntextIdentity(...text);\n      ",
		},
		{
			"upstream invalid 10",
			"\ndeclare function textIdentity(...args: string[]);\n\ndeclare const text: string;\n\ntextIdentity(...text, 'and', ...text);\n      ",
		},
		{
			"upstream invalid 11",
			"\ndeclare function textIdentity(...args: string[]);\n\nfunction withText<Text extends string>(text: Text) {\n  textIdentity(...text);\n}\n      ",
		},
		{
			"upstream invalid 12",
			"\ndeclare function getString<T extends string>(): T;\nconst a = [...getString()];\n      ",
		},
		{
			"upstream invalid 13",
			"\ndeclare function getString(): string & { __brand: 'test' };\nconst a = [...getString()];\n      ",
		},
		{
			"ahra Countries.ts:13, ISO letters to regional indicators",
			"export function getCountryEmojiByCountryCode(countryCode: string): string {\n    return [...countryCode.toUpperCase()]\n        .map(function(character) {\n            return String.fromCodePoint(0x1f1e6 + character.charCodeAt(0) - 0x41);\n        })\n        .join('');\n}\n",
		},
		{
			"ahra PngTextMetadata.ts:64, a Latin-1 filter by code point",
			"function toLatin1Safe(value: string): string {\n    return [...value].filter((character) => character.charCodeAt(0) <= 0xff).join('');\n}\n",
		},
		{
			"ahra PensieveDailies.ts:288, quote marks scanned by code point",
			"declare const quoteMarkCharacters: Set<string>;\nfunction leadingQuoteCount(anchor: string): number {\n    const characters = [...anchor.trim()];\n    let count = 0;\n    while(count < characters.length && quoteMarkCharacters.has(characters[count]!)) count++;\n    return count;\n}\n",
		},
		{
			"ahra PensieveDailies.ts:326, ignored characters filtered by code point",
			"declare const anchorIgnoredCharacters: Set<string>;\ndeclare function normalizeMomentText(text: string): string;\nfunction normalize(text: string): string {\n    return normalizeMomentText([...text].filter((character) => !anchorIgnoredCharacters.has(character)).join(''));\n}\n",
		},
		{
			"a string spread into a constructor",
			"class C {\n  constructor(...a: string[]) {}\n}\ndeclare const s: string;\nconst x = new C(...s);",
		},
	}
	for _, testCase := range silent {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(
				test,
				rule_testing.RunTyped(test, NoMisusedSpread, noMisusedSpreadFile, testCase.sourceText),
			)
		})
	}

	test.Run("control: an array spread into an object in the same harness still reports", func(test *testing.T) {
		test.Parallel()
		rule_testing.ExpectFindings(test, rule_testing.RunTyped(test, NoMisusedSpread, noMisusedSpreadFile,
			"declare const s: string;\nconst x = [...s];\nconst o = { ...[...s] };"), "noArraySpreadInObject")
	})
}

// TestNoMisusedSpreadCaseThatCannotBeExpressedHere records the one upstream invalid case absent from
// the imported list above, and why its absence is a fact about the harness rather than about the
// rule.
//
// Upstream's invalid case 61 spreads a type imported from an ambient `declare module 'module'`, and
// its allow list uses a `from: package` specifier naming that module. Reproducing it needs `module`
// to be a resolvable package name, which means `@types/node` on the program.
//
// `rule_testing` pins `types: []` deliberately, so that a fixture cannot pick up whatever happens to be
// installed near the temp directory and pass or fail by machine. With no node types the input is
// TypeScript error 2664, "Invalid module name in augmentation", and the rule is silent.
//
// This was measured rather than assumed, and the first hypothesis was wrong, which is why the
// evidence is recorded rather than the conclusion. The obvious suspect was `moduleDetection: "force"`,
// which a sibling rule hit on the same shape. Rebuilding the oracle without it changed nothing:
// still silent. Printing the full diagnostic list rather than grepping for the rule's own findings
// showed error 2664 and 2591, and adding `types: ["node"]` made the same input report
// `noIterableSpreadInObject` exactly as upstream records.
//
// So the case is left out of the imported list rather than being weakened into passing, and the
// half of it that can be expressed is pinned below: the same iterable shape without the ambient
// module reports, which is the control saying the arm works and only the module resolution is
// missing.
func TestNoMisusedSpreadCaseThatCannotBeExpressedHere(test *testing.T) {
	test.Parallel()

	test.Run("the same iterable shape without an ambient module reports", func(test *testing.T) {
		test.Parallel()
		result := rule_testing.RunTyped(
			test,
			NoMisusedSpread,
			noMisusedSpreadFile,
			"type CustomIterable = {\n  [Symbol.iterator]: () => string;\n};\ndeclare const iterator: CustomIterable;\nconst a = { ...iterator };",
		)
		rule_testing.ExpectFindings(test, result, "noIterableSpreadInObject")
	})

	test.Run("an allow specifier naming that type silences it", func(test *testing.T) {
		test.Parallel()
		// The other half of what case 61 was testing, expressed with a `from: file` specifier, which
		// needs no package resolution.
		result := rule_testing.RunTypedWithOptions(test, NoMisusedSpread, noMisusedSpreadFile,
			"type CustomIterable = {\n  [Symbol.iterator]: () => string;\n};\ndeclare const iterator: CustomIterable;\nconst a = { ...iterator };",
			NoMisusedSpreadOptions{Allow: []type_checking.TypeOrValueSpecifier{
				{From: type_checking.TypeOrValueSpecifierFromFile, Name: []string{"CustomIterable"}},
			}})
		rule_testing.ExpectClean(test, result)
	})
}

// TestNoMisusedSpreadCascadeOrdering pins the order of the object cascade, which the imported corpus
// exercises but never isolates.
//
// Several of these types satisfy more than one arm at once, and the message they get is decided by
// which arm is asked first. A Map is iterable and a class instance; an array is iterable; a Set is
// iterable and a class instance. Reversing any adjacent pair changes a real input's message while
// leaving the finding count alone, which every id fixture above would still accept for the wrong
// reason if it were checking only that something reported.
func TestNoMisusedSpreadCascadeOrdering(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		wantId     string
	}{
		{
			"a Map is iterable and a class instance, and Map wins",
			"declare const map: Map<string, number>;\nconst o = { ...map };",
			"noMapSpreadInObject",
		},
		{
			"an array is iterable, and array wins",
			"declare const arr: number[];\nconst o = { ...arr };",
			"noArraySpreadInObject",
		},
		{
			"a Set is iterable and a class instance, and iterable wins",
			"declare const set: Set<number>;\nconst o = { ...set };",
			"noIterableSpreadInObject",
		},
		{
			"a promise is a class instance, and promise wins",
			"declare const promise: Promise<number>;\nconst o = { ...promise };",
			"noPromiseSpreadInObject",
		},
		{
			"a non-iterable class instance falls through to the instance arm",
			"class A {\n  z = 1;\n  m() {}\n}\ndeclare const a: A;\nconst o = { ...a };",
			"noClassInstanceSpreadInObject",
		},
		{
			"the class itself is a declaration rather than an instance",
			"class A {\n  static z = 1;\n}\nconst o = { ...A };",
			"noClassDeclarationSpreadInObject",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(
				test,
				NoMisusedSpread,
				noMisusedSpreadFile,
				testCase.sourceText,
			)
			rule_testing.ExpectFindings(test, result, testCase.wantId)
		})
	}
}

// TestNoMisusedSpreadRequiresTheTypedHarness asserts the rule declares the checker and that the
// plain harness cannot prove it, so a later revert to rule_testing.Run fails loudly.
func TestNoMisusedSpreadRequiresTheTypedHarness(test *testing.T) {
	test.Parallel()

	if !NoMisusedSpread.NeedsTypeChecker {
		test.Fatal(
			"the rule stopped declaring NeedsTypeChecker, so every typed fixture would run against a nil checker",
		)
	}

	const source = "const o = { ...[1, 2, 3] };"

	rule_testing.ExpectFindings(
		test,
		rule_testing.RunTyped(test, NoMisusedSpread, noMisusedSpreadFile, source),
		"noArraySpreadInObject",
	)
	rule_testing.ExpectClean(test, rule_testing.Run(test, NoMisusedSpread, noMisusedSpreadFile, source))
}

// TestNoMisusedSpreadSurvivesMalformedSpreads runs the rule over spread shapes where a node it
// reaches for is absent or unusual.
//
// A panic costs every rule its verdict on the whole file. This rule reaches for a spread's
// expression, its parent, and an object literal's property list, and reads the source text between
// two computed offsets when building the Map suggestion, so a malformed parse has several ways in.
func TestNoMisusedSpreadSurvivesMalformedSpreads(test *testing.T) {
	test.Parallel()

	sources := []string{
		"const a = [...];\n",
		"const a = { ... };\n",
		"const a = f(...);\n",
		"const a = [... ,1];\n",
		"const a = { ...,  b: 1 };\n",
		"const a = new Set([...'x']);\n",
		"declare const m: Map<string, number>;\nconst a = { ...(m) };\n",
		"declare const m: Map<string, number>;\nconst a = { ...((m)) };\n",
		"declare const m: Map<string, number>;\nconst a = { ...(m, m) };\n",
		"declare const m: Map<string, number>;\nconst a = { ...m, ...m };\n",
		"declare const p: Promise<void>;\nconst a = { ...(p) };\n",
		"declare const p: Promise<void>;\nconst a = { ...(p as Promise<void>) };\n",
		"const a = { ...undefined };\n",
		"const a = { ...null };\n",
		"declare const x: never;\nconst a = { ...x };\n",
		"declare const x: any;\nconst a = { ...x };\n",
		"declare const x: unknown;\nconst a = { ...x };\n",
		"function f<T>(t: T) {\n  return { ...t };\n}\n",
	}

	for index, source := range sources {
		test.Run(fmt.Sprintf("shape-%d", index), func(test *testing.T) {
			test.Parallel()
			// A panic fails the test. Findings are deliberately unasserted.
			rule_testing.RunTyped(test, NoMisusedSpread, noMisusedSpreadFile, source)
		})
	}
}

// TestNoMisusedSpreadDecoder routes configuration through the rule's own exported decoder.
//
// Unlike restrict-plus-operands there is no default to invert here, since an empty allow list is
// both the default and the zero value. What the decoder still owns is the wire format: `allow` mixes
// bare strings with specifier objects, and `name` is itself either a string or an array of them, so
// a fixture built from the struct directly leaves all of that untested.
func TestNoMisusedSpreadDecoder(test *testing.T) {
	test.Parallel()

	decode := func(test *testing.T, raw string) NoMisusedSpreadOptions {
		test.Helper()
		decoded, decodeNoMisusedSpreadOptionsError := DecodeNoMisusedSpreadOptions([]byte(raw))
		if decodeNoMisusedSpreadOptionsError != nil {
			test.Fatalf("decoding %s: %v", raw, decodeNoMisusedSpreadOptionsError)
		}
		return decoded
	}

	test.Run("an empty object allows nothing", func(test *testing.T) {
		test.Parallel()
		got := decode(test, `{}`)
		if len(got.Allow) != 0 || len(got.AllowInline) != 0 {
			test.Errorf("got %+v, want an empty allow list", got)
		}
	})

	test.Run("a bare string becomes an inline specifier", func(test *testing.T) {
		test.Parallel()
		got := decode(test, `{"allow": ["Map"]}`)
		if len(got.AllowInline) != 1 || got.AllowInline[0] != "Map" {
			test.Errorf("got %+v, want one inline specifier naming Map", got)
		}
	})

	test.Run("a specifier object with a string name becomes a one-element name list", func(test *testing.T) {
		test.Parallel()
		got := decode(test, `{"allow": [{"from": "lib", "name": "Map"}]}`)
		if len(got.Allow) != 1 || len(got.Allow[0].Name) != 1 || got.Allow[0].Name[0] != "Map" {
			test.Fatalf("got %+v, want one specifier naming Map", got)
		}
		if got.Allow[0].From != type_checking.TypeOrValueSpecifierFromLib {
			test.Errorf("the from field decoded as %v, want lib", got.Allow[0].From)
		}
	})

	test.Run("the decoded allow list reaches the rule and changes its verdict", func(test *testing.T) {
		test.Parallel()
		// Byte-identical source, opposite verdicts, separated only by what came off the wire. The
		// subject is upstream valid 38's class instance, which an inline specifier names by type, with
		// a method added: a fields-only class is exempt without any allow list, so it could not show
		// the list changing anything (see TestNoMisusedSpreadExemptsAClassWhoseCopyIsComplete).
		const source = "class A {\n  a = 1;\n  m() {}\n}\nconst a = new A();\nconst o = { ...a };"

		rule_testing.ExpectFindings(
			test,
			rule_testing.RunTypedWithOptions(test, NoMisusedSpread, noMisusedSpreadFile, source,
				decode(test, `{}`)),
			"noClassInstanceSpreadInObject",
		)
		rule_testing.ExpectClean(
			test,
			rule_testing.RunTypedWithOptions(test, NoMisusedSpread, noMisusedSpreadFile, source,
				decode(test, `{"allow": ["A"]}`)),
		)
	})
}

// TestNoMisusedSpreadMapSuggestionKeepsExistingParentheses pins a repair the imported corpus cannot
// see, and which this port originally got wrong.
//
// When the spread has sibling properties the Map suggestion rewrites the argument in place, and
// upstream replaces the node its own tree hands it, which is the unparenthesized expression. So
// parentheses already in the source survive: `{ ...(map), other: 1 }` becomes
// `{ ...(Object.fromEntries(map)), other: 1 }`, keeping a pair that is now redundant.
//
// This port first replaced the whole argument including those parentheses, producing the tidier
// `{ ...Object.fromEntries(map), other: 1 }`. All 151 imported rows stayed green over that, because
// the corpus writes a parenthesized argument only in the sole-property shape, where the whole object
// literal is replaced and this branch never runs. Found by mutation, then settled against the
// installed rule rather than by reading, which is what showed the tidier answer was the wrong one.
//
// The last row is the control that keeps the two decisions apart: a comma expression is weak
// precedence, so it gets parentheses added by this rule regardless, and it would still pass if the
// keep-existing-parentheses behaviour were lost.
func TestNoMisusedSpreadMapSuggestionKeepsExistingParentheses(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		wantOutput string
	}{
		{
			"a parenthesized argument before a sibling keeps its parentheses",
			"declare const m: Map<string, number>;\nconst o = { ...(m), other: 1 };",
			"declare const m: Map<string, number>;\nconst o = { ...(Object.fromEntries(m)), other: 1 };",
		},
		{
			"a parenthesized argument after a sibling keeps its parentheses",
			"declare const m: Map<string, number>;\nconst o = { other: 1, ...(m) };",
			"declare const m: Map<string, number>;\nconst o = { other: 1, ...(Object.fromEntries(m)) };",
		},
		{
			"both pairs survive a doubly parenthesized argument",
			"declare const m: Map<string, number>;\nconst o = { ...((m)), other: 1 };",
			"declare const m: Map<string, number>;\nconst o = { ...((Object.fromEntries(m))), other: 1 };",
		},
		{
			"a weak-precedence argument gets parentheses added as well as kept",
			"declare const m: Map<string, number>;\nconst o = { ...(m, m), other: 1 };",
			"declare const m: Map<string, number>;\nconst o = { ...(Object.fromEntries((m, m))), other: 1 };",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(
				test,
				NoMisusedSpread,
				noMisusedSpreadFile,
				testCase.sourceText,
			)
			rule_testing.ExpectFindings(test, result, "noMapSpreadInObject")

			source := strings.TrimSpace(testCase.sourceText) + "\n"
			want := strings.TrimSpace(testCase.wantOutput) + "\n"
			if got := applySuggestion(test, source, result.Diagnostics[0].Suggestions[0]); got != want {
				test.Errorf("the repair produced\n%q\nwant\n%q", got, want)
			}
		})
	}
}

// TestNoMisusedSpreadMergedClassDeclarations pins that a class merged with an interface is still
// recognised as a class instance in either source ordering.
//
// Upstream reports both, measured against the installed rule. The rows matter less for the loop over
// declarations, which is inert here for reasons recorded at the line, than for the guard above it:
// a merged symbol is exactly the shape where a rule asking the wrong declaration goes silent, and
// these pin that it does not.
func TestNoMisusedSpreadMergedClassDeclarations(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
	}{
		{
			"an interface declared before the class it merges with",
			"interface A {\n  z: number;\n}\nclass A {\n  z = 1;\n}\ndeclare const a: A;\nconst o = { ...a };",
		},
		{
			"an interface declared after the class it merges with",
			"class A {\n  z = 1;\n}\ninterface A {\n  y: number;\n}\ndeclare const a: A;\nconst o = { ...a };",
		},
		{
			"two interfaces before the class",
			"interface B {\n  z: number;\n}\ninterface B {\n  y: number;\n}\nclass B {\n  z = 1;\n  y = 2;\n}\ndeclare const b: B;\nconst o = { ...b };",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(
				test,
				NoMisusedSpread,
				noMisusedSpreadFile,
				testCase.sourceText,
			)
			rule_testing.ExpectFindings(test, result, "noClassInstanceSpreadInObject")
		})
	}
}

// TestNoMisusedSpreadExemptsAClassWhoseCopyIsComplete pins cohere's second deliberate divergence from
// upstream: a spread of a class instance is silent when the copy loses nothing, because the class and
// every base declare no method, accessor or #private member, are written in our own source, and carry
// only decorators our own source declares. @system_cohere's ruling, 2026-10-03, from api's decorated
// GraphQL and Serializable data classes (#ynneze5). See noMisusedSpreadCopiesCompletely.
//
// The first group is upstream's invalid 69 through 76 and 83 verbatim, every one a fields-only class,
// which upstream reports and cohere does not. The rest are the clauses, each with the case it exempts
// and the case it must still report, so a mutant dropping any one clause fails here.
func TestNoMisusedSpreadExemptsAClassWhoseCopyIsComplete(test *testing.T) {
	test.Parallel()

	silent := []struct {
		name       string
		sourceText string
	}{
		{
			"upstream invalid 69",
			"\nclass A {\n  a = 1;\n  public b = 2;\n  private c = 3;\n  protected d = 4;\n  static e = 5;\n}\n\nconst o = { ...new A() };\n      ",
		},
		{"upstream invalid 70", "\nclass A {\n  a = 1;\n}\n\nconst a = new A();\n\nconst o = { ...a };\n      "},
		{"upstream invalid 71", "\nclass A {\n  a = 1;\n}\n\ndeclare const a: A;\n\nconst o = { ...a };\n      "},
		{
			"upstream invalid 72",
			"\nclass A {\n  a = 1;\n}\n\ndeclare function getA(): A;\n\nconst o = { ...getA() };\n      ",
		},
		{
			"upstream invalid 73",
			"\nclass A {\n  a = 1;\n}\n\ndeclare function getA<T extends A>(arg: T): T;\n\nconst o = { ...getA() };\n      ",
		},
		{
			"upstream invalid 74",
			"\nclass A {\n  a = 1;\n}\n\nclass B extends A {}\n\nconst o = { ...new B() };\n      ",
		},
		{
			"upstream invalid 75",
			"\nclass A {\n  a = 1;\n}\n\ndeclare const a: A | { b: string };\n\nconst o = { ...a };\n      ",
		},
		{
			"upstream invalid 76",
			"\nclass A {\n  a = 1;\n}\n\ndeclare const a: A & { b: string };\n\nconst o = { ...a };\n      ",
		},
		{"upstream invalid 83", "\n        const a = { ...new (class A { static value = 1; })() };\n      "},
		{
			"a generic abstract base, as Base's PaginationResult",
			"abstract class Page<T> {\n  abstract items: T[];\n  total = 0;\n}\nclass Users extends Page<string> {\n  items: string[] = [];\n}\ndeclare const page: Users;\nconst o = { ...page, more: true };",
		},
		{
			"a static method lives on the constructor, which an instance never carried",
			"class A {\n  a = 1;\n  static make(): A { return new A(); }\n}\nconst o = { ...new A() };",
		},
		{
			"constructor parameter properties are own properties",
			"class A {\n  constructor(public a: number, readonly b: string) {}\n}\nconst o = { ...new A(1, 'b') };",
		},
		{
			"decorators our own source declares, on the class, a field and a parameter",
			"function Entity(): ClassDecorator { return () => {}; }\nfunction Field(): PropertyDecorator { return () => {}; }\nfunction Inject(): ParameterDecorator { return () => {}; }\n@Entity()\nclass A {\n  @Field() a = 1;\n  constructor(@Inject() public b: number) {}\n}\ndeclare const a: A;\nconst o = { ...a };",
		},
		{
			"every class in a union is exempt",
			"class A {\n  a = 1;\n}\nclass B {\n  b = 2;\n}\ndeclare const value: A | B;\nconst o = { ...value };",
		},
	}
	for _, testCase := range silent {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(
				test,
				rule_testing.RunTyped(test, NoMisusedSpread, noMisusedSpreadFile, testCase.sourceText),
			)
		})
	}

	reported := []struct {
		name       string
		sourceText string
		wantId     string
	}{
		{"a method", "class A {\n  a = 1;\n  m() {}\n}\nconst o = { ...new A() };", "noClassInstanceSpreadInObject"},
		{
			"a getter",
			"class A {\n  a = 1;\n  get double() { return this.a * 2; }\n}\nconst o = { ...new A() };",
			"noClassInstanceSpreadInObject",
		},
		{
			"a setter",
			"class A {\n  a = 1;\n  set value(next: number) { this.a = next; }\n}\nconst o = { ...new A() };",
			"noClassInstanceSpreadInObject",
		},
		{
			"an auto-accessor",
			"class A {\n  accessor a = 1;\n}\nconst o = { ...new A() };",
			"noClassInstanceSpreadInObject",
		},
		{
			"a #private field, which a spread does not copy",
			"class A {\n  a = 1;\n  #secret = 2;\n}\nconst o = { ...new A() };",
			"noClassInstanceSpreadInObject",
		},
		{
			"a method on a base class",
			"class Base {\n  m() {}\n}\nclass A extends Base {\n  a = 1;\n}\nconst o = { ...new A() };",
			"noClassInstanceSpreadInObject",
		},
		{
			"a base from a mixin, which has no class declaration to read",
			"type Constructor = new (...args: any[]) => object;\nfunction Tagged<T extends Constructor>(Base: T) { return class extends Base { tag = 'x'; }; }\nclass Plain {}\nclass A extends Tagged(Plain) {\n  a = 1;\n}\nconst o = { ...new A() };",
			"noClassInstanceSpreadInObject",
		},
		{
			"an ambient class, whose prototype is not ours to read (upstream invalid 67)",
			"declare class A {\n  a: number;\n}\ndeclare const a: A;\nconst o = { ...a };",
			"noClassInstanceSpreadInObject",
		},
		{
			"an interface merged into the class, which may describe methods a mixin installs",
			"interface A {\n  m(): void;\n}\nclass A {\n  a = 1;\n}\ndeclare const a: A;\nconst o = { ...a };",
			"noClassInstanceSpreadInObject",
		},
		{
			"an ambient decorator, with no implementation in our source",
			"declare function observable(target: object, key: string): void;\nclass A {\n  @observable a = 1;\n}\nconst o = { ...new A() };",
			"noClassInstanceSpreadInObject",
		},
		{
			"an ambient decorator on the class alone",
			"declare function sealed(target: Function): void;\n@sealed\nclass A {\n  a = 1;\n}\nconst o = { ...new A() };",
			"noClassInstanceSpreadInObject",
		},
		{
			"an ambient decorator on a constructor parameter alone",
			"declare function inject(target: object, key: string | symbol | undefined, index: number): void;\nclass A {\n  constructor(@inject public a: number) {}\n}\nconst o = { ...new A(1) };",
			"noClassInstanceSpreadInObject",
		},
		{
			"one class in a union that is not exempt",
			"class A {\n  a = 1;\n}\nclass B {\n  b = 2;\n  m() {}\n}\ndeclare const value: A | B;\nconst o = { ...value };",
			"noClassInstanceSpreadInObject",
		},
		{
			"the class itself still reports as a declaration",
			"class A {\n  static a = 1;\n}\nconst o = { ...A };",
			"noClassDeclarationSpreadInObject",
		},
	}
	for _, testCase := range reported {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(
				test,
				NoMisusedSpread,
				noMisusedSpreadFile,
				testCase.sourceText,
			)
			rule_testing.ExpectFindings(test, result, testCase.wantId)
		})
	}

	// Decorators from other files: the package and declaration-file cases a single-file harness cannot
	// write, against an own-source decorator in a second file, which is exactly api's shape (Base's
	// GraphQlField imported into an entity).
	subject := "import { Field } from './Field';\nclass A {\n  @Field() a = 1;\n}\nconst o = { ...new A() };"
	files := []struct {
		name      string
		decorator map[string]string
		findings  int
	}{
		{"a decorator from our own source in another file", map[string]string{
			"Field.ts": "export function Field(): PropertyDecorator { return () => {}; }\n",
		}, 0},
		{"a decorator from a declaration file", map[string]string{
			"Field.d.ts": "export declare function Field(): PropertyDecorator;\n",
		}, 1},
		{"a decorator from a package", map[string]string{
			"Field.ts":                   "export { Field } from './node_modules/mobx/index';\n",
			"node_modules/mobx/index.ts": "export function Field(): PropertyDecorator { return () => {}; }\n",
		}, 1},
	}
	for _, testCase := range files {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			sources := map[string]string{"Subject.ts": subject}
			for name, text := range testCase.decorator {
				sources[name] = text
			}
			result := rule_testing.RunTypedFiles(test, NoMisusedSpread, sources, "Subject.ts")
			if len(result.Diagnostics) != testCase.findings {
				test.Errorf(
					"got %d findings, want %d: %+v",
					len(result.Diagnostics),
					testCase.findings,
					result.Diagnostics,
				)
			}
			// A package's file is the program's answer, never a folder in the path (#cqzwpnc): under a root
			// planted in a folder named node_modules, each verdict reads as under a plain root.
			rule_testing.ExpectTheSameWhereverTheTypedProjectSits(test, NoMisusedSpread,
				[]string{"work/node_modules/project"}, sources, "Subject.ts", rule.Given[NoMisusedSpreadOptions]{},
				testCase.findings > 0)
		})
	}
}

// spreadLibraryConfiguration is a project with the browser's library, and spreadNodeConfiguration one with an installed
// package's globals in its place, as a server's project has.
const (
	spreadLibraryConfiguration = `{"compilerOptions": {"strict": true, "noEmit": true, "module": "esnext", ` +
		`"moduleResolution": "bundler", "target": "es2022", ` +
		`"lib": ["es2022", "esnext.disposable", "dom", "dom.iterable"], "types": []}, ` +
		`"include": ["*.ts"]}`
	spreadNodeConfiguration = `{"compilerOptions": {"strict": true, "noEmit": true, "module": "esnext", ` +
		`"moduleResolution": "bundler", "target": "es2022", "lib": ["es2022"], "types": ["server"]}, ` +
		`"include": ["*.ts"]}`
)

// spreadNodePackage declares globals as @types/node does: an interface beside a var, and fetch's headers by a class of
// a module.
var spreadNodePackage = map[string]string{
	"node_modules/@types/server/package.json": `{"name": "@types/server", "types": "index.d.ts"}`,
	"node_modules/@types/server/index.d.ts": "import { Headers as ServerHeaders } from './fetch';\ndeclare global {\n" +
		"\tinterface Storage {\n\t\t[key: string]: any;\n\t\tgetItem(key: string): string | null;\n\t}\n" +
		"\tvar Storage: { new (): Storage };\n\tvar localStorage: Storage;\n" +
		"\tinterface URL {\n\t\treadonly href: string;\n\t}\n\tvar URL: { new (text: string): URL };\n" +
		"\tinterface RequestInit {\n\t\theaders?: string[][] | Record<string, string> | ServerHeaders;\n\t}\n" +
		"\tclass Stored {\n\t\tsize: number;\n\t}\n}\n",
	"node_modules/places/package.json": `{"name": "places", "types": "index.d.ts"}`,
	"node_modules/places/index.d.ts":   "export declare class Location {\n\tpath: string;\n\tgo(): void;\n}\n",
	"node_modules/@types/server/fetch.d.ts": "export declare class Headers {\n\tget(name: string): string | null;\n" +
		"\t[Symbol.iterator](): IterableIterator<[string, string]>;\n}\n",
}

// spreadOwnClass is a program's own class called name, with a method, and a copy of an instance.
func spreadOwnClass(name string) string {
	return "export class " + name + " {\n\tpath = '/';\n\tgo(): void {}\n}\n" +
		"export const copy = { ...new " + name + "() };"
}

// runSpread runs the rule over text under configuration, with an installed package's files beside it where given.
func runSpread(
	test *testing.T,
	text string,
	configuration string,
	installed map[string]string,
) rule_testing.Result {
	test.Helper()
	return rule_testing.RunTypedFilesWithSetup(test, NoMisusedSpread, map[string]string{"Copy.ts": text}, "Copy.ts",
		func(directory string) {
			written := map[string]string{"tsconfig.json": configuration}
			for name, contents := range installed {
				written[name] = contents
			}
			for name, contents := range written {
				path := filepath.Join(directory, filepath.FromSlash(name))
				if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
					test.Fatal(makeError)
				}
				if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
					test.Fatal(writeError)
				}
			}
		})
}

// TestNoMisusedSpreadOfALibrarysObject: a copy of a platform object that loses nothing its author missed is quiet, and
// any other is told what the spread leaves out, by the type's name. Each quiet row has one beside it that differs in
// the one thing that decides, so it can't be quiet for another reason.
func TestNoMisusedSpreadOfALibrarysObject(test *testing.T) {
	test.Parallel()
	const instance = "noClassInstanceSpreadInObject"
	const iterable = "noIterableSpreadInObject"
	const array = "noArraySpreadInObject"
	const byPrototype = "copies almost nothing of "
	const byClass = "class instances will lose"
	const byHeaders = "`new Headers(...)`"
	browser, server := spreadLibraryConfiguration, spreadNodeConfiguration
	for name, row := range map[string]struct {
		text string
		// configuration is the browser's when empty. id is "" for a copy that is quiet, and says part of what a
		// reported one is told.
		configuration string
		id            string
		says          string
	}{
		"an element's data attributes": {
			text: "export const copy = (element: HTMLElement) => ({ ...element.dataset });",
		},
		"an element's rectangle": {
			text: "export const copy = (element: Element) => ({ ...element.getBoundingClientRect() });",
			id:   instance, says: byPrototype + "`DOMRect`",
		},
		"stored items": {text: "export const copy = { ...localStorage };"},
		"stored items of an installed package's global": {
			text: "export const copy = { ...localStorage };", configuration: server,
		},
		"stored items with one more": {text: "export const copy = { ...localStorage, theme: 'dark' };"},
		"a storage in a test, one of its methods replaced and the rest lost": {
			text: "export const copy = { ...localStorage, setItem: () => { throw new Error('full'); } };",
			id:   instance, says: "has no `clear`, `getItem`, `key`, `length` or `removeItem`. Write each of them too.",
		},
		"a storage in a test, every member written": {
			text: "export const copy = { ...localStorage, length: 0, clear: () => {}, getItem: () => null, " +
				"key: () => null, removeItem: () => {}, setItem: () => {} };",
		},
		"a storage the program adds a method to, which the copy writes alone": {
			text: "declare global { interface Storage { getObject(key: string): unknown } }\n" +
				"const getObject = (key: string): unknown => JSON.parse(localStorage.getItem(key) ?? 'null');\n" +
				"export const copy = { ...localStorage, getObject };",
			id: instance, says: "has no `clear`, `getItem`, `key`, `length`, `removeItem` or `setItem`.",
		},
		"a location in a test": {text: "export const copy = { ...window.location, assign: () => undefined };"},
		"a window in a test":   {text: "export const copy = { ...window, innerWidth: 1 };"},
		"a window in a test, in a program that adds to Window": {
			text: "declare global { interface Window { dataLayer: unknown[] } }\n" +
				"export const copy = { ...window, innerWidth: 390 };",
		},
		"a navigator in a test": {text: "export const copy = { ...navigator, onLine: false };", id: instance,
			says: byPrototype + "`Navigator`"},
		"a program's own class called DOMStringMap": {
			text: spreadOwnClass("DOMStringMap"),
			id:   instance, says: byClass,
		},
		"a program's own class called Storage": {
			text: spreadOwnClass("Storage"),
			id:   instance, says: byClass,
		},
		"a program's own class called Location": {
			text: spreadOwnClass("Location"),
			id:   instance, says: byClass,
		},
		"a program's own class called Window": {
			text: spreadOwnClass("Window"),
			id:   instance, says: byClass,
		},
		"an installed package's own class called Location": {
			text:          "import { Location } from 'places';\nexport const copy = { ...new Location() };",
			configuration: server, id: instance, says: byClass,
		},
		"a script's own global class called Location": {
			text:          "class Location {\n\tpath = '/';\n\tgo(): void {}\n}\nconst copy = { ...new Location() };",
			configuration: server, id: instance, says: byClass,
		},
		"a location, or a class with a method": {
			text: "export class Place {\n\tpath = '/';\n\tgo(): void {}\n}\n" +
				"export const copy = (place: Location | Place) => ({ ...place });",
			id: instance, says: byClass,
		},
		"some of a style": {
			text: "export const copy = (style: Partial<CSSStyleDeclaration>) => ({ ...style });",
		},
		"a program's own class that can be iterated": {
			text: "export class Basket {\n\titems: string[] = [];\n" +
				"\t[Symbol.iterator](): Iterator<string> { return this.items.values(); }\n}\n" +
				"export const copy = { ...new Basket() };",
			id: iterable, says: "Iterable",
		},
		"a whole style, which Firefox copies none of": {
			text: "export const copy = (element: HTMLElement) => ({ ...element.style });",
			id:   iterable, says: "Iterable",
		},
		"an error with its name and its message copied by hand": {
			text: "export const copy = (error: Error) => ({ ...error, name: error.name, message: error.message });",
		},
		"an error with a name and a message of the copy's own, written before it": {
			text: "export const copy = (error: TypeError, name: string, message: string) => " +
				"({ name, message, ...error });",
		},
		"an error with only its message copied, so no code can tell what it is by its name": {
			text: "export const copy = (error: Error) => ({ ...error, message: error.message, stack: error.stack });",
			id:   instance, says: "Copy `message` and `name` by name",
		},
		"an error with only its name copied": {
			text: "export const copy = (error: Error) => ({ ...error, name: error.name });",
			id:   instance, says: "Copy `message` and `name` by name",
		},
		"an error with a code of the copy's own": {
			text: "export const copy = (error: Error) => ({ ...error, code: 1 });",
			id:   instance, says: "Copy `message` and `name` by name",
		},
		"an error whose name and message were taken from it first": {
			text: "export function copy(error: Error): object {\n\tconst { name, message } = error;\n" +
				"\treturn { ...error, name, message };\n}",
		},
		"several errors in one, all of it copied by hand": {
			text: "export const copy = (error: AggregateError) => " +
				"({ ...error, name: error.name, message: error.message, errors: error.errors });",
		},
		"several errors in one, and the errors not copied": {
			text: "export const copy = (error: AggregateError) => " +
				"({ ...error, name: error.name, message: error.message });",
			id: instance, says: "Copy `errors`, `message` and `name` by name",
		},
		"an error that hid another, all of it copied by hand": {
			text: "export const copy = (error: SuppressedError) => ({ ...error, name: error.name, " +
				"message: error.message, error: error.error, suppressed: error.suppressed });",
		},
		"an error that hid another, and the hidden one not copied": {
			text: "export const copy = (error: SuppressedError) => " +
				"({ ...error, name: error.name, message: error.message, error: error.error });",
			id: instance, says: "Copy `error`, `suppressed`, `message` and `name` by name",
		},
		"an error copied by hand, or a rectangle": {
			text: "export const copy = (value: Error | DOMRect) => ({ ...value, name: 'a', message: 'b' });",
			id:   instance, says: byPrototype + "`DOMRect`",
		},
		"another type's copy that writes a message": {
			text: "export const copy = (event: Event) => ({ ...event, name: 'a', message: 'seen' });",
			id:   instance, says: byPrototype + "`Event`",
		},
		"a program's own error, copied by hand and its method lost": {
			text: "export class ShopError extends Error {\n\tadvice(): string { return 'call'; }\n}\n" +
				"export const copy = (error: ShopError) => " +
				"({ ...error, name: error.name, message: error.message });",
			id: instance, says: byClass,
		},
		"a request": {
			text: "export const copy = (request: Request) => ({ ...request, headers: {} });",
			id:   instance, says: "`new Request(request, { ... })` makes another",
		},
		"a request in a log line": {
			text: "export const copy = (request: Request) => JSON.stringify({ ...request, at: 1 });",
			id:   instance, says: "For anything but another request, read each member it needs by name.",
		},
		"a request or its options": {
			text: "export const copy = (options: Request | RequestInit) => ({ ...options });",
			id:   instance, says: "`new Request(request, { ... })` makes another",
		},
		"a request's options": {text: "export const copy = (options: RequestInit) => ({ ...options });"},
		"a program's own type called Request": {
			text: "export interface Request { url: string }\n" +
				"export const copy = (request: Request) => ({ ...request });",
		},
		"an installed package's global": {
			text: "export const copy = { ...new URL('https://example.com/') };", configuration: server,
			id: instance, says: byPrototype + "`URL`",
		},
		"an installed package's global class, which may keep its data": {
			text: "export const copy = { ...new Stored() };", configuration: server, id: instance, says: byClass,
		},
		"a value typed Object": {
			text: "export const copy = (value: Object) => ({ ...value });", id: instance, says: byClass,
		},
		"headers": {
			text: "export const copy = (headers: Headers) => ({ ...headers });", id: iterable, says: byHeaders,
		},
		"what fetch takes as headers": {
			text: "export const copy = (options: RequestInit) => ({ ...options.headers });", id: array, says: byHeaders,
		},
		"a test client's headers, laid under one of its own": {
			text: "export function send(url: string, options: { headers?: HeadersInit } = {}): Promise<Response> {\n" +
				"\tconst headers = { ...(options.headers || {}), 'x-trace': '1' };\n" +
				"\treturn fetch(url, { headers });\n}",
			id: array, says: byHeaders,
		},
		"a caller's headers, laid over a default": {
			text: "export function ask(body: string, options?: { headers?: HeadersInit }): Promise<Response> {\n" +
				"\treturn fetch('/ask', { method: 'POST', " +
				"headers: { accept: 'application/json', ...options?.headers }, body });\n}",
			id: array, says: byHeaders,
		},
		"what an installed package's fetch takes as headers": {
			text: "export const copy = (options: RequestInit) => ({ ...options.headers });", configuration: server,
			id: array, says: byHeaders,
		},
		"headers as a plain record": {
			text: "export const copy = (headers: Record<string, string>) => ({ ...headers });",
		},
		"an array": {
			text: "export const copy = (list: string[]) => ({ ...list });", id: array, says: "a list of indices",
		},
		"a set": {text: "export const copy = (set: Set<string>) => ({ ...set });", id: iterable, says: "Iterable"},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			configuration, installed := browser, map[string]string(nil)
			if row.configuration != "" {
				configuration, installed = row.configuration, spreadNodePackage
			}
			result := runSpread(test, row.text, configuration, installed)
			if row.id == "" {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, row.id)
			for _, diagnostic := range result.Diagnostics {
				if !strings.Contains(diagnostic.Message.Description, row.says) {
					test.Errorf("it says %q, want it to say %q", diagnostic.Message.Description, row.says)
				}
			}
		})
	}
}
