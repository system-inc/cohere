package typescript

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

const returnAwaitFile = "/repository/source/Returning.ts"

func returnAwaitCaseName(index int) string {
	return "case" + strconv.Itoa(index)
}

// returnAwaitOptionsFor routes a case through the rule's own decoder.
//
// Building the options struct directly would leave the decoder untested, and the decoder is where
// the default lives. That default is `in-try-catch` rather than `always`, so a rule configured as
// a plain "error" arrives with nil options and must land on it; the zero value is an empty mode
// matching no arm, which would make the rule silently inert.
func returnAwaitOptionsFor(test *testing.T, optionsJson string) ReturnAwaitOptions {
	test.Helper()
	if optionsJson == "" || optionsJson == "null" {
		return DefaultReturnAwaitSettings()
	}
	decoded, decodeReturnAwaitOptionsError := DecodeReturnAwaitOptions(json.RawMessage(optionsJson))
	if decodeReturnAwaitOptionsError != nil {
		test.Fatalf("decoding %s: %v", optionsJson, decodeReturnAwaitOptionsError)
	}
	return decoded
}

// TestReturnAwaitStaysSilent is upstream's fifty one passing cases verbatim.
//
// Each carries its own option, because this rule's verdict for one input moves with the mode: the
// same source is valid under `never` and reports under `always`. Measured one file per program
// against the installed 8.67.0 build, using upstream's own fixture compilerOptions verbatim.
func TestReturnAwaitStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		sourceText  string
		optionsJson string
	}{
		{
			sourceText:  "return;\n",
			optionsJson: "",
		},
		{
			sourceText:  "function test() {\n  return;\n}\n",
			optionsJson: "",
		},
		{
			sourceText:  "function test() {\n  return 1;\n}\n",
			optionsJson: "",
		},
		{
			sourceText:  "async function test() {\n  return;\n}\n",
			optionsJson: "",
		},
		{
			sourceText:  "async function test() {\n  return 1;\n}\n",
			optionsJson: "",
		},
		{
			sourceText:  "const test = () => 1;\n",
			optionsJson: "",
		},
		{
			sourceText:  "const test = async () => 1;\n",
			optionsJson: "",
		},
		{
			sourceText:  "async function test() {\n  return Promise.resolve(1);\n}\n",
			optionsJson: "",
		},
		{
			sourceText:  "async function test() {\n  try {\n    return await Promise.resolve(1);\n  } catch (e) {\n    return await Promise.resolve(2);\n  } finally {\n    console.log('cleanup');\n  }\n}\n",
			optionsJson: "",
		},
		{
			sourceText:  "const fn = (): any => null;\nasync function test() {\n  return await fn();\n}\n",
			optionsJson: "",
		},
		{
			sourceText:  "const fn = (): unknown => null;\nasync function test() {\n  return await fn();\n}\n",
			optionsJson: "",
		},
		{
			sourceText:  "async function test(unknownParam: unknown) {\n  try {\n    return await unknownParam;\n  } finally {\n    console.log('In finally block');\n  }\n}\n",
			optionsJson: "",
		},
		{
			sourceText:  "async function test() {\n  if (Math.random() < 0.33) {\n    return await Promise.resolve(1);\n  } else if (Math.random() < 0.5) {\n    return Promise.resolve(2);\n  }\n\n  try {\n  } catch (e) {\n    return await Promise.resolve(3);\n  } finally {\n    console.log('cleanup');\n  }\n}\n",
			optionsJson: "\"error-handling-correctness-only\"",
		},
		{
			sourceText:  "async function test() {\n  try {\n    const one = await Promise.resolve(1);\n    return one;\n  } catch (e) {\n    const two = await Promise.resolve(2);\n    return two;\n  } finally {\n    console.log('cleanup');\n  }\n}\n",
			optionsJson: "",
		},
		{
			sourceText:  "function test() {\n  return 1;\n}\n",
			optionsJson: "\"in-try-catch\"",
		},
		{
			sourceText:  "async function test() {\n  return 1;\n}\n",
			optionsJson: "\"in-try-catch\"",
		},
		{
			sourceText:  "const test = () => 1;\n",
			optionsJson: "\"in-try-catch\"",
		},
		{
			sourceText:  "const test = async () => 1;\n",
			optionsJson: "\"in-try-catch\"",
		},
		{
			sourceText:  "async function test() {\n  return Promise.resolve(1);\n}\n",
			optionsJson: "\"in-try-catch\"",
		},
		{
			sourceText:  "async function test() {\n  try {\n    return await Promise.resolve(1);\n  } catch (e) {\n    return await Promise.resolve(2);\n  } finally {\n    console.log('cleanup');\n  }\n}\n",
			optionsJson: "\"in-try-catch\"",
		},
		{
			sourceText:  "async function test() {\n  try {\n    throw 'foo';\n  } catch (e) {\n    return Promise.resolve(1);\n  }\n}\n",
			optionsJson: "\"in-try-catch\"",
		},
		{
			sourceText:  "async function test() {\n  try {\n    throw 'foo';\n  } catch (e) {\n    throw 'foo2';\n  } finally {\n    return Promise.resolve(1);\n  }\n}\n",
			optionsJson: "\"in-try-catch\"",
		},
		{
			sourceText:  "async function test() {\n  try {\n    const one = await Promise.resolve(1);\n    return one;\n  } catch (e) {\n    const two = await Promise.resolve(2);\n    return two;\n  } finally {\n    console.log('cleanup');\n  }\n}\n",
			optionsJson: "\"in-try-catch\"",
		},
		{
			sourceText:  "async function test() {\n  return Promise.resolve(1);\n}\n",
			optionsJson: "\"never\"",
		},
		{
			sourceText:  "const test = async () => Promise.resolve(1);\n",
			optionsJson: "\"never\"",
		},
		{
			sourceText:  "async function test() {\n  try {\n    return Promise.resolve(1);\n  } catch (e) {\n    return Promise.resolve(2);\n  } finally {\n    console.log('cleanup');\n  }\n}\n",
			optionsJson: "\"never\"",
		},
		{
			sourceText:  "async function test() {\n  return await Promise.resolve(1);\n}\n",
			optionsJson: "\"always\"",
		},
		{
			sourceText:  "const test = async () => await Promise.resolve(1);\n",
			optionsJson: "\"always\"",
		},
		{
			sourceText:  "async function test() {\n  try {\n    return await Promise.resolve(1);\n  } catch (e) {\n    return await Promise.resolve(2);\n  } finally {\n    console.log('cleanup');\n  }\n}\n",
			optionsJson: "\"always\"",
		},
		{
			sourceText:  "declare function foo(): Promise<boolean>;\n\nfunction bar(baz: boolean): Promise<boolean> | boolean {\n  if (baz) {\n    return true;\n  } else {\n    return foo();\n  }\n}\n",
			optionsJson: "\"always\"",
		},
		{
			sourceText:  "async function test(): Promise<string> {\n  const res = await Promise.resolve('{}');\n  try {\n    return JSON.parse(res);\n  } catch (error) {\n    return res;\n  }\n}\n",
			optionsJson: "",
		},
		{
			sourceText:  "async function test() {\n  const res = await Promise.resolve('{}');\n  try {\n    async function nested() {\n      return Promise.resolve('ok');\n    }\n    return await nested();\n  } catch (error) {\n    return Promise.resolve('error');\n  }\n}\n",
			optionsJson: "",
		},
		{
			sourceText:  "async function f() {\n  try {\n  } catch {\n    try {\n    } catch {\n      return Promise.reject();\n    }\n  }\n}\n",
			optionsJson: "",
		},
		{
			sourceText:  "async function f() {\n  try {\n  } finally {\n    try {\n    } catch {\n      return Promise.reject();\n    }\n  }\n}\n",
			optionsJson: "",
		},
		{
			sourceText:  "async function f() {\n  try {\n  } finally {\n    try {\n    } finally {\n      try {\n      } catch {\n        return Promise.reject();\n      }\n    }\n  }\n}\n",
			optionsJson: "",
		},
		{
			sourceText:  "declare const bleh: any;\nasync function f() {\n  using something = bleh;\n  return await Promise.resolve(2);\n}\n",
			optionsJson: "",
		},
		{
			sourceText:  "declare const bleh: any;\nasync function f() {\n  await using something = bleh;\n  return await Promise.resolve(2);\n}\n",
			optionsJson: "",
		},
		{
			sourceText:  "declare const bleh: any;\nasync function f() {\n  using something = bleh;\n  {\n    return await Promise.resolve(2);\n  }\n}\n",
			optionsJson: "",
		},
		{
			sourceText:  "declare const bleh: any;\nasync function f() {\n  return Promise.resolve(2);\n  using something = bleh;\n}\n",
			optionsJson: "",
		},
		{
			sourceText:  "declare const bleh: any;\nasync function f() {\n  return await Promise.resolve(2);\n  using something = bleh;\n}\n",
			optionsJson: "\"always\"",
		},
		{
			sourceText:  "declare function asyncFn(): Promise<unknown>;\nasync function returnAwait() {\n  using _ = {\n    [Symbol.dispose]: () => {\n      console.log('dispose');\n    },\n  };\n\n  return await asyncFn();\n}\n",
			optionsJson: "\"in-try-catch\"",
		},
		{
			sourceText:  "declare function asyncFn(): Promise<unknown>;\nasync function outerFunction() {\n  using _ = {\n    [Symbol.dispose]: () => {\n      console.log('dispose');\n    },\n  };\n\n  async function innerFunction() {\n    return asyncFn();\n  }\n}\n",
			optionsJson: "\"in-try-catch\"",
		},
		{
			sourceText:  "declare function asyncFn(): Promise<unknown>;\nasync function outerFunction() {\n  using _ = {\n    [Symbol.dispose]: () => {\n      console.log('dispose');\n    },\n  };\n\n  const innerFunction = async () => asyncFn();\n}\n",
			optionsJson: "\"in-try-catch\"",
		},
		{
			sourceText:  "using foo = 1 as any;\nreturn Promise.resolve(42);\n",
			optionsJson: "",
		},
		{
			sourceText:  "{\n  using foo = 1 as any;\n  return Promise.resolve(42);\n}\n",
			optionsJson: "",
		},
		{
			sourceText:  "async function wrapper<T>(value: T) {\n  return await value;\n}\n",
			optionsJson: "",
		},
		{
			sourceText:  "async function wrapper<T extends unknown>(value: T) {\n  return await value;\n}\n",
			optionsJson: "",
		},
		{
			sourceText:  "async function wrapper<T extends any>(value: T) {\n  return await value;\n}\n",
			optionsJson: "",
		},
		{
			sourceText:  "class C<T> {\n  async wrapper<T>(value: T) {\n    return await value;\n  }\n}\n",
			optionsJson: "",
		},
		{
			sourceText:  "class C<R> {\n  async wrapper<T extends R>(value: T) {\n    return await value;\n  }\n}\n",
			optionsJson: "",
		},
		{
			sourceText:  "class C<R extends unknown> {\n  async wrapper<T extends R>(value: T) {\n    return await value;\n  }\n}\n",
			optionsJson: "",
		},
	}
	for index, testCase := range cases {
		test.Run(returnAwaitCaseName(index), func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, rule_testing.RunTypedWithOptions(test, ReturnAwait,
				returnAwaitFile, testCase.sourceText,
				returnAwaitOptionsFor(test, testCase.optionsJson)))
		})
	}
}

