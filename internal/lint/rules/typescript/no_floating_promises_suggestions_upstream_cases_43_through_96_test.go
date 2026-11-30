package typescript

import (
	"github.com/system-inc/cohere/internal/lint/checking"
	"github.com/system-inc/cohere/internal/lint/rule"
)

// noFloatingPromisesSuggestionsUpstreamCases43Through96 holds the rows of
// TestNoFloatingPromisesSuggestionsRewriteTheSource for upstream invalid cases 43 through 96.
func noFloatingPromisesSuggestionsUpstreamCases43Through96() []noFloatingPromisesSuggestionsCase {
	return []noFloatingPromisesSuggestionsCase{
		{
			"upstream invalid case 43",
			"\nPromise.reject() || 3;\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[][]noFloatingPromisesSuggestion{{
				{"floatingFixVoid", "\nvoid (Promise.reject() || 3);\n      "},
				{"floatingFixAwait", "\nawait (Promise.reject() || 3);\n      "},
			}},
		},
		{
			"upstream invalid case 44",
			"\nvoid Promise.resolve().then(() => {}, undefined);\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreVoid: type_checking.Reference(false)}),
			[][]noFloatingPromisesSuggestion{
				{{"floatingFixAwait", "\nawait Promise.resolve().then(() => {}, undefined);\n      "}},
			},
		},
		{
			"upstream invalid case 45",
			"\ndeclare const maybeCallable: string | (() => void);\nPromise.resolve().then(() => {}, maybeCallable);\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreVoid: type_checking.Reference(false)}),
			[][]noFloatingPromisesSuggestion{{{
				"floatingFixAwait",
				"\ndeclare const maybeCallable: string | (() => void);\nawait Promise.resolve().then(() => {}, maybeCallable);\n      ",
			}}},
		},
		{
			"upstream invalid case 46",
			"\ndeclare const maybeCallable: string | (() => void);\ndeclare const definitelyCallable: () => void;\nPromise.resolve().then(() => {}, undefined);\nPromise.resolve().then(() => {}, null);\nPromise.resolve().then(() => {}, 3);\nPromise.resolve().then(() => {}, maybeCallable);\nPromise.resolve().then(() => {}, definitelyCallable);\n\nPromise.resolve().catch(undefined);\nPromise.resolve().catch(null);\nPromise.resolve().catch(3);\nPromise.resolve().catch(maybeCallable);\nPromise.resolve().catch(definitelyCallable);\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreVoid: type_checking.Reference(false)}),
			[][]noFloatingPromisesSuggestion{
				{{
					"floatingFixAwait",
					"\ndeclare const maybeCallable: string | (() => void);\ndeclare const definitelyCallable: () => void;\nawait Promise.resolve().then(() => {}, undefined);\nPromise.resolve().then(() => {}, null);\nPromise.resolve().then(() => {}, 3);\nPromise.resolve().then(() => {}, maybeCallable);\nPromise.resolve().then(() => {}, definitelyCallable);\n\nPromise.resolve().catch(undefined);\nPromise.resolve().catch(null);\nPromise.resolve().catch(3);\nPromise.resolve().catch(maybeCallable);\nPromise.resolve().catch(definitelyCallable);\n      ",
				}},
				{{
					"floatingFixAwait",
					"\ndeclare const maybeCallable: string | (() => void);\ndeclare const definitelyCallable: () => void;\nPromise.resolve().then(() => {}, undefined);\nawait Promise.resolve().then(() => {}, null);\nPromise.resolve().then(() => {}, 3);\nPromise.resolve().then(() => {}, maybeCallable);\nPromise.resolve().then(() => {}, definitelyCallable);\n\nPromise.resolve().catch(undefined);\nPromise.resolve().catch(null);\nPromise.resolve().catch(3);\nPromise.resolve().catch(maybeCallable);\nPromise.resolve().catch(definitelyCallable);\n      ",
				}},
				{{
					"floatingFixAwait",
					"\ndeclare const maybeCallable: string | (() => void);\ndeclare const definitelyCallable: () => void;\nPromise.resolve().then(() => {}, undefined);\nPromise.resolve().then(() => {}, null);\nawait Promise.resolve().then(() => {}, 3);\nPromise.resolve().then(() => {}, maybeCallable);\nPromise.resolve().then(() => {}, definitelyCallable);\n\nPromise.resolve().catch(undefined);\nPromise.resolve().catch(null);\nPromise.resolve().catch(3);\nPromise.resolve().catch(maybeCallable);\nPromise.resolve().catch(definitelyCallable);\n      ",
				}},
				{{
					"floatingFixAwait",
					"\ndeclare const maybeCallable: string | (() => void);\ndeclare const definitelyCallable: () => void;\nPromise.resolve().then(() => {}, undefined);\nPromise.resolve().then(() => {}, null);\nPromise.resolve().then(() => {}, 3);\nawait Promise.resolve().then(() => {}, maybeCallable);\nPromise.resolve().then(() => {}, definitelyCallable);\n\nPromise.resolve().catch(undefined);\nPromise.resolve().catch(null);\nPromise.resolve().catch(3);\nPromise.resolve().catch(maybeCallable);\nPromise.resolve().catch(definitelyCallable);\n      ",
				}},
				{{
					"floatingFixAwait",
					"\ndeclare const maybeCallable: string | (() => void);\ndeclare const definitelyCallable: () => void;\nPromise.resolve().then(() => {}, undefined);\nPromise.resolve().then(() => {}, null);\nPromise.resolve().then(() => {}, 3);\nPromise.resolve().then(() => {}, maybeCallable);\nPromise.resolve().then(() => {}, definitelyCallable);\n\nawait Promise.resolve().catch(undefined);\nPromise.resolve().catch(null);\nPromise.resolve().catch(3);\nPromise.resolve().catch(maybeCallable);\nPromise.resolve().catch(definitelyCallable);\n      ",
				}},
				{{
					"floatingFixAwait",
					"\ndeclare const maybeCallable: string | (() => void);\ndeclare const definitelyCallable: () => void;\nPromise.resolve().then(() => {}, undefined);\nPromise.resolve().then(() => {}, null);\nPromise.resolve().then(() => {}, 3);\nPromise.resolve().then(() => {}, maybeCallable);\nPromise.resolve().then(() => {}, definitelyCallable);\n\nPromise.resolve().catch(undefined);\nawait Promise.resolve().catch(null);\nPromise.resolve().catch(3);\nPromise.resolve().catch(maybeCallable);\nPromise.resolve().catch(definitelyCallable);\n      ",
				}},
				{{
					"floatingFixAwait",
					"\ndeclare const maybeCallable: string | (() => void);\ndeclare const definitelyCallable: () => void;\nPromise.resolve().then(() => {}, undefined);\nPromise.resolve().then(() => {}, null);\nPromise.resolve().then(() => {}, 3);\nPromise.resolve().then(() => {}, maybeCallable);\nPromise.resolve().then(() => {}, definitelyCallable);\n\nPromise.resolve().catch(undefined);\nPromise.resolve().catch(null);\nawait Promise.resolve().catch(3);\nPromise.resolve().catch(maybeCallable);\nPromise.resolve().catch(definitelyCallable);\n      ",
				}},
				{{
					"floatingFixAwait",
					"\ndeclare const maybeCallable: string | (() => void);\ndeclare const definitelyCallable: () => void;\nPromise.resolve().then(() => {}, undefined);\nPromise.resolve().then(() => {}, null);\nPromise.resolve().then(() => {}, 3);\nPromise.resolve().then(() => {}, maybeCallable);\nPromise.resolve().then(() => {}, definitelyCallable);\n\nPromise.resolve().catch(undefined);\nPromise.resolve().catch(null);\nPromise.resolve().catch(3);\nawait Promise.resolve().catch(maybeCallable);\nPromise.resolve().catch(definitelyCallable);\n      ",
				}},
			},
		},
		{
			"upstream invalid case 47",
			"\nPromise.reject() || 3;\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreVoid: type_checking.Reference(false)}),
			[][]noFloatingPromisesSuggestion{{{"floatingFixAwait", "\nawait (Promise.reject() || 3);\n      "}}},
		},
		{
			"upstream invalid case 48",
			"\nPromise.reject().finally(() => {});\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[][]noFloatingPromisesSuggestion{{
				{"floatingFixVoid", "\nvoid Promise.reject().finally(() => {});\n      "},
				{"floatingFixAwait", "\nawait Promise.reject().finally(() => {});\n      "},
			}},
		},
		{
			"upstream invalid case 49",
			"\nPromise.reject()\n  .finally(() => {})\n  .finally(() => {});\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreVoid: type_checking.Reference(false)}),
			[][]noFloatingPromisesSuggestion{
				{{"floatingFixAwait", "\nawait Promise.reject()\n  .finally(() => {})\n  .finally(() => {});\n      "}},
			},
		},
		{
			"upstream invalid case 50",
			"\nPromise.reject()\n  .finally(() => {})\n  .finally(() => {})\n  .finally(() => {});\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[][]noFloatingPromisesSuggestion{{
				{
					"floatingFixVoid",
					"\nvoid Promise.reject()\n  .finally(() => {})\n  .finally(() => {})\n  .finally(() => {});\n      ",
				},
				{
					"floatingFixAwait",
					"\nawait Promise.reject()\n  .finally(() => {})\n  .finally(() => {})\n  .finally(() => {});\n      ",
				},
			}},
		},
		{
			"upstream invalid case 51",
			"\nPromise.reject()\n  .then(() => {})\n  .finally(() => {});\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[][]noFloatingPromisesSuggestion{{
				{"floatingFixVoid", "\nvoid Promise.reject()\n  .then(() => {})\n  .finally(() => {});\n      "},
				{"floatingFixAwait", "\nawait Promise.reject()\n  .then(() => {})\n  .finally(() => {});\n      "},
			}},
		},
		{
			"upstream invalid case 52",
			"\ndeclare const returnsPromise: () => Promise<void> | null;\nreturnsPromise()?.finally(() => {});\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[][]noFloatingPromisesSuggestion{{
				{
					"floatingFixVoid",
					"\ndeclare const returnsPromise: () => Promise<void> | null;\nvoid returnsPromise()?.finally(() => {});\n      ",
				},
				{
					"floatingFixAwait",
					"\ndeclare const returnsPromise: () => Promise<void> | null;\nawait returnsPromise()?.finally(() => {});\n      ",
				},
			}},
		},
		{
			"upstream invalid case 53",
			"\nconst promiseIntersection: Promise<number> & number;\npromiseIntersection.finally(() => {});\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[][]noFloatingPromisesSuggestion{{
				{
					"floatingFixVoid",
					"\nconst promiseIntersection: Promise<number> & number;\nvoid promiseIntersection.finally(() => {});\n      ",
				},
				{
					"floatingFixAwait",
					"\nconst promiseIntersection: Promise<number> & number;\nawait promiseIntersection.finally(() => {});\n      ",
				},
			}},
		},
		{
			"upstream invalid case 54",
			"\nPromise.resolve().finally(() => {}), 123;\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[][]noFloatingPromisesSuggestion{{
				{"floatingFixVoid", "\nvoid (Promise.resolve().finally(() => {}), 123);\n      "},
				{"floatingFixAwait", "\nawait (Promise.resolve().finally(() => {}), 123);\n      "},
			}},
		},
		{
			"upstream invalid case 55",
			"\n(async () => true)().finally();\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[][]noFloatingPromisesSuggestion{{
				{"floatingFixVoid", "\nvoid (async () => true)().finally();\n      "},
				{"floatingFixAwait", "\nawait (async () => true)().finally();\n      "},
			}},
		},
		{
			"upstream invalid case 56",
			"\nPromise.reject(new Error('message')).finally(() => {});\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[][]noFloatingPromisesSuggestion{{
				{"floatingFixVoid", "\nvoid Promise.reject(new Error('message')).finally(() => {});\n      "},
				{"floatingFixAwait", "\nawait Promise.reject(new Error('message')).finally(() => {});\n      "},
			}},
		},
		{
			"upstream invalid case 57",
			"\nfunction _<T, S extends Array<T | Promise<T>>>(\n  maybePromiseArray: S | undefined,\n): void {\n  maybePromiseArray?.[0];\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[][]noFloatingPromisesSuggestion{{
				{
					"floatingFixVoid",
					"\nfunction _<T, S extends Array<T | Promise<T>>>(\n  maybePromiseArray: S | undefined,\n): void {\n  void maybePromiseArray?.[0];\n}\n      ",
				},
				{
					"floatingFixAwait",
					"\nfunction _<T, S extends Array<T | Promise<T>>>(\n  maybePromiseArray: S | undefined,\n): void {\n  await maybePromiseArray?.[0];\n}\n      ",
				},
			}},
		},
		{
			"upstream invalid case 74",
			"\ninterface UnsafeThenable<T> {\n  then<TResult1 = T, TResult2 = never>(\n    onfulfilled?:\n      | ((value: T) => TResult1 | UnsafeThenable<TResult1>)\n      | undefined\n      | null,\n    onrejected?:\n      | ((reason: any) => TResult2 | UnsafeThenable<TResult2>)\n      | undefined\n      | null,\n  ): UnsafeThenable<TResult1 | TResult2>;\n}\nlet promise: UnsafeThenable<number> = Promise.resolve(5);\npromise;\n      ",
			rule.Configured(NoFloatingPromisesOptions{AllowForKnownSafePromises: []type_checking.TypeOrValueSpecifier{
				{From: type_checking.TypeOrValueSpecifierFromFile, Name: []string{"SafeThenable"}},
			}, CheckThenables: type_checking.Reference(true)}),
			[][]noFloatingPromisesSuggestion{{
				{
					"floatingFixVoid",
					"\ninterface UnsafeThenable<T> {\n  then<TResult1 = T, TResult2 = never>(\n    onfulfilled?:\n      | ((value: T) => TResult1 | UnsafeThenable<TResult1>)\n      | undefined\n      | null,\n    onrejected?:\n      | ((reason: any) => TResult2 | UnsafeThenable<TResult2>)\n      | undefined\n      | null,\n  ): UnsafeThenable<TResult1 | TResult2>;\n}\nlet promise: UnsafeThenable<number> = Promise.resolve(5);\nvoid promise;\n      ",
				},
				{
					"floatingFixAwait",
					"\ninterface UnsafeThenable<T> {\n  then<TResult1 = T, TResult2 = never>(\n    onfulfilled?:\n      | ((value: T) => TResult1 | UnsafeThenable<TResult1>)\n      | undefined\n      | null,\n    onrejected?:\n      | ((reason: any) => TResult2 | UnsafeThenable<TResult2>)\n      | undefined\n      | null,\n  ): UnsafeThenable<TResult1 | TResult2>;\n}\nlet promise: UnsafeThenable<number> = Promise.resolve(5);\nawait promise;\n      ",
				},
			}},
		},
		{
			"upstream invalid case 75",
			"\nclass SafePromise<T> extends Promise<T> {}\nlet promise: SafePromise<number> = Promise.resolve(5);\npromise.catch();\n      ",
			rule.Configured(NoFloatingPromisesOptions{AllowForKnownSafePromises: []type_checking.TypeOrValueSpecifier{
				{From: type_checking.TypeOrValueSpecifierFromFile, Name: []string{"SafePromise"}},
			}}),
			[][]noFloatingPromisesSuggestion{{
				{
					"floatingFixVoid",
					"\nclass SafePromise<T> extends Promise<T> {}\nlet promise: SafePromise<number> = Promise.resolve(5);\nvoid promise.catch();\n      ",
				},
				{
					"floatingFixAwait",
					"\nclass SafePromise<T> extends Promise<T> {}\nlet promise: SafePromise<number> = Promise.resolve(5);\nawait promise.catch();\n      ",
				},
			}},
		},
		{
			"upstream invalid case 76",
			"\nclass UnsafePromise<T> extends Promise<T> {}\nlet promise: () => UnsafePromise<number> = async () => 5;\npromise().finally();\n      ",
			rule.Configured(NoFloatingPromisesOptions{AllowForKnownSafePromises: []type_checking.TypeOrValueSpecifier{
				{From: type_checking.TypeOrValueSpecifierFromFile, Name: []string{"SafePromise"}},
			}}),
			[][]noFloatingPromisesSuggestion{{
				{
					"floatingFixVoid",
					"\nclass UnsafePromise<T> extends Promise<T> {}\nlet promise: () => UnsafePromise<number> = async () => 5;\nvoid promise().finally();\n      ",
				},
				{
					"floatingFixAwait",
					"\nclass UnsafePromise<T> extends Promise<T> {}\nlet promise: () => UnsafePromise<number> = async () => 5;\nawait promise().finally();\n      ",
				},
			}},
		},
		{
			"upstream invalid case 77",
			"\ntype UnsafePromise = Promise<number> & { hey?: string };\nlet promise: UnsafePromise = Promise.resolve(5);\n0 ? promise.catch() : 2;\n      ",
			rule.Configured(NoFloatingPromisesOptions{AllowForKnownSafePromises: []type_checking.TypeOrValueSpecifier{
				{From: type_checking.TypeOrValueSpecifierFromFile, Name: []string{"SafePromise"}},
			}}),
			[][]noFloatingPromisesSuggestion{
				{{
					"floatingFixVoid",
					"\ntype UnsafePromise = Promise<number> & { hey?: string };\nlet promise: UnsafePromise = Promise.resolve(5);\nvoid (0 ? promise.catch() : 2);\n      ",
				}, {
					"floatingFixAwait",
					"\ntype UnsafePromise = Promise<number> & { hey?: string };\nlet promise: UnsafePromise = Promise.resolve(5);\nawait (0 ? promise.catch() : 2);\n      ",
				}},
			},
		},
		{
			"upstream invalid case 78",
			"\ntype UnsafePromise = Promise<number> & { hey?: string };\nlet promise: () => UnsafePromise = async () => 5;\nnull ?? promise().catch();\n      ",
			rule.Configured(NoFloatingPromisesOptions{AllowForKnownSafePromises: []type_checking.TypeOrValueSpecifier{
				{From: type_checking.TypeOrValueSpecifierFromFile, Name: []string{"SafePromise"}},
			}}),
			[][]noFloatingPromisesSuggestion{
				{{
					"floatingFixVoid",
					"\ntype UnsafePromise = Promise<number> & { hey?: string };\nlet promise: () => UnsafePromise = async () => 5;\nvoid (null ?? promise().catch());\n      ",
				}, {
					"floatingFixAwait",
					"\ntype UnsafePromise = Promise<number> & { hey?: string };\nlet promise: () => UnsafePromise = async () => 5;\nawait (null ?? promise().catch());\n      ",
				}},
			},
		},
		{
			"upstream invalid case 82",
			"\ntype SafePromise = Promise<number> & { __linterBrands?: string };\ndeclare const myTag: (strings: TemplateStringsArray) => SafePromise;\nmyTag`abc`;\n      ",
			rule.Configured(NoFloatingPromisesOptions{AllowForKnownSafePromises: []type_checking.TypeOrValueSpecifier{
				{From: type_checking.TypeOrValueSpecifierFromFile, Name: []string{"Foo"}},
			}}),
			[][]noFloatingPromisesSuggestion{
				{{
					"floatingFixVoid",
					"\ntype SafePromise = Promise<number> & { __linterBrands?: string };\ndeclare const myTag: (strings: TemplateStringsArray) => SafePromise;\nvoid myTag`abc`;\n      ",
				}, {
					"floatingFixAwait",
					"\ntype SafePromise = Promise<number> & { __linterBrands?: string };\ndeclare const myTag: (strings: TemplateStringsArray) => SafePromise;\nawait myTag`abc`;\n      ",
				}},
			},
		},
		{
			"upstream invalid case 83",
			"\n        declare function unsafe(...args: unknown[]): Promise<void>;\n\n        unsafe('...', () => {});\n      ",
			rule.Configured(NoFloatingPromisesOptions{AllowForKnownSafeCalls: []type_checking.TypeOrValueSpecifier{{
				From: type_checking.TypeOrValueSpecifierFromFile,
				Name: []string{"it"},
				Path: "tests/fixtures/file.ts",
			}}}),
			[][]noFloatingPromisesSuggestion{{
				{
					"floatingFixVoid",
					"\n        declare function unsafe(...args: unknown[]): Promise<void>;\n\n        void unsafe('...', () => {});\n      ",
				},
				{
					"floatingFixAwait",
					"\n        declare function unsafe(...args: unknown[]): Promise<void>;\n\n        await unsafe('...', () => {});\n      ",
				},
			}},
		},
		{
			"upstream invalid case 84",
			"\n        declare function it(...args: unknown[]): Promise<void>;\n\n        it('...', () => {}).then(() => {});\n      ",
			rule.Configured(NoFloatingPromisesOptions{AllowForKnownSafeCalls: []type_checking.TypeOrValueSpecifier{{
				From: type_checking.TypeOrValueSpecifierFromFile,
				Name: []string{"it"},
				Path: "tests/fixtures/file.ts",
			}}}),
			[][]noFloatingPromisesSuggestion{{
				{
					"floatingFixVoid",
					"\n        declare function it(...args: unknown[]): Promise<void>;\n\n        void it('...', () => {}).then(() => {});\n      ",
				},
				{
					"floatingFixAwait",
					"\n        declare function it(...args: unknown[]): Promise<void>;\n\n        await it('...', () => {}).then(() => {});\n      ",
				},
			}},
		},
		{
			"upstream invalid case 85",
			"\n        declare function it(...args: unknown[]): Promise<void>;\n\n        it('...', () => {}).finally(() => {});\n      ",
			rule.Configured(NoFloatingPromisesOptions{AllowForKnownSafeCalls: []type_checking.TypeOrValueSpecifier{{
				From: type_checking.TypeOrValueSpecifierFromFile,
				Name: []string{"it"},
				Path: "tests/fixtures/file.ts",
			}}}),
			[][]noFloatingPromisesSuggestion{{
				{
					"floatingFixVoid",
					"\n        declare function it(...args: unknown[]): Promise<void>;\n\n        void it('...', () => {}).finally(() => {});\n      ",
				},
				{
					"floatingFixAwait",
					"\n        declare function it(...args: unknown[]): Promise<void>;\n\n        await it('...', () => {}).finally(() => {});\n      ",
				},
			}},
		},
		{
			"upstream invalid case 86",
			"\ndeclare const createPromise: () => PromiseLike<number>;\ncreatePromise();\n      ",
			rule.Configured(NoFloatingPromisesOptions{CheckThenables: type_checking.Reference(true)}),
			[][]noFloatingPromisesSuggestion{{
				{
					"floatingFixVoid",
					"\ndeclare const createPromise: () => PromiseLike<number>;\nvoid createPromise();\n      ",
				},
				{
					"floatingFixAwait",
					"\ndeclare const createPromise: () => PromiseLike<number>;\nawait createPromise();\n      ",
				},
			}},
		},
		{
			"upstream invalid case 87",
			"\ninterface MyThenable {\n  then(onFulfilled: () => void, onRejected: () => void): MyThenable;\n}\n\ndeclare function createMyThenable(): MyThenable;\n\ncreateMyThenable();\n      ",
			rule.Configured(NoFloatingPromisesOptions{CheckThenables: type_checking.Reference(true)}),
			[][]noFloatingPromisesSuggestion{{
				{
					"floatingFixVoid",
					"\ninterface MyThenable {\n  then(onFulfilled: () => void, onRejected: () => void): MyThenable;\n}\n\ndeclare function createMyThenable(): MyThenable;\n\nvoid createMyThenable();\n      ",
				},
				{
					"floatingFixAwait",
					"\ninterface MyThenable {\n  then(onFulfilled: () => void, onRejected: () => void): MyThenable;\n}\n\ndeclare function createMyThenable(): MyThenable;\n\nawait createMyThenable();\n      ",
				},
			}},
		},
		{
			"upstream invalid case 88",
			"\ndeclare const createPromise: () => Promise<number>;\ncreatePromise();\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[][]noFloatingPromisesSuggestion{{
				{
					"floatingFixVoid",
					"\ndeclare const createPromise: () => Promise<number>;\nvoid createPromise();\n      ",
				},
				{
					"floatingFixAwait",
					"\ndeclare const createPromise: () => Promise<number>;\nawait createPromise();\n      ",
				},
			}},
		},
		{
			"upstream invalid case 89",
			"\nclass MyPromise<T> extends Promise<T> {}\ndeclare const createMyPromise: () => MyPromise<number>;\ncreateMyPromise();\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[][]noFloatingPromisesSuggestion{{
				{
					"floatingFixVoid",
					"\nclass MyPromise<T> extends Promise<T> {}\ndeclare const createMyPromise: () => MyPromise<number>;\nvoid createMyPromise();\n      ",
				},
				{
					"floatingFixAwait",
					"\nclass MyPromise<T> extends Promise<T> {}\ndeclare const createMyPromise: () => MyPromise<number>;\nawait createMyPromise();\n      ",
				},
			}},
		},
		{
			"upstream invalid case 90",
			"\nclass MyPromise<T> extends Promise<T> {\n  additional: string;\n}\ndeclare const createMyPromise: () => MyPromise<number>;\ncreateMyPromise();\n      ",
			rule.Configured(NoFloatingPromisesOptions{CheckThenables: type_checking.Reference(true)}),
			[][]noFloatingPromisesSuggestion{{
				{
					"floatingFixVoid",
					"\nclass MyPromise<T> extends Promise<T> {\n  additional: string;\n}\ndeclare const createMyPromise: () => MyPromise<number>;\nvoid createMyPromise();\n      ",
				},
				{
					"floatingFixAwait",
					"\nclass MyPromise<T> extends Promise<T> {\n  additional: string;\n}\ndeclare const createMyPromise: () => MyPromise<number>;\nawait createMyPromise();\n      ",
				},
			}},
		},
		{
			"upstream invalid case 91",
			"\ndeclare const x: any;\nfunction* generator(): Generator<number, void, Promise<number>> {\n  yield x;\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[][]noFloatingPromisesSuggestion{{
				{
					"floatingFixVoid",
					"\ndeclare const x: any;\nfunction* generator(): Generator<number, void, Promise<number>> {\n  void (yield x);\n}\n      ",
				},
				{
					"floatingFixAwait",
					"\ndeclare const x: any;\nfunction* generator(): Generator<number, void, Promise<number>> {\n  await (yield x);\n}\n      ",
				},
			}},
		},
		{
			"upstream invalid case 92",
			"\ndeclare const x: Generator<number, Promise<number>, void>;\nfunction* generator(): Generator<number, void, void> {\n  yield* x;\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[][]noFloatingPromisesSuggestion{{
				{
					"floatingFixVoid",
					"\ndeclare const x: Generator<number, Promise<number>, void>;\nfunction* generator(): Generator<number, void, void> {\n  void (yield* x);\n}\n      ",
				},
				{
					"floatingFixAwait",
					"\ndeclare const x: Generator<number, Promise<number>, void>;\nfunction* generator(): Generator<number, void, void> {\n  await (yield* x);\n}\n      ",
				},
			}},
		},
		{
			"upstream invalid case 93",
			"\nconst value = {};\nvalue as Promise<number>;\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[][]noFloatingPromisesSuggestion{{
				{"floatingFixVoid", "\nconst value = {};\nvoid (value as Promise<number>);\n      "},
				{"floatingFixAwait", "\nconst value = {};\nawait (value as Promise<number>);\n      "},
			}},
		},
		{
			"upstream invalid case 94",
			"\n({}) as Promise<number> & number;\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[][]noFloatingPromisesSuggestion{{
				{"floatingFixVoid", "\nvoid (({}) as Promise<number> & number);\n      "},
				{"floatingFixAwait", "\nawait (({}) as Promise<number> & number);\n      "},
			}},
		},
		{
			"upstream invalid case 95",
			"\n({}) as Promise<number> & { yolo?: string };\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[][]noFloatingPromisesSuggestion{{
				{"floatingFixVoid", "\nvoid (({}) as Promise<number> & { yolo?: string });\n      "},
				{"floatingFixAwait", "\nawait (({}) as Promise<number> & { yolo?: string });\n      "},
			}},
		},
		{
			"upstream invalid case 96",
			"\n<Promise<number>>{};\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[][]noFloatingPromisesSuggestion{{
				{"floatingFixVoid", "\nvoid (<Promise<number>>{});\n      "},
				{"floatingFixAwait", "\nawait (<Promise<number>>{});\n      "},
			}},
		},
	}
}
