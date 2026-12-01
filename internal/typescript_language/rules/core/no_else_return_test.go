package core

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// elseReturnFile is where the fixtures pretend to live.
const elseReturnFile = "/repository/source/ElseReturn.ts"

var (
	boolTrue  = true
	boolFalse = false
)

// elseReturnOptions routes the option through the rule's own exported decoder.
//
// Building the settings struct directly would leave the decoder untested, and this rule's
// default is `true`, which is the one shape a generic decoder gets wrong: a zero-value struct
// sets allowElseIf false, and false is not a no-op here but a different judgment.
func elseReturnOptions(test *testing.T, allowElseIf *bool) NoElseReturnSettings {
	test.Helper()
	if allowElseIf == nil {
		decoded, decodeNoElseReturnOptionsError := DecodeNoElseReturnOptions(nil)
		if decodeNoElseReturnOptionsError != nil {
			test.Fatalf("the decoder refused an absent option: %v", decodeNoElseReturnOptionsError)
		}
		return decoded
	}
	raw, encodeError := json.Marshal(map[string]bool{"allowElseIf": *allowElseIf})
	if encodeError != nil {
		test.Fatalf("could not marshal the option: %v", encodeError)
	}
	decoded, decodeNoElseReturnOptionsError := DecodeNoElseReturnOptions(raw)
	if decodeNoElseReturnOptionsError != nil {
		test.Fatalf("the decoder refused %s: %v", raw, decodeNoElseReturnOptionsError)
	}
	return decoded
}

