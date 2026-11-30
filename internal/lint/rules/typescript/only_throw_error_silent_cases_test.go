package typescript

import (
	"github.com/system-inc/cohere/internal/lint/checking"
	"github.com/system-inc/cohere/internal/lint/rule"
)

// onlyThrowErrorSilentCases are the rows TestOnlyThrowErrorStaysSilent runs, described there.
var onlyThrowErrorSilentCases = []struct {
	name       string
	sourceText string
	options    rule.Given[OnlyThrowErrorOptions]
}{
	{"upstream valid case 0", "throw new Error();", rule.Given[OnlyThrowErrorOptions]{}},
	{"upstream valid case 1", "throw new Error('error');", rule.Given[OnlyThrowErrorOptions]{}},
	{"upstream valid case 2", "throw Error('error');", rule.Given[OnlyThrowErrorOptions]{}},
	{"upstream valid case 3", "\nconst e = new Error();\nthrow e;\n    ", rule.Given[OnlyThrowErrorOptions]{}},
	{
		"upstream valid case 4",
		"\ntry {\n  throw new Error();\n} catch (e) {\n  throw e;\n}\n    ",
		rule.Given[OnlyThrowErrorOptions]{},
	},
	{
		"upstream valid case 5",
		"\nfunction foo() {\n  return new Error();\n}\nthrow foo();\n    ",
		rule.Given[OnlyThrowErrorOptions]{},
	},
	{
		"upstream valid case 6",
		"\nconst foo = {\n  bar: new Error(),\n};\nthrow foo.bar;\n    ",
		rule.Given[OnlyThrowErrorOptions]{},
	},
	{
		"upstream valid case 7",
		"\nconst foo = {\n  bar: new Error(),\n};\n\nthrow foo['bar'];\n    ",
		rule.Given[OnlyThrowErrorOptions]{},
	},
	{
		"upstream valid case 8",
		"\nconst foo = {\n  bar: new Error(),\n};\n\nconst bar = 'bar';\nthrow foo[bar];\n    ",
		rule.Given[OnlyThrowErrorOptions]{},
	},
	{
		"upstream valid case 9",
		"\nclass CustomError extends Error {}\nthrow new CustomError();\n    ",
		rule.Given[OnlyThrowErrorOptions]{},
	},
	{
		"upstream valid case 10",
		"\nclass CustomError1 extends Error {}\nclass CustomError2 extends CustomError1 {}\nthrow new CustomError2();\n    ",
		rule.Given[OnlyThrowErrorOptions]{},
	},
	{"upstream valid case 11", "throw (foo = new Error());", rule.Given[OnlyThrowErrorOptions]{}},
	{"upstream valid case 12", "throw (1, 2, new Error());", rule.Given[OnlyThrowErrorOptions]{}},
	{"upstream valid case 13", "throw 'literal' && new Error();", rule.Given[OnlyThrowErrorOptions]{}},
	{"upstream valid case 14", "throw new Error() || 'literal';", rule.Given[OnlyThrowErrorOptions]{}},
	{"upstream valid case 15", "throw foo ? new Error() : new Error();", rule.Given[OnlyThrowErrorOptions]{}},
	{
		"upstream valid case 16",
		"\nfunction* foo() {\n  let index = 0;\n  throw yield index++;\n}\n    ",
		rule.Given[OnlyThrowErrorOptions]{},
	},
	{
		"upstream valid case 17",
		"\nasync function foo() {\n  throw await bar;\n}\n    ",
		rule.Given[OnlyThrowErrorOptions]{},
	},
	{
		"upstream valid case 18",
		"\nimport { Error } from './missing';\nthrow Error;\n    ",
		rule.Given[OnlyThrowErrorOptions]{},
	},
	{
		"upstream valid case 19",
		"\nclass CustomError<T, C> extends Error {}\nthrow new CustomError<string, string>();\n    ",
		rule.Given[OnlyThrowErrorOptions]{},
	},
	{
		"upstream valid case 20",
		"\nclass CustomError<T = {}> extends Error {}\nthrow new CustomError();\n    ",
		rule.Given[OnlyThrowErrorOptions]{},
	},
	{
		"upstream valid case 21",
		"\nclass CustomError<T extends object> extends Error {}\nthrow new CustomError();\n    ",
		rule.Given[OnlyThrowErrorOptions]{},
	},
	{
		"upstream valid case 22",
		"\nfunction foo() {\n  throw Object.assign(new Error('message'), { foo: 'bar' });\n}\n    ",
		rule.Given[OnlyThrowErrorOptions]{},
	},
	{
		"upstream valid case 23",
		"\nconst foo: Error | SyntaxError = bar();\nfunction bar() {\n  throw foo;\n}\n    ",
		rule.Given[OnlyThrowErrorOptions]{},
	},
	{
		"upstream valid case 24",
		"\ndeclare const foo: Error | string;\nthrow foo as Error;\n    ",
		rule.Given[OnlyThrowErrorOptions]{},
	},
	{"upstream valid case 25", "throw new Error() as Error;", rule.Given[OnlyThrowErrorOptions]{}},
	{
		"upstream valid case 26",
		"\ndeclare const nullishError: Error | undefined;\nthrow nullishError ?? new Error();\n    ",
		rule.Given[OnlyThrowErrorOptions]{},
	},
	{
		"upstream valid case 27",
		"\ndeclare const nullishError: Error | undefined;\nthrow nullishError || new Error();\n    ",
		rule.Given[OnlyThrowErrorOptions]{},
	},
	{
		"upstream valid case 28",
		"\ndeclare const nullishError: Error | undefined;\nthrow nullishError ? nullishError : new Error();\n    ",
		rule.Given[OnlyThrowErrorOptions]{},
	},
	{
		"upstream valid case 29",
		"\nfunction fun(value: any) {\n  throw value;\n}\n    ",
		rule.Given[OnlyThrowErrorOptions]{},
	},
	{
		"upstream valid case 30",
		"\nfunction fun(value: unknown) {\n  throw value;\n}\n    ",
		rule.Given[OnlyThrowErrorOptions]{},
	},
	{
		"upstream valid case 31",
		"\nfunction fun<T extends Error>(t: T): void {\n  throw t;\n}\n    ",
		rule.Given[OnlyThrowErrorOptions]{},
	},
	{
		"upstream valid case 32",
		"\nthrow undefined;\n      ",
		rule.Configured(OnlyThrowErrorOptions{Allow: []type_checking.TypeOrValueSpecifier{
			{From: type_checking.TypeOrValueSpecifierFromLib, Name: []string{"undefined"}},
		}, AllowThrowingAny: type_checking.Reference(false), AllowThrowingUnknown: type_checking.Reference(false)}),
	},
	{
		"upstream valid case 33",
		"\nclass CustomError implements Error {}\nthrow new CustomError();\n      ",
		rule.Configured(OnlyThrowErrorOptions{
			Allow: []type_checking.TypeOrValueSpecifier{
				{From: type_checking.TypeOrValueSpecifierFromFile, Name: []string{"CustomError"}},
			},
			AllowThrowingAny:     type_checking.Reference(false),
			AllowThrowingUnknown: type_checking.Reference(false),
		}),
	},
	{"upstream valid case 34", "\nthrow new Map();\n      ", rule.Configured(OnlyThrowErrorOptions{
		Allow: []type_checking.TypeOrValueSpecifier{
			{From: type_checking.TypeOrValueSpecifierFromLib, Name: []string{"Map"}},
		},
		AllowThrowingAny:     type_checking.Reference(false),
		AllowThrowingUnknown: type_checking.Reference(false),
	})},
	// upstream valid case 35 is not here. It is pinned by
	// TestOnlyThrowErrorAmbientPackageIsAHarnessLimit instead, because our fixture tsconfig
	// cannot express the program shape it needs. See that test for the measurement.
	{
		"upstream valid case 36",
		"\nfunction func<T1, T2>() {\n  let err: Promise<T1> | Promise<T2>;\n  throw err;\n}\n      ",
		rule.Configured(OnlyThrowErrorOptions{AllowInline: []string{"Promise"}}),
	},
	{
		"upstream valid case 37",
		"\ntry {\n} catch (e) {\n  throw e;\n}\n      ",
		rule.Configured(OnlyThrowErrorOptions{
			AllowRethrowing:      type_checking.Reference(true),
			AllowThrowingAny:     type_checking.Reference(false),
			AllowThrowingUnknown: type_checking.Reference(false),
		}),
	},
	{
		"upstream valid case 38",
		"\ntry {\n} catch (eOuter) {\n  try {\n    if (Math.random() > 0.5) {\n      throw eOuter;\n    }\n  } catch (eInner) {\n    if (Math.random() > 0.5) {\n      throw eOuter;\n    } else {\n      throw eInner;\n    }\n  }\n}\n      ",
		rule.Configured(OnlyThrowErrorOptions{
			AllowRethrowing:      type_checking.Reference(true),
			AllowThrowingAny:     type_checking.Reference(false),
			AllowThrowingUnknown: type_checking.Reference(false),
		}),
	},
	{
		"upstream valid case 39",
		"\nPromise.reject('foo').catch(e => {\n  throw e;\n});\n      ",
		rule.Configured(OnlyThrowErrorOptions{
			AllowRethrowing:      type_checking.Reference(true),
			AllowThrowingAny:     type_checking.Reference(false),
			AllowThrowingUnknown: type_checking.Reference(false),
		}),
	},
	{
		"upstream valid case 40",
		"\nasync function foo() {\n  throw await Promise.resolve(new Error('error'));\n}\n      ",
		rule.Configured(OnlyThrowErrorOptions{AllowThrowingAny: type_checking.Reference(false)}),
	},
	{
		"upstream valid case 41",
		"\nfunction* foo(): Generator<number, void, Error> {\n  throw yield 303;\n}\n      ",
		rule.Configured(OnlyThrowErrorOptions{AllowThrowingAny: type_checking.Reference(false)}),
	},
}
