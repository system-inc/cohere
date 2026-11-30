package typescript

import (
	"testing"

	"github.com/system-inc/cohere/internal/lint/checking"
	"github.com/system-inc/cohere/internal/lint/rule"
	"github.com/system-inc/cohere/internal/lint/testing"
)

func TestNoFloatingPromisesFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		options    rule.Given[NoFloatingPromisesOptions]
		wantIds    []string
	}{
		{
			"upstream invalid case 0",
			"\nasync function test() {\n  Promise.resolve('value');\n  Promise.resolve('value').then(() => {});\n  Promise.resolve('value').catch();\n  Promise.resolve('value').finally();\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingVoid", "floatingVoid", "floatingVoid", "floatingVoid"},
		},
		{
			"upstream invalid case 1",
			"\nconst doSomething = async (\n  obj1: { a?: { b?: { c?: () => Promise<void> } } },\n  obj2: { a?: { b?: { c: () => Promise<void> } } },\n  obj3: { a?: { b: { c?: () => Promise<void> } } },\n  obj4: { a: { b: { c?: () => Promise<void> } } },\n  obj5: { a?: () => { b?: { c?: () => Promise<void> } } },\n  obj6?: { a: { b: { c?: () => Promise<void> } } },\n  callback?: () => Promise<void>,\n): Promise<void> => {\n  obj1.a?.b?.c?.();\n  obj2.a?.b?.c();\n  obj3.a?.b.c?.();\n  obj4.a.b.c?.();\n  obj5.a?.().b?.c?.();\n  obj6?.a.b.c?.();\n\n  callback?.();\n};\n\ndoSomething();\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{
				"floatingVoid",
				"floatingVoid",
				"floatingVoid",
				"floatingVoid",
				"floatingVoid",
				"floatingVoid",
				"floatingVoid",
				"floatingVoid",
			},
		},
		{
			"upstream invalid case 2",
			"\ndeclare const myTag: (strings: TemplateStringsArray) => Promise<void>;\nmyTag`abc`;\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 3",
			"\ndeclare const myTag: (strings: TemplateStringsArray) => Promise<void>;\nmyTag`abc`.then(() => {});\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 4",
			"\ndeclare const myTag: (strings: TemplateStringsArray) => Promise<void>;\nmyTag`abc`.finally(() => {});\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 5",
			"\nasync function test() {\n  Promise.resolve('value');\n}\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreVoid: type_checking.Reference(true)}),
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 6",
			"\nasync function test() {\n  Promise.reject(new Error('message'));\n  Promise.reject(new Error('message')).then(() => {});\n  Promise.reject(new Error('message')).catch();\n  Promise.reject(new Error('message')).finally();\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingVoid", "floatingVoid", "floatingVoid", "floatingVoid"},
		},
		{
			"upstream invalid case 7",
			"\nasync function test() {\n  (async () => true)();\n  (async () => true)().then(() => {});\n  (async () => true)().catch();\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingVoid", "floatingVoid", "floatingVoid"},
		},
		{
			"upstream invalid case 8",
			"\nasync function test() {\n  async function returnsPromise() {}\n\n  returnsPromise();\n  returnsPromise().then(() => {});\n  returnsPromise().catch();\n  returnsPromise().finally();\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingVoid", "floatingVoid", "floatingVoid", "floatingVoid"},
		},
		{
			"upstream invalid case 9",
			"\nasync function test() {\n  Math.random() > 0.5 ? Promise.resolve() : null;\n  Math.random() > 0.5 ? null : Promise.resolve();\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingVoid", "floatingVoid"},
		},
		{
			"upstream invalid case 10",
			"\nasync function test() {\n  Promise.resolve(), 123;\n  123, Promise.resolve();\n  123, Promise.resolve(), 123;\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingVoid", "floatingVoid", "floatingVoid"},
		},
		{
			"upstream invalid case 11",
			"\nasync function test() {\n  void Promise.resolve();\n}\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreVoid: type_checking.Reference(false)}),
			[]string{"floating"},
		},
		{
			"upstream invalid case 12",
			"\nasync function test() {\n  const promise = new Promise((resolve, reject) => resolve('value'));\n  promise;\n}\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreVoid: type_checking.Reference(false)}),
			[]string{"floating"},
		},
		{
			"upstream invalid case 13",
			"\nasync function returnsPromise() {\n  return 'value';\n}\nvoid returnsPromise();\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreVoid: type_checking.Reference(false)}),
			[]string{"floating"},
		},
		{
			"upstream invalid case 14",
			"\nasync function returnsPromise() {\n  return 'value';\n}\nvoid /* ... */ returnsPromise();\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreVoid: type_checking.Reference(false)}),
			[]string{"floating"},
		},
		{
			"upstream invalid case 15",
			"\nasync function returnsPromise() {\n  return 'value';\n}\n1, returnsPromise();\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreVoid: type_checking.Reference(false)}),
			[]string{"floating"},
		},
		{
			"upstream invalid case 16",
			"\nasync function returnsPromise() {\n  return 'value';\n}\nbool ? returnsPromise() : null;\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreVoid: type_checking.Reference(false)}),
			[]string{"floating"},
		},
		{
			"upstream invalid case 17",
			"\nasync function test() {\n  const obj = { foo: Promise.resolve() };\n  obj.foo;\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 18",
			"\nasync function test() {\n  new Promise(resolve => resolve());\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 19",
			"\ndeclare const promiseValue: Promise<number>;\n\nasync function test() {\n  promiseValue;\n  promiseValue.then(() => {});\n  promiseValue.catch();\n  promiseValue.finally();\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingVoid", "floatingVoid", "floatingVoid", "floatingVoid"},
		},
		{
			"upstream invalid case 20",
			"\ndeclare const promiseUnion: Promise<number> | number;\n\nasync function test() {\n  promiseUnion;\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 21",
			"\ndeclare const promiseIntersection: Promise<number> & number;\n\nasync function test() {\n  promiseIntersection;\n  promiseIntersection.then(() => {});\n  promiseIntersection.catch();\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingVoid", "floatingVoid", "floatingVoid"},
		},
		{
			"upstream invalid case 22",
			"\nasync function test() {\n  class CanThen extends Promise<number> {}\n  const canThen: CanThen = Foo.resolve(2);\n\n  canThen;\n  canThen.then(() => {});\n  canThen.catch();\n  canThen.finally();\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingVoid", "floatingVoid", "floatingVoid", "floatingVoid"},
		},
		{
			"upstream invalid case 23",
			"\nasync function test() {\n  class CatchableThenable {\n    then(callback: () => void, callback: () => void): CatchableThenable {\n      return new CatchableThenable();\n    }\n  }\n  const thenable = new CatchableThenable();\n\n  thenable;\n  thenable.then(() => {});\n}\n      ",
			rule.Configured(NoFloatingPromisesOptions{CheckThenables: type_checking.Reference(true)}),
			[]string{"floatingVoid", "floatingVoid"},
		},
		{
			"upstream invalid case 24",
			"\n// https://github.com/DefinitelyTyped/DefinitelyTyped/blob/master/types/promise-polyfill/index.d.ts\n// Type definitions for promise-polyfill 6.0\n// Project: https://github.com/taylorhakes/promise-polyfill\n// Definitions by: Steve Jenkins <https://github.com/skysteve>\n//                 Daniel Cassidy <https://github.com/djcsdy>\n// Definitions: https://github.com/DefinitelyTyped/DefinitelyTyped\n\ninterface PromisePolyfillConstructor extends PromiseConstructor {\n  _immediateFn?: (handler: (() => void) | string) => void;\n}\n\ndeclare const PromisePolyfill: PromisePolyfillConstructor;\n\nasync function test() {\n  const promise = new PromisePolyfill(() => {});\n\n  promise;\n  promise.then(() => {});\n  promise.catch();\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingVoid", "floatingVoid", "floatingVoid"},
		},
		{
			"upstream invalid case 25",
			"\n        (async () => {\n          await something();\n        })();\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 26",
			"\n        (async () => {\n          something();\n        })();\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 27",
			"(async function foo() {})();",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 28",
			"\n        function foo() {\n          (async function bar() {})();\n        }\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 29",
			"\n        const foo = () =>\n          new Promise(res => {\n            (async function () {\n              await res(1);\n            })();\n          });\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 30",
			"\n        (async function () {\n          await res(1);\n        })();\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 31",
			"\n        (async function () {\n          Promise.resolve();\n        })();\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreIife: type_checking.Reference(true)}),
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 32",
			"\ndeclare const promiseIntersection: Promise<number> & number;\n(async function () {\n  promiseIntersection;\n  promiseIntersection.then(() => {});\n  promiseIntersection.catch();\n  promiseIntersection.finally();\n})();\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreIife: type_checking.Reference(true)}),
			[]string{"floatingVoid", "floatingVoid", "floatingVoid", "floatingVoid"},
		},
		{
			"upstream invalid case 33",
			"\nasync function foo() {\n  const myPromise = async () => void 0;\n  const condition = true;\n\n  void condition || myPromise();\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 34",
			"\nasync function foo() {\n  const myPromise = async () => void 0;\n  const condition = true;\n\n  (await condition) && myPromise();\n}\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreVoid: type_checking.Reference(false)}),
			[]string{"floating"},
		},
		{
			"upstream invalid case 35",
			"\nasync function foo() {\n  const myPromise = async () => void 0;\n  const condition = true;\n\n  condition && myPromise();\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 36",
			"\nasync function foo() {\n  const myPromise = async () => void 0;\n  const condition = false;\n\n  condition || myPromise();\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 37",
			"\nasync function foo() {\n  const myPromise = async () => void 0;\n  const condition = null;\n\n  condition ?? myPromise();\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 38",
			"\nasync function foo() {\n  const myPromise = Promise.resolve(true);\n  let condition = true;\n  condition && myPromise;\n}\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreVoid: type_checking.Reference(false)}),
			[]string{"floating"},
		},
		{
			"upstream invalid case 39",
			"\nasync function foo() {\n  const myPromise = Promise.resolve(true);\n  let condition = false;\n  condition || myPromise;\n}\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreVoid: type_checking.Reference(false)}),
			[]string{"floating"},
		},
		{
			"upstream invalid case 40",
			"\nasync function foo() {\n  const myPromise = Promise.resolve(true);\n  let condition = null;\n  condition ?? myPromise;\n}\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreVoid: type_checking.Reference(false)}),
			[]string{"floating"},
		},
		{
			"upstream invalid case 41",
			"\nasync function foo() {\n  const myPromise = async () => void 0;\n  const condition = false;\n\n  condition || condition || myPromise();\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 42",
			"\ndeclare const maybeCallable: string | (() => void);\ndeclare const definitelyCallable: () => void;\nPromise.resolve().then(() => {}, undefined);\nPromise.resolve().then(() => {}, null);\nPromise.resolve().then(() => {}, 3);\nPromise.resolve().then(() => {}, maybeCallable);\nPromise.resolve().then(() => {}, definitelyCallable);\n\nPromise.resolve().catch(undefined);\nPromise.resolve().catch(null);\nPromise.resolve().catch(3);\nPromise.resolve().catch(maybeCallable);\nPromise.resolve().catch(definitelyCallable);\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{
				"floatingUselessRejectionHandlerVoid",
				"floatingUselessRejectionHandlerVoid",
				"floatingUselessRejectionHandlerVoid",
				"floatingUselessRejectionHandlerVoid",
				"floatingUselessRejectionHandlerVoid",
				"floatingUselessRejectionHandlerVoid",
				"floatingUselessRejectionHandlerVoid",
				"floatingUselessRejectionHandlerVoid",
			},
		},
		{
			"upstream invalid case 43",
			"\nPromise.reject() || 3;\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 44",
			"\nvoid Promise.resolve().then(() => {}, undefined);\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreVoid: type_checking.Reference(false)}),
			[]string{"floatingUselessRejectionHandler"},
		},
		{
			"upstream invalid case 45",
			"\ndeclare const maybeCallable: string | (() => void);\nPromise.resolve().then(() => {}, maybeCallable);\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreVoid: type_checking.Reference(false)}),
			[]string{"floatingUselessRejectionHandler"},
		},
		{
			"upstream invalid case 46",
			"\ndeclare const maybeCallable: string | (() => void);\ndeclare const definitelyCallable: () => void;\nPromise.resolve().then(() => {}, undefined);\nPromise.resolve().then(() => {}, null);\nPromise.resolve().then(() => {}, 3);\nPromise.resolve().then(() => {}, maybeCallable);\nPromise.resolve().then(() => {}, definitelyCallable);\n\nPromise.resolve().catch(undefined);\nPromise.resolve().catch(null);\nPromise.resolve().catch(3);\nPromise.resolve().catch(maybeCallable);\nPromise.resolve().catch(definitelyCallable);\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreVoid: type_checking.Reference(false)}),
			[]string{
				"floatingUselessRejectionHandler",
				"floatingUselessRejectionHandler",
				"floatingUselessRejectionHandler",
				"floatingUselessRejectionHandler",
				"floatingUselessRejectionHandler",
				"floatingUselessRejectionHandler",
				"floatingUselessRejectionHandler",
				"floatingUselessRejectionHandler",
			},
		},
		{
			"upstream invalid case 47",
			"\nPromise.reject() || 3;\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreVoid: type_checking.Reference(false)}),
			[]string{"floating"},
		},
		{
			"upstream invalid case 48",
			"\nPromise.reject().finally(() => {});\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 49",
			"\nPromise.reject()\n  .finally(() => {})\n  .finally(() => {});\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreVoid: type_checking.Reference(false)}),
			[]string{"floating"},
		},
		{
			"upstream invalid case 50",
			"\nPromise.reject()\n  .finally(() => {})\n  .finally(() => {})\n  .finally(() => {});\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 51",
			"\nPromise.reject()\n  .then(() => {})\n  .finally(() => {});\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 52",
			"\ndeclare const returnsPromise: () => Promise<void> | null;\nreturnsPromise()?.finally(() => {});\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 53",
			"\nconst promiseIntersection: Promise<number> & number;\npromiseIntersection.finally(() => {});\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 54",
			"\nPromise.resolve().finally(() => {}), 123;\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 55",
			"\n(async () => true)().finally();\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 56",
			"\nPromise.reject(new Error('message')).finally(() => {});\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 57",
			"\nfunction _<T, S extends Array<T | Promise<T>>>(\n  maybePromiseArray: S | undefined,\n): void {\n  maybePromiseArray?.[0];\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 58",
			"\n[1, 2, 3].map(() => Promise.reject());\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingPromiseArrayVoid"},
		},
		{
			"upstream invalid case 59",
			"\ndeclare const array: unknown[];\narray.map(() => Promise.reject());\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingPromiseArrayVoid"},
		},
		{
			"upstream invalid case 60",
			"\ndeclare const promiseArray: Array<Promise<unknown>>;\nvoid promiseArray;\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreVoid: type_checking.Reference(false)}),
			[]string{"floatingPromiseArray"},
		},
		{
			"upstream invalid case 61",
			"\ndeclare const promiseArray: Array<Promise<unknown>>;\nasync function f() {\n  await promiseArray;\n}\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreVoid: type_checking.Reference(false)}),
			[]string{"floatingPromiseArray"},
		},
		{
			"upstream invalid case 62",
			"\n[1, 2, Promise.reject(), 3];\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingPromiseArrayVoid"},
		},
		{
			"upstream invalid case 63",
			"\n[1, 2, Promise.reject().catch(() => {}), 3];\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingPromiseArrayVoid"},
		},
		{
			"upstream invalid case 64",
			"\nconst data = ['test'];\ndata.map(async () => {\n  await new Promise((_res, rej) => setTimeout(rej, 1000));\n});\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingPromiseArrayVoid"},
		},
		{
			"upstream invalid case 65",
			"\nfunction _<T, S extends Array<T | Array<T | Promise<T>>>>(\n  maybePromiseArrayArray: S | undefined,\n): void {\n  maybePromiseArrayArray?.[0];\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingPromiseArrayVoid"},
		},
		{
			"upstream invalid case 66",
			"\nfunction f<T extends Array<Promise<number>>>(a: T): void {\n  a;\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingPromiseArrayVoid"},
		},
		{
			"upstream invalid case 67",
			"\ndeclare const a: Array<Promise<number>> | undefined;\na;\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingPromiseArrayVoid"},
		},
		{
			"upstream invalid case 68",
			"\nfunction f<T extends Array<Promise<number>>>(a: T | undefined): void {\n  a;\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingPromiseArrayVoid"},
		},
		{
			"upstream invalid case 69",
			"\n[Promise.reject()] as const;\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingPromiseArrayVoid"},
		},
		{
			"upstream invalid case 70",
			"\ndeclare function cursed(): [Promise<number>, Promise<string>];\ncursed();\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingPromiseArrayVoid"},
		},
		{
			"upstream invalid case 71",
			"\n[\n  'Type Argument number ',\n  1,\n  'is not',\n  Promise.resolve(),\n  'but it still is flagged',\n] as const;\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingPromiseArrayVoid"},
		},
		{
			"upstream invalid case 72",
			"\n        declare const arrayOrPromiseTuple:\n          | Array<number>\n          | [number, number, Promise<unknown>, string];\n        arrayOrPromiseTuple;\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingPromiseArrayVoid"},
		},
		{
			"upstream invalid case 73",
			"\n        declare const okArrayOrPromiseArray: Array<number> | Array<Promise<unknown>>;\n        okArrayOrPromiseArray;\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingPromiseArrayVoid"},
		},
		{
			"upstream invalid case 74",
			"\ninterface UnsafeThenable<T> {\n  then<TResult1 = T, TResult2 = never>(\n    onfulfilled?:\n      | ((value: T) => TResult1 | UnsafeThenable<TResult1>)\n      | undefined\n      | null,\n    onrejected?:\n      | ((reason: any) => TResult2 | UnsafeThenable<TResult2>)\n      | undefined\n      | null,\n  ): UnsafeThenable<TResult1 | TResult2>;\n}\nlet promise: UnsafeThenable<number> = Promise.resolve(5);\npromise;\n      ",
			rule.Configured(NoFloatingPromisesOptions{AllowForKnownSafePromises: []type_checking.TypeOrValueSpecifier{
				{From: type_checking.TypeOrValueSpecifierFromFile, Name: []string{"SafeThenable"}},
			}, CheckThenables: type_checking.Reference(true)}),
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 75",
			"\nclass SafePromise<T> extends Promise<T> {}\nlet promise: SafePromise<number> = Promise.resolve(5);\npromise.catch();\n      ",
			rule.Configured(NoFloatingPromisesOptions{AllowForKnownSafePromises: []type_checking.TypeOrValueSpecifier{
				{From: type_checking.TypeOrValueSpecifierFromFile, Name: []string{"SafePromise"}},
			}}),
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 76",
			"\nclass UnsafePromise<T> extends Promise<T> {}\nlet promise: () => UnsafePromise<number> = async () => 5;\npromise().finally();\n      ",
			rule.Configured(NoFloatingPromisesOptions{AllowForKnownSafePromises: []type_checking.TypeOrValueSpecifier{
				{From: type_checking.TypeOrValueSpecifierFromFile, Name: []string{"SafePromise"}},
			}}),
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 77",
			"\ntype UnsafePromise = Promise<number> & { hey?: string };\nlet promise: UnsafePromise = Promise.resolve(5);\n0 ? promise.catch() : 2;\n      ",
			rule.Configured(NoFloatingPromisesOptions{AllowForKnownSafePromises: []type_checking.TypeOrValueSpecifier{
				{From: type_checking.TypeOrValueSpecifierFromFile, Name: []string{"SafePromise"}},
			}}),
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 78",
			"\ntype UnsafePromise = Promise<number> & { hey?: string };\nlet promise: () => UnsafePromise = async () => 5;\nnull ?? promise().catch();\n      ",
			rule.Configured(NoFloatingPromisesOptions{AllowForKnownSafePromises: []type_checking.TypeOrValueSpecifier{
				{From: type_checking.TypeOrValueSpecifierFromFile, Name: []string{"SafePromise"}},
			}}),
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 79",
			"\ntype Foo<T> = Promise<T> & { hey?: string };\ndeclare const arrayOrPromiseTuple: Foo<unknown>[];\narrayOrPromiseTuple;\n      ",
			rule.Configured(NoFloatingPromisesOptions{AllowForKnownSafePromises: []type_checking.TypeOrValueSpecifier{
				{From: type_checking.TypeOrValueSpecifierFromFile, Name: []string{"Bar"}},
			}}),
			[]string{"floatingPromiseArrayVoid"},
		},
		{
			"upstream invalid case 80",
			"\ntype SafePromise = Promise<number> & { hey?: string };\nlet foo: SafePromise = Promise.resolve(1);\nlet bar = [Promise.resolve(2), foo];\nbar;\n      ",
			rule.Configured(NoFloatingPromisesOptions{AllowForKnownSafePromises: []type_checking.TypeOrValueSpecifier{
				{From: type_checking.TypeOrValueSpecifierFromFile, Name: []string{"SafePromise"}},
			}}),
			[]string{"floatingPromiseArrayVoid"},
		},
		{
			"upstream invalid case 81",
			"\ntype Foo<T> = Promise<T> & { hey?: string };\ndeclare const arrayOrPromiseTuple: [Foo<unknown>, 5];\narrayOrPromiseTuple;\n      ",
			rule.Configured(NoFloatingPromisesOptions{AllowForKnownSafePromises: []type_checking.TypeOrValueSpecifier{
				{From: type_checking.TypeOrValueSpecifierFromFile, Name: []string{"Bar"}},
			}}),
			[]string{"floatingPromiseArrayVoid"},
		},
		{
			"upstream invalid case 82",
			"\ntype SafePromise = Promise<number> & { __linterBrands?: string };\ndeclare const myTag: (strings: TemplateStringsArray) => SafePromise;\nmyTag`abc`;\n      ",
			rule.Configured(NoFloatingPromisesOptions{AllowForKnownSafePromises: []type_checking.TypeOrValueSpecifier{
				{From: type_checking.TypeOrValueSpecifierFromFile, Name: []string{"Foo"}},
			}}),
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 83",
			"\n        declare function unsafe(...args: unknown[]): Promise<void>;\n\n        unsafe('...', () => {});\n      ",
			rule.Configured(NoFloatingPromisesOptions{
				AllowForKnownSafeCalls: []type_checking.TypeOrValueSpecifier{{
					From: type_checking.TypeOrValueSpecifierFromFile,
					Name: []string{"it"},
					Path: "tests/fixtures/file.ts",
				}},
			}),
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 84",
			"\n        declare function it(...args: unknown[]): Promise<void>;\n\n        it('...', () => {}).then(() => {});\n      ",
			rule.Configured(NoFloatingPromisesOptions{
				AllowForKnownSafeCalls: []type_checking.TypeOrValueSpecifier{{
					From: type_checking.TypeOrValueSpecifierFromFile,
					Name: []string{"it"},
					Path: "tests/fixtures/file.ts",
				}},
			}),
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 85",
			"\n        declare function it(...args: unknown[]): Promise<void>;\n\n        it('...', () => {}).finally(() => {});\n      ",
			rule.Configured(NoFloatingPromisesOptions{
				AllowForKnownSafeCalls: []type_checking.TypeOrValueSpecifier{{
					From: type_checking.TypeOrValueSpecifierFromFile,
					Name: []string{"it"},
					Path: "tests/fixtures/file.ts",
				}},
			}),
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 86",
			"\ndeclare const createPromise: () => PromiseLike<number>;\ncreatePromise();\n      ",
			rule.Configured(NoFloatingPromisesOptions{CheckThenables: type_checking.Reference(true)}),
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 87",
			"\ninterface MyThenable {\n  then(onFulfilled: () => void, onRejected: () => void): MyThenable;\n}\n\ndeclare function createMyThenable(): MyThenable;\n\ncreateMyThenable();\n      ",
			rule.Configured(NoFloatingPromisesOptions{CheckThenables: type_checking.Reference(true)}),
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 88",
			"\ndeclare const createPromise: () => Promise<number>;\ncreatePromise();\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 89",
			"\nclass MyPromise<T> extends Promise<T> {}\ndeclare const createMyPromise: () => MyPromise<number>;\ncreateMyPromise();\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 90",
			"\nclass MyPromise<T> extends Promise<T> {\n  additional: string;\n}\ndeclare const createMyPromise: () => MyPromise<number>;\ncreateMyPromise();\n      ",
			rule.Configured(NoFloatingPromisesOptions{CheckThenables: type_checking.Reference(true)}),
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 91",
			"\ndeclare const x: any;\nfunction* generator(): Generator<number, void, Promise<number>> {\n  yield x;\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 92",
			"\ndeclare const x: Generator<number, Promise<number>, void>;\nfunction* generator(): Generator<number, void, void> {\n  yield* x;\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 93",
			"\nconst value = {};\nvalue as Promise<number>;\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 94",
			"\n({}) as Promise<number> & number;\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 95",
			"\n({}) as Promise<number> & { yolo?: string };\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingVoid"},
		},
		{
			"upstream invalid case 96",
			"\n<Promise<number>>{};\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[]string{"floatingVoid"},
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runNoFloatingPromises(test, testCase.sourceText, testCase.options)
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)
		})
	}
}