// The corpus is ESLint's own, imported from eslint/tests/lib/rules/no-else-return.js:
// 13 pass and 78 fail, with 32 fix vectors and 46 deliberate declines.
//
// 4 cases are excluded and counted rather than silently dropped: each binds the name
// arguments with let or const, which is a strict-mode parse error rather than a rule verdict.
// Measured against the installed rule, those inputs report nothing at all and the finding that
// comes back has a null rule id.
//
// Extracted by loading upstream's tester with a stubbed RuleTester and rendering these literals
// from that JSON, so nothing was retyped. The generator refuses any byte outside printable
// ASCII, emitting a non-ASCII rune as an explicit escape instead.
//
// The typed harness is used throughout because the collision check asks resolution what is in
// scope. The rule reports without a checker and declines to repair, which a fixture asserts.
func TestNoElseReturnFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		sourceText  string
		allowElseIf *bool
		findings    int
	}{
		{"function foo1() { if (true) { return x; } else { return y; } }", nil, 1},
		{"function foo2() { if (true) { var x = bar; return x; } else { var y = baz; return y; } }", nil, 1},
		{"function foo3() { if (true) return x; else return y; }", nil, 1},
		{"function foo4() { if (true) { if (false) return x; else return y; } else { return z; } }", nil, 2},
		{
			"function foo5() { if (true) { if (false) { if (true) return x; else { w = y; } } else { w = x; } } else { return z; } }",
			nil,
			1,
		},
		{
			"function foo6() { if (true) { if (false) { if (true) return x; else return y; } } else { return z; } }",
			nil,
			1,
		},
		{
			"function foo7() { if (true) { if (false) { if (true) return x; else return y; } return w; } else { return z; } }",
			nil,
			2,
		},
		{
			"function foo8() { if (true) { if (false) { if (true) return x; else return y; } else { w = x; } } else { return z; } }",
			nil,
			2,
		},
		{"function foo9() {if (x) { return true; } else if (y) { return true; } else { notAReturn(); } }", nil, 1},
		{
			"function foo9a() {if (x) { return true; } else if (y) { return true; } else { notAReturn(); } }",
			&boolFalse,
			1,
		},
		{"function foo9b() {if (x) { return true; } if (y) { return true; } else { notAReturn(); } }", &boolFalse, 1},
		{"function foo10() { if (foo) return bar; else (foo).bar(); }", nil, 1},
		{"function foo13() { if (foo) return bar; \nelse { [1, 2, 3].map(foo) } }", nil, 1},
		{"function foo14() { if (foo) return bar \nelse { baz(); } \n[1, 2, 3].map(foo) }", nil, 1},
		{"function foo17() { if (foo) return bar \nelse { baz() } \nqaz() }", nil, 1},
		{"function foo19() { if (true) { return x; } else if (false) { return y; } }", &boolFalse, 1},
		{
			"function foo20() {if (x) { return true; } else if (y) { notAReturn() } else { notAReturn(); } }",
			&boolFalse,
			1,
		},
		{
			"function foo21() { var x = true; if (x) { return x; } else if (x === false) { return false; } }",
			&boolFalse,
			1,
		},
		{"function foo() { var a; if (bar) { return true; } else { var a; } }", nil, 1},
		{"function foo() { if (bar) { var a; if (baz) { return true; } else { var a; } } }", nil, 1},
		{"function foo() { var a; if (bar) { return true; } else { var a; } }", nil, 1},
		{"function foo() { if (bar) { var a; if (baz) { return true; } else { var a; } } }", nil, 1},
		{"function foo() {let a; if (bar) { if (baz) { return true; } else { let a; } } }", nil, 1},
		{"function foo() { try {} catch (a) { if (bar) { if (baz) { return true; } else { let a; } } } }", nil, 1},
		{"function foo() { if (bar) { if (baz) { return true; } else { let a; } } a; }", nil, 1},
		{"function foo() { if (bar) { if (baz) { return true; } else { let a; } } if (quux) { var a; } }", nil, 1},
		{"function foo() { if (quux) { var a; } if (bar) { if (baz) { return true; } else { let a; } } }", nil, 1},
		{
			"function foo() { if (bar) { if (baz) { return true; } else { let a; } } if (quux) { function a(){}  } }",
			nil,
			1,
		},
		{"function foo() { if (bar) { if (baz) { return true; } else { let a; } } function a(){} }", nil, 1},
		{"if (foo) { return true; } else { let a; }", nil, 1},
		{"function foo11() { if (foo) return bar \nelse { [1, 2, 3].map(foo) } }", nil, 1},
		{"function foo12() { if (foo) return bar \nelse { baz() } \n[1, 2, 3].map(foo) }", nil, 1},
		{"function foo15() { if (foo) return bar; else { baz() } qaz() }", nil, 1},
		{"function foo16() { if (foo) return bar \nelse { baz() } qaz() }", nil, 1},
		{"function foo18() { if (foo) return function() {} \nelse [1, 2, 3].map(bar) }", nil, 1},
		{"function foo() { let a; if (bar) { return true; } else { let a; } }", nil, 1},
		{"class foo { bar() { let a; if (baz) { return true; } else { let a; } } }", nil, 1},
		{"function foo() { if (bar) { let a; if (baz) { return true; } else { let a; } } }", nil, 1},
		{"function foo() { const a = 1; if (bar) { return true; } else { let a; } }", nil, 1},
		{"function foo() { if (bar) { const a = 1; if (baz) { return true; } else { let a; } } }", nil, 1},
		{"function foo() { let a; if (bar) { return true; } else { const a = 1 } }", nil, 1},
		{"function foo() { if (bar) { let a; if (baz) { return true; } else { const a = 1; } } }", nil, 1},
		{"function foo() { class a {}; if (bar) { return true; } else { const a = 1; } }", nil, 1},
		{"function foo() { if (bar) { class a {}; if (baz) { return true; } else { const a = 1; } } }", nil, 1},
		{"function foo() { const a = 1; if (bar) { return true; } else { class a {} } }", nil, 1},
		{"function foo() { if (bar) { const a = 1; if (baz) { return true; } else { class a {} } } }", nil, 1},
		{"function foo() { var a; if (bar) { return true; } else { let a; } }", nil, 1},
		{"function foo() { if (bar) { var a; return true; } else { let a; } }", nil, 1},
		{"function foo() { if (bar) { return true; } else { let a; }  while (baz) { var a; } }", nil, 1},
		{"function foo(a) { if (bar) { return true; } else { let a; } }", nil, 1},
		{"function foo(a = 1) { if (bar) { return true; } else { let a; } }", nil, 1},
		{
			"function foo(a, b = a) { if (bar) { return true; } else { let a; }  if (bar) { return true; } else { let b; }}",
			nil,
			2,
		},
		{"function foo(...args) { if (bar) { return true; } else { let args; } }", nil, 1},
		{"function foo() { try {} catch (a) { if (bar) { return true; } else { let a; } } }", nil, 1},
		{"function foo() { try {} catch ({bar, a = 1}) { if (baz) { return true; } else { let a; } } }", nil, 1},
		{"function foo() { if (bar) { return true; } else { let a; } a; }", nil, 1},
		{"function foo() { if (bar) { return true; } else { let a; } if (baz) { a; } }", nil, 1},
		{"function foo() { if (bar) { if (baz) { return true; } else { let a; } a; } }", nil, 1},
		{"function foo() { if (bar) { if (baz) { return true; } else { let a; } if (quux) { a; } } }", nil, 1},
		{"function a() { if (foo) { return true; } else { let a; } a(); }", nil, 1},
		{"function a() { if (a) { return true; } else { let a; } }", nil, 1},
		{"function a() { if (foo) { return a; } else { let a; } }", nil, 1},
		{"function foo() { if (bar) { return true; } else { let a; } function baz() { a; } }", nil, 1},
		{"function foo() { if (bar) { if (baz) { return true; } else { let a; } (() => a) } }", nil, 1},
		{"function foo() { if (bar) { return true; } else { let a; } var a; }", nil, 1},
		{"function foo() { if (bar) { if (baz) { return true; } else { let a; } var a; } }", nil, 1},
		{"function foo() { if (bar) { if (baz) { return true; } else { let a; } var { a } = {}; } }", nil, 1},
		{"function foo() { if (bar) { if (baz) { return true; } else { let a; } if (quux) { var a; } } }", nil, 1},
		{"function foo() { if (bar) { return true; } else { let a; } function a(){} }", nil, 1},
		{"function foo() { if (baz) { if (bar) { return true; } else { let a; } function a(){} } }", nil, 1},
		{"function foo() { let a; if (bar) { return true; } else { function a(){} } }", nil, 1},
		{"function foo() { var a; if (bar) { return true; } else { function a(){} } }", nil, 1},
		{"function foo() { if (bar) { return true; } else function baz() {} };", nil, 1},
		{"let a; if (foo) { return true; } else { let a; }", nil, 1},
	}

	for _, testCase := range cases {
		test.Run(testCase.sourceText, func(test *testing.T) {
			test.Parallel()
			expected := make([]string, testCase.findings)
			for index := range expected {
				expected[index] = "unexpected"
			}
			rule_testing.ExpectFindings(test, rule_testing.RunTypedWithOptions(test, NoElseReturn,
				elseReturnFile, testCase.sourceText,
				elseReturnOptions(test, testCase.allowElseIf)), expected...)
		})
	}
}

