package typescript

import (
	"github.com/system-inc/cohere/internal/lint/checking"
	"github.com/system-inc/cohere/internal/lint/rule"
)

// noFloatingPromisesSuggestionsUpstreamCases20Through42 holds the rows of
// TestNoFloatingPromisesSuggestionsRewriteTheSource for upstream invalid cases 20 through 42.
func noFloatingPromisesSuggestionsUpstreamCases20Through42() []noFloatingPromisesSuggestionsCase {
	return []noFloatingPromisesSuggestionsCase{
		{
			"upstream invalid case 20",
			"\ndeclare const promiseUnion: Promise<number> | number;\n\nasync function test() {\n  promiseUnion;\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[][]noFloatingPromisesSuggestion{{
				{
					"floatingFixVoid",
					"\ndeclare const promiseUnion: Promise<number> | number;\n\nasync function test() {\n  void promiseUnion;\n}\n      ",
				},
				{
					"floatingFixAwait",
					"\ndeclare const promiseUnion: Promise<number> | number;\n\nasync function test() {\n  await promiseUnion;\n}\n      ",
				},
			}},
		},
		{
			"upstream invalid case 21",
			"\ndeclare const promiseIntersection: Promise<number> & number;\n\nasync function test() {\n  promiseIntersection;\n  promiseIntersection.then(() => {});\n  promiseIntersection.catch();\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[][]noFloatingPromisesSuggestion{
				{{
					"floatingFixVoid",
					"\ndeclare const promiseIntersection: Promise<number> & number;\n\nasync function test() {\n  void promiseIntersection;\n  promiseIntersection.then(() => {});\n  promiseIntersection.catch();\n}\n      ",
				}, {
					"floatingFixAwait",
					"\ndeclare const promiseIntersection: Promise<number> & number;\n\nasync function test() {\n  await promiseIntersection;\n  promiseIntersection.then(() => {});\n  promiseIntersection.catch();\n}\n      ",
				}},
				{{
					"floatingFixVoid",
					"\ndeclare const promiseIntersection: Promise<number> & number;\n\nasync function test() {\n  promiseIntersection;\n  void promiseIntersection.then(() => {});\n  promiseIntersection.catch();\n}\n      ",
				}, {
					"floatingFixAwait",
					"\ndeclare const promiseIntersection: Promise<number> & number;\n\nasync function test() {\n  promiseIntersection;\n  await promiseIntersection.then(() => {});\n  promiseIntersection.catch();\n}\n      ",
				}},
				{{
					"floatingFixVoid",
					"\ndeclare const promiseIntersection: Promise<number> & number;\n\nasync function test() {\n  promiseIntersection;\n  promiseIntersection.then(() => {});\n  void promiseIntersection.catch();\n}\n      ",
				}, {
					"floatingFixAwait",
					"\ndeclare const promiseIntersection: Promise<number> & number;\n\nasync function test() {\n  promiseIntersection;\n  promiseIntersection.then(() => {});\n  await promiseIntersection.catch();\n}\n      ",
				}},
			},
		},
		{
			"upstream invalid case 22",
			"\nasync function test() {\n  class CanThen extends Promise<number> {}\n  const canThen: CanThen = Foo.resolve(2);\n\n  canThen;\n  canThen.then(() => {});\n  canThen.catch();\n  canThen.finally();\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[][]noFloatingPromisesSuggestion{
				{{
					"floatingFixVoid",
					"\nasync function test() {\n  class CanThen extends Promise<number> {}\n  const canThen: CanThen = Foo.resolve(2);\n\n  void canThen;\n  canThen.then(() => {});\n  canThen.catch();\n  canThen.finally();\n}\n      ",
				}, {
					"floatingFixAwait",
					"\nasync function test() {\n  class CanThen extends Promise<number> {}\n  const canThen: CanThen = Foo.resolve(2);\n\n  await canThen;\n  canThen.then(() => {});\n  canThen.catch();\n  canThen.finally();\n}\n      ",
				}},
				{{
					"floatingFixVoid",
					"\nasync function test() {\n  class CanThen extends Promise<number> {}\n  const canThen: CanThen = Foo.resolve(2);\n\n  canThen;\n  void canThen.then(() => {});\n  canThen.catch();\n  canThen.finally();\n}\n      ",
				}, {
					"floatingFixAwait",
					"\nasync function test() {\n  class CanThen extends Promise<number> {}\n  const canThen: CanThen = Foo.resolve(2);\n\n  canThen;\n  await canThen.then(() => {});\n  canThen.catch();\n  canThen.finally();\n}\n      ",
				}},
				{{
					"floatingFixVoid",
					"\nasync function test() {\n  class CanThen extends Promise<number> {}\n  const canThen: CanThen = Foo.resolve(2);\n\n  canThen;\n  canThen.then(() => {});\n  void canThen.catch();\n  canThen.finally();\n}\n      ",
				}, {
					"floatingFixAwait",
					"\nasync function test() {\n  class CanThen extends Promise<number> {}\n  const canThen: CanThen = Foo.resolve(2);\n\n  canThen;\n  canThen.then(() => {});\n  await canThen.catch();\n  canThen.finally();\n}\n      ",
				}},
				{{
					"floatingFixVoid",
					"\nasync function test() {\n  class CanThen extends Promise<number> {}\n  const canThen: CanThen = Foo.resolve(2);\n\n  canThen;\n  canThen.then(() => {});\n  canThen.catch();\n  void canThen.finally();\n}\n      ",
				}, {
					"floatingFixAwait",
					"\nasync function test() {\n  class CanThen extends Promise<number> {}\n  const canThen: CanThen = Foo.resolve(2);\n\n  canThen;\n  canThen.then(() => {});\n  canThen.catch();\n  await canThen.finally();\n}\n      ",
				}},
			},
		},
		{
			"upstream invalid case 23",
			"\nasync function test() {\n  class CatchableThenable {\n    then(callback: () => void, callback: () => void): CatchableThenable {\n      return new CatchableThenable();\n    }\n  }\n  const thenable = new CatchableThenable();\n\n  thenable;\n  thenable.then(() => {});\n}\n      ",
			rule.Configured(NoFloatingPromisesOptions{CheckThenables: type_checking.Reference(true)}),
			[][]noFloatingPromisesSuggestion{
				{{
					"floatingFixVoid",
					"\nasync function test() {\n  class CatchableThenable {\n    then(callback: () => void, callback: () => void): CatchableThenable {\n      return new CatchableThenable();\n    }\n  }\n  const thenable = new CatchableThenable();\n\n  void thenable;\n  thenable.then(() => {});\n}\n      ",
				}, {
					"floatingFixAwait",
					"\nasync function test() {\n  class CatchableThenable {\n    then(callback: () => void, callback: () => void): CatchableThenable {\n      return new CatchableThenable();\n    }\n  }\n  const thenable = new CatchableThenable();\n\n  await thenable;\n  thenable.then(() => {});\n}\n      ",
				}},
				{{
					"floatingFixVoid",
					"\nasync function test() {\n  class CatchableThenable {\n    then(callback: () => void, callback: () => void): CatchableThenable {\n      return new CatchableThenable();\n    }\n  }\n  const thenable = new CatchableThenable();\n\n  thenable;\n  void thenable.then(() => {});\n}\n      ",
				}, {
					"floatingFixAwait",
					"\nasync function test() {\n  class CatchableThenable {\n    then(callback: () => void, callback: () => void): CatchableThenable {\n      return new CatchableThenable();\n    }\n  }\n  const thenable = new CatchableThenable();\n\n  thenable;\n  await thenable.then(() => {});\n}\n      ",
				}},
			},
		},
		{
			"upstream invalid case 24",
			"\n// https://github.com/DefinitelyTyped/DefinitelyTyped/blob/master/types/promise-polyfill/index.d.ts\n// Type definitions for promise-polyfill 6.0\n// Project: https://github.com/taylorhakes/promise-polyfill\n// Definitions by: Steve Jenkins <https://github.com/skysteve>\n//                 Daniel Cassidy <https://github.com/djcsdy>\n// Definitions: https://github.com/DefinitelyTyped/DefinitelyTyped\n\ninterface PromisePolyfillConstructor extends PromiseConstructor {\n  _immediateFn?: (handler: (() => void) | string) => void;\n}\n\ndeclare const PromisePolyfill: PromisePolyfillConstructor;\n\nasync function test() {\n  const promise = new PromisePolyfill(() => {});\n\n  promise;\n  promise.then(() => {});\n  promise.catch();\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[][]noFloatingPromisesSuggestion{
				{{
					"floatingFixVoid",
					"\n// https://github.com/DefinitelyTyped/DefinitelyTyped/blob/master/types/promise-polyfill/index.d.ts\n// Type definitions for promise-polyfill 6.0\n// Project: https://github.com/taylorhakes/promise-polyfill\n// Definitions by: Steve Jenkins <https://github.com/skysteve>\n//                 Daniel Cassidy <https://github.com/djcsdy>\n// Definitions: https://github.com/DefinitelyTyped/DefinitelyTyped\n\ninterface PromisePolyfillConstructor extends PromiseConstructor {\n  _immediateFn?: (handler: (() => void) | string) => void;\n}\n\ndeclare const PromisePolyfill: PromisePolyfillConstructor;\n\nasync function test() {\n  const promise = new PromisePolyfill(() => {});\n\n  void promise;\n  promise.then(() => {});\n  promise.catch();\n}\n      ",
				}, {
					"floatingFixAwait",
					"\n// https://github.com/DefinitelyTyped/DefinitelyTyped/blob/master/types/promise-polyfill/index.d.ts\n// Type definitions for promise-polyfill 6.0\n// Project: https://github.com/taylorhakes/promise-polyfill\n// Definitions by: Steve Jenkins <https://github.com/skysteve>\n//                 Daniel Cassidy <https://github.com/djcsdy>\n// Definitions: https://github.com/DefinitelyTyped/DefinitelyTyped\n\ninterface PromisePolyfillConstructor extends PromiseConstructor {\n  _immediateFn?: (handler: (() => void) | string) => void;\n}\n\ndeclare const PromisePolyfill: PromisePolyfillConstructor;\n\nasync function test() {\n  const promise = new PromisePolyfill(() => {});\n\n  await promise;\n  promise.then(() => {});\n  promise.catch();\n}\n      ",
				}},
				{{
					"floatingFixVoid",
					"\n// https://github.com/DefinitelyTyped/DefinitelyTyped/blob/master/types/promise-polyfill/index.d.ts\n// Type definitions for promise-polyfill 6.0\n// Project: https://github.com/taylorhakes/promise-polyfill\n// Definitions by: Steve Jenkins <https://github.com/skysteve>\n//                 Daniel Cassidy <https://github.com/djcsdy>\n// Definitions: https://github.com/DefinitelyTyped/DefinitelyTyped\n\ninterface PromisePolyfillConstructor extends PromiseConstructor {\n  _immediateFn?: (handler: (() => void) | string) => void;\n}\n\ndeclare const PromisePolyfill: PromisePolyfillConstructor;\n\nasync function test() {\n  const promise = new PromisePolyfill(() => {});\n\n  promise;\n  void promise.then(() => {});\n  promise.catch();\n}\n      ",
				}, {
					"floatingFixAwait",
					"\n// https://github.com/DefinitelyTyped/DefinitelyTyped/blob/master/types/promise-polyfill/index.d.ts\n// Type definitions for promise-polyfill 6.0\n// Project: https://github.com/taylorhakes/promise-polyfill\n// Definitions by: Steve Jenkins <https://github.com/skysteve>\n//                 Daniel Cassidy <https://github.com/djcsdy>\n// Definitions: https://github.com/DefinitelyTyped/DefinitelyTyped\n\ninterface PromisePolyfillConstructor extends PromiseConstructor {\n  _immediateFn?: (handler: (() => void) | string) => void;\n}\n\ndeclare const PromisePolyfill: PromisePolyfillConstructor;\n\nasync function test() {\n  const promise = new PromisePolyfill(() => {});\n\n  promise;\n  await promise.then(() => {});\n  promise.catch();\n}\n      ",
				}},
				{{
					"floatingFixVoid",
					"\n// https://github.com/DefinitelyTyped/DefinitelyTyped/blob/master/types/promise-polyfill/index.d.ts\n// Type definitions for promise-polyfill 6.0\n// Project: https://github.com/taylorhakes/promise-polyfill\n// Definitions by: Steve Jenkins <https://github.com/skysteve>\n//                 Daniel Cassidy <https://github.com/djcsdy>\n// Definitions: https://github.com/DefinitelyTyped/DefinitelyTyped\n\ninterface PromisePolyfillConstructor extends PromiseConstructor {\n  _immediateFn?: (handler: (() => void) | string) => void;\n}\n\ndeclare const PromisePolyfill: PromisePolyfillConstructor;\n\nasync function test() {\n  const promise = new PromisePolyfill(() => {});\n\n  promise;\n  promise.then(() => {});\n  void promise.catch();\n}\n      ",
				}, {
					"floatingFixAwait",
					"\n// https://github.com/DefinitelyTyped/DefinitelyTyped/blob/master/types/promise-polyfill/index.d.ts\n// Type definitions for promise-polyfill 6.0\n// Project: https://github.com/taylorhakes/promise-polyfill\n// Definitions by: Steve Jenkins <https://github.com/skysteve>\n//                 Daniel Cassidy <https://github.com/djcsdy>\n// Definitions: https://github.com/DefinitelyTyped/DefinitelyTyped\n\ninterface PromisePolyfillConstructor extends PromiseConstructor {\n  _immediateFn?: (handler: (() => void) | string) => void;\n}\n\ndeclare const PromisePolyfill: PromisePolyfillConstructor;\n\nasync function test() {\n  const promise = new PromisePolyfill(() => {});\n\n  promise;\n  promise.then(() => {});\n  await promise.catch();\n}\n      ",
				}},
			},
		},
		{
			"upstream invalid case 25",
			"\n        (async () => {\n          await something();\n        })();\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[][]noFloatingPromisesSuggestion{{
				{
					"floatingFixVoid",
					"\n        void (async () => {\n          await something();\n        })();\n      ",
				},
				{
					"floatingFixAwait",
					"\n        await (async () => {\n          await something();\n        })();\n      ",
				},
			}},
		},
		{
			"upstream invalid case 26",
			"\n        (async () => {\n          something();\n        })();\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[][]noFloatingPromisesSuggestion{{
				{"floatingFixVoid", "\n        void (async () => {\n          something();\n        })();\n      "},
				{"floatingFixAwait", "\n        await (async () => {\n          something();\n        })();\n      "},
			}},
		},
		{
			"upstream invalid case 27",
			"(async function foo() {})();",
			rule.Given[NoFloatingPromisesOptions]{},
			[][]noFloatingPromisesSuggestion{{
				{"floatingFixVoid", "void (async function foo() {})();"},
				{"floatingFixAwait", "await (async function foo() {})();"},
			}},
		},
		{
			"upstream invalid case 28",
			"\n        function foo() {\n          (async function bar() {})();\n        }\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[][]noFloatingPromisesSuggestion{{
				{
					"floatingFixVoid",
					"\n        function foo() {\n          void (async function bar() {})();\n        }\n      ",
				},
				{
					"floatingFixAwait",
					"\n        function foo() {\n          await (async function bar() {})();\n        }\n      ",
				},
			}},
		},
		{
			"upstream invalid case 29",
			"\n        const foo = () =>\n          new Promise(res => {\n            (async function () {\n              await res(1);\n            })();\n          });\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[][]noFloatingPromisesSuggestion{{
				{
					"floatingFixVoid",
					"\n        const foo = () =>\n          new Promise(res => {\n            void (async function () {\n              await res(1);\n            })();\n          });\n      ",
				},
				{
					"floatingFixAwait",
					"\n        const foo = () =>\n          new Promise(res => {\n            await (async function () {\n              await res(1);\n            })();\n          });\n      ",
				},
			}},
		},
		{
			"upstream invalid case 30",
			"\n        (async function () {\n          await res(1);\n        })();\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[][]noFloatingPromisesSuggestion{{
				{
					"floatingFixVoid",
					"\n        void (async function () {\n          await res(1);\n        })();\n      ",
				},
				{
					"floatingFixAwait",
					"\n        await (async function () {\n          await res(1);\n        })();\n      ",
				},
			}},
		},
		{
			"upstream invalid case 31",
			"\n        (async function () {\n          Promise.resolve();\n        })();\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreIife: type_checking.Reference(true)}),
			[][]noFloatingPromisesSuggestion{{
				{
					"floatingFixVoid",
					"\n        (async function () {\n          void Promise.resolve();\n        })();\n      ",
				},
				{
					"floatingFixAwait",
					"\n        (async function () {\n          await Promise.resolve();\n        })();\n      ",
				},
			}},
		},
		{
			"upstream invalid case 32",
			"\ndeclare const promiseIntersection: Promise<number> & number;\n(async function () {\n  promiseIntersection;\n  promiseIntersection.then(() => {});\n  promiseIntersection.catch();\n  promiseIntersection.finally();\n})();\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreIife: type_checking.Reference(true)}),
			[][]noFloatingPromisesSuggestion{
				{{
					"floatingFixVoid",
					"\ndeclare const promiseIntersection: Promise<number> & number;\n(async function () {\n  void promiseIntersection;\n  promiseIntersection.then(() => {});\n  promiseIntersection.catch();\n  promiseIntersection.finally();\n})();\n      ",
				}, {
					"floatingFixAwait",
					"\ndeclare const promiseIntersection: Promise<number> & number;\n(async function () {\n  await promiseIntersection;\n  promiseIntersection.then(() => {});\n  promiseIntersection.catch();\n  promiseIntersection.finally();\n})();\n      ",
				}},
				{{
					"floatingFixVoid",
					"\ndeclare const promiseIntersection: Promise<number> & number;\n(async function () {\n  promiseIntersection;\n  void promiseIntersection.then(() => {});\n  promiseIntersection.catch();\n  promiseIntersection.finally();\n})();\n      ",
				}, {
					"floatingFixAwait",
					"\ndeclare const promiseIntersection: Promise<number> & number;\n(async function () {\n  promiseIntersection;\n  await promiseIntersection.then(() => {});\n  promiseIntersection.catch();\n  promiseIntersection.finally();\n})();\n      ",
				}},
				{{
					"floatingFixVoid",
					"\ndeclare const promiseIntersection: Promise<number> & number;\n(async function () {\n  promiseIntersection;\n  promiseIntersection.then(() => {});\n  void promiseIntersection.catch();\n  promiseIntersection.finally();\n})();\n      ",
				}, {
					"floatingFixAwait",
					"\ndeclare const promiseIntersection: Promise<number> & number;\n(async function () {\n  promiseIntersection;\n  promiseIntersection.then(() => {});\n  await promiseIntersection.catch();\n  promiseIntersection.finally();\n})();\n      ",
				}},
				{{
					"floatingFixVoid",
					"\ndeclare const promiseIntersection: Promise<number> & number;\n(async function () {\n  promiseIntersection;\n  promiseIntersection.then(() => {});\n  promiseIntersection.catch();\n  void promiseIntersection.finally();\n})();\n      ",
				}, {
					"floatingFixAwait",
					"\ndeclare const promiseIntersection: Promise<number> & number;\n(async function () {\n  promiseIntersection;\n  promiseIntersection.then(() => {});\n  promiseIntersection.catch();\n  await promiseIntersection.finally();\n})();\n      ",
				}},
			},
		},
		{
			"upstream invalid case 33",
			"\nasync function foo() {\n  const myPromise = async () => void 0;\n  const condition = true;\n\n  void condition || myPromise();\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[][]noFloatingPromisesSuggestion{{
				{
					"floatingFixVoid",
					"\nasync function foo() {\n  const myPromise = async () => void 0;\n  const condition = true;\n\n  void (void condition || myPromise());\n}\n      ",
				},
				{
					"floatingFixAwait",
					"\nasync function foo() {\n  const myPromise = async () => void 0;\n  const condition = true;\n\n  await (void condition || myPromise());\n}\n      ",
				},
			}},
		},
		{
			"upstream invalid case 34",
			"\nasync function foo() {\n  const myPromise = async () => void 0;\n  const condition = true;\n\n  (await condition) && myPromise();\n}\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreVoid: type_checking.Reference(false)}),
			[][]noFloatingPromisesSuggestion{{{
				"floatingFixAwait",
				"\nasync function foo() {\n  const myPromise = async () => void 0;\n  const condition = true;\n\n  await ((await condition) && myPromise());\n}\n      ",
			}}},
		},
		{
			"upstream invalid case 35",
			"\nasync function foo() {\n  const myPromise = async () => void 0;\n  const condition = true;\n\n  condition && myPromise();\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[][]noFloatingPromisesSuggestion{{
				{
					"floatingFixVoid",
					"\nasync function foo() {\n  const myPromise = async () => void 0;\n  const condition = true;\n\n  void (condition && myPromise());\n}\n      ",
				},
				{
					"floatingFixAwait",
					"\nasync function foo() {\n  const myPromise = async () => void 0;\n  const condition = true;\n\n  await (condition && myPromise());\n}\n      ",
				},
			}},
		},
		{
			"upstream invalid case 36",
			"\nasync function foo() {\n  const myPromise = async () => void 0;\n  const condition = false;\n\n  condition || myPromise();\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[][]noFloatingPromisesSuggestion{{
				{
					"floatingFixVoid",
					"\nasync function foo() {\n  const myPromise = async () => void 0;\n  const condition = false;\n\n  void (condition || myPromise());\n}\n      ",
				},
				{
					"floatingFixAwait",
					"\nasync function foo() {\n  const myPromise = async () => void 0;\n  const condition = false;\n\n  await (condition || myPromise());\n}\n      ",
				},
			}},
		},
		{
			"upstream invalid case 37",
			"\nasync function foo() {\n  const myPromise = async () => void 0;\n  const condition = null;\n\n  condition ?? myPromise();\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[][]noFloatingPromisesSuggestion{{
				{
					"floatingFixVoid",
					"\nasync function foo() {\n  const myPromise = async () => void 0;\n  const condition = null;\n\n  void (condition ?? myPromise());\n}\n      ",
				},
				{
					"floatingFixAwait",
					"\nasync function foo() {\n  const myPromise = async () => void 0;\n  const condition = null;\n\n  await (condition ?? myPromise());\n}\n      ",
				},
			}},
		},
		{
			"upstream invalid case 38",
			"\nasync function foo() {\n  const myPromise = Promise.resolve(true);\n  let condition = true;\n  condition && myPromise;\n}\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreVoid: type_checking.Reference(false)}),
			[][]noFloatingPromisesSuggestion{{{
				"floatingFixAwait",
				"\nasync function foo() {\n  const myPromise = Promise.resolve(true);\n  let condition = true;\n  await (condition && myPromise);\n}\n      ",
			}}},
		},
		{
			"upstream invalid case 39",
			"\nasync function foo() {\n  const myPromise = Promise.resolve(true);\n  let condition = false;\n  condition || myPromise;\n}\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreVoid: type_checking.Reference(false)}),
			[][]noFloatingPromisesSuggestion{{{
				"floatingFixAwait",
				"\nasync function foo() {\n  const myPromise = Promise.resolve(true);\n  let condition = false;\n  await (condition || myPromise);\n}\n      ",
			}}},
		},
		{
			"upstream invalid case 40",
			"\nasync function foo() {\n  const myPromise = Promise.resolve(true);\n  let condition = null;\n  condition ?? myPromise;\n}\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreVoid: type_checking.Reference(false)}),
			[][]noFloatingPromisesSuggestion{{{
				"floatingFixAwait",
				"\nasync function foo() {\n  const myPromise = Promise.resolve(true);\n  let condition = null;\n  await (condition ?? myPromise);\n}\n      ",
			}}},
		},
		{
			"upstream invalid case 41",
			"\nasync function foo() {\n  const myPromise = async () => void 0;\n  const condition = false;\n\n  condition || condition || myPromise();\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[][]noFloatingPromisesSuggestion{{
				{
					"floatingFixVoid",
					"\nasync function foo() {\n  const myPromise = async () => void 0;\n  const condition = false;\n\n  void (condition || condition || myPromise());\n}\n      ",
				},
				{
					"floatingFixAwait",
					"\nasync function foo() {\n  const myPromise = async () => void 0;\n  const condition = false;\n\n  await (condition || condition || myPromise());\n}\n      ",
				},
			}},
		},
		{
			"upstream invalid case 42",
			"\ndeclare const maybeCallable: string | (() => void);\ndeclare const definitelyCallable: () => void;\nPromise.resolve().then(() => {}, undefined);\nPromise.resolve().then(() => {}, null);\nPromise.resolve().then(() => {}, 3);\nPromise.resolve().then(() => {}, maybeCallable);\nPromise.resolve().then(() => {}, definitelyCallable);\n\nPromise.resolve().catch(undefined);\nPromise.resolve().catch(null);\nPromise.resolve().catch(3);\nPromise.resolve().catch(maybeCallable);\nPromise.resolve().catch(definitelyCallable);\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[][]noFloatingPromisesSuggestion{
				{{
					"floatingFixVoid",
					"\ndeclare const maybeCallable: string | (() => void);\ndeclare const definitelyCallable: () => void;\nvoid Promise.resolve().then(() => {}, undefined);\nPromise.resolve().then(() => {}, null);\nPromise.resolve().then(() => {}, 3);\nPromise.resolve().then(() => {}, maybeCallable);\nPromise.resolve().then(() => {}, definitelyCallable);\n\nPromise.resolve().catch(undefined);\nPromise.resolve().catch(null);\nPromise.resolve().catch(3);\nPromise.resolve().catch(maybeCallable);\nPromise.resolve().catch(definitelyCallable);\n      ",
				}, {
					"floatingFixAwait",
					"\ndeclare const maybeCallable: string | (() => void);\ndeclare const definitelyCallable: () => void;\nawait Promise.resolve().then(() => {}, undefined);\nPromise.resolve().then(() => {}, null);\nPromise.resolve().then(() => {}, 3);\nPromise.resolve().then(() => {}, maybeCallable);\nPromise.resolve().then(() => {}, definitelyCallable);\n\nPromise.resolve().catch(undefined);\nPromise.resolve().catch(null);\nPromise.resolve().catch(3);\nPromise.resolve().catch(maybeCallable);\nPromise.resolve().catch(definitelyCallable);\n      ",
				}},
				{{
					"floatingFixVoid",
					"\ndeclare const maybeCallable: string | (() => void);\ndeclare const definitelyCallable: () => void;\nPromise.resolve().then(() => {}, undefined);\nvoid Promise.resolve().then(() => {}, null);\nPromise.resolve().then(() => {}, 3);\nPromise.resolve().then(() => {}, maybeCallable);\nPromise.resolve().then(() => {}, definitelyCallable);\n\nPromise.resolve().catch(undefined);\nPromise.resolve().catch(null);\nPromise.resolve().catch(3);\nPromise.resolve().catch(maybeCallable);\nPromise.resolve().catch(definitelyCallable);\n      ",
				}, {
					"floatingFixAwait",
					"\ndeclare const maybeCallable: string | (() => void);\ndeclare const definitelyCallable: () => void;\nPromise.resolve().then(() => {}, undefined);\nawait Promise.resolve().then(() => {}, null);\nPromise.resolve().then(() => {}, 3);\nPromise.resolve().then(() => {}, maybeCallable);\nPromise.resolve().then(() => {}, definitelyCallable);\n\nPromise.resolve().catch(undefined);\nPromise.resolve().catch(null);\nPromise.resolve().catch(3);\nPromise.resolve().catch(maybeCallable);\nPromise.resolve().catch(definitelyCallable);\n      ",
				}},
				{{
					"floatingFixVoid",
					"\ndeclare const maybeCallable: string | (() => void);\ndeclare const definitelyCallable: () => void;\nPromise.resolve().then(() => {}, undefined);\nPromise.resolve().then(() => {}, null);\nvoid Promise.resolve().then(() => {}, 3);\nPromise.resolve().then(() => {}, maybeCallable);\nPromise.resolve().then(() => {}, definitelyCallable);\n\nPromise.resolve().catch(undefined);\nPromise.resolve().catch(null);\nPromise.resolve().catch(3);\nPromise.resolve().catch(maybeCallable);\nPromise.resolve().catch(definitelyCallable);\n      ",
				}, {
					"floatingFixAwait",
					"\ndeclare const maybeCallable: string | (() => void);\ndeclare const definitelyCallable: () => void;\nPromise.resolve().then(() => {}, undefined);\nPromise.resolve().then(() => {}, null);\nawait Promise.resolve().then(() => {}, 3);\nPromise.resolve().then(() => {}, maybeCallable);\nPromise.resolve().then(() => {}, definitelyCallable);\n\nPromise.resolve().catch(undefined);\nPromise.resolve().catch(null);\nPromise.resolve().catch(3);\nPromise.resolve().catch(maybeCallable);\nPromise.resolve().catch(definitelyCallable);\n      ",
				}},
				{{
					"floatingFixVoid",
					"\ndeclare const maybeCallable: string | (() => void);\ndeclare const definitelyCallable: () => void;\nPromise.resolve().then(() => {}, undefined);\nPromise.resolve().then(() => {}, null);\nPromise.resolve().then(() => {}, 3);\nvoid Promise.resolve().then(() => {}, maybeCallable);\nPromise.resolve().then(() => {}, definitelyCallable);\n\nPromise.resolve().catch(undefined);\nPromise.resolve().catch(null);\nPromise.resolve().catch(3);\nPromise.resolve().catch(maybeCallable);\nPromise.resolve().catch(definitelyCallable);\n      ",
				}, {
					"floatingFixAwait",
					"\ndeclare const maybeCallable: string | (() => void);\ndeclare const definitelyCallable: () => void;\nPromise.resolve().then(() => {}, undefined);\nPromise.resolve().then(() => {}, null);\nPromise.resolve().then(() => {}, 3);\nawait Promise.resolve().then(() => {}, maybeCallable);\nPromise.resolve().then(() => {}, definitelyCallable);\n\nPromise.resolve().catch(undefined);\nPromise.resolve().catch(null);\nPromise.resolve().catch(3);\nPromise.resolve().catch(maybeCallable);\nPromise.resolve().catch(definitelyCallable);\n      ",
				}},
				{{
					"floatingFixVoid",
					"\ndeclare const maybeCallable: string | (() => void);\ndeclare const definitelyCallable: () => void;\nPromise.resolve().then(() => {}, undefined);\nPromise.resolve().then(() => {}, null);\nPromise.resolve().then(() => {}, 3);\nPromise.resolve().then(() => {}, maybeCallable);\nPromise.resolve().then(() => {}, definitelyCallable);\n\nvoid Promise.resolve().catch(undefined);\nPromise.resolve().catch(null);\nPromise.resolve().catch(3);\nPromise.resolve().catch(maybeCallable);\nPromise.resolve().catch(definitelyCallable);\n      ",
				}, {
					"floatingFixAwait",
					"\ndeclare const maybeCallable: string | (() => void);\ndeclare const definitelyCallable: () => void;\nPromise.resolve().then(() => {}, undefined);\nPromise.resolve().then(() => {}, null);\nPromise.resolve().then(() => {}, 3);\nPromise.resolve().then(() => {}, maybeCallable);\nPromise.resolve().then(() => {}, definitelyCallable);\n\nawait Promise.resolve().catch(undefined);\nPromise.resolve().catch(null);\nPromise.resolve().catch(3);\nPromise.resolve().catch(maybeCallable);\nPromise.resolve().catch(definitelyCallable);\n      ",
				}},
				{{
					"floatingFixVoid",
					"\ndeclare const maybeCallable: string | (() => void);\ndeclare const definitelyCallable: () => void;\nPromise.resolve().then(() => {}, undefined);\nPromise.resolve().then(() => {}, null);\nPromise.resolve().then(() => {}, 3);\nPromise.resolve().then(() => {}, maybeCallable);\nPromise.resolve().then(() => {}, definitelyCallable);\n\nPromise.resolve().catch(undefined);\nvoid Promise.resolve().catch(null);\nPromise.resolve().catch(3);\nPromise.resolve().catch(maybeCallable);\nPromise.resolve().catch(definitelyCallable);\n      ",
				}, {
					"floatingFixAwait",
					"\ndeclare const maybeCallable: string | (() => void);\ndeclare const definitelyCallable: () => void;\nPromise.resolve().then(() => {}, undefined);\nPromise.resolve().then(() => {}, null);\nPromise.resolve().then(() => {}, 3);\nPromise.resolve().then(() => {}, maybeCallable);\nPromise.resolve().then(() => {}, definitelyCallable);\n\nPromise.resolve().catch(undefined);\nawait Promise.resolve().catch(null);\nPromise.resolve().catch(3);\nPromise.resolve().catch(maybeCallable);\nPromise.resolve().catch(definitelyCallable);\n      ",
				}},
				{{
					"floatingFixVoid",
					"\ndeclare const maybeCallable: string | (() => void);\ndeclare const definitelyCallable: () => void;\nPromise.resolve().then(() => {}, undefined);\nPromise.resolve().then(() => {}, null);\nPromise.resolve().then(() => {}, 3);\nPromise.resolve().then(() => {}, maybeCallable);\nPromise.resolve().then(() => {}, definitelyCallable);\n\nPromise.resolve().catch(undefined);\nPromise.resolve().catch(null);\nvoid Promise.resolve().catch(3);\nPromise.resolve().catch(maybeCallable);\nPromise.resolve().catch(definitelyCallable);\n      ",
				}, {
					"floatingFixAwait",
					"\ndeclare const maybeCallable: string | (() => void);\ndeclare const definitelyCallable: () => void;\nPromise.resolve().then(() => {}, undefined);\nPromise.resolve().then(() => {}, null);\nPromise.resolve().then(() => {}, 3);\nPromise.resolve().then(() => {}, maybeCallable);\nPromise.resolve().then(() => {}, definitelyCallable);\n\nPromise.resolve().catch(undefined);\nPromise.resolve().catch(null);\nawait Promise.resolve().catch(3);\nPromise.resolve().catch(maybeCallable);\nPromise.resolve().catch(definitelyCallable);\n      ",
				}},
				{{
					"floatingFixVoid",
					"\ndeclare const maybeCallable: string | (() => void);\ndeclare const definitelyCallable: () => void;\nPromise.resolve().then(() => {}, undefined);\nPromise.resolve().then(() => {}, null);\nPromise.resolve().then(() => {}, 3);\nPromise.resolve().then(() => {}, maybeCallable);\nPromise.resolve().then(() => {}, definitelyCallable);\n\nPromise.resolve().catch(undefined);\nPromise.resolve().catch(null);\nPromise.resolve().catch(3);\nvoid Promise.resolve().catch(maybeCallable);\nPromise.resolve().catch(definitelyCallable);\n      ",
				}, {
					"floatingFixAwait",
					"\ndeclare const maybeCallable: string | (() => void);\ndeclare const definitelyCallable: () => void;\nPromise.resolve().then(() => {}, undefined);\nPromise.resolve().then(() => {}, null);\nPromise.resolve().then(() => {}, 3);\nPromise.resolve().then(() => {}, maybeCallable);\nPromise.resolve().then(() => {}, definitelyCallable);\n\nPromise.resolve().catch(undefined);\nPromise.resolve().catch(null);\nPromise.resolve().catch(3);\nawait Promise.resolve().catch(maybeCallable);\nPromise.resolve().catch(definitelyCallable);\n      ",
				}},
			},
		},
	}
}
