package typescript

// strictVoidReturnFiresCases are the rows TestStrictVoidReturnFiresOnUpstreamFailCases runs, described there.
var strictVoidReturnFiresCases = []struct {
	sourceText  string
	optionsJson string
	wantIds     []string
}{
	{
		sourceText:  "\ndeclare function foo(cb: () => void): void;\nfoo(() => null);\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn"},
	},
	{
		sourceText:  "\n        declare function foo(cb: () => void): void;\n        foo(() => (((true))));\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn"},
	},
	{
		sourceText:  "\n        declare function foo(cb: () => void): void;\n        foo(async () => (((Promise.resolve(true)))));\n      ",
		optionsJson: "",
		wantIds:     []string{"asyncFunc"},
	},
	{
		sourceText:  "\ndeclare function foo(cb: () => void): void;\nfoo(async () => /* before */ Promise.resolve(true) /* after */);\n      ",
		optionsJson: "",
		wantIds:     []string{"asyncFunc"},
	},
	{
		sourceText:  "\ndeclare function foo(cb: () => void): void;\nfoo(\n  async () => /* before */ {\n    /* inside */\n  } /* after */,\n);\n      ",
		optionsJson: "",
		wantIds:     []string{"asyncFunc"},
	},
	{
		sourceText:  "\n        declare function foo(cb: () => void): void;\n        foo(() => {\n          if (maybe) {\n            return (((1) + 1));\n          }\n        });\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn"},
	},
	{
		sourceText:  "\ndeclare function foo(arg: number, cb: () => void): void;\nfoo(0, () => 0);\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn"},
	},
	{
		sourceText:  "\ndeclare function foo(cb?: { (): void }): void;\nfoo(() => () => {});\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn"},
	},
	{
		sourceText:  "\ndeclare const obj: { foo(cb: () => void) } | null;\nobj?.foo(() => JSON.parse('{}'));\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn"},
	},
	{
		sourceText:  "\n((cb: () => void) => cb())!(() => 1);\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn"},
	},
	{
		sourceText:  "\ndeclare function foo(cb: { (): void }): void;\ndeclare function cb(): string;\nfoo(cb);\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidFunc"},
	},
	{
		sourceText:  "\ntype AnyFunc = (...args: unknown[]) => unknown;\ndeclare function foo<F extends AnyFunc>(cb: F): void;\nfoo(async () => ({}));\nfoo<() => void>(async () => ({}));\n      ",
		optionsJson: "",
		wantIds:     []string{"asyncFunc"},
	},
	{
		sourceText:  "\nfunction foo<T extends {}>(arg: T, cb: () => T);\nfunction foo(arg: null, cb: () => void);\nfunction foo(arg: any, cb: () => any) {}\n\nfoo(null, () => Math.random());\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn"},
	},
	{
		sourceText:  "\ndeclare function foo<T extends {}>(arg: T, cb: () => T): void;\ndeclare function foo(arg: any, cb: () => void): void;\n\nfoo(null, async () => {});\n      ",
		optionsJson: "",
		wantIds:     []string{"asyncFunc"},
	},
	{
		sourceText:  "\ndeclare function foo(cb: () => void): void;\ndeclare function foo(cb: () => any): void;\nfoo(async () => {\n  return Math.random();\n});\n      ",
		optionsJson: "",
		wantIds:     []string{"asyncFunc"},
	},
	{
		sourceText:  "\ndeclare function foo(cb: () => void): void;\nfoo(async function () {\n  return -Math.random();\n});\n      ",
		optionsJson: "",
		wantIds:     []string{"asyncFunc"},
	},
	{
		sourceText:  "\ndeclare function f<T extends void>(arg: T, cb: () => T): void;\n\nf(undefined, () => 'test');\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn"},
	},
	{
		sourceText:  "\ndeclare function foo(cb: { (): void }): void;\nfoo(cb);\nasync function cb() {}\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidFunc"},
	},
	{
		sourceText:  "\ndeclare function foo<Cb extends (...args: any[]) => void>(cb: Cb): void;\nfoo(() => {\n  console.log('a');\n  return 1;\n});\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn"},
	},
	{
		sourceText:  "\ndeclare function foo(cb: () => void): void;\nfunction bar<Cb extends () => number>(cb: Cb) {\n  foo(cb);\n}\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidFunc"},
	},
	{
		sourceText:  "\ndeclare function foo(cb: { (): void }): void;\nconst cb = () => dunno;\nfoo!(cb);\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidFunc"},
	},
	{
		sourceText:  "\ndeclare const foo: {\n  (arg: boolean, cb: () => void): void;\n};\nfoo(false, () => Promise.resolve(undefined));\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn"},
	},
	{
		sourceText:  "\ndeclare const foo: {\n  bar(cb1: () => any, cb2: () => void): void;\n};\nfoo.bar(\n  () => Promise.resolve(1),\n  () => Promise.resolve(1),\n);\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn"},
	},
	{
		sourceText:  "\ndeclare const Foo: {\n  new (cb: () => void): void;\n};\nnew Foo(async () => 123);\n      ",
		optionsJson: "",
		wantIds:     []string{"asyncFunc"},
	},
	{
		sourceText:  "\ndeclare function foo(cb: () => void): void;\nfoo(() => {\n  label: while (maybe) {\n    for (const i of [1, 2, 3]) {\n      if (maybe) return null;\n      else return null;\n    }\n  }\n  return void 0;\n});\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn", "nonVoidReturn"},
	},
	{
		sourceText:  "\ndeclare function foo(cb: () => void): void;\nfoo(() => {\n  do {\n    try {\n      throw 1;\n    } catch (e) {\n      return null;\n    } finally {\n      console.log('finally');\n    }\n  } while (maybe);\n});\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn"},
	},
	{
		sourceText:  "\ndeclare function foo(cb: () => void): void;\nfoo(async () => {\n  try {\n    await Promise.resolve();\n  } catch {\n    console.error('fail');\n  }\n});\n      ",
		optionsJson: "",
		wantIds:     []string{"asyncFunc"},
	},
	{
		sourceText:  "\ndeclare const Foo: {\n  new (cb: () => void): void;\n  (cb: () => unknown): void;\n};\nnew Foo(() => false);\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn"},
	},
	{
		sourceText:  "\ndeclare const Foo: {\n  new (cb: () => any): void;\n  (cb: () => void): void;\n};\nFoo(() => false);\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn"},
	},
	{
		sourceText:  "\ninterface Cb {\n  (arg: string): void;\n  (arg: number): void;\n}\ndeclare function foo(cb: Cb): void;\nfoo(cb);\nfunction cb() {\n  return true;\n}\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidFunc"},
	},
	{
		sourceText:  "\ndeclare function foo(\n  cb: ((arg: number) => void) | ((arg: string) => void),\n): void;\nfoo(cb);\nfunction cb() {\n  return 1 + 1;\n}\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidFunc"},
	},
	{
		sourceText:  "\ndeclare function foo(cb: (() => void) | null): void;\ndeclare function cb(): boolean;\nfoo(cb);\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidFunc"},
	},
	{
		sourceText:  "\ndeclare function foo(...cbs: Array<() => void>): void;\nfoo(\n  () => {},\n  () => false,\n  () => 0,\n  () => '',\n);\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn", "nonVoidReturn", "nonVoidReturn"},
	},
	{
		sourceText:  "\ndeclare function foo(...cbs: [() => void, () => void, (() => void)?]): void;\nfoo(\n  () => {},\n  () => Math.random(),\n  () => (1).toString(),\n);\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn", "nonVoidReturn"},
	},
	{
		sourceText:  "\ninterface Ev {}\ninterface EvMap {\n  DOMContentLoaded: Ev;\n}\ntype EvListOrEvListObj = EvList | EvListObj;\ninterface EvList {\n  (evt: Event): void;\n}\ninterface EvListObj {\n  handleEvent(object: Ev): void;\n}\ninterface Win {\n  addEventListener<K extends keyof EvMap>(\n    type: K,\n    listener: (ev: EvMap[K]) => any,\n  ): void;\n  addEventListener(type: string, listener: EvListOrEvListObj): void;\n}\ndeclare const win: Win;\nwin.addEventListener('DOMContentLoaded', ev => ev);\nwin.addEventListener('custom', ev => ev);\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn", "nonVoidReturn"},
	},
	{
		sourceText:  "\ndeclare function foo(x: null, cb: () => void): void;\ndeclare function foo(x: unknown, cb: () => any): void;\nfoo({}, async () => {});\n      ",
		optionsJson: "",
		wantIds:     []string{"asyncFunc"},
	},
	{
		sourceText:  "\nconst arr = [1, 2];\narr.forEach(async x => {\n  console.log(x);\n});\n      ",
		optionsJson: "",
		wantIds:     []string{"asyncFunc"},
	},
	{
		sourceText:  "\n[1, 2].forEach(async x => console.log(x));\n      ",
		optionsJson: "",
		wantIds:     []string{"asyncFunc"},
	},
	{
		sourceText:  "\nconst foo: () => void = () => false;\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn"},
	},
	{
		sourceText:  "\nconst { name }: () => void = function foo() {\n  return false;\n};\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn"},
	},
	{
		sourceText:  "\ndeclare const foo: Record<string, () => void>;\nfoo['a' + 'b'] = () => true;\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn"},
	},
	{
		sourceText:  "\nconst foo: () => void = async () => Promise.resolve(true);\n      ",
		optionsJson: "",
		wantIds:     []string{"asyncFunc"},
	},
	{
		sourceText:  "const cb: () => void = (): Array<number> => [];",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn"},
	},
	{
		sourceText:  "\nconst cb: () => void = (): Array<number> => {\n  return [];\n};\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidFunc"},
	},
	{sourceText: "const cb: () => void = function*foo() {}", optionsJson: "", wantIds: []string{"nonVoidFunc"}},
	{
		sourceText:  "const cb: () => void = (): Promise<number> => Promise.resolve(1);",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn"},
	},
	{
		sourceText:  "\nconst cb: () => void = async (): Promise<number> => {\n  try {\n    return Promise.resolve(1);\n  } catch {}\n};\n      ",
		optionsJson: "",
		wantIds:     []string{"asyncFunc"},
	},
	{
		sourceText:  "const cb: () => void = async (): Promise<number> => Promise.resolve(1);",
		optionsJson: "",
		wantIds:     []string{"asyncFunc"},
	},
	{
		sourceText:  "\nconst foo: () => void = async () => {\n  try {\n    return 1;\n  } catch {}\n};\n      ",
		optionsJson: "",
		wantIds:     []string{"asyncFunc"},
	},
	{
		sourceText:  "\nconst foo: () => void = async (): Promise<void> => {\n  try {\n    await Promise.resolve();\n  } finally {\n  }\n};\n      ",
		optionsJson: "",
		wantIds:     []string{"asyncFunc"},
	},
	{
		sourceText:  "\nconst foo: () => void = async () => {\n  try {\n    await Promise.resolve();\n  } catch (err) {\n    console.error(err);\n  }\n  console.log('ok');\n};\n      ",
		optionsJson: "",
		wantIds:     []string{"asyncFunc"},
	},
	{sourceText: "const foo: () => void = (): number => {};", optionsJson: "", wantIds: []string{"nonVoidFunc"}},
	{
		sourceText:  "\ndeclare function cb(): boolean;\nconst foo: () => void = cb;\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidFunc"},
	},
	{
		sourceText:  "\nconst foo: () => void = function () {\n  if (maybe) {\n    return null;\n  } else {\n    return null;\n  }\n};\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn", "nonVoidReturn"},
	},
	{
		sourceText:  "\nconst foo: () => void = function () {\n  if (maybe) {\n    console.log('elo');\n    return { [1]: Math.random() };\n  }\n};\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn"},
	},
	{
		sourceText:  "\nconst foo: { (arg: number): void; (arg: string): void } = arg => {\n  console.log('foo');\n  switch (typeof arg) {\n    case 'number':\n      return 0;\n    case 'string':\n      return '';\n  }\n};\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn", "nonVoidReturn"},
	},
	{
		sourceText:  "\nconst foo: ((arg: number) => void) | ((arg: string) => void) = async () => {\n  return 1;\n};\n      ",
		optionsJson: "",
		wantIds:     []string{"asyncFunc"},
	},
	{
		sourceText:  "\ntype Foo = () => void;\nconst foo: Foo = cb;\nfunction cb() {\n  return [1, 2, 3];\n}\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidFunc"},
	},
	{
		sourceText:  "\ninterface Foo {\n  (): void;\n}\nconst foo: Foo = cb;\nfunction cb() {\n  return { a: 1 };\n}\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidFunc"},
	},
	{
		sourceText:  "\ndeclare function cb(): unknown;\ndeclare let foo: () => void;\nfoo = cb;\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidFunc"},
	},
	{
		sourceText:  "\ndeclare let foo: { arg?: string; cb?: () => void };\nfoo.cb = () => {\n  return 'siema';\n  console.log('siema');\n};\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn"},
	},
	{
		sourceText:  "\ndeclare function cb(): unknown;\nlet foo: (() => void) | null = null;\nfoo ??= cb;\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidFunc"},
	},
	{
		sourceText:  "\ndeclare function cb(): unknown;\nlet foo: (() => void) | boolean = false;\nfoo ||= cb;\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidFunc"},
	},
	{
		sourceText:  "\ndeclare function cb(): unknown;\nlet foo: (() => void) | boolean = false;\nfoo &&= cb;\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidFunc"},
	},
	{
		sourceText:  "\ndeclare function foo(cbs: { arg: number; cb: () => void }): void;\nfoo({ arg: 1, cb: () => 1 });\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn"},
	},
	{
		sourceText:  "\ndeclare let foo: { arg?: string; cb: () => void };\nfoo = {\n  cb: () => {\n    let x = 'siema';\n    return x;\n  },\n};\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn"},
	},
	{
		sourceText:  "\ndeclare let foo: { cb: (n: number) => void };\nfoo = {\n  cb(n) {\n    return n;\n  },\n};\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn"},
	},
	{
		sourceText:  "\ndeclare let foo: { 1234: (n: number) => void };\nfoo = {\n  1234(n) {\n    return n;\n  },\n};\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn"},
	},
	{
		sourceText:  "\ndeclare let foo: { '1e+21': () => void };\nfoo = {\n  1_000_000_000_000_000_000_000: () => 1,\n};\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn"},
	},
	{
		sourceText:  "\ndeclare let foo: { cb: (() => void) | number };\nfoo = {\n  cb: async () => {\n    if (maybe) {\n      return 'asd';\n    }\n  },\n};\n      ",
		optionsJson: "",
		wantIds:     []string{"asyncFunc"},
	},
	{
		sourceText:  "\ndeclare function cb(): number;\nconst foo: Record<string, () => void> = {\n  cb1: cb,\n  cb2: cb,\n  ...cb,\n};\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidFunc", "nonVoidFunc"},
	},
	{
		sourceText:  "\ndeclare function cb(): number;\nconst foo: Array<(() => void) | false> = [false, cb, () => cb()];\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidFunc", "nonVoidReturn"},
	},
	{
		sourceText:  "\ndeclare function cb(): number;\nconst foo: [string, () => void, (() => void)?] = ['asd', cb];\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidFunc"},
	},
	{
		sourceText:  "\nconst foo: { cbs: Array<() => void> | null } = {\n  cbs: [\n    function* () {\n      yield 1;\n    },\n    async () => {\n      await 1;\n    },\n    null,\n  ],\n};\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidFunc", "asyncFunc"},
	},
	{
		sourceText:  "\nconst foo: { cb: () => void } = class {\n  static cb = () => ({});\n};\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn"},
	},
	{
		sourceText:  "\nclass Foo {\n  foo: () => void = () => [];\n}\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn"},
	},
	{
		sourceText:  "\nclass Foo {\n  static foo: () => void = Math.random;\n}\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidFunc"},
	},
	{
		sourceText:  "\nclass Foo {\n  cb = () => {};\n}\nclass Bar extends Foo {\n  cb = Math.random;\n}\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidFunc"},
	},
	{
		sourceText:  "\nconst foo = () =>\n  class {\n    cb = () => {};\n  };\nclass Bar extends foo() {\n  cb = Math.random;\n}\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidFunc"},
	},
	{
		sourceText:  "\nclass Foo {\n  cb() {\n    console.log('siema');\n  }\n}\nconst method = 'cb' as const;\nclass Bar extends Foo {\n  [method]() {\n    return 'nara';\n  }\n}\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn"},
	},
	{
		sourceText:  "\nclass Bar {\n  foo() {}\n}\nclass Foo extends Bar {\n  get foo() {\n    return () => 1;\n  }\n}\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn"},
	},
	{
		sourceText:  "\nclass Foo {\n  cb() {}\n}\nvoid class extends Foo {\n  cb() {\n    return Math.random();\n  }\n};\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn"},
	},
	{
		sourceText:  "\nclass Foo {\n  cb1 = () => {};\n}\nclass Bar extends Foo {\n  cb2() {}\n}\nclass Baz extends Bar {\n  cb1 = () => Math.random();\n  cb2() {\n    return Math.random();\n  }\n}\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn", "nonVoidReturn"},
	},
	{
		sourceText:  "\ndeclare function f(): Promise<void>;\ninterface Foo {\n  cb: () => void;\n}\nclass Bar {\n  cb = () => {};\n}\nclass Baz extends Bar implements Foo {\n  cb: () => void = f;\n}\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidFunc"},
	},
	{
		sourceText:  "\nclass Foo {\n  fn() {\n    return 'a';\n  }\n  cb() {}\n}\nclass Bar extends Foo {\n  cb() {\n    if (maybe) {\n      return Promise.resolve('siema');\n    } else {\n      return Promise.resolve('nara');\n    }\n  }\n}\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn", "nonVoidReturn"},
	},
	{
		sourceText:  "\nabstract class Foo {\n  abstract cb(): void;\n}\nclass Bar extends Foo {\n  async cb() {}\n}\n      ",
		optionsJson: "",
		wantIds:     []string{"asyncFunc"},
	},
	{
		sourceText:  "\nclass Foo {\n  fn() {\n    return 'a';\n  }\n  cb() {}\n}\nclass Bar extends Foo {\n  *cb() {}\n}\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidFunc"},
	},
	{
		sourceText:  "\ninterface Foo {\n  cb: () => void;\n}\nclass Bar implements Foo {\n  cb = Math.random;\n}\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidFunc"},
	},
	{
		sourceText:  "\nconst o = { cb() {} };\ntype O = typeof o;\nclass Bar implements O {\n  cb = Math.random;\n}\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidFunc"},
	},
	{
		sourceText:  "\n        class Foo {\n          cb() {}\n        }\n        class Bar extends Foo {\n          async*cb() {}\n        }\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidFunc"},
	},
	{
		sourceText:  "\ninterface Foo {\n  cb(): void;\n}\nclass Bar implements Foo {\n  async /* important comment */ cb(): Promise<string> {\n    return Promise.resolve('siema');\n  }\n}\n      ",
		optionsJson: "",
		wantIds:     []string{"asyncFunc"},
	},
	{
		sourceText:  "\ninterface Foo {\n  cb(): void;\n}\nclass Bar implements Foo {\n  async cb(): Promise<string> {\n    return Promise.resolve('siema');\n  }\n}\n      ",
		optionsJson: "",
		wantIds:     []string{"asyncFunc"},
	},
	{
		sourceText:  "\ninterface Foo {\n  cb(): void;\n}\nclass Bar implements Foo {\n  async cb() {\n    try {\n      return { a: ['asdf', 1234] };\n    } catch {\n      console.error('error');\n    }\n  }\n}\n      ",
		optionsJson: "",
		wantIds:     []string{"asyncFunc"},
	},
	{
		sourceText:  "\ninterface Foo {\n  cb(): void;\n}\nclass Bar implements Foo {\n  cb() {\n    if (maybe) {\n      return Promise.resolve(1);\n    } else {\n      return;\n    }\n  }\n}\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn"},
	},
	{
		sourceText:  "\ninterface Foo1 {\n  cb1(): void;\n}\ninterface Foo2 {\n  cb2: () => void;\n}\nclass Bar implements Foo1, Foo2 {\n  async cb1() {\n    console.log('a');\n  }\n  async *cb2() {\n    console.log('b');\n  }\n}\n      ",
		optionsJson: "",
		wantIds:     []string{"asyncFunc", "nonVoidFunc"},
	},
	{
		sourceText:  "\ninterface Foo1 {\n  cb1(): void;\n}\ninterface Foo2 {\n  cb2: () => void;\n}\nclass Baz {\n  cb3() {}\n}\nclass Bar extends Baz implements Foo1, Foo2 {\n  async cb1() {}\n  async *cb2() {}\n  cb3() {\n    return Math.random();\n  }\n}\n      ",
		optionsJson: "",
		wantIds:     []string{"asyncFunc", "nonVoidFunc", "nonVoidReturn"},
	},
	{
		sourceText:  "\nclass A extends class {\n  cb() {}\n} {\n  cb() {\n    return Math.random();\n  }\n}\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn"},
	},
	{
		sourceText:  "\nclass A extends class B {\n  cb() {}\n} {\n  cb() {\n    return Math.random();\n  }\n}\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn"},
	},
	{
		sourceText:  "\ninterface Foo1 {\n  cb1(): void;\n}\ninterface Foo2 extends Foo1 {\n  cb2: () => void;\n}\nclass Bar implements Foo2 {\n  async cb1() {\n    console.log('a');\n  }\n  async *cb2() {\n    console.log('b');\n  }\n}\n      ",
		optionsJson: "",
		wantIds:     []string{"asyncFunc", "nonVoidFunc"},
	},
	{
		sourceText:  "\ndeclare let foo: () => () => void;\nfoo = () => () => 1 + 1;\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn"},
	},
	{
		sourceText:  "\ndeclare let foo: () => () => void;\nfoo = () => () => Math.random();\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn"},
	},
	{
		sourceText:  "\ndeclare let foo: () => () => void;\ndeclare const cb: () => null | false;\nfoo = () => cb;\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidFunc"},
	},
	{
		sourceText:  "\ndeclare let foo: { f(): () => void };\nfoo = {\n  f() {\n    return () => cb;\n  },\n};\nfunction cb() {}\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn"},
	},
	{
		sourceText:  "\ndeclare let foo: { f(): () => void };\nfoo.f = function () {\n  return () => {\n    return null;\n  };\n};\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn"},
	},
	{
		sourceText:  "\ndeclare let foo: () => (() => void) | string;\nfoo = () => () => {\n  return 'asd' + 'zxc';\n};\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidReturn"},
	},
	{
		sourceText:  "\ndeclare function foo(cb: () => () => void): void;\nfoo(function () {\n  return async (): Promise<unknown[]> => ['asdf', 1234, true];\n});\n      ",
		optionsJson: "",
		wantIds:     []string{"asyncFunc"},
	},
	{
		sourceText:  "\ndeclare function foo(cb: (arg: string) => () => void): void;\ndeclare function foo(cb: (arg: number) => () => boolean): void;\nfoo((arg: string) => {\n  return cb;\n});\nasync function* cb() {\n  yield true;\n}\n      ",
		optionsJson: "",
		wantIds:     []string{"nonVoidFunc"},
	},
}
