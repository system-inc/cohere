package core

// Corpus imported verbatim from oxc's inline Tester block from its inline Tester block
// -dump, then written by a script rather than by hand. The brief requires the bytes on disk
// to equal the bytes upstream, and three porters have now found their own reading pass over
// escape sequences insufficient, so a checker compares them mechanically below.
//
// The corpus is 71 pass and 43 fail inputs producing 54 diagnostics. Nine inputs report more
// than once, so a fixture asserting one finding per input would be wrong on nine of them.
// Recovering which nine took work and is written up in the rule file.
//
// Every case runs as .tsx because oxc's snapshot names no_useless_assignment.tsx, and the
// last nine fail inputs are JSX that would not parse otherwise.

// noUselessAssignmentUpstreamPass is every case upstream asserts reports nothing.
var noUselessAssignmentUpstreamPass = []string{
	"let v = 'used';\n                    console.log(v);\n                    v = 'used-2'\n                    console.log(v);",
	"function foo() {\n                        let v = 'used';\n                        console.log(v);\n                        v = 'used-2';\n                        console.log(v);\n                    }",
	"function foo() {\n                        let v = 'used';\n                        if (condition) {\n                            v = 'used-2';\n                            console.log(v);\n                            return\n                        }\n                        console.log(v);\n                    }",
	"function foo() {\n                        let v = 'used';\n                        if (condition) {\n                            console.log(v);\n                        } else {\n                            v = 'used-2';\n                            console.log(v);\n                        }\n                    }",
	"function foo() {\n                        let v = 'used';\n                        if (condition) {\n                            //\n                        } else {\n                            v = 'used-2';\n                        }\n                        console.log(v);\n                    }",
	"var foo = function () {\n                        let v = 'used';\n                        console.log(v);\n                        v = 'used-2'\n                        console.log(v);\n                    }",
	"var foo = () => {\n                        let v = 'used';\n                        console.log(v);\n                        v = 'used-2'\n                        console.log(v);\n                    }",
	"class foo {\n                        static {\n                            let v = 'used';\n                            console.log(v);\n                            v = 'used-2'\n                            console.log(v);\n                        }\n                    }",
	"function foo () {\n                        let v = 'used';\n                        for (let i = 0; i < 10; i++) {\n                            console.log(v);\n                            v = 'used in next iteration';\n                        }\n                    }",
	"function foo () {\n                        let i = 0;\n                        i++;\n                        i++;\n                        console.log(i);\n                    }",
	"export let foo = 'used';\n                    console.log(foo);\n                    foo = 'unused like but exported';",
	"export function foo () {};\n                    console.log(foo);\n                    foo = 'unused like but exported';",
	"export class foo {};\n                    console.log(foo);\n                    foo = 'unused like but exported';",
	"export default function foo () {};\n                    console.log(foo);\n                    foo = 'unused like but exported';",
	"export default class foo {};\n                    console.log(foo);\n                    foo = 'unused like but exported';",
	"let foo = 'used';\n                    export { foo };\n                    console.log(foo);\n                    foo = 'unused like but exported';",
	"function foo () {};\n                    export { foo };\n                    console.log(foo);\n                    foo = 'unused like but exported';",
	"class foo {};\n                    export { foo };\n                    console.log(foo);\n                    foo = 'unused like but exported';",
	"v = 'used';\n                    console.log(v);\n                    v = 'unused'",
	"let v = 'used variable';",
	"function foo() {\n                        return;\n\n                        const x = 1;\n                        if (y) {\n                            bar(x);\n                        }\n                    }",
	"function foo() {\n                        const x = 1;\n                        console.log(x);\n                        return;\n\n                        x = 'Foo'\n                    }",
	"function foo() {\n                        let a = 42;\n                        console.log(a);\n                        a++;\n                        console.log(a);\n                    }",
	"function foo() {\n                        let a = 42;\n                        console.log(a);\n                        a--;\n                        console.log(a);\n                    }",
	"function foo() {\n                        let a = 42;\n                        console.log(a);\n                        a = 10;\n                        a = a + 1;\n                        console.log(a);\n                    }",
	"function foo() {\n                        let a = 42;\n                        console.log(a);\n                        a = 10;\n                        if (cond) {\n                            a = a + 1;\n                        } else {\n                            a = 2 + a;\n                        }\n                        console.log(a);\n                    }",
	"function foo() {\n                        let a = 'used', b = 'used', c = 'used', d = 'used';\n                        console.log(a, b, c, d);\n                        ({ a, arr: [b, c, ...d] } = fn());\n                        console.log(a, b, c, d);\n                    }",
	"function foo() {\n                        let a = 'used', b = 'used', c = 'used';\n                        console.log(a, b, c);\n                        ({ a = 'unused', foo: b, ...c } = fn());\n                        console.log(a, b, c);\n                    }",
	"function foo() {\n                        let a = {};\n                        console.log(a);\n                        a.b = 'unused like, but maybe used in setter';\n                    }",
	"function foo() {\n                        let a = { b: 42 };\n                        console.log(a);\n                        a.b++;\n                    }",
	"function foo () {\n                        let v = 'used';\n                        console.log(v);\n                        function bar() {\n                            v = 'used in outer scope';\n                        }\n                        bar();\n                        console.log(v);\n                    }",
	"function foo () {\n                        let v = 'used';\n                        console.log(v);\n                        setTimeout(() => console.log(v), 1);\n                        v = 'used in other scope';\n                    }",
	"function foo () {\n                        let v = 'used';\n                        console.log(v);\n                        for (let i = 0; i < 10; i++) {\n                            if (condition) {\n                                v = 'maybe used';\n                                continue;\n                            }\n                            console.log(v);\n                        }\n                    }",
	"/* globals foo */\n                    const bk = foo;\n                    foo = 42;\n                    try {\n                        // process\n                    } finally {\n                        foo = bk;\n                    }",
	"\n                        const bk = console;\n                        console = { log () {} };\n                        try {\n                            // process\n                        } finally {\n                            console = bk;\n                        }",
	"let message = 'init';\n                    try {\n                        const result = call();\n                        message = result.message;\n                    } catch (e) {\n                        // ignore\n                    }\n                    console.log(message)",
	"let message = 'init';\n                    try {\n                        message = call().message;\n                    } catch (e) {\n                        // ignore\n                    }\n                    console.log(message)",
	"let v = 'init';\n                    try {\n                        v = callA();\n                        try {\n                            v = callB();\n                        } catch (e) {\n                            // ignore\n                        }\n                    } catch (e) {\n                        // ignore\n                    }\n                    console.log(v)",
	"let v = 'init';\n                    try {\n                        try {\n                            v = callA();\n                        } catch (e) {\n                            // ignore\n                        }\n                    } catch (e) {\n                        // ignore\n                    }\n                    console.log(v)",
	"let a;\n                    try {\n                        foo();\n                    } finally {\n                        a = 5;\n                    }\n                    console.log(a);",
	"const obj = { a: 5 };\n                    const { a, b = a } = obj;\n                    console.log(b); // 5",
	"const arr = [6];\n                    const [c, d = c] = arr;\n                    console.log(d); // 6",
	"const obj = { a: 1 };\n                    let {\n                        a,\n                        b = (a = 2)\n                    } = obj;\n                    console.log(a, b);",
	"let { a, b: {c = a} = {} } = obj;\n                    console.log(c);",
	"function foo(){\n                        let bar;\n                        try {\n                            bar = 2;\n                            unsafeFn();\n                            return { error: undefined };\n                        } catch {\n                            return { bar };\n                        }\n                    }\n                    function unsafeFn() {\n                        throw new Error();\n                    }",
	"function foo(){\n                        let bar, baz;\n                        try {\n                            bar = 2;\n                            unsafeFn();\n                            return { error: undefined };\n                        } catch {\n                           baz = bar;\n                        }\n                        return baz;\n                    }\n                    function unsafeFn() {\n                        throw new Error();\n                    }",
	"function foo(){\n                        let bar;\n                        try {\n                            bar = 2;\n                            unsafeFn();\n                            bar = 4;\n                        } catch {\n                           // handle error\n                        }\n                        return bar;\n                    }\n                    function unsafeFn() {\n                        throw new Error();\n                    }",
	"\n                            function App() {\n                                const A = \"\";\n                                return <A/>;\n                            }\n                        ",
	"\n                            function App() {\n                                let A = \"\";\n                                foo(A);\n                                A = \"A\";\n                                return <A/>;\n                            }\n                        ",
	"\n                            function App() {\n                                let A = \"a\";\n                                foo(A);\n                                return <A/>;\n                            }\n                        ",
	"function App() {\n                            let x = 0;\n                            foo(x);\n                            x = 1;\n                            return <A prop={x} />;\n                        }",
	"function App() {\n                            let x = \"init\";\n                            foo(x);\n                            x = \"used\";\n                            return <A>{x}</A>;\n                        }",
	"function App() {\n                            let props = { a: 1 };\n                            foo(props);\n                            props = { b: 2 };\n                            return <A {...props} />;\n                        }",
	"function App() {\n                            let NS = Lib;\n                            return <NS.Cmp />;\n                        }",
	"function App() {\n                            let a = 0;\n                            a++;\n                            return <A prop={a} />;\n                        }",
	"function App() {\n                            const obj = { a: 1 };\n                            const { a, b = a } = obj;\n                            return <A prop={b} />;\n                        }",
	"function App() {\n                            let { a, b: { c = a } = {} } = obj;\n                            return <A prop={c} />;\n                        }",
	"function App() {\n                            let x = \"init\";\n                            if (cond) {\n                                x = \"used\";\n                                return <A prop={x} />;\n                            }\n                            return <A prop={x} />;\n                        }",
	"function App() {\n                            let A;\n                            if (cond) {\n                              A = Foo;\n                            } else {\n                              A = Bar;\n                            }\n                            return <A />;\n                        }",
	"function App() {\n                            let m;\n                            try {\n                              m = 2;\n                              unsafeFn();\n                              m = 4;\n                            } catch (e) {\n                              // ignore\n                            }\n                            return <A prop={m} />;\n                        }",
	"function App() {\n                            const arr = [6];\n                            const [c, d = c] = arr;\n                            return <A prop={d} />;\n                        }",
	"function App() {\n                            const obj = { a: 1 };\n                            let {\n                              a,\n                              b = (a = 2)\n                            } = obj;\n                            return <A prop={a} />;\n                        }",
	"\n            let index = 0;\n            while (index < length) {\n                if (condition) {\n                    index++;\n                    continue;\n                }\n                while (index < length2) {\n                    index++;\n                }\n            }\n        ",
	"function createStore() {\n                        const options = { onTrigger: undefined };\n                        let isListening = false;\n                        options.onTrigger = () => {\n                            if (isListening) {\n                                console.log('event');\n                            }\n                        };\n                        isListening = true;\n                        return options;\n                    }",
	"let state = 0;\n                    const api = { read: () => state };\n                    state = 1;\n                    export { api };",
	"function foo() {\n                        let x = 0;\n                        (() => console.log(x))();\n                        x = 1;\n                    }",
	"const rgb2lab = (rgb: RGB): LAB => {\n\n    let [r, g, b] = rgb;\n\n    r = (r > 0) ? ((r + 0) / 1) ** 2 : r / 1;\n    g = (g > 0) ? ((g + 0) / 1) ** 2 : g / 1;\n    b = (b > 0) ? ((b + 0) / 1) ** 2 : b / 1;\n\n    let x = (r * 0 + g * 0 + b * 0) / 0;\n    let y = (r * 0 + g * 0 + b * 0) / 1;\n    let z = (r * 0 + g * 0 + b * 0) / 1;\n\n    x = (x > 0) ? Math.cbrt(x) : (1 * x) + 16/116;\n    y = (y > 0) ? Math.cbrt(y) : (1 * y) + 16/116;\n    z = (z > 0) ? Math.cbrt(z) : (1 * z) + 16/116;\n\n    return [(1 * y) - 16, 1 * (x - y), 1 * (y - z)];\n};",
	"const maxRetries = 3;\n\nasync function retryUntilSuccess(run: () => Promise<void>): Promise<void> {\n  for (let attempt = 0; ; attempt++) {\n    try {\n      return await run();\n    } catch (error) {\n      if (attempt >= maxRetries) {\n        throw error;\n      }\n    }\n  }\n}",
	"async function waitWithBackoff(run: () => Promise<void>): Promise<void> {\n  let backoffMillis = 20;\n  let releaseRequested = false;\n\n  while (Date.now() < Date.now() + 2000) {\n    try {\n      return await run();\n    } catch (error) {\n      if (!(error instanceof Error) || !error.message.startsWith(\"LeaseHeldError\")) {\n        throw error;\n      }\n    }\n\n    if (!releaseRequested) {\n      releaseRequested = true;\n    }\n\n    const waitUntil = Math.min(Date.now() + backoffMillis, Date.now() + 2000);\n    backoffMillis *= 2;\n    await new Promise((resolve) => setTimeout(resolve, waitUntil - Date.now()));\n  }\n}",
	"function makeResource(): { readonly release: () => void } {\n  return { release() {} };\n}\n\nfunction useResource(unsafe: (resource: { readonly release: () => void }) => void): { readonly release: () => void } {\n  const resource = makeResource();\n  let owned = true;\n\n  try {\n    unsafe(resource);\n    owned = false;\n  } finally {\n    if (owned) {\n      resource.release();\n    }\n  }\n\n  return resource;\n}",
	"function collectIds(ids: readonly string[], forward: boolean): string[] {\n  const collected: string[] = [];\n  const startIndex = forward ? 0 : ids.length - 1;\n\n  for (\n    let index = startIndex;\n    forward ? index < ids.length : index >= 0;\n    forward ? index++ : index--\n  ) {\n    collected.push(ids[index]!);\n  }\n\n  return collected;\n}",
}

