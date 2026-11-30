package typescript

import (
	"github.com/system-inc/cohere/internal/lint/checking"
	"github.com/system-inc/cohere/internal/lint/rule"
)

// onlyThrowErrorFiresCases are the rows TestOnlyThrowErrorFires runs, described there.
var onlyThrowErrorFiresCases = []struct {
	name       string
	sourceText string
	options    rule.Given[OnlyThrowErrorOptions]
	wantIds    []string
}{
	{"upstream invalid case 0", "throw undefined;", rule.Given[OnlyThrowErrorOptions]{}, []string{"undef"}},
	{"upstream invalid case 1", "throw new String('');", rule.Given[OnlyThrowErrorOptions]{}, []string{"object"}},
	{"upstream invalid case 2", "throw 'error';", rule.Given[OnlyThrowErrorOptions]{}, []string{"object"}},
	{"upstream invalid case 3", "throw 0;", rule.Given[OnlyThrowErrorOptions]{}, []string{"object"}},
	{"upstream invalid case 4", "throw false;", rule.Given[OnlyThrowErrorOptions]{}, []string{"object"}},
	{"upstream invalid case 5", "throw null;", rule.Given[OnlyThrowErrorOptions]{}, []string{"object"}},
	{"upstream invalid case 6", "throw {};", rule.Given[OnlyThrowErrorOptions]{}, []string{"object"}},
	{"upstream invalid case 7", "throw 'a' + 'b';", rule.Given[OnlyThrowErrorOptions]{}, []string{"object"}},
	{
		"upstream invalid case 8",
		"\nconst a = '';\nthrow a + 'b';\n      ",
		rule.Given[OnlyThrowErrorOptions]{},
		[]string{"object"},
	},
	{"upstream invalid case 9", "throw (foo = 'error');", rule.Given[OnlyThrowErrorOptions]{}, []string{"object"}},
	{
		"upstream invalid case 10",
		"throw (new Error(), 1, 2, 3);",
		rule.Given[OnlyThrowErrorOptions]{},
		[]string{"object"},
	},
	{
		"upstream invalid case 11",
		"throw 'literal' && 'not an Error';",
		rule.Given[OnlyThrowErrorOptions]{},
		[]string{"object"},
	},
	{
		"upstream invalid case 12",
		"throw 'literal' || new Error();",
		rule.Given[OnlyThrowErrorOptions]{},
		[]string{"object"},
	},
	{
		"upstream invalid case 13",
		"throw new Error() && 'literal';",
		rule.Given[OnlyThrowErrorOptions]{},
		[]string{"object"},
	},
	{
		"upstream invalid case 14",
		"throw 'literal' ?? new Error();",
		rule.Given[OnlyThrowErrorOptions]{},
		[]string{"object"},
	},
	{
		"upstream invalid case 15",
		"throw foo ? 'not an Error' : 'literal';",
		rule.Given[OnlyThrowErrorOptions]{},
		[]string{"object"},
	},
	{
		"upstream invalid case 16",
		"throw foo ? new Error() : 'literal';",
		rule.Given[OnlyThrowErrorOptions]{},
		[]string{"object"},
	},
	{
		"upstream invalid case 17",
		"throw foo ? 'literal' : new Error();",
		rule.Given[OnlyThrowErrorOptions]{},
		[]string{"object"},
	},
	{"upstream invalid case 18", "throw `${err}`;", rule.Given[OnlyThrowErrorOptions]{}, []string{"object"}},
	{
		"upstream invalid case 19",
		"\nconst err = 'error';\nthrow err;\n      ",
		rule.Given[OnlyThrowErrorOptions]{},
		[]string{"object"},
	},
	{
		"upstream invalid case 20",
		"\nfunction foo(msg) {}\nthrow foo('error');\n      ",
		rule.Given[OnlyThrowErrorOptions]{},
		[]string{"object"},
	},
	{
		"upstream invalid case 21",
		"\nconst foo = {\n  msg: 'error',\n};\nthrow foo.msg;\n      ",
		rule.Given[OnlyThrowErrorOptions]{},
		[]string{"object"},
	},
	{
		"upstream invalid case 22",
		"\nconst foo = {\n  msg: undefined,\n};\nthrow foo.msg;\n      ",
		rule.Given[OnlyThrowErrorOptions]{},
		[]string{"undef"},
	},
	{
		"upstream invalid case 23",
		"\nclass CustomError {}\nthrow new CustomError();\n      ",
		rule.Given[OnlyThrowErrorOptions]{},
		[]string{"object"},
	},
	{
		"upstream invalid case 24",
		"\nclass Foo {}\nclass CustomError extends Foo {}\nthrow new CustomError();\n      ",
		rule.Given[OnlyThrowErrorOptions]{},
		[]string{"object"},
	},
	{
		"upstream invalid case 25",
		"\nconst Error = null;\nthrow Error;\n      ",
		rule.Given[OnlyThrowErrorOptions]{},
		[]string{"object"},
	},
	{
		"upstream invalid case 26",
		"\nimport { Error } from './class';\nthrow new Error();\n      ",
		rule.Given[OnlyThrowErrorOptions]{},
		[]string{"object"},
	},
	{
		"upstream invalid case 27",
		"\nclass CustomError<T extends object> extends Foo {}\nthrow new CustomError();\n      ",
		rule.Given[OnlyThrowErrorOptions]{},
		[]string{"object"},
	},
	{
		"upstream invalid case 28",
		"\nfunction foo<T>() {\n  const res: T;\n  throw res;\n}\n      ",
		rule.Given[OnlyThrowErrorOptions]{},
		[]string{"object"},
	},
	{
		"upstream invalid case 29",
		"\nfunction foo<T>(fn: () => Promise<T>) {\n  const promise = fn();\n  const res = promise.then(() => {}).catch(() => {});\n  throw res;\n}\n      ",
		rule.Given[OnlyThrowErrorOptions]{},
		[]string{"object"},
	},
	{
		"upstream invalid case 30",
		"\nfunction foo() {\n  throw Object.assign({ foo: 'foo' }, { bar: 'bar' });\n}\n      ",
		rule.Given[OnlyThrowErrorOptions]{},
		[]string{"object"},
	},
	{
		"upstream invalid case 31",
		"\nconst foo: Error | { bar: string } = bar();\nfunction bar() {\n  throw foo;\n}\n      ",
		rule.Given[OnlyThrowErrorOptions]{},
		[]string{"object"},
	},
	{
		"upstream invalid case 32",
		"\ndeclare const foo: Error | string;\nthrow foo as string;\n      ",
		rule.Given[OnlyThrowErrorOptions]{},
		[]string{"object"},
	},
	{
		"upstream invalid case 33",
		"\nfunction fun(value: any) {\n  throw value;\n}\n      ",
		rule.Configured(OnlyThrowErrorOptions{AllowThrowingAny: type_checking.Reference(false)}),
		[]string{"object"},
	},
	{
		"upstream invalid case 34",
		"\nfunction fun(value: unknown) {\n  throw value;\n}\n      ",
		rule.Configured(OnlyThrowErrorOptions{AllowThrowingUnknown: type_checking.Reference(false)}),
		[]string{"object"},
	},
	{
		"upstream invalid case 35",
		"\nfunction fun<T extends number>(t: T): void {\n  throw t;\n}\n      ",
		rule.Given[OnlyThrowErrorOptions]{},
		[]string{"object"},
	},
	{
		"upstream invalid case 36",
		"\nfunction func<T1, T2>() {\n  let err: Promise<T1> | Promise<T2> | void;\n  throw err;\n}\n      ",
		rule.Configured(OnlyThrowErrorOptions{AllowInline: []string{"Promise"}}),
		[]string{"object"},
	},
	{
		"upstream invalid case 37",
		"\nclass UnknownError implements Error {}\nthrow new UnknownError();\n      ",
		rule.Configured(OnlyThrowErrorOptions{
			Allow: []type_checking.TypeOrValueSpecifier{
				{From: type_checking.TypeOrValueSpecifierFromFile, Name: []string{"CustomError"}},
			},
			AllowThrowingAny:     type_checking.Reference(false),
			AllowThrowingUnknown: type_checking.Reference(false),
		}),
		[]string{"object"},
	},
	{
		"upstream invalid case 38",
		"\nlet x = 1;\nPromise.reject('foo').catch(e => {\n  throw x;\n});\n      ",
		rule.Configured(OnlyThrowErrorOptions{
			AllowRethrowing:      type_checking.Reference(true),
			AllowThrowingAny:     type_checking.Reference(false),
			AllowThrowingUnknown: type_checking.Reference(false),
		}),
		[]string{"object"},
	},
	{
		"upstream invalid case 39",
		"\nPromise.reject('foo').catch((...e) => {\n  throw e;\n});\n      ",
		rule.Configured(OnlyThrowErrorOptions{
			AllowRethrowing:      type_checking.Reference(true),
			AllowThrowingAny:     type_checking.Reference(false),
			AllowThrowingUnknown: type_checking.Reference(false),
		}),
		[]string{"object"},
	},
	{
		"upstream invalid case 40",
		"\ndeclare const x: any[];\nPromise.reject('foo').catch(...x, e => {\n  throw e;\n});\n      ",
		rule.Configured(OnlyThrowErrorOptions{
			AllowRethrowing:      type_checking.Reference(true),
			AllowThrowingAny:     type_checking.Reference(false),
			AllowThrowingUnknown: type_checking.Reference(false),
		}),
		[]string{"object"},
	},
	{
		"upstream invalid case 41",
		"\ndeclare const x: any[];\nPromise.reject('foo').then(...x, e => {\n  throw e;\n});\n      ",
		rule.Configured(OnlyThrowErrorOptions{
			AllowRethrowing:      type_checking.Reference(true),
			AllowThrowingAny:     type_checking.Reference(false),
			AllowThrowingUnknown: type_checking.Reference(false),
		}),
		[]string{"object"},
	},
	{
		"upstream invalid case 42",
		"\ndeclare const onFulfilled: any;\ndeclare const x: any[];\nPromise.reject('foo').then(onFulfilled, ...x, e => {\n  throw e;\n});\n      ",
		rule.Configured(OnlyThrowErrorOptions{
			AllowRethrowing:      type_checking.Reference(true),
			AllowThrowingAny:     type_checking.Reference(false),
			AllowThrowingUnknown: type_checking.Reference(false),
		}),
		[]string{"object"},
	},
	{
		"upstream invalid case 43",
		"\nPromise.reject('foo').then((...e) => {\n  throw e;\n});\n      ",
		rule.Configured(OnlyThrowErrorOptions{
			AllowRethrowing:      type_checking.Reference(true),
			AllowThrowingAny:     type_checking.Reference(false),
			AllowThrowingUnknown: type_checking.Reference(false),
		}),
		[]string{"object"},
	},
	{
		"upstream invalid case 44",
		"\nPromise.reject('foo').then(e => {\n  throw globalThis;\n});\n      ",
		rule.Configured(OnlyThrowErrorOptions{
			AllowRethrowing:      type_checking.Reference(true),
			AllowThrowingAny:     type_checking.Reference(false),
			AllowThrowingUnknown: type_checking.Reference(false),
		}),
		[]string{"object"},
	},
	{
		"upstream invalid case 45",
		"\nasync function foo() {\n  throw await bar;\n}\n      ",
		rule.Configured(OnlyThrowErrorOptions{AllowThrowingAny: type_checking.Reference(false)}),
		[]string{"object"},
	},
	{
		"upstream invalid case 46",
		"\nasync function foo() {\n  throw await Promise.resolve<number>(303);\n}\n      ",
		rule.Configured(OnlyThrowErrorOptions{AllowThrowingAny: type_checking.Reference(false)}),
		[]string{"object"},
	},
}