// The clean cases.
func TestNoElseReturnStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		sourceText  string
		allowElseIf *bool
	}{
		{"function foo() { if (true) { if (false) { return x; } } else { return y; } }", nil},
		{"function foo() { if (true) { return x; } return y; }", nil},
		{"function foo() { if (true) { for (;;) { return x; } } else { return y; } }", nil},
		{"function foo() { var x = true; if (x) { return x; } else if (x === false) { return false; } }", nil},
		{"function foo() { if (true) notAReturn(); else return y; }", nil},
		{"function foo() {if (x) { notAReturn(); } else if (y) { return true; } else { notAReturn(); } }", nil},
		{"function foo() {if (x) { return true; } else if (y) { notAReturn() } else { notAReturn(); } }", nil},
		{"if (0) { if (0) {} else {} } else {}", nil},
		{
			"\n            function foo() {\n                if (foo)\n                    if (bar) return;\n                    else baz;\n                else qux;\n            }\n        ",
			nil,
		},
		{
			"\n            function foo() {\n                while (foo)\n                    if (bar) return;\n                    else baz;\n            }\n        ",
			nil,
		},
		{"function foo19() { if (true) { return x; } else if (false) { return y; } }", &boolTrue},
		{"function foo20() {if (x) { return true; } else if (y) { notAReturn() } else { notAReturn(); } }", &boolTrue},
		{"function foo21() { var x = true; if (x) { return x; } else if (x === false) { return false; } }", &boolTrue},
	}

	for _, testCase := range cases {
		test.Run(testCase.sourceText, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, rule_testing.RunTypedWithOptions(test, NoElseReturn,
				elseReturnFile, testCase.sourceText, elseReturnOptions(test, testCase.allowElseIf)))
		})
	}
}

// The fix vectors, which are upstream's own output fields.
//
// Only the 27 single-finding vectors are asserted here. The other 3 report twice, and both repairs
// retain the whole function as upstream's do, so they overlap and land one per pass: applying them
// together, as ExpectFixedSource does, is a thing no pass does. Those are the nested pairs the rule's
// doc comment records, and TestNoElseReturnNestedPairReachesEsLintsFixpoint drives one through the fix
// pass instead.
//
// The typed harness writes strings.TrimSpace(source)+newline, so the expectation is transformed
// the same way the input was rather than the rule being padded to match.
func TestNoElseReturnFixes(test *testing.T) {
	test.Parallel()

	cases := []struct {
		sourceText  string
		wantSource  string
		allowElseIf *bool
	}{
		{
			"function foo1() { if (true) { return x; } else { return y; } }",
			"function foo1() { if (true) { return x; }  return y;  }",
			nil,
		},
		{
			"function foo2() { if (true) { var x = bar; return x; } else { var y = baz; return y; } }",
			"function foo2() { if (true) { var x = bar; return x; }  var y = baz; return y;  }",
			nil,
		},
		{
			"function foo3() { if (true) return x; else return y; }",
			"function foo3() { if (true) return x; return y; }",
			nil,
		},
		{
			"function foo5() { if (true) { if (false) { if (true) return x; else { w = y; } } else { w = x; } } else { return z; } }",
			"function foo5() { if (true) { if (false) { if (true) return x;  w = y;  } else { w = x; } } else { return z; } }",
			nil,
		},
		{
			"function foo6() { if (true) { if (false) { if (true) return x; else return y; } } else { return z; } }",
			"function foo6() { if (true) { if (false) { if (true) return x; return y; } } else { return z; } }",
			nil,
		},
		{
			"function foo9() {if (x) { return true; } else if (y) { return true; } else { notAReturn(); } }",
			"function foo9() {if (x) { return true; } else if (y) { return true; }  notAReturn();  }",
			nil,
		},
		{
			"function foo9a() {if (x) { return true; } else if (y) { return true; } else { notAReturn(); } }",
			"function foo9a() {if (x) { return true; } if (y) { return true; } else { notAReturn(); } }",
			&boolFalse,
		},
		{
			"function foo9b() {if (x) { return true; } if (y) { return true; } else { notAReturn(); } }",
			"function foo9b() {if (x) { return true; } if (y) { return true; }  notAReturn();  }",
			&boolFalse,
		},
		{
			"function foo10() { if (foo) return bar; else (foo).bar(); }",
			"function foo10() { if (foo) return bar; (foo).bar(); }",
			nil,
		},
		{
			"function foo13() { if (foo) return bar; \nelse { [1, 2, 3].map(foo) } }",
			"function foo13() { if (foo) return bar; \n [1, 2, 3].map(foo)  }",
			nil,
		},
		{
			"function foo14() { if (foo) return bar \nelse { baz(); } \n[1, 2, 3].map(foo) }",
			"function foo14() { if (foo) return bar \n baz();  \n[1, 2, 3].map(foo) }",
			nil,
		},
		{
			"function foo17() { if (foo) return bar \nelse { baz() } \nqaz() }",
			"function foo17() { if (foo) return bar \n baz()  \nqaz() }",
			nil,
		},
		{
			"function foo19() { if (true) { return x; } else if (false) { return y; } }",
			"function foo19() { if (true) { return x; } if (false) { return y; } }",
			&boolFalse,
		},
		{
			"function foo20() {if (x) { return true; } else if (y) { notAReturn() } else { notAReturn(); } }",
			"function foo20() {if (x) { return true; } if (y) { notAReturn() } else { notAReturn(); } }",
			&boolFalse,
		},
		{
			"function foo21() { var x = true; if (x) { return x; } else if (x === false) { return false; } }",
			"function foo21() { var x = true; if (x) { return x; } if (x === false) { return false; } }",
			&boolFalse,
		},
		{
			"function foo() { var a; if (bar) { return true; } else { var a; } }",
			"function foo() { var a; if (bar) { return true; }  var a;  }",
			nil,
		},
		{
			"function foo() { if (bar) { var a; if (baz) { return true; } else { var a; } } }",
			"function foo() { if (bar) { var a; if (baz) { return true; }  var a;  } }",
			nil,
		},
		{
			"function foo() { var a; if (bar) { return true; } else { var a; } }",
			"function foo() { var a; if (bar) { return true; }  var a;  }",
			nil,
		},
		{
			"function foo() { if (bar) { var a; if (baz) { return true; } else { var a; } } }",
			"function foo() { if (bar) { var a; if (baz) { return true; }  var a;  } }",
			nil,
		},
		{
			"function foo() { if (bar) { if (baz) { return true; } else { let a; } } a; }",
			"function foo() { if (bar) { if (baz) { return true; }  let a;  } a; }",
			nil,
		},
		{
			"function foo() { if (bar) { if (baz) { return true; } else { let a; } } if (quux) { function a(){}  } }",
			"function foo() { if (bar) { if (baz) { return true; }  let a;  } if (quux) { function a(){}  } }",
			nil,
		},
		{"if (foo) { return true; } else { let a; }", "if (foo) { return true; }  let a; ", nil},
	}

	for _, testCase := range cases {
		test.Run(testCase.sourceText, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFixedSource(test, rule_testing.RunTypedWithOptions(test, NoElseReturn,
				elseReturnFile, testCase.sourceText, elseReturnOptions(test, testCase.allowElseIf)),
				trailingNewlineOn(testCase.wantSource))
		})
	}
}

