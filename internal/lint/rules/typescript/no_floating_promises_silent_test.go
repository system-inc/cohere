package typescript

import (
	"testing"

	"github.com/system-inc/cohere/internal/lint/checking"
	"github.com/system-inc/cohere/internal/lint/rule"
	"github.com/system-inc/cohere/internal/lint/testing"
)

func TestNoFloatingPromisesStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		options    rule.Given[NoFloatingPromisesOptions]
	}{
		{
			"upstream valid case 0",
			"\nasync function test() {\n  await Promise.resolve('value');\n  Promise.resolve('value').then(\n    () => {},\n    () => {},\n  );\n  Promise.resolve('value')\n    .then(() => {})\n    .catch(() => {});\n  Promise.resolve('value')\n    .then(() => {})\n    .catch(() => {})\n    .finally(() => {});\n  Promise.resolve('value').catch(() => {});\n  return Promise.resolve('value');\n}\n    ",
			rule.Given[NoFloatingPromisesOptions]{},
		},
		{
			"upstream valid case 1",
			"\nasync function test() {\n  void Promise.resolve('value');\n}\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreVoid: type_checking.Reference(true)}),
		},
		{
			"upstream valid case 2",
			"\nasync function test() {\n  await Promise.reject(new Error('message'));\n  Promise.reject(new Error('message')).then(\n    () => {},\n    () => {},\n  );\n  Promise.reject(new Error('message'))\n    .then(() => {})\n    .catch(() => {});\n  Promise.reject(new Error('message'))\n    .then(() => {})\n    .catch(() => {})\n    .finally(() => {});\n  Promise.reject(new Error('message')).catch(() => {});\n  return Promise.reject(new Error('message'));\n}\n    ",
			rule.Given[NoFloatingPromisesOptions]{},
		},
		{
			"upstream valid case 3",
			"\nasync function test() {\n  await (async () => true)();\n  (async () => true)().then(\n    () => {},\n    () => {},\n  );\n  (async () => true)()\n    .then(() => {})\n    .catch(() => {});\n  (async () => true)()\n    .then(() => {})\n    .catch(() => {})\n    .finally(() => {});\n  (async () => true)().catch(() => {});\n  return (async () => true)();\n}\n    ",
			rule.Given[NoFloatingPromisesOptions]{},
		},
		{
			"upstream valid case 4",
			"\nasync function test() {\n  async function returnsPromise() {}\n  await returnsPromise();\n  returnsPromise().then(\n    () => {},\n    () => {},\n  );\n  returnsPromise()\n    .then(() => {})\n    .catch(() => {});\n  returnsPromise()\n    .then(() => {})\n    .catch(() => {})\n    .finally(() => {});\n  returnsPromise().catch(() => {});\n  return returnsPromise();\n}\n    ",
			rule.Given[NoFloatingPromisesOptions]{},
		},
		{
			"upstream valid case 5",
			"\nasync function test() {\n  const x = Promise.resolve();\n  const y = x.then(() => {});\n  y.catch(() => {});\n}\n    ",
			rule.Given[NoFloatingPromisesOptions]{},
		},
		{
			"upstream valid case 6",
			"\nasync function test() {\n  Math.random() > 0.5 ? Promise.resolve().catch(() => {}) : null;\n}\n    ",
			rule.Given[NoFloatingPromisesOptions]{},
		},
		{
			"upstream valid case 7",
			"\nasync function test() {\n  Promise.resolve().catch(() => {}), 123;\n  123,\n    Promise.resolve().then(\n      () => {},\n      () => {},\n    );\n  123,\n    Promise.resolve().then(\n      () => {},\n      () => {},\n    ),\n    123;\n}\n    ",
			rule.Given[NoFloatingPromisesOptions]{},
		},
		{
			"upstream valid case 8",
			"\nasync function test() {\n  void Promise.resolve().catch(() => {});\n}\n    ",
			rule.Given[NoFloatingPromisesOptions]{},
		},
		{
			"upstream valid case 9",
			"\nasync function test() {\n  Promise.resolve().catch(() => {}) ||\n    Promise.resolve().then(\n      () => {},\n      () => {},\n    );\n}\n    ",
			rule.Given[NoFloatingPromisesOptions]{},
		},
		{
			"upstream valid case 10",
			"\ndeclare const promiseValue: Promise<number>;\nasync function test() {\n  await promiseValue;\n  promiseValue.then(\n    () => {},\n    () => {},\n  );\n  promiseValue.then(() => {}).catch(() => {});\n  promiseValue\n    .then(() => {})\n    .catch(() => {})\n    .finally(() => {});\n  promiseValue.catch(() => {});\n  return promiseValue;\n}\n    ",
			rule.Given[NoFloatingPromisesOptions]{},
		},
		{
			"upstream valid case 11",
			"\ndeclare const promiseUnion: Promise<number> | number;\nasync function test() {\n  await promiseUnion;\n  promiseUnion.then(\n    () => {},\n    () => {},\n  );\n  promiseUnion.then(() => {}).catch(() => {});\n  promiseUnion\n    .then(() => {})\n    .catch(() => {})\n    .finally(() => {});\n  promiseUnion.catch(() => {});\n  promiseValue.finally(() => {});\n  return promiseUnion;\n}\n    ",
			rule.Given[NoFloatingPromisesOptions]{},
		},
		{
			"upstream valid case 12",
			"\ndeclare const promiseIntersection: Promise<number> & number;\nasync function test() {\n  await promiseIntersection;\n  promiseIntersection.then(\n    () => {},\n    () => {},\n  );\n  promiseIntersection.then(() => {}).catch(() => {});\n  promiseIntersection.catch(() => {});\n  return promiseIntersection;\n}\n    ",
			rule.Given[NoFloatingPromisesOptions]{},
		},
		{
			"upstream valid case 13",
			"\nasync function test() {\n  class CanThen extends Promise<number> {}\n  const canThen: CanThen = Foo.resolve(2);\n\n  await canThen;\n  canThen.then(\n    () => {},\n    () => {},\n  );\n  canThen.then(() => {}).catch(() => {});\n  canThen\n    .then(() => {})\n    .catch(() => {})\n    .finally(() => {});\n  canThen.catch(() => {});\n  return canThen;\n}\n    ",
			rule.Given[NoFloatingPromisesOptions]{},
		},
		{
			"upstream valid case 14",
			"\ndeclare const intersectionPromise: Promise<number> & number;\nasync function test() {\n  await (Math.random() > 0.5 ? numberPromise : 0);\n  await (Math.random() > 0.5 ? foo : 0);\n  await (Math.random() > 0.5 ? bar : 0);\n\n  await intersectionPromise;\n}\n    ",
			rule.Given[NoFloatingPromisesOptions]{},
		},
		{
			"upstream valid case 15",
			"\nasync function test() {\n  class Thenable {\n    then(callback: () => void): Thenable {\n      return new Thenable();\n    }\n  }\n  const thenable = new Thenable();\n\n  await thenable;\n  thenable;\n  thenable.then(() => {});\n  return thenable;\n}\n    ",
			rule.Given[NoFloatingPromisesOptions]{},
		},
		{
			"upstream valid case 16",
			"\nasync function test() {\n  class NonFunctionParamThenable {\n    then(param: string, param2: number): NonFunctionParamThenable {\n      return new NonFunctionParamThenable();\n    }\n  }\n  const thenable = new NonFunctionParamThenable();\n\n  await thenable;\n  thenable;\n  thenable.then('abc', 'def');\n  return thenable;\n}\n    ",
			rule.Given[NoFloatingPromisesOptions]{},
		},
		{
			"upstream valid case 17",
			"\nasync function test() {\n  class NonFunctionThenable {\n    then: number;\n  }\n  const thenable = new NonFunctionThenable();\n\n  thenable;\n  thenable.then;\n  return thenable;\n}\n    ",
			rule.Given[NoFloatingPromisesOptions]{},
		},
		{
			"upstream valid case 18",
			"\nasync function test() {\n  class CatchableThenable {\n    then(callback: () => void, callback: () => void): CatchableThenable {\n      return new CatchableThenable();\n    }\n  }\n  const thenable = new CatchableThenable();\n\n  await thenable;\n  return thenable;\n}\n    ",
			rule.Given[NoFloatingPromisesOptions]{},
		},
		{
			"upstream valid case 19",
			"\n// https://github.com/DefinitelyTyped/DefinitelyTyped/blob/master/types/promise-polyfill/index.d.ts\n// Type definitions for promise-polyfill 6.0\n// Project: https://github.com/taylorhakes/promise-polyfill\n// Definitions by: Steve Jenkins <https://github.com/skysteve>\n//                 Daniel Cassidy <https://github.com/djcsdy>\n// Definitions: https://github.com/DefinitelyTyped/DefinitelyTyped\n\ninterface PromisePolyfillConstructor extends PromiseConstructor {\n  _immediateFn?: (handler: (() => void) | string) => void;\n}\n\ndeclare const PromisePolyfill: PromisePolyfillConstructor;\n\nasync function test() {\n  const promise = new PromisePolyfill(() => {});\n\n  await promise;\n  promise.then(\n    () => {},\n    () => {},\n  );\n  promise.then(() => {}).catch(() => {});\n  promise\n    .then(() => {})\n    .catch(() => {})\n    .finally(() => {});\n  promise.catch(() => {});\n  return promise;\n}\n    ",
			rule.Given[NoFloatingPromisesOptions]{},
		},
		{
			"upstream valid case 20",
			"\ndeclare const returnsPromise: () => Promise<void> | null;\nasync function test() {\n  await returnsPromise?.();\n  returnsPromise()?.then(\n    () => {},\n    () => {},\n  );\n  returnsPromise()\n    ?.then(() => {})\n    ?.catch(() => {});\n  returnsPromise()?.catch(() => {});\n  return returnsPromise();\n}\n    ",
			rule.Given[NoFloatingPromisesOptions]{},
		},
		{
			"upstream valid case 21",
			"\nconst doSomething = async (\n  obj1: { a?: { b?: { c?: () => Promise<void> } } },\n  obj2: { a?: { b?: { c: () => Promise<void> } } },\n  obj3: { a?: { b: { c?: () => Promise<void> } } },\n  obj4: { a: { b: { c?: () => Promise<void> } } },\n  obj5: { a?: () => { b?: { c?: () => Promise<void> } } },\n  obj6?: { a: { b: { c?: () => Promise<void> } } },\n  callback?: () => Promise<void>,\n): Promise<void> => {\n  await obj1.a?.b?.c?.();\n  await obj2.a?.b?.c();\n  await obj3.a?.b.c?.();\n  await obj4.a.b.c?.();\n  await obj5.a?.().b?.c?.();\n  await obj6?.a.b.c?.();\n\n  return callback?.();\n};\n\nvoid doSomething();\n    ",
			rule.Given[NoFloatingPromisesOptions]{},
		},
		{
			"upstream valid case 22",
			"\n        (async () => {\n          await something();\n        })();\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreIife: type_checking.Reference(true)}),
		},
		{
			"upstream valid case 23",
			"\n        (async () => {\n          something();\n        })();\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreIife: type_checking.Reference(true)}),
		},
		{
			"upstream valid case 24",
			"(async function foo() {})();",
			rule.Configured(NoFloatingPromisesOptions{IgnoreIife: type_checking.Reference(true)}),
		},
		{
			"upstream valid case 25",
			"\n        function foo() {\n          (async function bar() {})();\n        }\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreIife: type_checking.Reference(true)}),
		},
		{
			"upstream valid case 26",
			"\n        const foo = () =>\n          new Promise(res => {\n            (async function () {\n              await res(1);\n            })();\n          });\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreIife: type_checking.Reference(true)}),
		},
		{
			"upstream valid case 27",
			"\n        (async function () {\n          await res(1);\n        })();\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreIife: type_checking.Reference(true)}),
		},
		{
			"upstream valid case 28",
			"\nasync function foo() {\n  const myPromise = async () => void 0;\n  const condition = true;\n  void (condition && myPromise());\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
		},
		{
			"upstream valid case 29",
			"\nasync function foo() {\n  const myPromise = async () => void 0;\n  const condition = true;\n  await (condition && myPromise());\n}\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreVoid: type_checking.Reference(false)}),
		},
		{
			"upstream valid case 30",
			"\nasync function foo() {\n  const myPromise = async () => void 0;\n  const condition = true;\n  condition && void myPromise();\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
		},
		{
			"upstream valid case 31",
			"\nasync function foo() {\n  const myPromise = async () => void 0;\n  const condition = true;\n  condition && (await myPromise());\n}\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreVoid: type_checking.Reference(false)}),
		},
		{
			"upstream valid case 32",
			"\nasync function foo() {\n  const myPromise = async () => void 0;\n  let condition = false;\n  condition && myPromise();\n  condition = true;\n  condition || myPromise();\n  condition ?? myPromise();\n}\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreVoid: type_checking.Reference(false)}),
		},
		{
			"upstream valid case 33",
			"\ndeclare const definitelyCallable: () => void;\nPromise.reject().catch(definitelyCallable);\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreVoid: type_checking.Reference(false)}),
		},
		{
			"upstream valid case 34",
			"\nPromise.reject()\n  .catch(() => {})\n  .finally(() => {});\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
		},
		{
			"upstream valid case 35",
			"\nPromise.reject()\n  .catch(() => {})\n  .finally(() => {})\n  .finally(() => {});\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreVoid: type_checking.Reference(false)}),
		},
		{
			"upstream valid case 36",
			"\nPromise.reject()\n  .catch(() => {})\n  .finally(() => {})\n  .finally(() => {})\n  .finally(() => {});\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
		},
		{
			"upstream valid case 37",
			"\nawait Promise.all([Promise.resolve(), Promise.resolve()]);\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
		},
		{
			"upstream valid case 38",
			"\ndeclare const promiseArray: Array<Promise<unknown>>;\nvoid promiseArray;\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
		},
		{
			"upstream valid case 39",
			"\n[1, 2, void Promise.reject(), 3];\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreVoid: type_checking.Reference(false)}),
		},
		{
			"upstream valid case 40",
			"\n['I', 'am', 'just', 'an', 'array'];\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
		},
		{
			"upstream valid case 41",
			"\ninterface SafeThenable<T> {\n  then<TResult1 = T, TResult2 = never>(\n    onfulfilled?:\n      | ((value: T) => TResult1 | SafeThenable<TResult1>)\n      | undefined\n      | null,\n    onrejected?:\n      | ((reason: any) => TResult2 | SafeThenable<TResult2>)\n      | undefined\n      | null,\n  ): SafeThenable<TResult1 | TResult2>;\n}\nlet promise: SafeThenable<number> = Promise.resolve(5);\n0, promise;\n      ",
			rule.Configured(NoFloatingPromisesOptions{AllowForKnownSafePromises: []type_checking.TypeOrValueSpecifier{
				{From: type_checking.TypeOrValueSpecifierFromFile, Name: []string{"SafeThenable"}},
			}}),
		},
		{
			"upstream valid case 42",
			"\ninterface SafeThenable<T> {\n  then<TResult1 = T, TResult2 = never>(\n    onfulfilled?:\n      | ((value: T) => TResult1 | SafeThenable<TResult1>)\n      | undefined\n      | null,\n    onrejected?:\n      | ((reason: any) => TResult2 | SafeThenable<TResult2>)\n      | undefined\n      | null,\n  ): SafeThenable<TResult1 | TResult2>;\n}\nlet promise: SafeThenable<number> = Promise.resolve(5);\n0 ? promise : 3;\n      ",
			rule.Configured(NoFloatingPromisesOptions{AllowForKnownSafePromises: []type_checking.TypeOrValueSpecifier{
				{From: type_checking.TypeOrValueSpecifierFromFile, Name: []string{"SafeThenable"}},
			}}),
		},
		{
			"upstream valid case 43",
			"\nclass SafePromise<T> extends Promise<T> {}\nlet promise: { a: SafePromise<number> } = { a: Promise.resolve(5) };\npromise.a;\n      ",
			rule.Configured(NoFloatingPromisesOptions{AllowForKnownSafePromises: []type_checking.TypeOrValueSpecifier{
				{From: type_checking.TypeOrValueSpecifierFromFile, Name: []string{"SafePromise"}},
			}}),
		},
		{
			"upstream valid case 44",
			"\nclass SafePromise<T> extends Promise<T> {}\nlet promise: SafePromise<number> = Promise.resolve(5);\npromise;\n      ",
			rule.Configured(NoFloatingPromisesOptions{
				AllowForKnownSafePromises: []type_checking.TypeOrValueSpecifier{
					{From: type_checking.TypeOrValueSpecifierFromFile, Name: []string{"SafePromise"}},
				},
			}),
		},
		{
			"upstream valid case 45",
			"\ntype Foo = Promise<number> & { hey?: string };\nlet promise: Foo = Promise.resolve(5);\n0 || promise;\n      ",
			rule.Configured(NoFloatingPromisesOptions{
				AllowForKnownSafePromises: []type_checking.TypeOrValueSpecifier{
					{From: type_checking.TypeOrValueSpecifierFromFile, Name: []string{"Foo"}},
				},
			}),
		},
		{
			"upstream valid case 46",
			"\ntype Foo = Promise<number> & { hey?: string };\nlet promise: Foo = Promise.resolve(5);\npromise.finally();\n      ",
			rule.Configured(NoFloatingPromisesOptions{AllowForKnownSafePromises: []type_checking.TypeOrValueSpecifier{
				{From: type_checking.TypeOrValueSpecifierFromFile, Name: []string{"Foo"}},
			}}),
		},
		{
			"upstream valid case 47",
			"\ninterface SafeThenable<T> {\n  then<TResult1 = T, TResult2 = never>(\n    onfulfilled?:\n      | ((value: T) => TResult1 | SafeThenable<TResult1>)\n      | undefined\n      | null,\n    onrejected?:\n      | ((reason: any) => TResult2 | SafeThenable<TResult2>)\n      | undefined\n      | null,\n  ): SafeThenable<TResult1 | TResult2>;\n}\nlet promise: () => SafeThenable<number> = () => Promise.resolve(5);\n0, promise();\n      ",
			rule.Configured(NoFloatingPromisesOptions{AllowForKnownSafePromises: []type_checking.TypeOrValueSpecifier{
				{From: type_checking.TypeOrValueSpecifierFromFile, Name: []string{"SafeThenable"}},
			}}),
		},
		{
			"upstream valid case 48",
			"\ninterface SafeThenable<T> {\n  then<TResult1 = T, TResult2 = never>(\n    onfulfilled?:\n      | ((value: T) => TResult1 | SafeThenable<TResult1>)\n      | undefined\n      | null,\n    onrejected?:\n      | ((reason: any) => TResult2 | SafeThenable<TResult2>)\n      | undefined\n      | null,\n  ): SafeThenable<TResult1 | TResult2>;\n}\nlet promise: () => SafeThenable<number> = () => Promise.resolve(5);\n0 ? promise() : 3;\n      ",
			rule.Configured(NoFloatingPromisesOptions{AllowForKnownSafePromises: []type_checking.TypeOrValueSpecifier{
				{From: type_checking.TypeOrValueSpecifierFromFile, Name: []string{"SafeThenable"}},
			}}),
		},
		{
			"upstream valid case 49",
			"\ntype Foo = Promise<number> & { hey?: string };\nlet promise: () => Foo = () => Promise.resolve(5);\npromise();\n      ",
			rule.Configured(NoFloatingPromisesOptions{AllowForKnownSafePromises: []type_checking.TypeOrValueSpecifier{
				{From: type_checking.TypeOrValueSpecifierFromFile, Name: []string{"Foo"}},
			}}),
		},
		{
			"upstream valid case 50",
			"\ntype Foo = Promise<number> & { hey?: string };\nlet promise: () => Foo = async () => 5;\npromise().finally();\n      ",
			rule.Configured(NoFloatingPromisesOptions{AllowForKnownSafePromises: []type_checking.TypeOrValueSpecifier{
				{From: type_checking.TypeOrValueSpecifierFromFile, Name: []string{"Foo"}},
			}}),
		},
		{
			"upstream valid case 51",
			"\nclass SafePromise<T> extends Promise<T> {}\nlet promise: () => SafePromise<number> = async () => 5;\n0 || promise();\n      ",
			rule.Configured(NoFloatingPromisesOptions{AllowForKnownSafePromises: []type_checking.TypeOrValueSpecifier{
				{From: type_checking.TypeOrValueSpecifierFromFile, Name: []string{"SafePromise"}},
			}}),
		},
		{
			"upstream valid case 52",
			"\nclass SafePromise<T> extends Promise<T> {}\nlet promise: () => SafePromise<number> = async () => 5;\nnull ?? promise();\n      ",
			rule.Configured(NoFloatingPromisesOptions{AllowForKnownSafePromises: []type_checking.TypeOrValueSpecifier{
				{From: type_checking.TypeOrValueSpecifierFromFile, Name: []string{"SafePromise"}},
			}}),
		},
		{
			"upstream valid case 53",
			"\nlet promise: () => PromiseLike<number> = () => Promise.resolve(5);\npromise();\n      ",
			rule.Configured(NoFloatingPromisesOptions{
				AllowForKnownSafePromises: []type_checking.TypeOrValueSpecifier{
					{From: type_checking.TypeOrValueSpecifierFromLib, Name: []string{"PromiseLike"}},
				},
			}),
		},
		{
			"upstream valid case 54",
			"\ntype Foo<T> = Promise<T> & { hey?: string };\ndeclare const arrayOrPromiseTuple: Foo<unknown>[];\narrayOrPromiseTuple;\n      ",
			rule.Configured(NoFloatingPromisesOptions{AllowForKnownSafePromises: []type_checking.TypeOrValueSpecifier{
				{From: type_checking.TypeOrValueSpecifierFromFile, Name: []string{"Foo"}},
			}}),
		},
		{
			"upstream valid case 55",
			"\ntype Foo<T> = Promise<T> & { hey?: string };\ndeclare const arrayOrPromiseTuple: [Foo<unknown>, 5];\narrayOrPromiseTuple;\n      ",
			rule.Configured(NoFloatingPromisesOptions{AllowForKnownSafePromises: []type_checking.TypeOrValueSpecifier{
				{From: type_checking.TypeOrValueSpecifierFromFile, Name: []string{"Foo"}},
			}}),
		},
		{
			"upstream valid case 56",
			"\ntype SafePromise = Promise<number> & { __linterBrands?: string };\ndeclare const myTag: (strings: TemplateStringsArray) => SafePromise;\nmyTag`abc`;\n      ",
			rule.Configured(NoFloatingPromisesOptions{AllowForKnownSafePromises: []type_checking.TypeOrValueSpecifier{
				{From: type_checking.TypeOrValueSpecifierFromFile, Name: []string{"SafePromise"}},
			}}),
		},
		{
			"upstream valid case 57",
			"\n        declare function it(...args: unknown[]): Promise<void>;\n\n        it('...', () => {});\n      ",
			rule.Configured(NoFloatingPromisesOptions{
				AllowForKnownSafeCalls: []type_checking.TypeOrValueSpecifier{
					{From: type_checking.TypeOrValueSpecifierFromFile, Name: []string{"it"}, Path: "file.ts"},
				},
			}),
		},
		{
			"upstream valid case 58",
			"\ndeclare const myTag: (strings: TemplateStringsArray) => Promise<void>;\nmyTag`abc`.catch(() => {});\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
		},
		{
			"upstream valid case 59",
			"\ndeclare const myTag: (strings: TemplateStringsArray) => string;\nmyTag`abc`;\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
		},
		{
			"upstream valid case 60",
			"\ndeclare let x: any;\ndeclare const promiseArray: Array<Promise<unknown>>;\nx = promiseArray;\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
		},
		{
			"upstream valid case 61",
			"\ndeclare let x: Promise<number>;\nx = Promise.resolve(2);\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
		},
		{
			"upstream valid case 62",
			"\ndeclare const promiseArray: Array<Promise<unknown>>;\nasync function f() {\n  return promiseArray;\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
		},
		{
			"upstream valid case 63",
			"\ndeclare const promiseArray: Array<Promise<unknown>>;\nasync function* generator() {\n  yield* promiseArray;\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
		},
		{
			"upstream valid case 64",
			"\nasync function* generator() {\n  yield Promise.resolve();\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
		},
		{
			"upstream valid case 65",
			"\ninterface SafeThenable<T> {\n  then<TResult1 = T, TResult2 = never>(\n    onfulfilled?:\n      | ((value: T) => TResult1 | SafeThenable<TResult1>)\n      | undefined\n      | null,\n    onrejected?:\n      | ((reason: any) => TResult2 | SafeThenable<TResult2>)\n      | undefined\n      | null,\n  ): SafeThenable<TResult1 | TResult2>;\n}\nlet promise: () => SafeThenable<number> = () => Promise.resolve(5);\npromise().then(() => {});\n      ",
			rule.Configured(NoFloatingPromisesOptions{AllowForKnownSafePromises: []type_checking.TypeOrValueSpecifier{
				{From: type_checking.TypeOrValueSpecifierFromFile, Name: []string{"SafeThenable"}},
			}}),
		},
		{
			"upstream valid case 66",
			"\n        declare module 'abc' {\n          export function it(name: string, action: () => void): void;\n        }\n        it('...', () => {});\n      ",
			rule.Configured(NoFloatingPromisesOptions{AllowForKnownSafeCalls: []type_checking.TypeOrValueSpecifier{
				{From: type_checking.TypeOrValueSpecifierFromPackage, Name: []string{"it"}, Package: "abc"},
			}}),
		},
		{
			"upstream valid case 67",
			"\n        declare module 'abc' {\n          export function it(name: string, action: () => void): void;\n        }\n\n        it('...', () => {});\n      ",
			rule.Configured(NoFloatingPromisesOptions{AllowForKnownSafeCalls: []type_checking.TypeOrValueSpecifier{
				{From: type_checking.TypeOrValueSpecifierFromPackage, Name: []string{"it"}, Package: "abc"},
			}}),
		},
		{
			"upstream valid case 68",
			"\n        import { it } from 'node:test';\n\n        it('...', () => {});\n      ",
			rule.Configured(NoFloatingPromisesOptions{
				AllowForKnownSafeCalls: []type_checking.TypeOrValueSpecifier{
					{From: type_checking.TypeOrValueSpecifierFromPackage, Name: []string{"it"}, Package: "node:test"},
				},
			}),
		},
		{
			"upstream valid case 69",
			"\ninterface SafePromise<T> extends Promise<T> {\n  brand: 'safe';\n}\n\ndeclare const createSafePromise: () => SafePromise<string>;\ncreateSafePromise();\n      ",
			rule.Configured(NoFloatingPromisesOptions{
				AllowForKnownSafePromises: []type_checking.TypeOrValueSpecifier{
					{From: type_checking.TypeOrValueSpecifierFromFile, Name: []string{"SafePromise"}},
				},
				CheckThenables: type_checking.Reference(true),
			}),
		},
		{
			"upstream valid case 70",
			"\ndeclare const createPromiseLike: () => PromiseLike<number>;\ncreatePromiseLike();\n    ",
			rule.Given[NoFloatingPromisesOptions]{},
		},
		{
			"upstream valid case 71",
			"\ninterface MyThenable {\n  then(onFulfilled: () => void, onRejected: () => void): MyThenable;\n}\n\ndeclare function createMyThenable(): MyThenable;\n\ncreateMyThenable();\n    ",
			rule.Given[NoFloatingPromisesOptions]{},
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runNoFloatingPromises(test, testCase.sourceText, testCase.options)
			rule_testing.ExpectClean(test, result)
		})
	}
}
