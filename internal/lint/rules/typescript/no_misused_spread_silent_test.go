package typescript

import (
	"testing"

	"github.com/system-inc/cohere/internal/lint/checking"
	"github.com/system-inc/cohere/internal/lint/rule"
	"github.com/system-inc/cohere/internal/lint/testing"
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