// trailingNewlineOn transforms an upstream output the way the harness transformed the input.
//
// The typed harness writes strings.TrimSpace(contents)+newline, so a fixed-source expectation
// needs the same trailing newline. It does not need TrimSpace applied to itself, and applying it
// is wrong: upstream's unwrap of `else { let a; }` legitimately leaves a trailing space inside
// the file, and trimming the expectation reported a byte-correct repair as broken. Only the
// leading whitespace is the harness's doing, and no upstream output here carries any.
func trailingNewlineOn(want string) string {
	return strings.TrimLeft(want, " \t\n\r") + "\n"
}

// The cases upstream reports and deliberately declines to repair.
//
// 44 of upstream's 78 failing cases carry output: null, so refusing correctly is the
// larger half of this port rather than a detail of it. Three independent reasons: a name
// collision the unwrap would create, and automatic semicolon insertion at either end.
//
// Asserted as the absence of a proposal rather than through ExpectFixedSource, which refuses a
// result carrying no fixes rather than treating it as an unchanged rewrite.
func TestNoElseReturnDeclinesToFix(test *testing.T) {
	test.Parallel()

	cases := []struct {
		sourceText  string
		allowElseIf *bool
		findings    int
	}{
		{"function foo11() { if (foo) return bar \nelse { [1, 2, 3].map(foo) } }", nil, 1},
		{"function foo12() { if (foo) return bar \nelse { baz() } \n[1, 2, 3].map(foo) }", nil, 1},
		{"function foo15() { if (foo) return bar; else { baz() } qaz() }", nil, 1},
		{"function foo16() { if (foo) return bar \nelse { baz() } qaz() }", nil, 1},
		{"function foo18() { if (foo) return function() {} \nelse [1, 2, 3].map(bar) }", nil, 1},
		{"function foo() { let a; if (bar) { return true; } else { let a; } }", nil, 1},
		{"class foo { bar() { let a; if (baz) { return true; } else { let a; } } }", nil, 1},
		{"function foo() { if (bar) { let a; if (baz) { return true; } else { let a; } } }", nil, 1},
		{"function foo() { const a = 1; if (bar) { return true; } else { let a; } }", nil, 1},
		{"function foo() { if (bar) { const a = 1; if (baz) { return true; } else { let a; } } }", nil, 1},
		{"function foo() { let a; if (bar) { return true; } else { const a = 1 } }", nil, 1},
		{"function foo() { if (bar) { let a; if (baz) { return true; } else { const a = 1; } } }", nil, 1},
		{"function foo() { class a {}; if (bar) { return true; } else { const a = 1; } }", nil, 1},
		{"function foo() { if (bar) { class a {}; if (baz) { return true; } else { const a = 1; } } }", nil, 1},
		{"function foo() { const a = 1; if (bar) { return true; } else { class a {} } }", nil, 1},
		{"function foo() { if (bar) { const a = 1; if (baz) { return true; } else { class a {} } } }", nil, 1},
		{"function foo() { var a; if (bar) { return true; } else { let a; } }", nil, 1},
		{"function foo() { if (bar) { var a; return true; } else { let a; } }", nil, 1},
		{"function foo() { if (bar) { return true; } else { let a; }  while (baz) { var a; } }", nil, 1},
		{"function foo(a) { if (bar) { return true; } else { let a; } }", nil, 1},
		{"function foo(a = 1) { if (bar) { return true; } else { let a; } }", nil, 1},
		{
			"function foo(a, b = a) { if (bar) { return true; } else { let a; }  if (bar) { return true; } else { let b; }}",
			nil,
			2,
		},
		{"function foo(...args) { if (bar) { return true; } else { let args; } }", nil, 1},
		{"function foo() { try {} catch (a) { if (bar) { return true; } else { let a; } } }", nil, 1},
		{"function foo() { try {} catch ({bar, a = 1}) { if (baz) { return true; } else { let a; } } }", nil, 1},
		{"function foo() { if (bar) { return true; } else { let a; } a; }", nil, 1},
		{"function foo() { if (bar) { return true; } else { let a; } if (baz) { a; } }", nil, 1},
		{"function foo() { if (bar) { if (baz) { return true; } else { let a; } a; } }", nil, 1},
		{"function foo() { if (bar) { if (baz) { return true; } else { let a; } if (quux) { a; } } }", nil, 1},
		{"function a() { if (foo) { return true; } else { let a; } a(); }", nil, 1},
		{"function a() { if (a) { return true; } else { let a; } }", nil, 1},
		{"function a() { if (foo) { return a; } else { let a; } }", nil, 1},
		{"function foo() { if (bar) { return true; } else { let a; } function baz() { a; } }", nil, 1},
		{"function foo() { if (bar) { if (baz) { return true; } else { let a; } (() => a) } }", nil, 1},
		{"function foo() { if (bar) { return true; } else { let a; } var a; }", nil, 1},
		{"function foo() { if (bar) { if (baz) { return true; } else { let a; } var a; } }", nil, 1},
		{"function foo() { if (bar) { if (baz) { return true; } else { let a; } var { a } = {}; } }", nil, 1},
		{"function foo() { if (bar) { if (baz) { return true; } else { let a; } if (quux) { var a; } } }", nil, 1},
		{"function foo() { if (bar) { return true; } else { let a; } function a(){} }", nil, 1},
		{"function foo() { if (baz) { if (bar) { return true; } else { let a; } function a(){} } }", nil, 1},
		{"function foo() { let a; if (bar) { return true; } else { function a(){} } }", nil, 1},
		{"function foo() { var a; if (bar) { return true; } else { function a(){} } }", nil, 1},
		{"function foo() { if (bar) { return true; } else function baz() {} };", nil, 1},
		{"let a; if (foo) { return true; } else { let a; }", nil, 1},
	}

	for _, testCase := range cases {
		test.Run(testCase.sourceText, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedWithOptions(test, NoElseReturn, elseReturnFile,
				testCase.sourceText, elseReturnOptions(test, testCase.allowElseIf))
			expected := make([]string, testCase.findings)
			for index := range expected {
				expected[index] = "unexpected"
			}
			rule_testing.ExpectFindings(test, result, expected...)
			for _, diagnostic := range result.Diagnostics {
				if len(diagnostic.Fixes) != 0 {
					test.Errorf("expected no repair to be offered, got %d", len(diagnostic.Fixes))
				}
			}
		})
	}
}