// returnAwaitFinding is one expected finding with every layer it can be wrong at.
type returnAwaitFinding struct {
	wantSpan string
	wantId   string
}

// returnAwaitMessages is the text each id renders, typed here rather than read from the rule, so a
// finding is checked against words the rule did not build.
var returnAwaitMessages = map[string]string{
	"disallowedPromiseAwait": "Returning an awaited promise is not allowed in this context.",
	"nonPromiseAwait":        "Returning an awaited value that is not a promise is not allowed.",
	"requiredPromiseAwait":   "Returning an awaited promise is required in this context.",
}

// TestReturnAwaitFires is upstream's fifty two reporting cases verbatim, each with every layer it can be
// wrong at.
//
// Every row asserts the span, the id and the whole rendered message. The id carries the judgment:
// `requiredPromiseAwait` and `disallowedPromiseAwait` are opposite verdicts on the same syntax,
// separated only by whether the position affects error handling, and `nonPromiseAwait` is a third
// answer about the type rather than the context.
//
// Then the repair. A row upstream fixes unattended carries the whole rewritten file, replayed through
// ExpectFixedSource. A row whose repair is a suggestion carries the suggestion texts and must carry no
// fix: where the position affects error handling, adding or removing the await changes which frame
// catches a rejection, and a fix would have the fix pass rewriting control flow unattended.
//
// Four fixed outputs come from the clone rather than the installed build, the only four where the two
// disagree. Removing `await` from an arrow body that begins with `{` leaves source parsing as a
// Block rather than an object literal, so the function silently stops returning anything; the installed
// 8.67 build produces exactly that, and these rows assert 8.68's corrected output.
func TestReturnAwaitFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		sourceText      string
		optionsJson     string
		wantFindings    []returnAwaitFinding
		wantFixed       string
		wantSuggestions []string
	}{
		{
			sourceText:   "async function test() {\n  return await 1;\n}\n",
			optionsJson:  "",
			wantFindings: []returnAwaitFinding{{"await 1", "nonPromiseAwait"}},
			wantFixed:    "async function test() {\n  return 1;\n}\n",
		},
		{
			sourceText:   "async function test() {\n  const foo = 1;\n  return await { foo };\n}\n",
			optionsJson:  "",
			wantFindings: []returnAwaitFinding{{"await { foo }", "nonPromiseAwait"}},
			wantFixed:    "async function test() {\n  const foo = 1;\n  return { foo };\n}\n",
		},
		{
			sourceText:   "async function test() {\n  const foo = 1;\n  return await foo;\n}\n",
			optionsJson:  "",
			wantFindings: []returnAwaitFinding{{"await foo", "nonPromiseAwait"}},
			wantFixed:    "async function test() {\n  const foo = 1;\n  return foo;\n}\n",
		},
		{
			sourceText:   "const test = async () => await 1;\n",
			optionsJson:  "",
			wantFindings: []returnAwaitFinding{{"await 1", "nonPromiseAwait"}},
			wantFixed:    "const test = async () => 1;\n",
		},
		{
			sourceText:   "const test = async () => await { a: 1 };\n",
			optionsJson:  "",
			wantFindings: []returnAwaitFinding{{"await { a: 1 }", "nonPromiseAwait"}},
			wantFixed:    "const test = async () => ({ a: 1 });\n",
		},
		{
			sourceText:   "const test = async () => await { a: 1 }.a;\n",
			optionsJson:  "",
			wantFindings: []returnAwaitFinding{{"await { a: 1 }.a", "nonPromiseAwait"}},
			wantFixed:    "const test = async () => ({ a: 1 }.a);\n",
		},
		{
			sourceText:   "const test = async () => await ({ a: 1 });\n",
			optionsJson:  "",
			wantFindings: []returnAwaitFinding{{"await ({ a: 1 })", "nonPromiseAwait"}},
			wantFixed:    "const test = async () => ({ a: 1 });\n",
		},
		{
			sourceText:   "const test = async () => (await { a: 1 });\n",
			optionsJson:  "",
			wantFindings: []returnAwaitFinding{{"await { a: 1 }", "nonPromiseAwait"}},
			wantFixed:    "const test = async () => ({ a: 1 });\n",
		},
		{
			sourceText:   "declare const cond: boolean;\nconst test = async () => (cond ? await { a: 1 } : 2);\n",
			optionsJson:  "",
			wantFindings: []returnAwaitFinding{{"await { a: 1 }", "nonPromiseAwait"}},
			wantFixed:    "declare const cond: boolean;\nconst test = async () => (cond ? { a: 1 } : 2);\n",
		},
		{
			sourceText:   "const test = async () => await /* comment */ 1;\n",
			optionsJson:  "",
			wantFindings: []returnAwaitFinding{{"await /* comment */ 1", "nonPromiseAwait"}},
			wantFixed:    "const test = async () => /* comment */ 1;\n",
		},
		{
			sourceText:   "const test = async () => await /* comment */ { a: 1 };\n",
			optionsJson:  "",
			wantFindings: []returnAwaitFinding{{"await /* comment */ { a: 1 }", "nonPromiseAwait"}},
			wantFixed:    "const test = async () => /* comment */ ({ a: 1 });\n",
		},
		{
			sourceText:   "const test = async () => await Promise.resolve(1);\n",
			optionsJson:  "",
			wantFindings: []returnAwaitFinding{{"await Promise.resolve(1)", "disallowedPromiseAwait"}},
			wantFixed:    "const test = async () => Promise.resolve(1);\n",
		},
		{
			sourceText:   "const test = async () => await { then(cb: () => void) {} };\n",
			optionsJson:  "",
			wantFindings: []returnAwaitFinding{{"await { then(cb: () => void) {} }", "disallowedPromiseAwait"}},
			wantFixed:    "const test = async () => ({ then(cb: () => void) {} });\n",
		},
		{
			sourceText:  "async function test() {\n  try {\n    return Promise.resolve(1);\n  } catch (e) {\n    return Promise.resolve(2);\n  } finally {\n    console.log('cleanup');\n  }\n}\n",
			optionsJson: "\"error-handling-correctness-only\"",
			wantFindings: []returnAwaitFinding{
				{"Promise.resolve(1)", "requiredPromiseAwait"},
				{"Promise.resolve(2)", "requiredPromiseAwait"},
			},
			wantSuggestions: []string{
				"Add `await` before the expression. Use caution as this may impact control flow.",
				"Add `await` before the expression. Use caution as this may impact control flow.",
			},
		},
		{
			sourceText:  "async function test() {\n  try {\n    return Promise.resolve(1);\n  } catch (e) {\n    return Promise.resolve(2);\n  } finally {\n    console.log('cleanup');\n  }\n}\n",
			optionsJson: "\"always\"",
			wantFindings: []returnAwaitFinding{
				{"Promise.resolve(1)", "requiredPromiseAwait"},
				{"Promise.resolve(2)", "requiredPromiseAwait"},
			},
			wantSuggestions: []string{
				"Add `await` before the expression. Use caution as this may impact control flow.",
				"Add `await` before the expression. Use caution as this may impact control flow.",
			},
		},
		{
			sourceText:  "async function test() {\n  try {\n    return Promise.resolve(1);\n  } catch (e) {\n    return Promise.resolve(2);\n  } finally {\n    console.log('cleanup');\n  }\n}\n",
			optionsJson: "\"in-try-catch\"",
			wantFindings: []returnAwaitFinding{
				{"Promise.resolve(1)", "requiredPromiseAwait"},
				{"Promise.resolve(2)", "requiredPromiseAwait"},
			},
			wantSuggestions: []string{
				"Add `await` before the expression. Use caution as this may impact control flow.",
				"Add `await` before the expression. Use caution as this may impact control flow.",
			},
		},
		{
			sourceText:   "async function test() {\n  return await Promise.resolve(1);\n}\n",
			optionsJson:  "",
			wantFindings: []returnAwaitFinding{{"await Promise.resolve(1)", "disallowedPromiseAwait"}},
			wantFixed:    "async function test() {\n  return Promise.resolve(1);\n}\n",
		},
		{
			sourceText:   "async function test() {\n  return await 1;\n}\n",
			optionsJson:  "\"in-try-catch\"",
			wantFindings: []returnAwaitFinding{{"await 1", "nonPromiseAwait"}},
			wantFixed:    "async function test() {\n  return 1;\n}\n",
		},
		{
			sourceText:   "const test = async () => await 1;\n",
			optionsJson:  "\"in-try-catch\"",
			wantFindings: []returnAwaitFinding{{"await 1", "nonPromiseAwait"}},
			wantFixed:    "const test = async () => 1;\n",
		},
		{
			sourceText:   "const test = async () => await Promise.resolve(1);\n",
			optionsJson:  "\"in-try-catch\"",
			wantFindings: []returnAwaitFinding{{"await Promise.resolve(1)", "disallowedPromiseAwait"}},
			wantFixed:    "const test = async () => Promise.resolve(1);\n",
		},
		{
			sourceText:   "async function test() {\n  return await Promise.resolve(1);\n}\n",
			optionsJson:  "\"in-try-catch\"",
			wantFindings: []returnAwaitFinding{{"await Promise.resolve(1)", "disallowedPromiseAwait"}},
			wantFixed:    "async function test() {\n  return Promise.resolve(1);\n}\n",
		},
		{
			sourceText:   "async function test() {\n  return await 1;\n}\n",
			optionsJson:  "\"never\"",
			wantFindings: []returnAwaitFinding{{"await 1", "nonPromiseAwait"}},
			wantFixed:    "async function test() {\n  return 1;\n}\n",
		},
		{
			sourceText:  "async function test() {\n  try {\n    return await Promise.resolve(1);\n  } catch (e) {\n    return await Promise.resolve(2);\n  } finally {\n    console.log('cleanup');\n  }\n}\n",
			optionsJson: "\"never\"",
			wantFindings: []returnAwaitFinding{
				{"await Promise.resolve(1)", "disallowedPromiseAwait"},
				{"await Promise.resolve(2)", "disallowedPromiseAwait"},
			},
			wantSuggestions: []string{
				"Remove `await` before the expression. Use caution as this may impact control flow.",
				"Remove `await` before the expression. Use caution as this may impact control flow.",
			},
		},
		{
			sourceText:   "async function test() {\n  return await Promise.resolve(1);\n}\n",
			optionsJson:  "\"never\"",
			wantFindings: []returnAwaitFinding{{"await Promise.resolve(1)", "disallowedPromiseAwait"}},
			wantFixed:    "async function test() {\n  return Promise.resolve(1);\n}\n",
		},
		{
			sourceText:   "async function test() {\n  return await 1;\n}\n",
			optionsJson:  "\"always\"",
			wantFindings: []returnAwaitFinding{{"await 1", "nonPromiseAwait"}},
			wantFixed:    "async function test() {\n  return 1;\n}\n",
		},
		{
			sourceText:   "async function test() {\n  return Promise.resolve(1);\n}\n",
			optionsJson:  "\"always\"",
			wantFindings: []returnAwaitFinding{{"Promise.resolve(1)", "requiredPromiseAwait"}},
			wantFixed:    "async function test() {\n  return await Promise.resolve(1);\n}\n",
		},
		{
			sourceText:   "const test = async () => Promise.resolve(1);\n",
			optionsJson:  "\"always\"",
			wantFindings: []returnAwaitFinding{{"Promise.resolve(1)", "requiredPromiseAwait"}},
			wantFixed:    "const test = async () => await Promise.resolve(1);\n",
		},
		{
			sourceText:   "async function foo() {}\nasync function bar() {}\nasync function baz() {}\nasync function qux() {}\nasync function buzz() {\n  return (await foo()) ? bar() : baz();\n}\n",
			optionsJson:  "\"always\"",
			wantFindings: []returnAwaitFinding{{"bar()", "requiredPromiseAwait"}, {"baz()", "requiredPromiseAwait"}},
			wantFixed:    "async function foo() {}\nasync function bar() {}\nasync function baz() {}\nasync function qux() {}\nasync function buzz() {\n  return (await foo()) ? await bar() : await baz();\n}\n",
		},
		{
			sourceText:  "async function foo() {}\nasync function bar() {}\nasync function baz() {}\nasync function qux() {}\nasync function buzz() {\n  return (await foo())\n    ? (\n      bar ? bar() : baz()\n    ) : baz ? baz() : bar();\n}\n",
			optionsJson: "\"always\"",
			wantFindings: []returnAwaitFinding{
				{"bar()", "requiredPromiseAwait"},
				{"baz()", "requiredPromiseAwait"},
				{"baz()", "requiredPromiseAwait"},
				{"bar()", "requiredPromiseAwait"},
			},
			wantFixed: "async function foo() {}\nasync function bar() {}\nasync function baz() {}\nasync function qux() {}\nasync function buzz() {\n  return (await foo())\n    ? (\n      bar ? await bar() : await baz()\n    ) : baz ? await baz() : await bar();\n}\n",
		},
		{
			sourceText:   "async function foo() {}\nasync function bar() {}\nasync function buzz() {\n  return (await foo()) ? await 1 : bar();\n}\n",
			optionsJson:  "\"always\"",
			wantFindings: []returnAwaitFinding{{"await 1", "nonPromiseAwait"}, {"bar()", "requiredPromiseAwait"}},
			wantFixed:    "async function foo() {}\nasync function bar() {}\nasync function buzz() {\n  return (await foo()) ? 1 : await bar();\n}\n",
		},
		{
			sourceText:   "async function foo() {}\nasync function bar() {}\nasync function baz() {}\nconst buzz = async () => ((await foo()) ? bar() : baz());\n",
			optionsJson:  "\"always\"",
			wantFindings: []returnAwaitFinding{{"bar()", "requiredPromiseAwait"}, {"baz()", "requiredPromiseAwait"}},
			wantFixed:    "async function foo() {}\nasync function bar() {}\nasync function baz() {}\nconst buzz = async () => ((await foo()) ? await bar() : await baz());\n",
		},
		{
			sourceText:   "async function foo() {}\nasync function bar() {}\nconst buzz = async () => ((await foo()) ? await 1 : bar());\n",
			optionsJson:  "\"always\"",
			wantFindings: []returnAwaitFinding{{"await 1", "nonPromiseAwait"}, {"bar()", "requiredPromiseAwait"}},
			wantFixed:    "async function foo() {}\nasync function bar() {}\nconst buzz = async () => ((await foo()) ? 1 : await bar());\n",
		},
		{
			sourceText:   "async function test<T>(): Promise<T> {\n  const res = await fetch('...');\n  try {\n    return res.json() as Promise<T>;\n  } catch (err) {\n    throw Error('Request Failed.');\n  }\n}\n",
			optionsJson:  "",
			wantFindings: []returnAwaitFinding{{"res.json() as Promise<T>", "requiredPromiseAwait"}},
			wantSuggestions: []string{
				"Add `await` before the expression. Use caution as this may impact control flow.",
			},
		},
		{
			sourceText:   "async function test() {\n  try {\n    const callback1 = function () {};\n    const callback2 = async function () {};\n    function callback3() {}\n    async function callback4() {}\n    const callback5 = () => {};\n    const callback6 = async () => {};\n    return Promise.resolve('try');\n  } finally {\n    return Promise.resolve('finally');\n  }\n}\n",
			optionsJson:  "",
			wantFindings: []returnAwaitFinding{{"Promise.resolve('try')", "requiredPromiseAwait"}},
			wantSuggestions: []string{
				"Add `await` before the expression. Use caution as this may impact control flow.",
			},
		},
		{
			sourceText:   "async function bar() {}\nasync function foo() {\n  try {\n    return undefined || bar();\n  } catch {}\n}\n",
			optionsJson:  "",
			wantFindings: []returnAwaitFinding{{"undefined || bar()", "requiredPromiseAwait"}},
			wantSuggestions: []string{
				"Add `await` before the expression. Use caution as this may impact control flow.",
			},
		},
		{
			sourceText:   "async function bar() {}\nasync function foo() {\n  try {\n    return bar() || undefined || bar();\n  } catch {}\n}\n",
			optionsJson:  "",
			wantFindings: []returnAwaitFinding{{"bar() || undefined || bar()", "requiredPromiseAwait"}},
			wantSuggestions: []string{
				"Add `await` before the expression. Use caution as this may impact control flow.",
			},
		},
		{
			sourceText:   "async function bar() {}\nasync function func1() {\n  try {\n    return null ?? bar();\n  } catch {}\n}\n",
			optionsJson:  "",
			wantFindings: []returnAwaitFinding{{"null ?? bar()", "requiredPromiseAwait"}},
			wantSuggestions: []string{
				"Add `await` before the expression. Use caution as this may impact control flow.",
			},
		},
		{
			sourceText:   "async function bar() {}\nasync function func2() {\n  try {\n    return 1 && bar();\n  } catch {}\n}\n",
			optionsJson:  "",
			wantFindings: []returnAwaitFinding{{"1 && bar()", "requiredPromiseAwait"}},
			wantSuggestions: []string{
				"Add `await` before the expression. Use caution as this may impact control flow.",
			},
		},
		{
			sourceText:   "const foo = {\n  bar: async function () {},\n};\nasync function func3() {\n  try {\n    return foo.bar();\n  } catch {}\n}\n",
			optionsJson:  "",
			wantFindings: []returnAwaitFinding{{"foo.bar()", "requiredPromiseAwait"}},
			wantSuggestions: []string{
				"Add `await` before the expression. Use caution as this may impact control flow.",
			},
		},
		{
			sourceText:   "class X {\n  async bar() {\n    return;\n  }\n  async func2() {\n    try {\n      return this.bar();\n    } catch {}\n  }\n}\n",
			optionsJson:  "",
			wantFindings: []returnAwaitFinding{{"this.bar()", "requiredPromiseAwait"}},
			wantSuggestions: []string{
				"Add `await` before the expression. Use caution as this may impact control flow.",
			},
		},
		{
			sourceText:   "async function test() {\n  const res = await Promise.resolve('{}');\n  try {\n    async function nested() {\n      return Promise.resolve('ok');\n    }\n    return await nested();\n  } catch (error) {\n    return await Promise.resolve('error');\n  }\n}\n",
			optionsJson:  "",
			wantFindings: []returnAwaitFinding{{"await Promise.resolve('error')", "disallowedPromiseAwait"}},
			wantFixed:    "async function test() {\n  const res = await Promise.resolve('{}');\n  try {\n    async function nested() {\n      return Promise.resolve('ok');\n    }\n    return await nested();\n  } catch (error) {\n    return Promise.resolve('error');\n  }\n}\n",
		},
		{
			sourceText:   "async function f() {\n  try {\n    try {\n    } finally {\n      // affects error handling of outer catch\n      return Promise.reject();\n    }\n  } catch {}\n}\n",
			optionsJson:  "",
			wantFindings: []returnAwaitFinding{{"Promise.reject()", "requiredPromiseAwait"}},
			wantSuggestions: []string{
				"Add `await` before the expression. Use caution as this may impact control flow.",
			},
		},
		{
			sourceText:   "async function f() {\n  try {\n    try {\n    } catch {\n      // affects error handling of outer catch\n      return Promise.reject();\n    }\n  } catch {}\n}\n",
			optionsJson:  "",
			wantFindings: []returnAwaitFinding{{"Promise.reject()", "requiredPromiseAwait"}},
			wantSuggestions: []string{
				"Add `await` before the expression. Use caution as this may impact control flow.",
			},
		},
		{
			sourceText:   "async function f() {\n  try {\n  } catch {\n    try {\n    } finally {\n      try {\n      } catch {\n        return Promise.reject();\n      }\n    }\n  } finally {\n  }\n}\n",
			optionsJson:  "",
			wantFindings: []returnAwaitFinding{{"Promise.reject()", "requiredPromiseAwait"}},
			wantSuggestions: []string{
				"Add `await` before the expression. Use caution as this may impact control flow.",
			},
		},
		{
			sourceText:   "declare const bleh: any;\nasync function f() {\n  if (cond) {\n    using something = bleh;\n    if (anotherCondition) {\n      return Promise.resolve(2);\n    }\n  }\n}\n",
			optionsJson:  "\"always\"",
			wantFindings: []returnAwaitFinding{{"Promise.resolve(2)", "requiredPromiseAwait"}},
			wantSuggestions: []string{
				"Add `await` before the expression. Use caution as this may impact control flow.",
			},
		},
		{
			sourceText:   "declare const bleh: any;\nasync function f() {\n  if (cond) {\n    await using something = bleh;\n    if (anotherCondition) {\n      return Promise.resolve(2);\n    }\n  }\n}\n",
			optionsJson:  "\"always\"",
			wantFindings: []returnAwaitFinding{{"Promise.resolve(2)", "requiredPromiseAwait"}},
			wantSuggestions: []string{
				"Add `await` before the expression. Use caution as this may impact control flow.",
			},
		},
		{
			sourceText:   "declare const bleh: any;\nasync function f() {\n  if (cond) {\n    using something = bleh;\n  } else if (anotherCondition) {\n    return Promise.resolve(2);\n  }\n}\n",
			optionsJson:  "\"always\"",
			wantFindings: []returnAwaitFinding{{"Promise.resolve(2)", "requiredPromiseAwait"}},
			wantFixed:    "declare const bleh: any;\nasync function f() {\n  if (cond) {\n    using something = bleh;\n  } else if (anotherCondition) {\n    return await Promise.resolve(2);\n  }\n}\n",
		},
		{
			sourceText:   "declare function asyncFn(): Promise<unknown>;\nasync function outerFunction() {\n  using _ = {\n    [Symbol.dispose]: () => {\n      console.log('dispose');\n    },\n  };\n\n  async function innerFunction() {\n    return await asyncFn();\n  }\n}\n",
			optionsJson:  "\"in-try-catch\"",
			wantFindings: []returnAwaitFinding{{"await asyncFn()", "disallowedPromiseAwait"}},
			wantFixed:    "declare function asyncFn(): Promise<unknown>;\nasync function outerFunction() {\n  using _ = {\n    [Symbol.dispose]: () => {\n      console.log('dispose');\n    },\n  };\n\n  async function innerFunction() {\n    return asyncFn();\n  }\n}\n",
		},
		{
			sourceText:   "declare function asyncFn(): Promise<unknown>;\nasync function outerFunction() {\n  using _ = {\n    [Symbol.dispose]: () => {\n      console.log('dispose');\n    },\n  };\n\n  const innerFunction = async () => await asyncFn();\n}\n",
			optionsJson:  "\"in-try-catch\"",
			wantFindings: []returnAwaitFinding{{"await asyncFn()", "disallowedPromiseAwait"}},
			wantFixed:    "declare function asyncFn(): Promise<unknown>;\nasync function outerFunction() {\n  using _ = {\n    [Symbol.dispose]: () => {\n      console.log('dispose');\n    },\n  };\n\n  const innerFunction = async () => asyncFn();\n}\n",
		},
		{
			sourceText:   "async function wrapper<T extends number>(value: T) {\n  return await value;\n}\n",
			optionsJson:  "",
			wantFindings: []returnAwaitFinding{{"await value", "nonPromiseAwait"}},
			wantFixed:    "async function wrapper<T extends number>(value: T) {\n  return value;\n}\n",
		},
		{
			sourceText:   "class C<T> {\n  async wrapper<T extends string>(value: T) {\n    return await value;\n  }\n}\n",
			optionsJson:  "",
			wantFindings: []returnAwaitFinding{{"await value", "nonPromiseAwait"}},
			wantFixed:    "class C<T> {\n  async wrapper<T extends string>(value: T) {\n    return value;\n  }\n}\n",
		},
		{
			sourceText:   "class C<R extends number> {\n  async wrapper<T extends R>(value: T) {\n    return await value;\n  }\n}\n",
			optionsJson:  "",
			wantFindings: []returnAwaitFinding{{"await value", "nonPromiseAwait"}},
			wantFixed:    "class C<R extends number> {\n  async wrapper<T extends R>(value: T) {\n    return value;\n  }\n}\n",
		},
	}
	for index, testCase := range cases {
		test.Run(returnAwaitCaseName(index), func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedWithOptions(test, ReturnAwait, returnAwaitFile,
				testCase.sourceText, returnAwaitOptionsFor(test, testCase.optionsJson))

			wantIds := make([]string, len(testCase.wantFindings))
			for position, want := range testCase.wantFindings {
				wantIds[position] = want.wantId
			}
			rule_testing.ExpectFindings(test, result, wantIds...)

			// The harness writes the fixture trimmed, so span slices and the expected rewrite are
			// against that text rather than the Go literal above.
			onDisk := strings.TrimSpace(testCase.sourceText) + "\n"
			for position, want := range testCase.wantFindings {
				diagnostic := result.Diagnostics[position]
				if gotSpan := onDisk[diagnostic.Range.Pos():diagnostic.Range.End()]; gotSpan != want.wantSpan {
					test.Fatalf("finding %d span: expected %q, got %q", position, want.wantSpan, gotSpan)
				}
				if diagnostic.Message.Description != returnAwaitMessages[want.wantId] {
					test.Fatalf("finding %d message: expected %q, got %q", position,
						returnAwaitMessages[want.wantId], diagnostic.Message.Description)
				}
			}

			if testCase.wantFixed != "" {
				rule_testing.ExpectFixedSource(test, result, strings.TrimSpace(testCase.wantFixed)+"\n")
				return
			}
			var got []string
			for _, diagnostic := range result.Diagnostics {
				if len(diagnostic.Fixes) != 0 {
					test.Fatalf("finding %q carries a fix; upstream offers only a suggestion here, and a "+
						"fix would let the linter rewrite control flow unattended", diagnostic.Message.Id)
				}
				for _, suggestion := range diagnostic.Suggestions {
					got = append(got, suggestion.Message.Description)
				}
			}
			if strings.Join(got, "\n") != strings.Join(testCase.wantSuggestions, "\n") ||
				len(got) != len(testCase.wantSuggestions) {
				test.Fatalf("expected suggestions %q, got %q", testCase.wantSuggestions, got)
			}
		})
	}
}