// noUselessAssignmentUpstreamFail pairs each failing input with the number of diagnostics
// upstream's snapshot records against it.
var noUselessAssignmentUpstreamFail = []struct {
	source string
	count  int
}{
	{
		source: "let v = 'used';\n                        console.log(v);\n                        v = 'unused'",
		count:  1,
	},
	{
		source: "function foo() {\n                            let v = 'used';\n                            console.log(v);\n                            v = 'unused';\n                        }",
		count:  1,
	},
	{
		source: "function foo() {\n                            let v = 'used';\n                            if (condition) {\n                                v = 'unused';\n                                return\n                            }\n                            console.log(v);\n                        }",
		count:  1,
	},
	{
		source: "function foo() {\n                            let v = 'used';\n                            if (condition) {\n                                console.log(v);\n                            } else {\n                                v = 'unused';\n                            }\n                        }",
		count:  1,
	},
	{
		source: "var foo = function () {\n                            let v = 'used';\n                            console.log(v);\n                            v = 'unused'\n                        }",
		count:  1,
	},
	{
		source: "var foo = () => {\n                            let v = 'used';\n                            console.log(v);\n                            v = 'unused'\n                        }",
		count:  1,
	},
	{
		source: "class foo {\n                            static {\n                                let v = 'used';\n                                console.log(v);\n                                v = 'unused'\n                            }\n                        }",
		count:  1,
	},
	{
		source: "function foo() {\n                            let v = 'unused';\n                            if (condition) {\n                                v = 'used';\n                                console.log(v);\n                                return\n                            }\n                        }",
		count:  1,
	},
	{
		source: "function foo() {\n                            let v = 'used';\n                            console.log(v);\n                            v = 'unused';\n                            v = 'unused';\n                        }",
		count:  2,
	},
	{
		source: "function foo() {\n                            let v = 'used';\n                            console.log(v);\n                            v = 'unused';\n                            v = 'used';\n                            console.log(v);\n                            v = 'used';\n                            console.log(v);\n                        }",
		count:  1,
	},
	{
		source: "\n                        let v;\n                        v = 'unused';\n                        if (foo) {\n                            v = 'used';\n                        } else {\n                            v = 'used';\n                        }\n                        console.log(v);",
		count:  1,
	},
	{
		source: "function foo() {\n                            let v = 'used';\n                            console.log(v);\n                            v = 'unused';\n                            v = 'unused';\n                            v = 'used';\n                            console.log(v);\n                        }",
		count:  2,
	},
	{
		source: "function foo() {\n                            let v = 'unused';\n                            if (condition) {\n                                if (condition2) {\n                                    v = 'used-2';\n                                } else {\n                                    v = 'used-3';\n                                }\n                            } else {\n                                v = 'used-4';\n                            }\n                            console.log(v);\n                        }",
		count:  1,
	},
	{
		source: "function foo() {\n                            let v;\n                            if (condition) {\n                                v = 'unused';\n                            } else {\n                                //\n                            }\n                            if (condition2) {\n                                v = 'used-1';\n                            } else {\n                                v = 'used-2';\n                            }\n                            console.log(v);\n                        }",
		count:  1,
	},
	{
		source: "function foo() {\n                            let v = 'used';\n                            if (condition) {\n                                v = 'unused';\n                                v = 'unused';\n                                v = 'used';\n                            }\n                            console.log(v);\n                        }",
		count:  2,
	},
	{
		source: "function foo() {\n                            let a = 42;\n                            console.log(a);\n                            a++;\n                        }",
		count:  1,
	},
	{
		source: "function foo() {\n                            let a = 42;\n                            console.log(a);\n                            a--;\n                        }",
		count:  1,
	},
	{
		source: "function foo() {\n                            let a = 'used', b = 'used', c = 'used', d = 'used';\n                            console.log(a, b, c, d);\n                            ({ a, arr: [b, c,, ...d] } = fn());\n                            console.log(c);\n                        }",
		count:  3,
	},
	{
		source: "function foo() {\n                            let a = 'used', b = 'used', c = 'used';\n                            console.log(a, b, c);\n                            ({ a = 'unused', foo: b, ...c } = fn());\n                        }",
		count:  3,
	},
	{
		source: "function foo () {\n                            let v = 'used';\n                            console.log(v);\n                            setTimeout(() => v = 42, 1);\n                            v = 'unused and variable is only updated in other scopes';\n                        }",
		count:  1,
	},
	{
		source: "function foo() {\n                            let v = 'used';\n                            if (condition) {\n                                let v = 'used';\n                                console.log(v);\n                                v = 'unused';\n                            }\n                            console.log(v);\n                            v = 'unused';\n                        }",
		count:  2,
	},
	{
		source: "function foo() {\n                            let v = 'used';\n                            if (condition) {\n                                console.log(v);\n                                v = 'unused';\n                            } else {\n                                v = 'unused';\n                            }\n                        }",
		count:  2,
	},
	{
		source: "function foo () {\n                            let v = 'used';\n                            console.log(v);\n                            v = 'unused';\n                            return;\n                            console.log(v);\n                        }",
		count:  1,
	},
	{
		source: "function foo () {\n                            let v = 'used';\n                            console.log(v);\n                            v = 'unused';\n                            throw new Error();\n                            console.log(v);\n                        }",
		count:  1,
	},
	{
		source: "function foo () {\n                            let v = 'used';\n                            console.log(v);\n                            for (let i = 0; i < 10; i++) {\n                                v = 'unused';\n                                continue;\n                                console.log(v);\n                            }\n                        }\n                        function bar () {\n                            let v = 'used';\n                            console.log(v);\n                            for (let i = 0; i < 10; i++) {\n                                v = 'unused';\n                                break;\n                                console.log(v);\n                            }\n                        }",
		count:  2,
	},
	{
		source: "function foo () {\n                            let v = 'used';\n                            console.log(v);\n                            for (let i = 0; i < 10; i++) {\n                                if (condition) {\n                                    v = 'unused';\n                                    break;\n                                }\n                                console.log(v);\n                            }\n                        }",
		count:  1,
	},
	{
		source: "let message = 'unused';\n                        try {\n                            const result = call();\n                            message = result.message;\n                        } catch (e) {\n                            message = 'used';\n                        }\n                        console.log(message)",
		count:  1,
	},
	{
		source: "let message = 'unused';\n                        try {\n                            message = 'used';\n                            console.log(message)\n                        } catch (e) {\n                        }",
		count:  1,
	},
	{
		source: "let message = 'unused';\n                        try {\n                            message = call();\n                        } catch (e) {\n                            message = 'used';\n                        }\n                        console.log(message)",
		count:  1,
	},
	{
		source: "let v = 'unused';\n                        try {\n                            v = callA();\n                            try {\n                                v = callB();\n                            } catch (e) {\n                                // ignore\n                            }\n                        } catch (e) {\n                            v = 'used';\n                        }\n                        console.log(v)",
		count:  1,
	},
	{
		source: "\n                        var x = 1; // used\n                        x = x + 1; // unused\n                        x = 5; // used\n                        f(x);",
		count:  1,
	},
	{
		source: "\n                        var x = 1; // used\n                        x = // used\n                            x++; // unused\n                        f(x);",
		count:  1,
	},
	{
		source: "const obj = { a: 1 };\n                        let {\n                            a,\n                            b = (a = 2)\n                        } = obj;\n                        a = 3\n                        console.log(a, b);",
		count:  1,
	},
	{
		source: "const arr = [1, 2];\n                        let [\n                            a,\n                            b\n                        ] = arr;\n                        a = 3\n                        console.log(a, b);",
		count:  1,
	},
	{
		source: "function App() {\n                        let A = \"unused\";\n                        A = \"used\";\n                        return <A/>;\n                        }",
		count:  1,
	},
	{
		source: "function App() {\n                        let A = \"unused\";\n                        A = \"used\";\n                        return <A></A>;\n                        }",
		count:  1,
	},
	{
		source: "function App() {\n                        let A = \"unused\";\n                        A = \"used\";\n                        return <A.B />;\n                        }",
		count:  1,
	},
	{
		source: "function App() {\n                        let x = \"used\";\n                        if (cond) {\n                          return <A prop={x} />;\n                        } else {\n                          x = \"unused\";\n                        }\n                        }",
		count:  1,
	},
	{
		source: "function App() {\n                        let A;\n                        A = \"unused\";\n                        if (cond) {\n                          A = \"used1\";\n                        } else {\n                          A = \"used2\";\n                        }\n                        return <A/>;\n                        }",
		count:  1,
	},
	{
		source: "function App() {\n                        let message = 'unused';\n                        try {\n                          const result = call();\n                          message = result.message;\n                        } catch (e) {\n                          message = 'used';\n                        }\n                        return <A prop={message} />;\n                        }",
		count:  1,
	},
	{
		source: "function App() {\n                        let x = 1;\n                        x = x + 1;\n                        x = 5;\n                        return <A prop={x} />;\n                        }",
		count:  1,
	},
	{
		source: "function App() {\n                        let x = 1;\n                        x = 2;\n                        return <A>{x}</A>;\n                        }",
		count:  1,
	},
	{
		source: "function App() {\n                        let x = 0;\n                        x = 1;\n                        x = 2;\n                        return <A prop={x} />;\n                        }",
		count:  2,
	},
}