// A global another script declares collides wherever its offsets fall.
//
// Only this file's declarations can be the one the unwrap moves. Comparing another file's offsets with
// this else block's range answers by coincidence, and the coincidence moves whenever that file's
// bodies are edited, so here the global's `a` is padded to sit at the else block's own offsets, which a
// range test across files takes for the declaration inside it, and repairs. The control without the
// global is repaired, so the decline is the global's.
func TestNoElseReturnDeclinesOverAGlobalAtTheElseBlocksOffsets(test *testing.T) {
	test.Parallel()

	subject := "function foo() { if (bar) { return true; } else { let a; } }"
	// The script's declaration of `a` starts where the subject's else block opens, offset for offset.
	padding := strings.Repeat("x", strings.Index(subject, "{ let a; }")-len("/**/let"))
	configuration := `{"compilerOptions": {"strict": true, "target": "ES2022", "lib": ["ES2022"], "types": []}, "include": ["*.ts"]}`
	keepConfiguration := func(string) {
		// Nothing to add. Passing a hook at all is what keeps the fixture's own tsconfig rather than the
		// harness's, which forces every file to be a module, and a module's `let` is not a global.
	}

	control := rule_testing.RunTypedFilesWithSetup(test, NoElseReturn,
		map[string]string{"tsconfig.json": configuration, "subject.ts": subject}, "subject.ts", keepConfiguration)
	rule_testing.ExpectFindings(test, control, "unexpected")
	if len(control.Diagnostics[0].Fixes) == 0 {
		test.Fatal("without the global the repair was withheld, so the case below proves nothing")
	}

	result := rule_testing.RunTypedFilesWithSetup(test, NoElseReturn, map[string]string{
		"tsconfig.json": configuration,
		"globals.ts":    "/*" + padding + "*/let a;",
		"subject.ts":    subject,
	}, "subject.ts", keepConfiguration)
	rule_testing.ExpectFindings(test, result, "unexpected")
	if len(result.Diagnostics[0].Fixes) != 0 {
		test.Errorf("a global named a was taken for the else block's own declaration and the repair offered")
	}
}

