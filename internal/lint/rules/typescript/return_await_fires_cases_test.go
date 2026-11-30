package typescript

// returnAwaitFiresCases are the rows TestReturnAwaitFires runs, described there.
var returnAwaitFiresCases = []struct {
	sourceText   string
	optionsJson  string
	wantFindings []returnAwaitFinding
}{
	{
		sourceText:  "async function test() {\n  return await 1;\n}\n",
		optionsJson: "",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "await 1",
				wantId:      "nonPromiseAwait",
				wantMessage: "Returning an awaited value that is not a promise is not allowed.",
			},
		},
	},
	{
		sourceText:  "async function test() {\n  const foo = 1;\n  return await { foo };\n}\n",
		optionsJson: "",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "await { foo }",
				wantId:      "nonPromiseAwait",
				wantMessage: "Returning an awaited value that is not a promise is not allowed.",
			},
		},
	},
	{
		sourceText:  "async function test() {\n  const foo = 1;\n  return await foo;\n}\n",
		optionsJson: "",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "await foo",
				wantId:      "nonPromiseAwait",
				wantMessage: "Returning an awaited value that is not a promise is not allowed.",
			},
		},
	},
	{
		sourceText:  "const test = async () => await 1;\n",
		optionsJson: "",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "await 1",
				wantId:      "nonPromiseAwait",
				wantMessage: "Returning an awaited value that is not a promise is not allowed.",
			},
		},
	},
	{
		sourceText:  "const test = async () => await { a: 1 };\n",
		optionsJson: "",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "await { a: 1 }",
				wantId:      "nonPromiseAwait",
				wantMessage: "Returning an awaited value that is not a promise is not allowed.",
			},
		},
	},
	{
		sourceText:  "const test = async () => await { a: 1 }.a;\n",
		optionsJson: "",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "await { a: 1 }.a",
				wantId:      "nonPromiseAwait",
				wantMessage: "Returning an awaited value that is not a promise is not allowed.",
			},
		},
	},
	{
		sourceText:  "const test = async () => await ({ a: 1 });\n",
		optionsJson: "",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "await ({ a: 1 })",
				wantId:      "nonPromiseAwait",
				wantMessage: "Returning an awaited value that is not a promise is not allowed.",
			},
		},
	},
	{
		sourceText:  "const test = async () => (await { a: 1 });\n",
		optionsJson: "",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "await { a: 1 }",
				wantId:      "nonPromiseAwait",
				wantMessage: "Returning an awaited value that is not a promise is not allowed.",
			},
		},
	},
	{
		sourceText:  "declare const cond: boolean;\nconst test = async () => (cond ? await { a: 1 } : 2);\n",
		optionsJson: "",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "await { a: 1 }",
				wantId:      "nonPromiseAwait",
				wantMessage: "Returning an awaited value that is not a promise is not allowed.",
			},
		},
	},
	{
		sourceText:  "const test = async () => await /* comment */ 1;\n",
		optionsJson: "",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "await /* comment */ 1",
				wantId:      "nonPromiseAwait",
				wantMessage: "Returning an awaited value that is not a promise is not allowed.",
			},
		},
	},
	{
		sourceText:  "const test = async () => await /* comment */ { a: 1 };\n",
		optionsJson: "",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "await /* comment */ { a: 1 }",
				wantId:      "nonPromiseAwait",
				wantMessage: "Returning an awaited value that is not a promise is not allowed.",
			},
		},
	},
	{
		sourceText:  "const test = async () => await Promise.resolve(1);\n",
		optionsJson: "",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "await Promise.resolve(1)",
				wantId:      "disallowedPromiseAwait",
				wantMessage: "Returning an awaited promise is not allowed in this context.",
			},
		},
	},
	{
		sourceText:  "const test = async () => await { then(cb: () => void) {} };\n",
		optionsJson: "",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "await { then(cb: () => void) {} }",
				wantId:      "disallowedPromiseAwait",
				wantMessage: "Returning an awaited promise is not allowed in this context.",
			},
		},
	},
	{
		sourceText:  "async function test() {\n  try {\n    return Promise.resolve(1);\n  } catch (e) {\n    return Promise.resolve(2);\n  } finally {\n    console.log('cleanup');\n  }\n}\n",
		optionsJson: "\"error-handling-correctness-only\"",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "Promise.resolve(1)",
				wantId:      "requiredPromiseAwait",
				wantMessage: "Returning an awaited promise is required in this context.",
			},
			{
				wantSpan:    "Promise.resolve(2)",
				wantId:      "requiredPromiseAwait",
				wantMessage: "Returning an awaited promise is required in this context.",
			},
		},
	},
	{
		sourceText:  "async function test() {\n  try {\n    return Promise.resolve(1);\n  } catch (e) {\n    return Promise.resolve(2);\n  } finally {\n    console.log('cleanup');\n  }\n}\n",
		optionsJson: "\"always\"",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "Promise.resolve(1)",
				wantId:      "requiredPromiseAwait",
				wantMessage: "Returning an awaited promise is required in this context.",
			},
			{
				wantSpan:    "Promise.resolve(2)",
				wantId:      "requiredPromiseAwait",
				wantMessage: "Returning an awaited promise is required in this context.",
			},
		},
	},
	{
		sourceText:  "async function test() {\n  try {\n    return Promise.resolve(1);\n  } catch (e) {\n    return Promise.resolve(2);\n  } finally {\n    console.log('cleanup');\n  }\n}\n",
		optionsJson: "\"in-try-catch\"",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "Promise.resolve(1)",
				wantId:      "requiredPromiseAwait",
				wantMessage: "Returning an awaited promise is required in this context.",
			},
			{
				wantSpan:    "Promise.resolve(2)",
				wantId:      "requiredPromiseAwait",
				wantMessage: "Returning an awaited promise is required in this context.",
			},
		},
	},
	{
		sourceText:  "async function test() {\n  return await Promise.resolve(1);\n}\n",
		optionsJson: "",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "await Promise.resolve(1)",
				wantId:      "disallowedPromiseAwait",
				wantMessage: "Returning an awaited promise is not allowed in this context.",
			},
		},
	},
	{
		sourceText:  "async function test() {\n  return await 1;\n}\n",
		optionsJson: "\"in-try-catch\"",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "await 1",
				wantId:      "nonPromiseAwait",
				wantMessage: "Returning an awaited value that is not a promise is not allowed.",
			},
		},
	},
	{
		sourceText:  "const test = async () => await 1;\n",
		optionsJson: "\"in-try-catch\"",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "await 1",
				wantId:      "nonPromiseAwait",
				wantMessage: "Returning an awaited value that is not a promise is not allowed.",
			},
		},
	},
	{
		sourceText:  "const test = async () => await Promise.resolve(1);\n",
		optionsJson: "\"in-try-catch\"",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "await Promise.resolve(1)",
				wantId:      "disallowedPromiseAwait",
				wantMessage: "Returning an awaited promise is not allowed in this context.",
			},
		},
	},
	{
		sourceText:  "async function test() {\n  return await Promise.resolve(1);\n}\n",
		optionsJson: "\"in-try-catch\"",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "await Promise.resolve(1)",
				wantId:      "disallowedPromiseAwait",
				wantMessage: "Returning an awaited promise is not allowed in this context.",
			},
		},
	},
	{
		sourceText:  "async function test() {\n  return await 1;\n}\n",
		optionsJson: "\"never\"",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "await 1",
				wantId:      "nonPromiseAwait",
				wantMessage: "Returning an awaited value that is not a promise is not allowed.",
			},
		},
	},
	{
		sourceText:  "async function test() {\n  try {\n    return await Promise.resolve(1);\n  } catch (e) {\n    return await Promise.resolve(2);\n  } finally {\n    console.log('cleanup');\n  }\n}\n",
		optionsJson: "\"never\"",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "await Promise.resolve(1)",
				wantId:      "disallowedPromiseAwait",
				wantMessage: "Returning an awaited promise is not allowed in this context.",
			},
			{
				wantSpan:    "await Promise.resolve(2)",
				wantId:      "disallowedPromiseAwait",
				wantMessage: "Returning an awaited promise is not allowed in this context.",
			},
		},
	},
	{
		sourceText:  "async function test() {\n  return await Promise.resolve(1);\n}\n",
		optionsJson: "\"never\"",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "await Promise.resolve(1)",
				wantId:      "disallowedPromiseAwait",
				wantMessage: "Returning an awaited promise is not allowed in this context.",
			},
		},
	},
	{
		sourceText:  "async function test() {\n  return await 1;\n}\n",
		optionsJson: "\"always\"",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "await 1",
				wantId:      "nonPromiseAwait",
				wantMessage: "Returning an awaited value that is not a promise is not allowed.",
			},
		},
	},
	{
		sourceText:  "async function test() {\n  return Promise.resolve(1);\n}\n",
		optionsJson: "\"always\"",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "Promise.resolve(1)",
				wantId:      "requiredPromiseAwait",
				wantMessage: "Returning an awaited promise is required in this context.",
			},
		},
	},
	{
		sourceText:  "const test = async () => Promise.resolve(1);\n",
		optionsJson: "\"always\"",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "Promise.resolve(1)",
				wantId:      "requiredPromiseAwait",
				wantMessage: "Returning an awaited promise is required in this context.",
			},
		},
	},
	{
		sourceText:  "async function foo() {}\nasync function bar() {}\nasync function baz() {}\nasync function qux() {}\nasync function buzz() {\n  return (await foo()) ? bar() : baz();\n}\n",
		optionsJson: "\"always\"",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "bar()",
				wantId:      "requiredPromiseAwait",
				wantMessage: "Returning an awaited promise is required in this context.",
			},
			{
				wantSpan:    "baz()",
				wantId:      "requiredPromiseAwait",
				wantMessage: "Returning an awaited promise is required in this context.",
			},
		},
	},
	{
		sourceText:  "async function foo() {}\nasync function bar() {}\nasync function baz() {}\nasync function qux() {}\nasync function buzz() {\n  return (await foo())\n    ? (\n      bar ? bar() : baz()\n    ) : baz ? baz() : bar();\n}\n",
		optionsJson: "\"always\"",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "bar()",
				wantId:      "requiredPromiseAwait",
				wantMessage: "Returning an awaited promise is required in this context.",
			},
			{
				wantSpan:    "baz()",
				wantId:      "requiredPromiseAwait",
				wantMessage: "Returning an awaited promise is required in this context.",
			},
			{
				wantSpan:    "baz()",
				wantId:      "requiredPromiseAwait",
				wantMessage: "Returning an awaited promise is required in this context.",
			},
			{
				wantSpan:    "bar()",
				wantId:      "requiredPromiseAwait",
				wantMessage: "Returning an awaited promise is required in this context.",
			},
		},
	},
	{
		sourceText:  "async function foo() {}\nasync function bar() {}\nasync function buzz() {\n  return (await foo()) ? await 1 : bar();\n}\n",
		optionsJson: "\"always\"",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "await 1",
				wantId:      "nonPromiseAwait",
				wantMessage: "Returning an awaited value that is not a promise is not allowed.",
			},
			{
				wantSpan:    "bar()",
				wantId:      "requiredPromiseAwait",
				wantMessage: "Returning an awaited promise is required in this context.",
			},
		},
	},
	{
		sourceText:  "async function foo() {}\nasync function bar() {}\nasync function baz() {}\nconst buzz = async () => ((await foo()) ? bar() : baz());\n",
		optionsJson: "\"always\"",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "bar()",
				wantId:      "requiredPromiseAwait",
				wantMessage: "Returning an awaited promise is required in this context.",
			},
			{
				wantSpan:    "baz()",
				wantId:      "requiredPromiseAwait",
				wantMessage: "Returning an awaited promise is required in this context.",
			},
		},
	},
	{
		sourceText:  "async function foo() {}\nasync function bar() {}\nconst buzz = async () => ((await foo()) ? await 1 : bar());\n",
		optionsJson: "\"always\"",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "await 1",
				wantId:      "nonPromiseAwait",
				wantMessage: "Returning an awaited value that is not a promise is not allowed.",
			},
			{
				wantSpan:    "bar()",
				wantId:      "requiredPromiseAwait",
				wantMessage: "Returning an awaited promise is required in this context.",
			},
		},
	},
	{
		sourceText:  "async function test<T>(): Promise<T> {\n  const res = await fetch('...');\n  try {\n    return res.json() as Promise<T>;\n  } catch (err) {\n    throw Error('Request Failed.');\n  }\n}\n",
		optionsJson: "",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "res.json() as Promise<T>",
				wantId:      "requiredPromiseAwait",
				wantMessage: "Returning an awaited promise is required in this context.",
			},
		},
	},
	{
		sourceText:  "async function test() {\n  try {\n    const callback1 = function () {};\n    const callback2 = async function () {};\n    function callback3() {}\n    async function callback4() {}\n    const callback5 = () => {};\n    const callback6 = async () => {};\n    return Promise.resolve('try');\n  } finally {\n    return Promise.resolve('finally');\n  }\n}\n",
		optionsJson: "",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "Promise.resolve('try')",
				wantId:      "requiredPromiseAwait",
				wantMessage: "Returning an awaited promise is required in this context.",
			},
		},
	},
	{
		sourceText:  "async function bar() {}\nasync function foo() {\n  try {\n    return undefined || bar();\n  } catch {}\n}\n",
		optionsJson: "",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "undefined || bar()",
				wantId:      "requiredPromiseAwait",
				wantMessage: "Returning an awaited promise is required in this context.",
			},
		},
	},
	{
		sourceText:  "async function bar() {}\nasync function foo() {\n  try {\n    return bar() || undefined || bar();\n  } catch {}\n}\n",
		optionsJson: "",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "bar() || undefined || bar()",
				wantId:      "requiredPromiseAwait",
				wantMessage: "Returning an awaited promise is required in this context.",
			},
		},
	},
	{
		sourceText:  "async function bar() {}\nasync function func1() {\n  try {\n    return null ?? bar();\n  } catch {}\n}\n",
		optionsJson: "",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "null ?? bar()",
				wantId:      "requiredPromiseAwait",
				wantMessage: "Returning an awaited promise is required in this context.",
			},
		},
	},
	{
		sourceText:  "async function bar() {}\nasync function func2() {\n  try {\n    return 1 && bar();\n  } catch {}\n}\n",
		optionsJson: "",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "1 && bar()",
				wantId:      "requiredPromiseAwait",
				wantMessage: "Returning an awaited promise is required in this context.",
			},
		},
	},
	{
		sourceText:  "const foo = {\n  bar: async function () {},\n};\nasync function func3() {\n  try {\n    return foo.bar();\n  } catch {}\n}\n",
		optionsJson: "",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "foo.bar()",
				wantId:      "requiredPromiseAwait",
				wantMessage: "Returning an awaited promise is required in this context.",
			},
		},
	},
	{
		sourceText:  "class X {\n  async bar() {\n    return;\n  }\n  async func2() {\n    try {\n      return this.bar();\n    } catch {}\n  }\n}\n",
		optionsJson: "",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "this.bar()",
				wantId:      "requiredPromiseAwait",
				wantMessage: "Returning an awaited promise is required in this context.",
			},
		},
	},
	{
		sourceText:  "async function test() {\n  const res = await Promise.resolve('{}');\n  try {\n    async function nested() {\n      return Promise.resolve('ok');\n    }\n    return await nested();\n  } catch (error) {\n    return await Promise.resolve('error');\n  }\n}\n",
		optionsJson: "",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "await Promise.resolve('error')",
				wantId:      "disallowedPromiseAwait",
				wantMessage: "Returning an awaited promise is not allowed in this context.",
			},
		},
	},
	{
		sourceText:  "async function f() {\n  try {\n    try {\n    } finally {\n      // affects error handling of outer catch\n      return Promise.reject();\n    }\n  } catch {}\n}\n",
		optionsJson: "",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "Promise.reject()",
				wantId:      "requiredPromiseAwait",
				wantMessage: "Returning an awaited promise is required in this context.",
			},
		},
	},
	{
		sourceText:  "async function f() {\n  try {\n    try {\n    } catch {\n      // affects error handling of outer catch\n      return Promise.reject();\n    }\n  } catch {}\n}\n",
		optionsJson: "",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "Promise.reject()",
				wantId:      "requiredPromiseAwait",
				wantMessage: "Returning an awaited promise is required in this context.",
			},
		},
	},
	{
		sourceText:  "async function f() {\n  try {\n  } catch {\n    try {\n    } finally {\n      try {\n      } catch {\n        return Promise.reject();\n      }\n    }\n  } finally {\n  }\n}\n",
		optionsJson: "",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "Promise.reject()",
				wantId:      "requiredPromiseAwait",
				wantMessage: "Returning an awaited promise is required in this context.",
			},
		},
	},
	{
		sourceText:  "declare const bleh: any;\nasync function f() {\n  if (cond) {\n    using something = bleh;\n    if (anotherCondition) {\n      return Promise.resolve(2);\n    }\n  }\n}\n",
		optionsJson: "\"always\"",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "Promise.resolve(2)",
				wantId:      "requiredPromiseAwait",
				wantMessage: "Returning an awaited promise is required in this context.",
			},
		},
	},
	{
		sourceText:  "declare const bleh: any;\nasync function f() {\n  if (cond) {\n    await using something = bleh;\n    if (anotherCondition) {\n      return Promise.resolve(2);\n    }\n  }\n}\n",
		optionsJson: "\"always\"",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "Promise.resolve(2)",
				wantId:      "requiredPromiseAwait",
				wantMessage: "Returning an awaited promise is required in this context.",
			},
		},
	},
	{
		sourceText:  "declare const bleh: any;\nasync function f() {\n  if (cond) {\n    using something = bleh;\n  } else if (anotherCondition) {\n    return Promise.resolve(2);\n  }\n}\n",
		optionsJson: "\"always\"",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "Promise.resolve(2)",
				wantId:      "requiredPromiseAwait",
				wantMessage: "Returning an awaited promise is required in this context.",
			},
		},
	},
	{
		sourceText:  "declare function asyncFn(): Promise<unknown>;\nasync function outerFunction() {\n  using _ = {\n    [Symbol.dispose]: () => {\n      console.log('dispose');\n    },\n  };\n\n  async function innerFunction() {\n    return await asyncFn();\n  }\n}\n",
		optionsJson: "\"in-try-catch\"",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "await asyncFn()",
				wantId:      "disallowedPromiseAwait",
				wantMessage: "Returning an awaited promise is not allowed in this context.",
			},
		},
	},
	{
		sourceText:  "declare function asyncFn(): Promise<unknown>;\nasync function outerFunction() {\n  using _ = {\n    [Symbol.dispose]: () => {\n      console.log('dispose');\n    },\n  };\n\n  const innerFunction = async () => await asyncFn();\n}\n",
		optionsJson: "\"in-try-catch\"",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "await asyncFn()",
				wantId:      "disallowedPromiseAwait",
				wantMessage: "Returning an awaited promise is not allowed in this context.",
			},
		},
	},
	{
		sourceText:  "async function wrapper<T extends number>(value: T) {\n  return await value;\n}\n",
		optionsJson: "",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "await value",
				wantId:      "nonPromiseAwait",
				wantMessage: "Returning an awaited value that is not a promise is not allowed.",
			},
		},
	},
	{
		sourceText:  "class C<T> {\n  async wrapper<T extends string>(value: T) {\n    return await value;\n  }\n}\n",
		optionsJson: "",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "await value",
				wantId:      "nonPromiseAwait",
				wantMessage: "Returning an awaited value that is not a promise is not allowed.",
			},
		},
	},
	{
		sourceText:  "class C<R extends number> {\n  async wrapper<T extends R>(value: T) {\n    return await value;\n  }\n}\n",
		optionsJson: "",
		wantFindings: []returnAwaitFinding{
			{
				wantSpan:    "await value",
				wantId:      "nonPromiseAwait",
				wantMessage: "Returning an awaited value that is not a promise is not allowed.",
			},
		},
	},
}
