package typescript

import (
	"testing"

	"github.com/system-inc/cohere/internal/lint/rule"
	"github.com/system-inc/cohere/internal/lint/testing"
)

// TestNoMisusedSpreadFires is upstream's invalid list, with the ids it records per case.
//
// Upstream invalid 0 through 13 are absent: they are the string branch, which cohere drops on
// purpose, and they sit in TestNoMisusedSpreadLeavesStringSpreadAlone as must-stay-silent rows.
//
// Seven of the rule's nine message ids appear here; the other two are the suggestion ids, which no
// finding carries and which TestNoMisusedSpreadSuggestions asserts instead.
//
// The ordering of the object cascade is what most of these rows really pin. A Map is iterable, an
// array is iterable, and a class instance can be, so several of these inputs satisfy two arms at
// once and the id recorded is the one the earlier arm produces.
func TestNoMisusedSpreadFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		fileName   string
		sourceText string
		options    rule.Given[NoMisusedSpreadOptions]
		wantIds    []string
	}{
		{
			"upstream invalid 14",
			"file.ts",
			"const o = { ...[1, 2, 3] };",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noArraySpreadInObject"},
		},
		{
			"upstream invalid 15",
			"file.ts",
			"\nconst arr = [1, 2, 3];\nconst o = { ...arr };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noArraySpreadInObject"},
		},
		{
			"upstream invalid 16",
			"file.ts",
			"\nconst arr = [1, 2, 3] as const;\nconst o = { ...arr };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noArraySpreadInObject"},
		},
		{
			"upstream invalid 17",
			"file.ts",
			"\ndeclare const arr: number[];\nconst o = { ...arr };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noArraySpreadInObject"},
		},
		{
			"upstream invalid 18",
			"file.ts",
			"\ndeclare const arr: readonly number[];\nconst o = { ...arr };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noArraySpreadInObject"},
		},
		{
			"upstream invalid 19",
			"file.ts",
			"\ndeclare const arr: number[] | string[];\nconst o = { ...arr };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noArraySpreadInObject"},
		},
		{
			"upstream invalid 20",
			"file.ts",
			"\ndeclare const arr: number[] & string[];\nconst o = { ...arr };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noArraySpreadInObject"},
		},
		{
			"upstream invalid 21",
			"file.ts",
			"\ndeclare function getArray(): number[];\nconst o = { ...getArray() };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noArraySpreadInObject"},
		},
		{
			"upstream invalid 22",
			"file.ts",
			"\ndeclare function getArray(): readonly number[];\nconst o = { ...getArray() };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noArraySpreadInObject"},
		},
		{
			"upstream invalid 23",
			"file.ts",
			"const o = { ...new Set([1, 2, 3]) };",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noIterableSpreadInObject"},
		},
		{
			"upstream invalid 24",
			"file.ts",
			"\nconst set = new Set([1, 2, 3]);\nconst o = { ...set };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noIterableSpreadInObject"},
		},
		{
			"upstream invalid 25",
			"file.ts",
			"\ndeclare const set: Set<number>;\nconst o = { ...set };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noIterableSpreadInObject"},
		},
		{
			"upstream invalid 26",
			"file.ts",
			"\ndeclare const set: WeakSet<object>;\nconst o = { ...set };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noClassInstanceSpreadInObject"},
		},
		{
			"upstream invalid 27",
			"file.ts",
			"\ndeclare const set: ReadonlySet<number>;\nconst o = { ...set };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noIterableSpreadInObject"},
		},
		{
			"upstream invalid 28",
			"file.ts",
			"\ndeclare const set: Set<number> | { a: number };\nconst o = { ...set };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noIterableSpreadInObject"},
		},
		{
			"upstream invalid 29",
			"file.ts",
			"\ndeclare function getSet(): Set<number>;\nconst o = { ...getSet() };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noIterableSpreadInObject"},
		},
		{
			"upstream invalid 30",
			"file.ts",
			"\nconst o = {\n  ...new Map([\n    ['test-1', 1],\n    ['test-2', 2],\n  ]),\n};\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noMapSpreadInObject"},
		},
		{
			"upstream invalid 31",
			"file.ts",
			"\nconst map = new Map([\n  ['test-1', 1],\n  ['test-2', 2],\n]);\n\nconst o = { ...map };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noMapSpreadInObject"},
		},
		{
			"upstream invalid 32",
			"file.ts",
			"\ndeclare const map: Map<string, number>;\nconst o = { ...map };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noMapSpreadInObject"},
		},
		{
			"upstream invalid 33",
			"file.ts",
			"\n        declare const map: Map<string, number>;\n        const o = { ...(map) };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noMapSpreadInObject"},
		},
		{
			"upstream invalid 34",
			"file.ts",
			"\ndeclare const map: Map<string, number>;\nconst o = { ...(map, map) };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noMapSpreadInObject"},
		},
		{
			"upstream invalid 35",
			"file.ts",
			"\ndeclare const map: Map<string, number>;\nconst others = { a: 1 };\nconst o = { ...map, ...others };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noMapSpreadInObject"},
		},
		{
			"upstream invalid 36",
			"file.ts",
			"\ndeclare const map: Map<string, number>;\nconst o = { other: 1, ...map };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noMapSpreadInObject"},
		},
		{
			"upstream invalid 37",
			"file.ts",
			"\ndeclare const map: ReadonlyMap<string, number>;\nconst o = { ...map };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noMapSpreadInObject"},
		},
		{
			"upstream invalid 38",
			"file.ts",
			"\ndeclare const map: WeakMap<{ a: number }, string>;\nconst o = { ...map };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noMapSpreadInObject"},
		},
		{
			"upstream invalid 39",
			"file.ts",
			"\ndeclare const map: Map<string, number> | { a: number };\nconst o = { ...map };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noMapSpreadInObject"},
		},
		{
			"upstream invalid 40",
			"file.ts",
			"\ndeclare function getMap(): Map<string, number>;\nconst o = { ...getMap() };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noMapSpreadInObject"},
		},
		{
			"upstream invalid 41",
			"file.ts",
			"\ndeclare const a: Map<boolean, string> & Set<number>;\nconst o = { ...a };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noMapSpreadInObject"},
		},
		{
			"upstream invalid 42",
			"file.ts",
			"\nconst ref = new WeakRef({ a: 1 });\nconst o = { ...ref };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noClassInstanceSpreadInObject"},
		},
		{
			"upstream invalid 43",
			"file.ts",
			"\nconst promise = new Promise(() => {});\nconst o = { ...promise };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noPromiseSpreadInObject"},
		},
		{
			"upstream invalid 44",
			"file.ts",
			"\ndeclare const promise: Promise<{ a: 1 }>;\nasync function foo() {\n  return { ...(promise || {}) };\n}\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noPromiseSpreadInObject"},
		},
		{
			"upstream invalid 45",
			"file.ts",
			"\ndeclare const promise: Promise<any>;\nasync function foo() {\n  return { ...(Math.random() < 0.5 ? promise : {}) };\n}\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noPromiseSpreadInObject"},
		},
		{
			"upstream invalid 46",
			"file.ts",
			"\nfunction withPromise<P extends Promise<void>>(promise: P) {\n  return { ...promise };\n}\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noPromiseSpreadInObject"},
		},
		{
			"upstream invalid 47",
			"file.ts",
			"\ndeclare const maybePromise: Promise<number> | { a: number };\nconst o = { ...maybePromise };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noPromiseSpreadInObject"},
		},
		{
			"upstream invalid 48",
			"file.ts",
			"\ndeclare const promise: Promise<number> & { a: number };\nconst o = { ...promise };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noPromiseSpreadInObject"},
		},
		{
			"upstream invalid 49",
			"file.ts",
			"\ndeclare function getPromise(): Promise<number>;\nconst o = { ...getPromise() };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noPromiseSpreadInObject"},
		},
		{
			"upstream invalid 50",
			"file.ts",
			"\ndeclare function getPromise<T extends Promise<number>>(arg: T): T;\nconst o = { ...getPromise() };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noPromiseSpreadInObject"},
		},
		{
			"upstream invalid 51",
			"file.ts",
			"\nfunction f() {}\n\nconst o = { ...f };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noFunctionSpreadInObject"},
		},
		{
			"upstream invalid 52",
			"file.ts",
			"\ninterface FunctionWithProps {\n  (): string;\n  prop: boolean;\n}\n\ntype FunctionWithoutProps = () => string;\n\ndeclare const obj: FunctionWithProps | FunctionWithoutProps | object;\n\nconst o = { ...obj };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noFunctionSpreadInObject"},
		},
		{
			"upstream invalid 53",
			"file.ts",
			"\nconst f = () => {};\n\nconst o = { ...f };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noFunctionSpreadInObject"},
		},
		{
			"upstream invalid 54",
			"file.ts",
			"\ndeclare function f(): void;\n\nconst o = { ...f };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noFunctionSpreadInObject"},
		},
		{
			"upstream invalid 55",
			"file.ts",
			"\ndeclare function getFunction(): () => void;\n\nconst o = { ...getFunction() };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noFunctionSpreadInObject"},
		},
		{
			"upstream invalid 56",
			"file.ts",
			"\ndeclare const f: () => void;\n\nconst o = { ...f };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noFunctionSpreadInObject"},
		},
		{
			"upstream invalid 57",
			"file.ts",
			"\ndeclare const f: () => void | { a: number };\n\nconst o = { ...f };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noFunctionSpreadInObject"},
		},
		{
			"upstream invalid 58",
			"file.ts",
			"\nfunction* generator() {}\n\nconst o = { ...generator };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noFunctionSpreadInObject"},
		},
		{
			"upstream invalid 59",
			"file.ts",
			"\nconst iterator = {\n  *[Symbol.iterator]() {\n    yield 'test';\n  },\n};\n\nconst o = { ...iterator };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noIterableSpreadInObject"},
		},
		{
			"upstream invalid 60",
			"file.ts",
			"\ntype CustomIterable = {\n  [Symbol.iterator]: () => Generator<string>;\n};\n\nconst iterator: CustomIterable = {\n  *[Symbol.iterator]() {\n    yield 'test';\n  },\n};\n\nconst a = { ...iterator };\n      ",
			rule.Configured(NoMisusedSpreadOptions{AllowInline: []string{"AnotherIterable"}}),
			[]string{"noIterableSpreadInObject"},
		},
		{
			"upstream invalid 62",
			"file.ts",
			"\ndeclare const iterator: Iterable<string>;\n\nconst o = { ...iterator };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noIterableSpreadInObject"},
		},
		{
			"upstream invalid 63",
			"file.ts",
			"\ndeclare const iterator: Iterable<string> | { a: number };\n\nconst o = { ...iterator };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noIterableSpreadInObject"},
		},
		{
			"upstream invalid 64",
			"file.ts",
			"\ndeclare function getIterable(): Iterable<string>;\n\nconst o = { ...getIterable() };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noIterableSpreadInObject"},
		},
		{
			"upstream invalid 65",
			"file.ts",
			"\nclass A {\n  [Symbol.iterator]() {\n    return {\n      next() {\n        return { done: true, value: undefined };\n      },\n    };\n  }\n}\n\nconst a = { ...new A() };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noIterableSpreadInObject"},
		},
		{
			"upstream invalid 66",
			"file.ts",
			"\nconst o = { ...new Date() };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noClassInstanceSpreadInObject"},
		},
		{
			"upstream invalid 67",
			"file.ts",
			"\ndeclare class HTMLElementLike {}\ndeclare const element: HTMLElementLike;\nconst o = { ...element };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noClassInstanceSpreadInObject"},
		},
		{
			"upstream invalid 68",
			"file.ts",
			"\ndeclare const regex: RegExp;\nconst o = { ...regex };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noClassInstanceSpreadInObject"},
		},
		{
			"upstream invalid 77",
			"file.ts",
			"\nclass A {}\n\nconst o = { ...A };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noClassDeclarationSpreadInObject"},
		},
		{
			"upstream invalid 78",
			"file.ts",
			"\nconst A = class {};\n\nconst o = { ...A };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noClassDeclarationSpreadInObject"},
		},
		{
			"upstream invalid 79",
			"file.ts",
			"\nclass Declaration {\n  declaration?: boolean;\n}\nconst Expression = class {\n  expression?: boolean;\n};\n\ndeclare const either: typeof Declaration | typeof Expression;\n\nconst o = { ...either };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noClassDeclarationSpreadInObject"},
		},
		{
			"upstream invalid 80",
			"file.ts",
			"\nconst A = Set<number>;\n\nconst o = { ...A };\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noClassDeclarationSpreadInObject"},
		},
		{
			"upstream invalid 81",
			"file.ts",
			"\nconst a = {\n  ...class A {\n    static value = 1;\n    nonStatic = 2;\n  },\n};\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noClassDeclarationSpreadInObject"},
		},
		{
			"upstream invalid 82",
			"file.ts",
			"\n        const a = { ...(class A { static value = 1 }) }\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noClassDeclarationSpreadInObject"},
		},
		{
			"upstream invalid 84",
			"file.tsx",
			"\nconst o = <div {...[1, 2, 3]} />;\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noArraySpreadInObject"},
		},
		{
			"upstream invalid 85",
			"file.tsx",
			"\nclass A {}\n\nconst o = <div {...A} />;\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noClassDeclarationSpreadInObject"},
		},
		{
			"upstream invalid 86",
			"file.tsx",
			"\nconst o = <div {...new Date()} />;\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noClassInstanceSpreadInObject"},
		},
		{
			"upstream invalid 87",
			"file.tsx",
			"\nfunction f() {}\n\nconst o = <div {...f} />;\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noFunctionSpreadInObject"},
		},
		{
			"upstream invalid 88",
			"file.tsx",
			"\nconst o = <div {...new Set([1, 2, 3])} />;\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noIterableSpreadInObject"},
		},
		{
			"upstream invalid 89",
			"file.tsx",
			"\ndeclare const map: Map<string, number>;\n\nconst o = <div {...map} />;\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noMapSpreadInObject"},
		},
		{
			"upstream invalid 90",
			"file.tsx",
			"\nconst promise = new Promise(() => {});\n\nconst o = <div {...promise} />;\n      ",
			rule.Given[NoMisusedSpreadOptions]{},
			[]string{"noPromiseSpreadInObject"},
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
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)
		})
	}
}