// Five fix vectors this port reports and declines to repair, where upstream repairs.
//
// One mechanism: GetSymbolsInScope answers whether a name is visible at the if statement and
// not at which scope depth it was bound, so a binding one scope out reads as colliding with an
// else block nested a block deeper. Upstream separates the two levels through eslint-scope.
//
// Declining is the safe direction and the finding still fires, so nothing is missed and only
// the automatic repair is withheld. A withheld repair costs a manual edit; a wrong one lifts a
// binding into a scope where the name is taken, which parses and means something else, and the
// fix pass's parse check structurally cannot refuse that.
//
// Recorded as reporting-without-a-fix rather than deleted, so the gap is legible and a later
// scope-depth answer turns these five green rather than leaving no trace they existed.
func TestNoElseReturnDivergesOnScopeDepth(test *testing.T) {
	test.Parallel()

	cases := []struct {
		sourceText     string
		upstreamOutput string
	}{
		{
			"function foo() {let a; if (bar) { if (baz) { return true; } else { let a; } } }",
			"function foo() {let a; if (bar) { if (baz) { return true; }  let a;  } }",
		},
		{
			"function foo() { try {} catch (a) { if (bar) { if (baz) { return true; } else { let a; } } } }",
			"function foo() { try {} catch (a) { if (bar) { if (baz) { return true; }  let a;  } } }",
		},
		{
			"function foo() { if (bar) { if (baz) { return true; } else { let a; } } if (quux) { var a; } }",
			"function foo() { if (bar) { if (baz) { return true; }  let a;  } if (quux) { var a; } }",
		},
		{
			"function foo() { if (quux) { var a; } if (bar) { if (baz) { return true; } else { let a; } } }",
			"function foo() { if (quux) { var a; } if (bar) { if (baz) { return true; }  let a;  } }",
		},
		{
			"function foo() { if (bar) { if (baz) { return true; } else { let a; } } function a(){} }",
			"function foo() { if (bar) { if (baz) { return true; }  let a;  } function a(){} }",
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.sourceText, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedWithOptions(test, NoElseReturn, elseReturnFile,
				testCase.sourceText, elseReturnOptions(test, nil))
			rule_testing.ExpectFindings(test, result, "unexpected")
			for _, diagnostic := range result.Diagnostics {
				if len(diagnostic.Fixes) != 0 {
					test.Errorf("this case is recorded as a scope-depth divergence and should carry "+
						"no repair; if it now repairs, the divergence is closed and it belongs in "+
						"TestNoElseReturnFixes with upstream's output %q", testCase.upstreamOutput)
				}
			}
		})
	}
}

// TypeScript shapes upstream's corpus cannot contain, because its corpus is JavaScript.
//
// Two rules in this tree destroyed type information this month while passing every one of upstream's
// fixture cases: no-undef-init widened eight declarations to any, and no-arrow-function-lifecycle
// dropped a return annotation. Both fixers built a replacement rather than deleting one, and both
// were correct about JavaScript.
//
// This fixer also builds a replacement, so everything living inside the replaced span has to
// survive. The span runs from the `else` keyword to the end of the else statement and the
// replacement is that block's own inner source text, carried through byte for byte rather than
// reconstructed from the tree. These cases assert that on an annotated declaration, a generic call,
// a satisfies expression, a type assertion, a definite-assignment marker and a decorator, and the
// guard was mutated to confirm they fail without it.
func TestNoElseReturnFixPreservesTypeScript(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		wantSource string
	}{
		{"a type annotation on a lifted declaration",
			"function f(): number { if (a) { return 1; } else { let b: string | undefined = c; g(b); } }",
			"function f(): number { if (a) { return 1; }  let b: string | undefined = c; g(b);  }"},
		{"a definite assignment marker",
			"function f(): number { if (a) { return 1; } else { let b!: string; g(b); } }",
			"function f(): number { if (a) { return 1; }  let b!: string; g(b);  }"},
		{"a generic call",
			"function f(): number { if (a) { return 1; } else { g<string, number>(b); } }",
			"function f(): number { if (a) { return 1; }  g<string, number>(b);  }"},
		{"a satisfies expression",
			"function f(): number { if (a) { return 1; } else { const b = c satisfies D; g(b); } }",
			"function f(): number { if (a) { return 1; }  const b = c satisfies D; g(b);  }"},
		{"a type assertion",
			"function f(): number { if (a) { return 1; } else { g(b as unknown as string); } }",
			"function f(): number { if (a) { return 1; }  g(b as unknown as string);  }"},
		{"a readonly array type",
			"function f(): number { if (a) { return 1; } else { const b: readonly string[] = c; g(b); } }",
			"function f(): number { if (a) { return 1; }  const b: readonly string[] = c; g(b);  }"},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedWithOptions(test, NoElseReturn, elseReturnFile,
				testCase.sourceText, elseReturnOptions(test, nil))
			rule_testing.ExpectFindings(test, result, "unexpected")
			rule_testing.ExpectFixedSource(test, result, trailingNewlineOn(testCase.wantSource))
		})
	}
}

