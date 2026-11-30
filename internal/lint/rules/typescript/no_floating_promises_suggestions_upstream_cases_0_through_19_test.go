package typescript

import (
	"github.com/system-inc/cohere/internal/lint/checking"
	"github.com/system-inc/cohere/internal/lint/rule"
)

// noFloatingPromisesSuggestionsUpstreamCases0Through19 holds the rows of
// TestNoFloatingPromisesSuggestionsRewriteTheSource for upstream invalid cases 0 through 19.
func noFloatingPromisesSuggestionsUpstreamCases0Through19() []noFloatingPromisesSuggestionsCase {
	return []noFloatingPromisesSuggestionsCase{
		{
			"upstream invalid case 0",
			"\nasync function test() {\n  Promise.resolve('value');\n  Promise.resolve('value').then(() => {});\n  Promise.resolve('value').catch();\n  Promise.resolve('value').finally();\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[][]noFloatingPromisesSuggestion{
				{{
					"floatingFixVoid",
					"\nasync function test() {\n  void Promise.resolve('value');\n  Promise.resolve('value').then(() => {});\n  Promise.resolve('value').catch();\n  Promise.resolve('value').finally();\n}\n      ",
				}, {
					"floatingFixAwait",
					"\nasync function test() {\n  await Promise.resolve('value');\n  Promise.resolve('value').then(() => {});\n  Promise.resolve('value').catch();\n  Promise.resolve('value').finally();\n}\n      ",
				}},
				{{
					"floatingFixVoid",
					"\nasync function test() {\n  Promise.resolve('value');\n  void Promise.resolve('value').then(() => {});\n  Promise.resolve('value').catch();\n  Promise.resolve('value').finally();\n}\n      ",
				}, {
					"floatingFixAwait",
					"\nasync function test() {\n  Promise.resolve('value');\n  await Promise.resolve('value').then(() => {});\n  Promise.resolve('value').catch();\n  Promise.resolve('value').finally();\n}\n      ",
				}},
				{{
					"floatingFixVoid",
					"\nasync function test() {\n  Promise.resolve('value');\n  Promise.resolve('value').then(() => {});\n  void Promise.resolve('value').catch();\n  Promise.resolve('value').finally();\n}\n      ",
				}, {
					"floatingFixAwait",
					"\nasync function test() {\n  Promise.resolve('value');\n  Promise.resolve('value').then(() => {});\n  await Promise.resolve('value').catch();\n  Promise.resolve('value').finally();\n}\n      ",
				}},
				{{
					"floatingFixVoid",
					"\nasync function test() {\n  Promise.resolve('value');\n  Promise.resolve('value').then(() => {});\n  Promise.resolve('value').catch();\n  void Promise.resolve('value').finally();\n}\n      ",
				}, {
					"floatingFixAwait",
					"\nasync function test() {\n  Promise.resolve('value');\n  Promise.resolve('value').then(() => {});\n  Promise.resolve('value').catch();\n  await Promise.resolve('value').finally();\n}\n      ",
				}},
			},
		},
		{
			"upstream invalid case 1",
			"\nconst doSomething = async (\n  obj1: { a?: { b?: { c?: () => Promise<void> } } },\n  obj2: { a?: { b?: { c: () => Promise<void> } } },\n  obj3: { a?: { b: { c?: () => Promise<void> } } },\n  obj4: { a: { b: { c?: () => Promise<void> } } },\n  obj5: { a?: () => { b?: { c?: () => Promise<void> } } },\n  obj6?: { a: { b: { c?: () => Promise<void> } } },\n  callback?: () => Promise<void>,\n): Promise<void> => {\n  obj1.a?.b?.c?.();\n  obj2.a?.b?.c();\n  obj3.a?.b.c?.();\n  obj4.a.b.c?.();\n  obj5.a?.().b?.c?.();\n  obj6?.a.b.c?.();\n\n  callback?.();\n};\n\ndoSomething();\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[][]noFloatingPromisesSuggestion{
				{{
					"floatingFixVoid",
					"\nconst doSomething = async (\n  obj1: { a?: { b?: { c?: () => Promise<void> } } },\n  obj2: { a?: { b?: { c: () => Promise<void> } } },\n  obj3: { a?: { b: { c?: () => Promise<void> } } },\n  obj4: { a: { b: { c?: () => Promise<void> } } },\n  obj5: { a?: () => { b?: { c?: () => Promise<void> } } },\n  obj6?: { a: { b: { c?: () => Promise<void> } } },\n  callback?: () => Promise<void>,\n): Promise<void> => {\n  void obj1.a?.b?.c?.();\n  obj2.a?.b?.c();\n  obj3.a?.b.c?.();\n  obj4.a.b.c?.();\n  obj5.a?.().b?.c?.();\n  obj6?.a.b.c?.();\n\n  callback?.();\n};\n\ndoSomething();\n      ",
				}, {
					"floatingFixAwait",
					"\nconst doSomething = async (\n  obj1: { a?: { b?: { c?: () => Promise<void> } } },\n  obj2: { a?: { b?: { c: () => Promise<void> } } },\n  obj3: { a?: { b: { c?: () => Promise<void> } } },\n  obj4: { a: { b: { c?: () => Promise<void> } } },\n  obj5: { a?: () => { b?: { c?: () => Promise<void> } } },\n  obj6?: { a: { b: { c?: () => Promise<void> } } },\n  callback?: () => Promise<void>,\n): Promise<void> => {\n  await obj1.a?.b?.c?.();\n  obj2.a?.b?.c();\n  obj3.a?.b.c?.();\n  obj4.a.b.c?.();\n  obj5.a?.().b?.c?.();\n  obj6?.a.b.c?.();\n\n  callback?.();\n};\n\ndoSomething();\n      ",
				}},
				{{
					"floatingFixVoid",
					"\nconst doSomething = async (\n  obj1: { a?: { b?: { c?: () => Promise<void> } } },\n  obj2: { a?: { b?: { c: () => Promise<void> } } },\n  obj3: { a?: { b: { c?: () => Promise<void> } } },\n  obj4: { a: { b: { c?: () => Promise<void> } } },\n  obj5: { a?: () => { b?: { c?: () => Promise<void> } } },\n  obj6?: { a: { b: { c?: () => Promise<void> } } },\n  callback?: () => Promise<void>,\n): Promise<void> => {\n  obj1.a?.b?.c?.();\n  void obj2.a?.b?.c();\n  obj3.a?.b.c?.();\n  obj4.a.b.c?.();\n  obj5.a?.().b?.c?.();\n  obj6?.a.b.c?.();\n\n  callback?.();\n};\n\ndoSomething();\n      ",
				}, {
					"floatingFixAwait",
					"\nconst doSomething = async (\n  obj1: { a?: { b?: { c?: () => Promise<void> } } },\n  obj2: { a?: { b?: { c: () => Promise<void> } } },\n  obj3: { a?: { b: { c?: () => Promise<void> } } },\n  obj4: { a: { b: { c?: () => Promise<void> } } },\n  obj5: { a?: () => { b?: { c?: () => Promise<void> } } },\n  obj6?: { a: { b: { c?: () => Promise<void> } } },\n  callback?: () => Promise<void>,\n): Promise<void> => {\n  obj1.a?.b?.c?.();\n  await obj2.a?.b?.c();\n  obj3.a?.b.c?.();\n  obj4.a.b.c?.();\n  obj5.a?.().b?.c?.();\n  obj6?.a.b.c?.();\n\n  callback?.();\n};\n\ndoSomething();\n      ",
				}},
				{{
					"floatingFixVoid",
					"\nconst doSomething = async (\n  obj1: { a?: { b?: { c?: () => Promise<void> } } },\n  obj2: { a?: { b?: { c: () => Promise<void> } } },\n  obj3: { a?: { b: { c?: () => Promise<void> } } },\n  obj4: { a: { b: { c?: () => Promise<void> } } },\n  obj5: { a?: () => { b?: { c?: () => Promise<void> } } },\n  obj6?: { a: { b: { c?: () => Promise<void> } } },\n  callback?: () => Promise<void>,\n): Promise<void> => {\n  obj1.a?.b?.c?.();\n  obj2.a?.b?.c();\n  void obj3.a?.b.c?.();\n  obj4.a.b.c?.();\n  obj5.a?.().b?.c?.();\n  obj6?.a.b.c?.();\n\n  callback?.();\n};\n\ndoSomething();\n      ",
				}, {
					"floatingFixAwait",
					"\nconst doSomething = async (\n  obj1: { a?: { b?: { c?: () => Promise<void> } } },\n  obj2: { a?: { b?: { c: () => Promise<void> } } },\n  obj3: { a?: { b: { c?: () => Promise<void> } } },\n  obj4: { a: { b: { c?: () => Promise<void> } } },\n  obj5: { a?: () => { b?: { c?: () => Promise<void> } } },\n  obj6?: { a: { b: { c?: () => Promise<void> } } },\n  callback?: () => Promise<void>,\n): Promise<void> => {\n  obj1.a?.b?.c?.();\n  obj2.a?.b?.c();\n  await obj3.a?.b.c?.();\n  obj4.a.b.c?.();\n  obj5.a?.().b?.c?.();\n  obj6?.a.b.c?.();\n\n  callback?.();\n};\n\ndoSomething();\n      ",
				}},
				{{
					"floatingFixVoid",
					"\nconst doSomething = async (\n  obj1: { a?: { b?: { c?: () => Promise<void> } } },\n  obj2: { a?: { b?: { c: () => Promise<void> } } },\n  obj3: { a?: { b: { c?: () => Promise<void> } } },\n  obj4: { a: { b: { c?: () => Promise<void> } } },\n  obj5: { a?: () => { b?: { c?: () => Promise<void> } } },\n  obj6?: { a: { b: { c?: () => Promise<void> } } },\n  callback?: () => Promise<void>,\n): Promise<void> => {\n  obj1.a?.b?.c?.();\n  obj2.a?.b?.c();\n  obj3.a?.b.c?.();\n  void obj4.a.b.c?.();\n  obj5.a?.().b?.c?.();\n  obj6?.a.b.c?.();\n\n  callback?.();\n};\n\ndoSomething();\n      ",
				}, {
					"floatingFixAwait",
					"\nconst doSomething = async (\n  obj1: { a?: { b?: { c?: () => Promise<void> } } },\n  obj2: { a?: { b?: { c: () => Promise<void> } } },\n  obj3: { a?: { b: { c?: () => Promise<void> } } },\n  obj4: { a: { b: { c?: () => Promise<void> } } },\n  obj5: { a?: () => { b?: { c?: () => Promise<void> } } },\n  obj6?: { a: { b: { c?: () => Promise<void> } } },\n  callback?: () => Promise<void>,\n): Promise<void> => {\n  obj1.a?.b?.c?.();\n  obj2.a?.b?.c();\n  obj3.a?.b.c?.();\n  await obj4.a.b.c?.();\n  obj5.a?.().b?.c?.();\n  obj6?.a.b.c?.();\n\n  callback?.();\n};\n\ndoSomething();\n      ",
				}},
				{{
					"floatingFixVoid",
					"\nconst doSomething = async (\n  obj1: { a?: { b?: { c?: () => Promise<void> } } },\n  obj2: { a?: { b?: { c: () => Promise<void> } } },\n  obj3: { a?: { b: { c?: () => Promise<void> } } },\n  obj4: { a: { b: { c?: () => Promise<void> } } },\n  obj5: { a?: () => { b?: { c?: () => Promise<void> } } },\n  obj6?: { a: { b: { c?: () => Promise<void> } } },\n  callback?: () => Promise<void>,\n): Promise<void> => {\n  obj1.a?.b?.c?.();\n  obj2.a?.b?.c();\n  obj3.a?.b.c?.();\n  obj4.a.b.c?.();\n  void obj5.a?.().b?.c?.();\n  obj6?.a.b.c?.();\n\n  callback?.();\n};\n\ndoSomething();\n      ",
				}, {
					"floatingFixAwait",
					"\nconst doSomething = async (\n  obj1: { a?: { b?: { c?: () => Promise<void> } } },\n  obj2: { a?: { b?: { c: () => Promise<void> } } },\n  obj3: { a?: { b: { c?: () => Promise<void> } } },\n  obj4: { a: { b: { c?: () => Promise<void> } } },\n  obj5: { a?: () => { b?: { c?: () => Promise<void> } } },\n  obj6?: { a: { b: { c?: () => Promise<void> } } },\n  callback?: () => Promise<void>,\n): Promise<void> => {\n  obj1.a?.b?.c?.();\n  obj2.a?.b?.c();\n  obj3.a?.b.c?.();\n  obj4.a.b.c?.();\n  await obj5.a?.().b?.c?.();\n  obj6?.a.b.c?.();\n\n  callback?.();\n};\n\ndoSomething();\n      ",
				}},
				{{
					"floatingFixVoid",
					"\nconst doSomething = async (\n  obj1: { a?: { b?: { c?: () => Promise<void> } } },\n  obj2: { a?: { b?: { c: () => Promise<void> } } },\n  obj3: { a?: { b: { c?: () => Promise<void> } } },\n  obj4: { a: { b: { c?: () => Promise<void> } } },\n  obj5: { a?: () => { b?: { c?: () => Promise<void> } } },\n  obj6?: { a: { b: { c?: () => Promise<void> } } },\n  callback?: () => Promise<void>,\n): Promise<void> => {\n  obj1.a?.b?.c?.();\n  obj2.a?.b?.c();\n  obj3.a?.b.c?.();\n  obj4.a.b.c?.();\n  obj5.a?.().b?.c?.();\n  void obj6?.a.b.c?.();\n\n  callback?.();\n};\n\ndoSomething();\n      ",
				}, {
					"floatingFixAwait",
					"\nconst doSomething = async (\n  obj1: { a?: { b?: { c?: () => Promise<void> } } },\n  obj2: { a?: { b?: { c: () => Promise<void> } } },\n  obj3: { a?: { b: { c?: () => Promise<void> } } },\n  obj4: { a: { b: { c?: () => Promise<void> } } },\n  obj5: { a?: () => { b?: { c?: () => Promise<void> } } },\n  obj6?: { a: { b: { c?: () => Promise<void> } } },\n  callback?: () => Promise<void>,\n): Promise<void> => {\n  obj1.a?.b?.c?.();\n  obj2.a?.b?.c();\n  obj3.a?.b.c?.();\n  obj4.a.b.c?.();\n  obj5.a?.().b?.c?.();\n  await obj6?.a.b.c?.();\n\n  callback?.();\n};\n\ndoSomething();\n      ",
				}},
				{{
					"floatingFixVoid",
					"\nconst doSomething = async (\n  obj1: { a?: { b?: { c?: () => Promise<void> } } },\n  obj2: { a?: { b?: { c: () => Promise<void> } } },\n  obj3: { a?: { b: { c?: () => Promise<void> } } },\n  obj4: { a: { b: { c?: () => Promise<void> } } },\n  obj5: { a?: () => { b?: { c?: () => Promise<void> } } },\n  obj6?: { a: { b: { c?: () => Promise<void> } } },\n  callback?: () => Promise<void>,\n): Promise<void> => {\n  obj1.a?.b?.c?.();\n  obj2.a?.b?.c();\n  obj3.a?.b.c?.();\n  obj4.a.b.c?.();\n  obj5.a?.().b?.c?.();\n  obj6?.a.b.c?.();\n\n  void callback?.();\n};\n\ndoSomething();\n      ",
				}, {
					"floatingFixAwait",
					"\nconst doSomething = async (\n  obj1: { a?: { b?: { c?: () => Promise<void> } } },\n  obj2: { a?: { b?: { c: () => Promise<void> } } },\n  obj3: { a?: { b: { c?: () => Promise<void> } } },\n  obj4: { a: { b: { c?: () => Promise<void> } } },\n  obj5: { a?: () => { b?: { c?: () => Promise<void> } } },\n  obj6?: { a: { b: { c?: () => Promise<void> } } },\n  callback?: () => Promise<void>,\n): Promise<void> => {\n  obj1.a?.b?.c?.();\n  obj2.a?.b?.c();\n  obj3.a?.b.c?.();\n  obj4.a.b.c?.();\n  obj5.a?.().b?.c?.();\n  obj6?.a.b.c?.();\n\n  await callback?.();\n};\n\ndoSomething();\n      ",
				}},
				{{
					"floatingFixVoid",
					"\nconst doSomething = async (\n  obj1: { a?: { b?: { c?: () => Promise<void> } } },\n  obj2: { a?: { b?: { c: () => Promise<void> } } },\n  obj3: { a?: { b: { c?: () => Promise<void> } } },\n  obj4: { a: { b: { c?: () => Promise<void> } } },\n  obj5: { a?: () => { b?: { c?: () => Promise<void> } } },\n  obj6?: { a: { b: { c?: () => Promise<void> } } },\n  callback?: () => Promise<void>,\n): Promise<void> => {\n  obj1.a?.b?.c?.();\n  obj2.a?.b?.c();\n  obj3.a?.b.c?.();\n  obj4.a.b.c?.();\n  obj5.a?.().b?.c?.();\n  obj6?.a.b.c?.();\n\n  callback?.();\n};\n\nvoid doSomething();\n      ",
				}, {
					"floatingFixAwait",
					"\nconst doSomething = async (\n  obj1: { a?: { b?: { c?: () => Promise<void> } } },\n  obj2: { a?: { b?: { c: () => Promise<void> } } },\n  obj3: { a?: { b: { c?: () => Promise<void> } } },\n  obj4: { a: { b: { c?: () => Promise<void> } } },\n  obj5: { a?: () => { b?: { c?: () => Promise<void> } } },\n  obj6?: { a: { b: { c?: () => Promise<void> } } },\n  callback?: () => Promise<void>,\n): Promise<void> => {\n  obj1.a?.b?.c?.();\n  obj2.a?.b?.c();\n  obj3.a?.b.c?.();\n  obj4.a.b.c?.();\n  obj5.a?.().b?.c?.();\n  obj6?.a.b.c?.();\n\n  callback?.();\n};\n\nawait doSomething();\n      ",
				}},
			},
		},
		{
			"upstream invalid case 2",
			"\ndeclare const myTag: (strings: TemplateStringsArray) => Promise<void>;\nmyTag`abc`;\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[][]noFloatingPromisesSuggestion{{
				{
					"floatingFixVoid",
					"\ndeclare const myTag: (strings: TemplateStringsArray) => Promise<void>;\nvoid myTag`abc`;\n      ",
				},
				{
					"floatingFixAwait",
					"\ndeclare const myTag: (strings: TemplateStringsArray) => Promise<void>;\nawait myTag`abc`;\n      ",
				},
			}},
		},
		{
			"upstream invalid case 3",
			"\ndeclare const myTag: (strings: TemplateStringsArray) => Promise<void>;\nmyTag`abc`.then(() => {});\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[][]noFloatingPromisesSuggestion{{
				{
					"floatingFixVoid",
					"\ndeclare const myTag: (strings: TemplateStringsArray) => Promise<void>;\nvoid myTag`abc`.then(() => {});\n      ",
				},
				{
					"floatingFixAwait",
					"\ndeclare const myTag: (strings: TemplateStringsArray) => Promise<void>;\nawait myTag`abc`.then(() => {});\n      ",
				},
			}},
		},
		{
			"upstream invalid case 4",
			"\ndeclare const myTag: (strings: TemplateStringsArray) => Promise<void>;\nmyTag`abc`.finally(() => {});\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[][]noFloatingPromisesSuggestion{{
				{
					"floatingFixVoid",
					"\ndeclare const myTag: (strings: TemplateStringsArray) => Promise<void>;\nvoid myTag`abc`.finally(() => {});\n      ",
				},
				{
					"floatingFixAwait",
					"\ndeclare const myTag: (strings: TemplateStringsArray) => Promise<void>;\nawait myTag`abc`.finally(() => {});\n      ",
				},
			}},
		},
		{
			"upstream invalid case 5",
			"\nasync function test() {\n  Promise.resolve('value');\n}\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreVoid: type_checking.Reference(true)}),
			[][]noFloatingPromisesSuggestion{{
				{"floatingFixVoid", "\nasync function test() {\n  void Promise.resolve('value');\n}\n      "},
				{"floatingFixAwait", "\nasync function test() {\n  await Promise.resolve('value');\n}\n      "},
			}},
		},
		{
			"upstream invalid case 6",
			"\nasync function test() {\n  Promise.reject(new Error('message'));\n  Promise.reject(new Error('message')).then(() => {});\n  Promise.reject(new Error('message')).catch();\n  Promise.reject(new Error('message')).finally();\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[][]noFloatingPromisesSuggestion{
				{{
					"floatingFixVoid",
					"\nasync function test() {\n  void Promise.reject(new Error('message'));\n  Promise.reject(new Error('message')).then(() => {});\n  Promise.reject(new Error('message')).catch();\n  Promise.reject(new Error('message')).finally();\n}\n      ",
				}, {
					"floatingFixAwait",
					"\nasync function test() {\n  await Promise.reject(new Error('message'));\n  Promise.reject(new Error('message')).then(() => {});\n  Promise.reject(new Error('message')).catch();\n  Promise.reject(new Error('message')).finally();\n}\n      ",
				}},
				{{
					"floatingFixVoid",
					"\nasync function test() {\n  Promise.reject(new Error('message'));\n  void Promise.reject(new Error('message')).then(() => {});\n  Promise.reject(new Error('message')).catch();\n  Promise.reject(new Error('message')).finally();\n}\n      ",
				}, {
					"floatingFixAwait",
					"\nasync function test() {\n  Promise.reject(new Error('message'));\n  await Promise.reject(new Error('message')).then(() => {});\n  Promise.reject(new Error('message')).catch();\n  Promise.reject(new Error('message')).finally();\n}\n      ",
				}},
				{{
					"floatingFixVoid",
					"\nasync function test() {\n  Promise.reject(new Error('message'));\n  Promise.reject(new Error('message')).then(() => {});\n  void Promise.reject(new Error('message')).catch();\n  Promise.reject(new Error('message')).finally();\n}\n      ",
				}, {
					"floatingFixAwait",
					"\nasync function test() {\n  Promise.reject(new Error('message'));\n  Promise.reject(new Error('message')).then(() => {});\n  await Promise.reject(new Error('message')).catch();\n  Promise.reject(new Error('message')).finally();\n}\n      ",
				}},
				{{
					"floatingFixVoid",
					"\nasync function test() {\n  Promise.reject(new Error('message'));\n  Promise.reject(new Error('message')).then(() => {});\n  Promise.reject(new Error('message')).catch();\n  void Promise.reject(new Error('message')).finally();\n}\n      ",
				}, {
					"floatingFixAwait",
					"\nasync function test() {\n  Promise.reject(new Error('message'));\n  Promise.reject(new Error('message')).then(() => {});\n  Promise.reject(new Error('message')).catch();\n  await Promise.reject(new Error('message')).finally();\n}\n      ",
				}},
			},
		},
		{
			"upstream invalid case 7",
			"\nasync function test() {\n  (async () => true)();\n  (async () => true)().then(() => {});\n  (async () => true)().catch();\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[][]noFloatingPromisesSuggestion{
				{{
					"floatingFixVoid",
					"\nasync function test() {\n  void (async () => true)();\n  (async () => true)().then(() => {});\n  (async () => true)().catch();\n}\n      ",
				}, {
					"floatingFixAwait",
					"\nasync function test() {\n  await (async () => true)();\n  (async () => true)().then(() => {});\n  (async () => true)().catch();\n}\n      ",
				}},
				{{
					"floatingFixVoid",
					"\nasync function test() {\n  (async () => true)();\n  void (async () => true)().then(() => {});\n  (async () => true)().catch();\n}\n      ",
				}, {
					"floatingFixAwait",
					"\nasync function test() {\n  (async () => true)();\n  await (async () => true)().then(() => {});\n  (async () => true)().catch();\n}\n      ",
				}},
				{{
					"floatingFixVoid",
					"\nasync function test() {\n  (async () => true)();\n  (async () => true)().then(() => {});\n  void (async () => true)().catch();\n}\n      ",
				}, {
					"floatingFixAwait",
					"\nasync function test() {\n  (async () => true)();\n  (async () => true)().then(() => {});\n  await (async () => true)().catch();\n}\n      ",
				}},
			},
		},
		{
			"upstream invalid case 8",
			"\nasync function test() {\n  async function returnsPromise() {}\n\n  returnsPromise();\n  returnsPromise().then(() => {});\n  returnsPromise().catch();\n  returnsPromise().finally();\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[][]noFloatingPromisesSuggestion{
				{{
					"floatingFixVoid",
					"\nasync function test() {\n  async function returnsPromise() {}\n\n  void returnsPromise();\n  returnsPromise().then(() => {});\n  returnsPromise().catch();\n  returnsPromise().finally();\n}\n      ",
				}, {
					"floatingFixAwait",
					"\nasync function test() {\n  async function returnsPromise() {}\n\n  await returnsPromise();\n  returnsPromise().then(() => {});\n  returnsPromise().catch();\n  returnsPromise().finally();\n}\n      ",
				}},
				{{
					"floatingFixVoid",
					"\nasync function test() {\n  async function returnsPromise() {}\n\n  returnsPromise();\n  void returnsPromise().then(() => {});\n  returnsPromise().catch();\n  returnsPromise().finally();\n}\n      ",
				}, {
					"floatingFixAwait",
					"\nasync function test() {\n  async function returnsPromise() {}\n\n  returnsPromise();\n  await returnsPromise().then(() => {});\n  returnsPromise().catch();\n  returnsPromise().finally();\n}\n      ",
				}},
				{{
					"floatingFixVoid",
					"\nasync function test() {\n  async function returnsPromise() {}\n\n  returnsPromise();\n  returnsPromise().then(() => {});\n  void returnsPromise().catch();\n  returnsPromise().finally();\n}\n      ",
				}, {
					"floatingFixAwait",
					"\nasync function test() {\n  async function returnsPromise() {}\n\n  returnsPromise();\n  returnsPromise().then(() => {});\n  await returnsPromise().catch();\n  returnsPromise().finally();\n}\n      ",
				}},
				{{
					"floatingFixVoid",
					"\nasync function test() {\n  async function returnsPromise() {}\n\n  returnsPromise();\n  returnsPromise().then(() => {});\n  returnsPromise().catch();\n  void returnsPromise().finally();\n}\n      ",
				}, {
					"floatingFixAwait",
					"\nasync function test() {\n  async function returnsPromise() {}\n\n  returnsPromise();\n  returnsPromise().then(() => {});\n  returnsPromise().catch();\n  await returnsPromise().finally();\n}\n      ",
				}},
			},
		},
		{
			"upstream invalid case 9",
			"\nasync function test() {\n  Math.random() > 0.5 ? Promise.resolve() : null;\n  Math.random() > 0.5 ? null : Promise.resolve();\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[][]noFloatingPromisesSuggestion{
				{{
					"floatingFixVoid",
					"\nasync function test() {\n  void (Math.random() > 0.5 ? Promise.resolve() : null);\n  Math.random() > 0.5 ? null : Promise.resolve();\n}\n      ",
				}, {
					"floatingFixAwait",
					"\nasync function test() {\n  await (Math.random() > 0.5 ? Promise.resolve() : null);\n  Math.random() > 0.5 ? null : Promise.resolve();\n}\n      ",
				}},
				{{
					"floatingFixVoid",
					"\nasync function test() {\n  Math.random() > 0.5 ? Promise.resolve() : null;\n  void (Math.random() > 0.5 ? null : Promise.resolve());\n}\n      ",
				}, {
					"floatingFixAwait",
					"\nasync function test() {\n  Math.random() > 0.5 ? Promise.resolve() : null;\n  await (Math.random() > 0.5 ? null : Promise.resolve());\n}\n      ",
				}},
			},
		},
		{
			"upstream invalid case 10",
			"\nasync function test() {\n  Promise.resolve(), 123;\n  123, Promise.resolve();\n  123, Promise.resolve(), 123;\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[][]noFloatingPromisesSuggestion{
				{{
					"floatingFixVoid",
					"\nasync function test() {\n  void (Promise.resolve(), 123);\n  123, Promise.resolve();\n  123, Promise.resolve(), 123;\n}\n      ",
				}, {
					"floatingFixAwait",
					"\nasync function test() {\n  await (Promise.resolve(), 123);\n  123, Promise.resolve();\n  123, Promise.resolve(), 123;\n}\n      ",
				}},
				{{
					"floatingFixVoid",
					"\nasync function test() {\n  Promise.resolve(), 123;\n  void (123, Promise.resolve());\n  123, Promise.resolve(), 123;\n}\n      ",
				}, {
					"floatingFixAwait",
					"\nasync function test() {\n  Promise.resolve(), 123;\n  await (123, Promise.resolve());\n  123, Promise.resolve(), 123;\n}\n      ",
				}},
				{{
					"floatingFixVoid",
					"\nasync function test() {\n  Promise.resolve(), 123;\n  123, Promise.resolve();\n  void (123, Promise.resolve(), 123);\n}\n      ",
				}, {
					"floatingFixAwait",
					"\nasync function test() {\n  Promise.resolve(), 123;\n  123, Promise.resolve();\n  await (123, Promise.resolve(), 123);\n}\n      ",
				}},
			},
		},
		{
			"upstream invalid case 11",
			"\nasync function test() {\n  void Promise.resolve();\n}\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreVoid: type_checking.Reference(false)}),
			[][]noFloatingPromisesSuggestion{
				{{"floatingFixAwait", "\nasync function test() {\n  await Promise.resolve();\n}\n      "}},
			},
		},
		{
			"upstream invalid case 12",
			"\nasync function test() {\n  const promise = new Promise((resolve, reject) => resolve('value'));\n  promise;\n}\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreVoid: type_checking.Reference(false)}),
			[][]noFloatingPromisesSuggestion{{{
				"floatingFixAwait",
				"\nasync function test() {\n  const promise = new Promise((resolve, reject) => resolve('value'));\n  await promise;\n}\n      ",
			}}},
		},
		{
			"upstream invalid case 13",
			"\nasync function returnsPromise() {\n  return 'value';\n}\nvoid returnsPromise();\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreVoid: type_checking.Reference(false)}),
			[][]noFloatingPromisesSuggestion{{{
				"floatingFixAwait",
				"\nasync function returnsPromise() {\n  return 'value';\n}\nawait returnsPromise();\n      ",
			}}},
		},
		{
			"upstream invalid case 14",
			"\nasync function returnsPromise() {\n  return 'value';\n}\nvoid /* ... */ returnsPromise();\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreVoid: type_checking.Reference(false)}),
			[][]noFloatingPromisesSuggestion{{{
				"floatingFixAwait",
				"\nasync function returnsPromise() {\n  return 'value';\n}\nawait /* ... */ returnsPromise();\n      ",
			}}},
		},
		{
			"upstream invalid case 15",
			"\nasync function returnsPromise() {\n  return 'value';\n}\n1, returnsPromise();\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreVoid: type_checking.Reference(false)}),
			[][]noFloatingPromisesSuggestion{{{
				"floatingFixAwait",
				"\nasync function returnsPromise() {\n  return 'value';\n}\nawait (1, returnsPromise());\n      ",
			}}},
		},
		{
			"upstream invalid case 16",
			"\nasync function returnsPromise() {\n  return 'value';\n}\nbool ? returnsPromise() : null;\n      ",
			rule.Configured(NoFloatingPromisesOptions{IgnoreVoid: type_checking.Reference(false)}),
			[][]noFloatingPromisesSuggestion{{{
				"floatingFixAwait",
				"\nasync function returnsPromise() {\n  return 'value';\n}\nawait (bool ? returnsPromise() : null);\n      ",
			}}},
		},
		{
			"upstream invalid case 17",
			"\nasync function test() {\n  const obj = { foo: Promise.resolve() };\n  obj.foo;\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[][]noFloatingPromisesSuggestion{{
				{
					"floatingFixVoid",
					"\nasync function test() {\n  const obj = { foo: Promise.resolve() };\n  void obj.foo;\n}\n      ",
				},
				{
					"floatingFixAwait",
					"\nasync function test() {\n  const obj = { foo: Promise.resolve() };\n  await obj.foo;\n}\n      ",
				},
			}},
		},
		{
			"upstream invalid case 18",
			"\nasync function test() {\n  new Promise(resolve => resolve());\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[][]noFloatingPromisesSuggestion{{
				{"floatingFixVoid", "\nasync function test() {\n  void new Promise(resolve => resolve());\n}\n      "},
				{
					"floatingFixAwait",
					"\nasync function test() {\n  await new Promise(resolve => resolve());\n}\n      ",
				},
			}},
		},
		{
			"upstream invalid case 19",
			"\ndeclare const promiseValue: Promise<number>;\n\nasync function test() {\n  promiseValue;\n  promiseValue.then(() => {});\n  promiseValue.catch();\n  promiseValue.finally();\n}\n      ",
			rule.Given[NoFloatingPromisesOptions]{},
			[][]noFloatingPromisesSuggestion{
				{{
					"floatingFixVoid",
					"\ndeclare const promiseValue: Promise<number>;\n\nasync function test() {\n  void promiseValue;\n  promiseValue.then(() => {});\n  promiseValue.catch();\n  promiseValue.finally();\n}\n      ",
				}, {
					"floatingFixAwait",
					"\ndeclare const promiseValue: Promise<number>;\n\nasync function test() {\n  await promiseValue;\n  promiseValue.then(() => {});\n  promiseValue.catch();\n  promiseValue.finally();\n}\n      ",
				}},
				{{
					"floatingFixVoid",
					"\ndeclare const promiseValue: Promise<number>;\n\nasync function test() {\n  promiseValue;\n  void promiseValue.then(() => {});\n  promiseValue.catch();\n  promiseValue.finally();\n}\n      ",
				}, {
					"floatingFixAwait",
					"\ndeclare const promiseValue: Promise<number>;\n\nasync function test() {\n  promiseValue;\n  await promiseValue.then(() => {});\n  promiseValue.catch();\n  promiseValue.finally();\n}\n      ",
				}},
				{{
					"floatingFixVoid",
					"\ndeclare const promiseValue: Promise<number>;\n\nasync function test() {\n  promiseValue;\n  promiseValue.then(() => {});\n  void promiseValue.catch();\n  promiseValue.finally();\n}\n      ",
				}, {
					"floatingFixAwait",
					"\ndeclare const promiseValue: Promise<number>;\n\nasync function test() {\n  promiseValue;\n  promiseValue.then(() => {});\n  await promiseValue.catch();\n  promiseValue.finally();\n}\n      ",
				}},
				{{
					"floatingFixVoid",
					"\ndeclare const promiseValue: Promise<number>;\n\nasync function test() {\n  promiseValue;\n  promiseValue.then(() => {});\n  promiseValue.catch();\n  void promiseValue.finally();\n}\n      ",
				}, {
					"floatingFixAwait",
					"\ndeclare const promiseValue: Promise<number>;\n\nasync function test() {\n  promiseValue;\n  promiseValue.then(() => {});\n  promiseValue.catch();\n  await promiseValue.finally();\n}\n      ",
				}},
			},
		},
	}
}