// TestReturnAwaitReadsARestThenParameterThroughItsElement holds how type_checking.IsCallback tells a rest parameter,
// off the `then` signature rather than off the parameter's declaration. A `then` whose one parameter is a rest of
// callbacks is a thenable, so returning one inside a try without awaiting it is reported. The same callbacks taken
// as one array parameter, or a rest of plain values, make no thenable and stay silent. A rest after a plain first
// parameter leaves that first one read as itself, a callback, so that `then` is a thenable too.
func TestReturnAwaitReadsARestThenParameterThroughItsElement(test *testing.T) {
	test.Parallel()
	for name, testCase := range map[string]struct {
		then    string
		wantIds []string
	}{
		"a rest of callbacks": {
			"then(...callbacks: Array<(value: number) => void>): void;",
			[]string{"requiredPromiseAwait"},
		},
		"an array of callbacks": {"then(callbacks: Array<(value: number) => void>): void;", nil},
		"a rest of values":      {"then(...values: number[]): void;", nil},
		"a callback before a rest": {
			"then(onFulfilled: (value: number) => void, ...more: unknown[]): void;",
			[]string{"requiredPromiseAwait"},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := "interface ThenableInterface {\n  " + testCase.then + "\n}\n" +
				"declare function make(): ThenableInterface;\n" +
				"async function run() {\n  try {\n    return make();\n  } catch {\n    return undefined;\n  }\n}\nvoid run;\n"
			result := rule_testing.RunTypedWithOptions(test, ReturnAwait, returnAwaitFile, source,
				returnAwaitOptionsFor(test, ""))
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)
		})
	}
}