// The rule reports without a checker and declines to repair.
//
// The collision question is the only thing here that needs resolution, so the plain harness leaves
// the rule able to judge but unable to prove a repair safe. Withholding rather than guessing is the
// right direction: a repair that lifts a binding into a scope where the name is taken parses and
// means something else, which the fix pass's parse check structurally cannot refuse.
func TestNoElseReturnReportsWithoutACheckerAndDeclinesToFix(test *testing.T) {
	test.Parallel()

	source := "function f() { if (a) { return 1; } else { let b = 2; g(b); } }"

	typed := rule_testing.RunTypedWithOptions(test, NoElseReturn, elseReturnFile, source,
		elseReturnOptions(test, nil))
	rule_testing.ExpectFindings(test, typed, "unexpected")
	if len(typed.Diagnostics[0].Fixes) == 0 {
		test.Error("expected the typed harness to offer a repair")
	}

	untyped := rule_testing.RunWithOptions(test, NoElseReturn, elseReturnFile, source,
		elseReturnOptions(test, nil))
	rule_testing.ExpectFindings(test, untyped, "unexpected")
	for _, diagnostic := range untyped.Diagnostics {
		if len(diagnostic.Fixes) != 0 {
			test.Errorf("expected no repair without a checker, got %d", len(diagnostic.Fixes))
		}
	}
}

// Two `else` blocks in one function, through the fix pass. When each declares `let x`, each repair is
// sound alone, and the narrow repairs landed together lifted both into one scope: two declarations of
// `x` that parse and do not compile (#sxkq7wk). Retained to the function, the first lands and the next
// pass's collision check declines the second. Where nothing collides the second lands a pass later.
// Every expectation is ESLint's installed Linter's, one pass of its SourceCodeFixer and its
// verifyAndFix.
func TestNoElseReturnLiftsOneElsePerFunctionPerPass(test *testing.T) {
	test.Parallel()
	bound := rule.Bind(NoElseReturn, rule.Given[NoElseReturnSettings]{})

	cases := []struct {
		name         string
		source       string
		wantOnePass  string
		wantFixpoint string
	}{
		{"two blocks declaring one name",
			"function pick(a, c) { if (a) { return 1; } else { let x = 1; } if (c) { return 2; } else { let x = 2; } }\n",
			"function pick(a, c) { if (a) { return 1; }  let x = 1;  if (c) { return 2; } else { let x = 2; } }\n",
			"function pick(a, c) { if (a) { return 1; }  let x = 1;  if (c) { return 2; } else { let x = 2; } }\n"},
		{"two blocks declaring nothing",
			"function pick(a, c) { if (a) { return 1; } else { log(a); } if (c) { return 2; } else { log(c); } }\n",
			"function pick(a, c) { if (a) { return 1; }  log(a);  if (c) { return 2; } else { log(c); } }\n",
			"function pick(a, c) { if (a) { return 1; }  log(a);  if (c) { return 2; }  log(c);  }\n"},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			if got := fixedInOnePass(test, testCase.source, bound); got != testCase.wantOnePass {
				test.Errorf("one pass left\n  %q\nwant\n  %q", got, testCase.wantOnePass)
			}
			if got := fixedThroughTheFixPass(test, testCase.source, bound); got != testCase.wantFixpoint {
				test.Errorf("the fixpoint is\n  %q\nwant\n  %q", got, testCase.wantFixpoint)
			}
		})
	}
}

// The composition ESLint's retained range exists for (eslint/eslint#8026): no-useless-return removes the
// `return;` and no-else-return unwraps the `else`, each sound alone, and together `work()` runs on both
// paths. Before the retained range both landed in one pass here and left exactly that.
//
// Retained, both claim the whole function and one lands per pass. ESLint lands the `return;` removal,
// first by place, and stops at `if (ready) {  } else { work(); }`, since the `else` then follows a branch
// that does not return. The fix pass breaks the same tie by rule name, so the `else` goes first here, and
// the `return;` then stands before `work();` and is not useless. Both leave a function that does what it
// did, which is what this pins.
func TestNoElseReturnAndNoUselessReturnLandOnePerPass(test *testing.T) {
	test.Parallel()
	fixed := fixedThroughTheFixPass(test, "function step(ready) { if (ready) { return; } else { work(); } }\n",
		rule.Bind(NoElseReturn, rule.Given[NoElseReturnSettings]{}),
		rule.Bind(NoUselessReturn, rule.Given[rule.NoOptions]{}))
	if want := "function step(ready) { if (ready) { return; }  work();  }\n"; fixed != want {
		test.Errorf("fixed to\n  %q\nwant\n  %q", fixed, want)
	}
}

// A nested pair, the difference the rule's doc comment records: both repairs retain the function, the
// outer `else` is reported first and lands first where ESLint lands the inner one, and the next pass
// lands the other. The one pass is ours and the fixpoint is ESLint's installed Linter's verifyAndFix.
func TestNoElseReturnNestedPairReachesEsLintsFixpoint(test *testing.T) {
	test.Parallel()
	source := "function grade(score) { if (score > 1) { if (score > 2) return 'high'; else return 'mid'; } " +
		"else { return 'low'; } }\n"
	bound := rule.Bind(NoElseReturn, rule.Given[NoElseReturnSettings]{})

	if got, want := fixedInOnePass(test, source, bound),
		"function grade(score) { if (score > 1) { if (score > 2) return 'high'; else return 'mid'; }  "+
			"return 'low';  }\n"; got != want {
		test.Errorf("one pass left\n  %q\nwant\n  %q", got, want)
	}
	if got, want := fixedThroughTheFixPass(test, source, bound),
		"function grade(score) { if (score > 1) { if (score > 2) return 'high'; return 'mid'; }  "+
			"return 'low';  }\n"; got != want {
		test.Errorf("the fixpoint is\n  %q\nwant\n  %q", got, want)
	}
}

// The finding points at the else statement, not at the if.
//
// Upstream reports the alternate. Every ExpectFindings assertion above is satisfied by a rule
// reporting the whole if statement instead, and on a fixable rule the span is what says the repair
// lands where the reader was shown.
func TestNoElseReturnPointsAtTheElse(test *testing.T) {
	test.Parallel()

	result := rule_testing.RunTypedWithOptions(test, NoElseReturn, elseReturnFile,
		"function f() { if (a) { return 1; } else { return 2; } }", elseReturnOptions(test, nil))
	rule_testing.ExpectFindings(test, result, "unexpected")

	source := result.SourceFile.Text()
	reported := source[result.Diagnostics[0].Range.Pos():result.Diagnostics[0].Range.End()]
	if reported != "{ return 2; }" {
		test.Errorf("expected the finding on the else block, pointed at %q", reported)
	}
}

// The decoder's own shapes, and the default is the dangerous one.
//
// allowElseIf defaults to `true`, so a generic decoder handing back a zero-value struct would set it
// false, and false is not a no-op here but a different judgment: it reports an `else if` after a
// returning branch, which the default deliberately allows. Upstream's corpus proves the two are
// distinct by carrying the same source in its valid list under true and its invalid list under
// false.
func TestDecodeNoElseReturnOptions(test *testing.T) {
	test.Parallel()

	test.Run("an absent option allows else if", func(test *testing.T) {
		test.Parallel()
		decoded, decodeNoElseReturnOptionsError := DecodeNoElseReturnOptions(nil)
		if decodeNoElseReturnOptionsError != nil {
			test.Fatalf("the decoder refused an absent option: %v", decodeNoElseReturnOptionsError)
		}
		if !decoded.AllowElseIf {
			test.Error("expected allowElseIf to default to true")
		}
	})

	test.Run("an empty object keeps the default", func(test *testing.T) {
		test.Parallel()
		decoded, decodeNoElseReturnOptionsError := DecodeNoElseReturnOptions(json.RawMessage(`{}`))
		if decodeNoElseReturnOptionsError != nil {
			test.Fatalf("the decoder refused an empty object: %v", decodeNoElseReturnOptionsError)
		}
		if !decoded.AllowElseIf {
			test.Error("expected allowElseIf to stay true")
		}
	})

	test.Run("an explicit false is distinguishable from absent", func(test *testing.T) {
		test.Parallel()
		decoded, decodeNoElseReturnOptionsError := DecodeNoElseReturnOptions(json.RawMessage(`{"allowElseIf":false}`))
		if decodeNoElseReturnOptionsError != nil {
			test.Fatalf("the decoder refused an explicit false: %v", decodeNoElseReturnOptionsError)
		}
		if decoded.AllowElseIf {
			test.Error("expected allowElseIf to be false")
		}
	})

	test.Run("a bare severity leaves the rule allowing else if", func(test *testing.T) {
		test.Parallel()
		// A rule configured as "error" is handed no options, which arrives at Run unconfigured
		// rather than as settings. This covers the fallback inside Run, which no decoder test
		// can reach, and it is the case the config actually uses.
		chain := "function f() { if (a) { return 1; } else if (b) { return 2; } }"
		rule_testing.ExpectClean(test, rule_testing.RunTyped(test, NoElseReturn,
			elseReturnFile, chain))
		rule_testing.ExpectFindings(test, rule_testing.RunTyped(test, NoElseReturn,
			elseReturnFile, "function f() { if (a) { return 1; } else { return 2; } }"),
			"unexpected")
	})
}

// The last-statement-only check is upstream's, including its deliberate naivety.
//
// alwaysReturns scans every statement of a branch, while naiveHasReturn looks only at the last one.
// The asymmetry is upstream's and reproducing it matters: a nested `if` counts as fully returning
// only when both of its branches end in a return, so a branch whose return is followed by anything
// stops the outer else from being reported.
//
// Written for a surviving mutant. Making naiveHasReturn scan all statements changed no fixture,
// because upstream's corpus never writes a nested if whose branch returns and then continues. The
// counts here were measured against the installed rule: the first two report once and the control
// reports twice.
func TestNoElseReturnLooksAtTheLastStatementOnly(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		findings   int
	}{
		{"a nested consequent whose return is not last",
			"function f() { if (a) { if (b) { return 1; c(); } else { return 2; } } else { return 3; } }", 1},
		{"a nested alternate whose return is not last",
			"function f() { if (a) { if (b) { return 1; } else { return 2; c(); } } else { return 3; } }", 1},
		{"the control, where both nested branches end in a return",
			"function f() { if (a) { if (b) { return 1; } else { return 2; } } else { return 3; } }", 2},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			expected := make([]string, testCase.findings)
			for index := range expected {
				expected[index] = "unexpected"
			}
			rule_testing.ExpectFindings(test, rule_testing.RunTypedWithOptions(test, NoElseReturn,
				elseReturnFile, testCase.sourceText, elseReturnOptions(test, nil)), expected...)
		})
	}
}
