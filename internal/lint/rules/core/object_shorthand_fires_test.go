package core

import (
	"testing"

	"github.com/system-inc/cohere/internal/lint/rule"
	rule_testing "github.com/system-inc/cohere/internal/lint/testing"
)

// The corpus is ESLint's own, taken from
// /tmp/lint-sources-fresh/eslint/tests/lib/rules/object-shorthand.js by running that file with
// RuleTester intercepted. 262 cases from one RuleTester.run call, across 20 distinct option shapes.
//
// Every expectation is what the installed ESLint 10.8.1 rule answered, driven through the Linter
// interface under `sourceType: module` with the typescript-eslint parser. The oracle reproduced all
// 262 declared verdicts and all 122 declared outputs, 16 of which are `output: null` declines.
//
// This rule has seven message ids, so the findings column carries the real id per finding rather
// than a repeated one: a rule reporting the right count under the wrong id would otherwise pass.
//
//	134 reporting cases (16 declines), 128 clean cases.
func TestObjectShorthandFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		source         string
		settings       rule.Given[ObjectShorthandSettings]
		findings       []string
		fixed          *string
		declinesRepair bool
	}{
		{
			source:         "var x = {x: x}",
			findings:       []string{messageObjectShorthandExpectedPropertyShorthand.Id},
			fixed:          pointerTo("var x = {x}"),
			declinesRepair: false,
		},
		{
			source:         "var x = {'x': x}",
			findings:       []string{messageObjectShorthandExpectedPropertyShorthand.Id},
			fixed:          pointerTo("var x = {x}"),
			declinesRepair: false,
		},
		{source: "var x = {y: y, x: x}", findings: []string{
			messageObjectShorthandExpectedPropertyShorthand.Id,
			messageObjectShorthandExpectedPropertyShorthand.Id,
		}, fixed: pointerTo("var x = {y, x}"), declinesRepair: false},
		{
			source:         "var x = {y: z, x: x, a: b}",
			findings:       []string{messageObjectShorthandExpectedPropertyShorthand.Id},
			fixed:          pointerTo("var x = {y: z, x, a: b}"),
			declinesRepair: false,
		},
		{
			source:         "var x = {y: z,\n x: x,\n a: b\n // comment \n}",
			findings:       []string{messageObjectShorthandExpectedPropertyShorthand.Id},
			fixed:          pointerTo("var x = {y: z,\n x,\n a: b\n // comment \n}"),
			declinesRepair: false,
		},
		{
			source:         "var x = {y: z,\n a: b,\n // comment \nf: function() {}}",
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("var x = {y: z,\n a: b,\n // comment \nf() {}}"),
			declinesRepair: false,
		},
		{
			source:         "var x = {a: b,\n/* comment */\ny: y\n }",
			findings:       []string{messageObjectShorthandExpectedPropertyShorthand.Id},
			fixed:          pointerTo("var x = {a: b,\n/* comment */\ny\n }"),
			declinesRepair: false,
		},
		{
			source:         "var x = {\n  a: b,\n  /* comment */\n  y: y\n}",
			findings:       []string{messageObjectShorthandExpectedPropertyShorthand.Id},
			fixed:          pointerTo("var x = {\n  a: b,\n  /* comment */\n  y\n}"),
			declinesRepair: false,
		},
		{
			source:         "var x = {\n  f: function() {\n    /* comment */\n    a(b);\n    }\n  }",
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("var x = {\n  f() {\n    /* comment */\n    a(b);\n    }\n  }"),
			declinesRepair: false,
		},
		{
			source:         "var x = {\n  [f]: function() {\n    /* comment */\n    a(b);\n    }\n  }",
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("var x = {\n  [f]() {\n    /* comment */\n    a(b);\n    }\n  }"),
			declinesRepair: false,
		},
		{
			source:         "var x = {\n  f: function*() {\n    /* comment */\n    a(b);\n    }\n  }",
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("var x = {\n  *f() {\n    /* comment */\n    a(b);\n    }\n  }"),
			declinesRepair: false,
		},
		{
			source:         "var x = {\n  f: /* comment */ function() {\n  }\n  }",
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          nil,
			declinesRepair: true,
		},
		{
			source:         "var x = {\n f /* comment */: function() {\n  }\n  }",
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          nil,
			declinesRepair: true,
		},
		{
			source:         "var x = {a: /* comment */ a}",
			findings:       []string{messageObjectShorthandExpectedPropertyShorthand.Id},
			fixed:          nil,
			declinesRepair: true,
		},
		{
			source:         "var x = {a /* comment */: a}",
			findings:       []string{messageObjectShorthandExpectedPropertyShorthand.Id},
			fixed:          nil,
			declinesRepair: true,
		},
		{
			source:         "var x = {a: (a /* comment */)}",
			findings:       []string{messageObjectShorthandExpectedPropertyShorthand.Id},
			fixed:          nil,
			declinesRepair: true,
		},
		{
			source:         "var x = {'a': /* comment */ a}",
			findings:       []string{messageObjectShorthandExpectedPropertyShorthand.Id},
			fixed:          nil,
			declinesRepair: true,
		},
		{
			source:         "var x = {'a': (a /* comment */)}",
			findings:       []string{messageObjectShorthandExpectedPropertyShorthand.Id},
			fixed:          nil,
			declinesRepair: true,
		},
		{
			source:         "var x = {'a' /* comment */: a}",
			findings:       []string{messageObjectShorthandExpectedPropertyShorthand.Id},
			fixed:          nil,
			declinesRepair: true,
		},
		{
			source:         "var x = {y: function() {}}",
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("var x = {y() {}}"),
			declinesRepair: false,
		},
		{
			source:         "var x = {y: function*() {}}",
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("var x = {*y() {}}"),
			declinesRepair: false,
		},
		{
			source:         "var x = {x: y, y: z, a: a}",
			findings:       []string{messageObjectShorthandExpectedPropertyShorthand.Id},
			fixed:          pointerTo("var x = {x: y, y: z, a}"),
			declinesRepair: false,
		},
		{
			source:         "var x = {ConstructorFunction: function(){}, a: b}",
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("var x = {ConstructorFunction(){}, a: b}"),
			declinesRepair: false,
		},
		{
			source:         "var x = {x: y, y: z, a: function(){}, b() {}}",
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("var x = {x: y, y: z, a(){}, b() {}}"),
			declinesRepair: false,
		},
		{source: "var x = {x: x, y: function() {}}", findings: []string{
			messageObjectShorthandExpectedPropertyShorthand.Id,
			messageObjectShorthandExpectedMethodShorthand.Id,
		}, fixed: pointerTo("var x = {x, y() {}}"), declinesRepair: false},
		{
			source:         "doSomething({x: x})",
			findings:       []string{messageObjectShorthandExpectedPropertyShorthand.Id},
			fixed:          pointerTo("doSomething({x})"),
			declinesRepair: false,
		},
		{
			source:         "doSomething({'x': x})",
			findings:       []string{messageObjectShorthandExpectedPropertyShorthand.Id},
			fixed:          pointerTo("doSomething({x})"),
			declinesRepair: false,
		},
		{
			source:         "doSomething({a: 'a', 'x': x})",
			findings:       []string{messageObjectShorthandExpectedPropertyShorthand.Id},
			fixed:          pointerTo("doSomething({a: 'a', x})"),
			declinesRepair: false,
		},
		{
			source:         "doSomething({y: function() {}})",
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("doSomething({y() {}})"),
			declinesRepair: false,
		},
		{
			source:         "doSomething({[y]: function() {}})",
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("doSomething({[y]() {}})"),
			declinesRepair: false,
		},
		{
			source:         "doSomething({['y']: function() {}})",
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("doSomething({['y']() {}})"),
			declinesRepair: false,
		},
		{
			source:         "({ foo: async function () {} })",
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("({ async foo () {} })"),
			declinesRepair: false,
		},
		{
			source:         "({ 'foo': async function() {} })",
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("({ async 'foo'() {} })"),
			declinesRepair: false,
		},
		{
			source:         "({ [foo]: async function() {} })",
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("({ async [foo]() {} })"),
			declinesRepair: false,
		},
		{
			source:         "({ [foo.bar]: function*() {} })",
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("({ *[foo.bar]() {} })"),
			declinesRepair: false,
		},
		{
			source:         "({ [foo   ]: function() {} })",
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("({ [foo   ]() {} })"),
			declinesRepair: false,
		},
		{
			source:         "({ [ foo ]: async function() {} })",
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("({ async [ foo ]() {} })"),
			declinesRepair: false,
		},
		{
			source:         "({ foo: function *() {} })",
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("({ *foo() {} })"),
			declinesRepair: false,
		},
		{
			source:         "({ [  foo   ]: function() {} })",
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("({ [  foo   ]() {} })"),
			declinesRepair: false,
		},
		{
			source:         "({ [  foo]: function() {} })",
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("({ [  foo]() {} })"),
			declinesRepair: false,
		},
		{
			source:         "var x = {y: function() {}}",
			settings:       objectShorthandOf("[\"methods\"]"),
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("var x = {y() {}}"),
			declinesRepair: false,
		},
		{
			source:         "var x = {x, y() {}, z: function() {}}",
			settings:       objectShorthandOf("[\"methods\"]"),
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("var x = {x, y() {}, z() {}}"),
			declinesRepair: false,
		},
		{
			source:         "var x = {ConstructorFunction: function(){}, a: b}",
			settings:       objectShorthandOf("[\"methods\"]"),
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("var x = {ConstructorFunction(){}, a: b}"),
			declinesRepair: false,
		},
		{
			source:         "var x = {[y]: function() {}}",
			settings:       objectShorthandOf("[\"methods\"]"),
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("var x = {[y]() {}}"),
			declinesRepair: false,
		},
		{
			source:         "({ [(foo)]: function() { return; } })",
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("({ [(foo)]() { return; } })"),
			declinesRepair: false,
		},
		{
			source:         "({ [(foo)]: async function() { return; } })",
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("({ async [(foo)]() { return; } })"),
			declinesRepair: false,
		},
		{
			source:         "({ [(((((((foo)))))))]: function() { return; } })",
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("({ [(((((((foo)))))))]() { return; } })"),
			declinesRepair: false,
		},
		{
			source:         "({ [(foo)]() { return; } })",
			settings:       objectShorthandOf("[\"never\"]"),
			findings:       []string{messageObjectShorthandExpectedMethodLongform.Id},
			fixed:          pointerTo("({ [(foo)]: function() { return; } })"),
			declinesRepair: false,
		},
		{
			source:         "({ async [(foo)]() { return; } })",
			settings:       objectShorthandOf("[\"never\"]"),
			findings:       []string{messageObjectShorthandExpectedMethodLongform.Id},
			fixed:          pointerTo("({ [(foo)]: async function() { return; } })"),
			declinesRepair: false,
		},
		{
			source:         "({ *[((foo))]() { return; } })",
			settings:       objectShorthandOf("[\"never\"]"),
			findings:       []string{messageObjectShorthandExpectedMethodLongform.Id},
			fixed:          pointerTo("({ [((foo))]: function*() { return; } })"),
			declinesRepair: false,
		},
		{
			source:         "({ [(((((((foo)))))))]() { return; } })",
			settings:       objectShorthandOf("[\"never\"]"),
			findings:       []string{messageObjectShorthandExpectedMethodLongform.Id},
			fixed:          pointerTo("({ [(((((((foo)))))))]: function() { return; } })"),
			declinesRepair: false,
		},
		{
			source:         "({ 'foo bar'() { return; } })",
			settings:       objectShorthandOf("[\"never\"]"),
			findings:       []string{messageObjectShorthandExpectedMethodLongform.Id},
			fixed:          pointerTo("({ 'foo bar': function() { return; } })"),
			declinesRepair: false,
		},
		{
			source:         "({ *foo() { return; } })",
			settings:       objectShorthandOf("[\"never\"]"),
			findings:       []string{messageObjectShorthandExpectedMethodLongform.Id},
			fixed:          pointerTo("({ foo: function*() { return; } })"),
			declinesRepair: false,
		},
		{
			source:         "({ async foo() { return; } })",
			settings:       objectShorthandOf("[\"never\"]"),
			findings:       []string{messageObjectShorthandExpectedMethodLongform.Id},
			fixed:          pointerTo("({ foo: async function() { return; } })"),
			declinesRepair: false,
		},
		{
			source:         "({ *['foo bar']() { return; } })",
			settings:       objectShorthandOf("[\"never\"]"),
			findings:       []string{messageObjectShorthandExpectedMethodLongform.Id},
			fixed:          pointerTo("({ ['foo bar']: function*() { return; } })"),
			declinesRepair: false,
		},
		{
			source:         "var x = {x: x}",
			settings:       objectShorthandOf("[\"properties\"]"),
			findings:       []string{messageObjectShorthandExpectedPropertyShorthand.Id},
			fixed:          pointerTo("var x = {x}"),
			declinesRepair: false,
		},
		{
			source:         "var x = {a, b, c(){}, x: x}",
			settings:       objectShorthandOf("[\"properties\"]"),
			findings:       []string{messageObjectShorthandExpectedPropertyShorthand.Id},
			fixed:          pointerTo("var x = {a, b, c(){}, x}"),
			declinesRepair: false,
		},
		{
			source:         "var x = {y() {}}",
			settings:       objectShorthandOf("[\"never\"]"),
			findings:       []string{messageObjectShorthandExpectedMethodLongform.Id},
			fixed:          pointerTo("var x = {y: function() {}}"),
			declinesRepair: false,
		},
		{
			source:         "var x = {*y() {}}",
			settings:       objectShorthandOf("[\"never\"]"),
			findings:       []string{messageObjectShorthandExpectedMethodLongform.Id},
			fixed:          pointerTo("var x = {y: function*() {}}"),
			declinesRepair: false,
		},
		{
			source:         "var x = {y}",
			settings:       objectShorthandOf("[\"never\"]"),
			findings:       []string{messageObjectShorthandExpectedPropertyLongform.Id},
			fixed:          pointerTo("var x = {y: y}"),
			declinesRepair: false,
		},
		{source: "var x = {y, a: b, *x(){}}", settings: objectShorthandOf("[\"never\"]"), findings: []string{
			messageObjectShorthandExpectedPropertyLongform.Id,
			messageObjectShorthandExpectedMethodLongform.Id,
		}, fixed: pointerTo("var x = {y: y, a: b, x: function*(){}}"), declinesRepair: false},
		{
			source:         "var x = {y: {x}}",
			settings:       objectShorthandOf("[\"never\"]"),
			findings:       []string{messageObjectShorthandExpectedPropertyLongform.Id},
			fixed:          pointerTo("var x = {y: {x: x}}"),
			declinesRepair: false,
		},
		{
			source:         "var x = {ConstructorFunction(){}, a: b}",
			settings:       objectShorthandOf("[\"never\"]"),
			findings:       []string{messageObjectShorthandExpectedMethodLongform.Id},
			fixed:          pointerTo("var x = {ConstructorFunction: function(){}, a: b}"),
			declinesRepair: false,
		},
		{
			source:         "var x = {notConstructorFunction(){}, b: c}",
			settings:       objectShorthandOf("[\"never\"]"),
			findings:       []string{messageObjectShorthandExpectedMethodLongform.Id},
			fixed:          pointerTo("var x = {notConstructorFunction: function(){}, b: c}"),
			declinesRepair: false,
		},
		{
			source:         "var x = {foo: foo, bar: baz, ...qux}",
			settings:       objectShorthandOf("[\"always\"]"),
			findings:       []string{messageObjectShorthandExpectedPropertyShorthand.Id},
			fixed:          pointerTo("var x = {foo, bar: baz, ...qux}"),
			declinesRepair: false,
		},
		{
			source:         "var x = {foo, bar: baz, ...qux}",
			settings:       objectShorthandOf("[\"never\"]"),
			findings:       []string{messageObjectShorthandExpectedPropertyLongform.Id},
			fixed:          pointerTo("var x = {foo: foo, bar: baz, ...qux}"),
			declinesRepair: false,
		},
		{
			source:         "var x = {y: function() {}}",
			settings:       objectShorthandOf("[\"methods\", {\"ignoreConstructors\": true}]"),
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("var x = {y() {}}"),
			declinesRepair: false,
		},
		{
			source:         "var x = {_y: function() {}}",
			settings:       objectShorthandOf("[\"methods\", {\"ignoreConstructors\": true}]"),
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("var x = {_y() {}}"),
			declinesRepair: false,
		},
		{
			source:         "var x = {$y: function() {}}",
			settings:       objectShorthandOf("[\"methods\", {\"ignoreConstructors\": true}]"),
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("var x = {$y() {}}"),
			declinesRepair: false,
		},
		{
			source:         "var x = {__y: function() {}}",
			settings:       objectShorthandOf("[\"methods\", {\"ignoreConstructors\": true}]"),
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("var x = {__y() {}}"),
			declinesRepair: false,
		},
		{
			source:         "var x = {_0y: function() {}}",
			settings:       objectShorthandOf("[\"methods\", {\"ignoreConstructors\": true}]"),
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("var x = {_0y() {}}"),
			declinesRepair: false,
		},
		{
			source:         "var x = { afoob: function() {} }",
			settings:       objectShorthandOf("[\"always\", {\"methodsIgnorePattern\": \"^foo$\"}]"),
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("var x = { afoob() {} }"),
			declinesRepair: false,
		},
		{
			source:         "var x = { afoob: function() {} }",
			settings:       objectShorthandOf("[\"methods\", {\"methodsIgnorePattern\": \"^foo$\"}]"),
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("var x = { afoob() {} }"),
			declinesRepair: false,
		},
		{
			source:         "var x = { 'afoob': function() {} }",
			settings:       objectShorthandOf("[\"always\", {\"methodsIgnorePattern\": \"^foo$\"}]"),
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("var x = { 'afoob'() {} }"),
			declinesRepair: false,
		},
		{
			source:         "var x = { 1234: function() {} }",
			settings:       objectShorthandOf("[\"always\", {\"methodsIgnorePattern\": \"^123$\"}]"),
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("var x = { 1234() {} }"),
			declinesRepair: false,
		},
		{
			source:         "var x = { bar: function() {} }",
			settings:       objectShorthandOf("[\"always\", {\"methodsIgnorePattern\": \"foo\"}]"),
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("var x = { bar() {} }"),
			declinesRepair: false,
		},
		{
			source:         "var x = { [foo]: function() {} }",
			settings:       objectShorthandOf("[\"always\", {\"methodsIgnorePattern\": \"foo\"}]"),
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("var x = { [foo]() {} }"),
			declinesRepair: false,
		},
		{
			source:         "var x = { foo: foo }",
			settings:       objectShorthandOf("[\"always\", {\"methodsIgnorePattern\": \"^foo$\"}]"),
			findings:       []string{messageObjectShorthandExpectedPropertyShorthand.Id},
			fixed:          pointerTo("var x = { foo }"),
			declinesRepair: false,
		},
		// #7mztrdd: controls for the JavaScript-read patterns below. In Node, new RegExp("^a(?=bar)", "u") tests false
		// on afoob and new RegExp("^foo\\sbar$", "u") tests false on "foo\u00a0baz", so the method is still reported.
		{
			source:         "var x = { afoob: function() {} }",
			settings:       objectShorthandOf("[\"always\", {\"methodsIgnorePattern\": \"^a(?=bar)\"}]"),
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("var x = { afoob() {} }"),
			declinesRepair: false,
		},
		{
			source:         "var x = { 'foo\u00a0baz': function() {} }",
			settings:       objectShorthandOf("[\"always\", {\"methodsIgnorePattern\": \"^foo\\\\sbar$\"}]"),
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("var x = { 'foo\u00a0baz'() {} }"),
			declinesRepair: false,
		},
		{
			source:         "var x = {a: a}",
			settings:       objectShorthandOf("[\"always\", {\"avoidQuotes\": true}]"),
			findings:       []string{messageObjectShorthandExpectedPropertyShorthand.Id},
			fixed:          pointerTo("var x = {a}"),
			declinesRepair: false,
		},
		{
			source:         "var x = {a: function(){}}",
			settings:       objectShorthandOf("[\"methods\", {\"avoidQuotes\": true}]"),
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("var x = {a(){}}"),
			declinesRepair: false,
		},
		{
			source:         "var x = {[a]: function(){}}",
			settings:       objectShorthandOf("[\"methods\", {\"avoidQuotes\": true}]"),
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("var x = {[a](){}}"),
			declinesRepair: false,
		},
		{
			source:         "var x = {'a'(){}}",
			settings:       objectShorthandOf("[\"always\", {\"avoidQuotes\": true}]"),
			findings:       []string{messageObjectShorthandExpectedLiteralMethodLongform.Id},
			fixed:          pointerTo("var x = {'a': function(){}}"),
			declinesRepair: false,
		},
		{
			source:         "var x = {['a'](){}}",
			settings:       objectShorthandOf("[\"methods\", {\"avoidQuotes\": true}]"),
			findings:       []string{messageObjectShorthandExpectedLiteralMethodLongform.Id},
			fixed:          pointerTo("var x = {['a']: function(){}}"),
			declinesRepair: false,
		},
		{
			source:         "var x = {a: a, b}",
			settings:       objectShorthandOf("[\"consistent\"]"),
			findings:       []string{messageObjectShorthandUnexpectedMix.Id},
			fixed:          nil,
			declinesRepair: true,
		},
		{
			source:         "var x = {b, c: d, f: g}",
			settings:       objectShorthandOf("[\"consistent\"]"),
			findings:       []string{messageObjectShorthandUnexpectedMix.Id},
			fixed:          nil,
			declinesRepair: true,
		},
		{
			source:         "var x = {foo, bar: baz, ...qux}",
			settings:       objectShorthandOf("[\"consistent\"]"),
			findings:       []string{messageObjectShorthandUnexpectedMix.Id},
			fixed:          nil,
			declinesRepair: true,
		},
		{
			source:         "var x = {a: a, b: b}",
			settings:       objectShorthandOf("[\"consistent-as-needed\"]"),
			findings:       []string{messageObjectShorthandExpectedAllPropertiesShorthanded.Id},
			fixed:          nil,
			declinesRepair: true,
		},
		{
			source:         "var x = {a, z: function z(){}}",
			settings:       objectShorthandOf("[\"consistent-as-needed\"]"),
			findings:       []string{messageObjectShorthandUnexpectedMix.Id},
			fixed:          nil,
			declinesRepair: true,
		},
		{
			source:         "var x = {foo: function() {}}",
			settings:       objectShorthandOf("[\"consistent-as-needed\"]"),
			findings:       []string{messageObjectShorthandExpectedAllPropertiesShorthanded.Id},
			fixed:          nil,
			declinesRepair: true,
		},
		{
			source:         "var x = {a: a, b: b, ...baz}",
			settings:       objectShorthandOf("[\"consistent-as-needed\"]"),
			findings:       []string{messageObjectShorthandExpectedAllPropertiesShorthanded.Id},
			fixed:          nil,
			declinesRepair: true,
		},
		{
			source:         "var x = {foo, bar: bar, ...qux}",
			settings:       objectShorthandOf("[\"consistent-as-needed\"]"),
			findings:       []string{messageObjectShorthandUnexpectedMix.Id},
			fixed:          nil,
			declinesRepair: true,
		},
		{
			source:         "({ x: (arg => { return; }) })",
			settings:       objectShorthandOf("[\"always\", {\"avoidExplicitReturnArrows\": true}]"),
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("({ x(arg) { return; } })"),
			declinesRepair: false,
		},
		{
			source:         "({ x: () => { return; } })",
			settings:       objectShorthandOf("[\"always\", {\"avoidExplicitReturnArrows\": true}]"),
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("({ x() { return; } })"),
			declinesRepair: false,
		},
		{
			source:         "({ x() { return; }, y: () => { return; } })",
			settings:       objectShorthandOf("[\"always\", {\"avoidExplicitReturnArrows\": true}]"),
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("({ x() { return; }, y() { return; } })"),
			declinesRepair: false,
		},
		{
			source:         "({ x: () => { return; }, y: () => foo })",
			settings:       objectShorthandOf("[\"always\", {\"avoidExplicitReturnArrows\": true}]"),
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("({ x() { return; }, y: () => foo })"),
			declinesRepair: false,
		},
		{
			source:   "({ x: () => { return; }, y: () => { return; } })",
			settings: objectShorthandOf("[\"always\", {\"avoidExplicitReturnArrows\": true}]"),
			findings: []string{
				messageObjectShorthandExpectedMethodShorthand.Id,
				messageObjectShorthandExpectedMethodShorthand.Id,
			},
			fixed:          pointerTo("({ x() { return; }, y() { return; } })"),
			declinesRepair: false,
		},
		{
			source:         "({ x: foo => { return; } })",
			settings:       objectShorthandOf("[\"always\", {\"avoidExplicitReturnArrows\": true}]"),
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("({ x(foo) { return; } })"),
			declinesRepair: false,
		},
		{
			source:         "({ x: (foo = 1) => { return; } })",
			settings:       objectShorthandOf("[\"always\", {\"avoidExplicitReturnArrows\": true}]"),
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("({ x(foo = 1) { return; } })"),
			declinesRepair: false,
		},
		{
			source:         "({ x: ({ foo: bar = 1 } = {}) => { return; } })",
			settings:       objectShorthandOf("[\"always\", {\"avoidExplicitReturnArrows\": true}]"),
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("({ x({ foo: bar = 1 } = {}) { return; } })"),
			declinesRepair: false,
		},
		{
			source:         "({ x: () => { function foo() { this; } } })",
			settings:       objectShorthandOf("[\"always\", {\"avoidExplicitReturnArrows\": true}]"),
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("({ x() { function foo() { this; } } })"),
			declinesRepair: false,
		},
		{
			source:         "({ x: () => { var foo = function() { arguments; } } })",
			settings:       objectShorthandOf("[\"always\", {\"avoidExplicitReturnArrows\": true}]"),
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("({ x() { var foo = function() { arguments; } } })"),
			declinesRepair: false,
		},
		{
			source:         "({ x: () => { function foo() { arguments; } } })",
			settings:       objectShorthandOf("[\"always\", {\"avoidExplicitReturnArrows\": true}]"),
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("({ x() { function foo() { arguments; } } })"),
			declinesRepair: false,
		},
		{
			source:   "\n                ({\n                    x: () => {\n                        class Foo extends Bar {\n                            constructor() {\n                                super();\n                            }\n                        }\n                    }\n                })\n            ",
			settings: objectShorthandOf("[\"always\", {\"avoidExplicitReturnArrows\": true}]"),
			findings: []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed: pointerTo(
				"\n                ({\n                    x() {\n                        class Foo extends Bar {\n                            constructor() {\n                                super();\n                            }\n                        }\n                    }\n                })\n            ",
			),
			declinesRepair: false,
		},
		{
			source:   "\n                ({\n                    x: () => {\n                        function foo() {\n                            new.target;\n                        }\n                    }\n                })\n            ",
			settings: objectShorthandOf("[\"always\", {\"avoidExplicitReturnArrows\": true}]"),
			findings: []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed: pointerTo(
				"\n                ({\n                    x() {\n                        function foo() {\n                            new.target;\n                        }\n                    }\n                })\n            ",
			),
			declinesRepair: false,
		},
		{
			source:         "({ 'foo bar': () => { return; } })",
			settings:       objectShorthandOf("[\"always\", {\"avoidExplicitReturnArrows\": true}]"),
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("({ 'foo bar'() { return; } })"),
			declinesRepair: false,
		},
		{
			source:         "({ [foo]: () => { return; } })",
			settings:       objectShorthandOf("[\"always\", {\"avoidExplicitReturnArrows\": true}]"),
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("({ [foo]() { return; } })"),
			declinesRepair: false,
		},
		{
			source:         "({ a: 1, foo: async (bar = 1) => { return; } })",
			settings:       objectShorthandOf("[\"always\", {\"avoidExplicitReturnArrows\": true}]"),
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("({ a: 1, async foo(bar = 1) { return; } })"),
			declinesRepair: false,
		},
		{
			source:         "({ [ foo ]: async bar => { return; } })",
			settings:       objectShorthandOf("[\"always\", {\"avoidExplicitReturnArrows\": true}]"),
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("({ async [ foo ](bar) { return; } })"),
			declinesRepair: false,
		},
		{
			source:         "({ key: (arg = () => {}) => {} })",
			settings:       objectShorthandOf("[\"always\", {\"avoidExplicitReturnArrows\": true}]"),
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("({ key(arg = () => {}) {} })"),
			declinesRepair: false,
		},
		{
			source:   "\n                function foo() {\n                    var x = {\n                        x: () => {\n                            this;\n                            return { y: () => { foo; } };\n                        }\n                    };\n                }\n            ",
			settings: objectShorthandOf("[\"always\", {\"avoidExplicitReturnArrows\": true}]"),
			findings: []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed: pointerTo(
				"\n                function foo() {\n                    var x = {\n                        x: () => {\n                            this;\n                            return { y() { foo; } };\n                        }\n                    };\n                }\n            ",
			),
			declinesRepair: false,
		},
		{
			source:   "\n                function foo() {\n                    var x = {\n                        x: () => {\n                            ({ y: () => { foo; } });\n                            this;\n                        }\n                    };\n                }\n            ",
			settings: objectShorthandOf("[\"always\", {\"avoidExplicitReturnArrows\": true}]"),
			findings: []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed: pointerTo(
				"\n                function foo() {\n                    var x = {\n                        x: () => {\n                            ({ y() { foo; } });\n                            this;\n                        }\n                    };\n                }\n            ",
			),
			declinesRepair: false,
		},
		{
			source:         "({ a: (function(){ return foo; }) })",
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("({ a(){ return foo; } })"),
			declinesRepair: false,
		},
		{
			source:         "({ a: (() => { return foo; }) })",
			settings:       objectShorthandOf("[\"always\", {\"avoidExplicitReturnArrows\": true}]"),
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("({ a() { return foo; } })"),
			declinesRepair: false,
		},
		{
			source:         "({ a: ((arg) => { return foo; }) })",
			settings:       objectShorthandOf("[\"always\", {\"avoidExplicitReturnArrows\": true}]"),
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("({ a(arg) { return foo; } })"),
			declinesRepair: false,
		},
		{
			source:         "({ a: ((arg, arg2) => { return foo; }) })",
			settings:       objectShorthandOf("[\"always\", {\"avoidExplicitReturnArrows\": true}]"),
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("({ a(arg, arg2) { return foo; } })"),
			declinesRepair: false,
		},
		{
			source:         "({ a: (async () => { return foo; }) })",
			settings:       objectShorthandOf("[\"always\", {\"avoidExplicitReturnArrows\": true}]"),
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("({ async a() { return foo; } })"),
			declinesRepair: false,
		},
		{
			source:         "({ a: (async (arg) => { return foo; }) })",
			settings:       objectShorthandOf("[\"always\", {\"avoidExplicitReturnArrows\": true}]"),
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("({ async a(arg) { return foo; } })"),
			declinesRepair: false,
		},
		{
			source:         "({ a: (async (arg, arg2) => { return foo; }) })",
			settings:       objectShorthandOf("[\"always\", {\"avoidExplicitReturnArrows\": true}]"),
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("({ async a(arg, arg2) { return foo; } })"),
			declinesRepair: false,
		},
		{
			source:         "({ a: async function*() {} })",
			settings:       objectShorthandOf("[\"always\"]"),
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("({ async *a() {} })"),
			declinesRepair: false,
		},
		{
			source:         "({ async* a() {} })",
			settings:       objectShorthandOf("[\"never\"]"),
			findings:       []string{messageObjectShorthandExpectedMethodLongform.Id},
			fixed:          pointerTo("({ a: async function*() {} })"),
			declinesRepair: false,
		},
		{
			source:   "const test = {\n    key: <T>(): void => { },\n    key: async <T>(): Promise<void> => { },\n\n    key: <T>(arg: T): T => { return arg },\n    key: async <T>(arg: T): Promise<T> => { return arg },\n}",
			settings: objectShorthandOf("[\"always\", {\"avoidExplicitReturnArrows\": true}]"),
			findings: []string{
				messageObjectShorthandExpectedMethodShorthand.Id,
				messageObjectShorthandExpectedMethodShorthand.Id,
				messageObjectShorthandExpectedMethodShorthand.Id,
				messageObjectShorthandExpectedMethodShorthand.Id,
			},
			fixed: pointerTo(
				"const test = {\n    key<T>(): void { },\n    async key<T>(): Promise<void> { },\n\n    key<T>(arg: T): T { return arg },\n    async key<T>(arg: T): Promise<T> { return arg },\n}",
			),
			declinesRepair: false,
		},
		{
			source:   "const test = {\n    key: (): void => {x()},\n    key: ( (): void => {x()} ),\n    key: ( (): (void) => {x()} ),\n\n    key: (arg: t): void => {x()},\n    key: ( (arg: t): void => {x()} ),\n    key: ( (arg: t): (void) => {x()} ),\n\n    key: (arg: t, arg2: t): void => {x()},\n    key: ( (arg: t, arg2: t): void => {x()} ),\n    key: ( (arg: t, arg2: t): (void) => {x()} ),\n\n    key: async (): void => {x()},\n    key: ( async (): void => {x()} ),\n    key: ( async (): (void) => {x()} ),\n\n    key: async (arg: t): void => {x()},\n    key: ( async (arg: t): void => {x()} ),\n    key: ( async (arg: t): (void) => {x()} ),\n\n    key: async (arg: t, arg2: t): void => {x()},\n    key: ( async (arg: t, arg2: t): void => {x()} ),\n    key: ( async (arg: t, arg2: t): (void) => {x()} ),\n}",
			settings: objectShorthandOf("[\"always\", {\"avoidExplicitReturnArrows\": true}]"),
			findings: []string{
				messageObjectShorthandExpectedMethodShorthand.Id,
				messageObjectShorthandExpectedMethodShorthand.Id,
				messageObjectShorthandExpectedMethodShorthand.Id,
				messageObjectShorthandExpectedMethodShorthand.Id,
				messageObjectShorthandExpectedMethodShorthand.Id,
				messageObjectShorthandExpectedMethodShorthand.Id,
				messageObjectShorthandExpectedMethodShorthand.Id,
				messageObjectShorthandExpectedMethodShorthand.Id,
				messageObjectShorthandExpectedMethodShorthand.Id,
				messageObjectShorthandExpectedMethodShorthand.Id,
				messageObjectShorthandExpectedMethodShorthand.Id,
				messageObjectShorthandExpectedMethodShorthand.Id,
				messageObjectShorthandExpectedMethodShorthand.Id,
				messageObjectShorthandExpectedMethodShorthand.Id,
				messageObjectShorthandExpectedMethodShorthand.Id,
				messageObjectShorthandExpectedMethodShorthand.Id,
				messageObjectShorthandExpectedMethodShorthand.Id,
				messageObjectShorthandExpectedMethodShorthand.Id,
			},
			fixed: pointerTo(
				"const test = {\n    key(): void {x()},\n    key(): void {x()},\n    key(): (void) {x()},\n\n    key(arg: t): void {x()},\n    key(arg: t): void {x()},\n    key(arg: t): (void) {x()},\n\n    key(arg: t, arg2: t): void {x()},\n    key(arg: t, arg2: t): void {x()},\n    key(arg: t, arg2: t): (void) {x()},\n\n    async key(): void {x()},\n    async key(): void {x()},\n    async key(): (void) {x()},\n\n    async key(arg: t): void {x()},\n    async key(arg: t): void {x()},\n    async key(arg: t): (void) {x()},\n\n    async key(arg: t, arg2: t): void {x()},\n    async key(arg: t, arg2: t): void {x()},\n    async key(arg: t, arg2: t): (void) {x()},\n}",
			),
			declinesRepair: false,
		},
		{
			source:         "({ val: /** regular comment */ (val) })",
			findings:       []string{messageObjectShorthandExpectedPropertyShorthand.Id},
			fixed:          nil,
			declinesRepair: false,
		},
		{
			source:         "({ val: /** @param {string} name */ (val) })",
			findings:       []string{messageObjectShorthandExpectedPropertyShorthand.Id},
			fixed:          nil,
			declinesRepair: false,
		},
		{
			source:         "({ val: /** @returns {number} */ (val) })",
			findings:       []string{messageObjectShorthandExpectedPropertyShorthand.Id},
			fixed:          nil,
			declinesRepair: false,
		},
		{
			source:         "({ val: /** @description some text */ (val) })",
			findings:       []string{messageObjectShorthandExpectedPropertyShorthand.Id},
			fixed:          nil,
			declinesRepair: false,
		},
		{
			source:         "({ val: /**\n * @param {string} name\n */ (val) })",
			findings:       []string{messageObjectShorthandExpectedPropertyShorthand.Id},
			fixed:          nil,
			declinesRepair: false,
		},
		{
			source:         "({ val: /**\n  * @returns {number}\n  */ (val) })",
			findings:       []string{messageObjectShorthandExpectedPropertyShorthand.Id},
			fixed:          nil,
			declinesRepair: false,
		},
		{
			source:         "({ val: /**\n   * @description some text\n   */ (val) })",
			findings:       []string{messageObjectShorthandExpectedPropertyShorthand.Id},
			fixed:          nil,
			declinesRepair: false,
		},
		{
			source:         "({ val: /**\n\t* @param {string} name\n\t*/ (val) })",
			findings:       []string{messageObjectShorthandExpectedPropertyShorthand.Id},
			fixed:          nil,
			declinesRepair: false,
		},
		{
			source:         "({ val: /**\n\t * @returns {number}\n\t */ (val) })",
			findings:       []string{messageObjectShorthandExpectedPropertyShorthand.Id},
			fixed:          nil,
			declinesRepair: false,
		},
		{
			source:         "({ val: /**\n  *  @param   {string}  name  \n  */ (val) })",
			findings:       []string{messageObjectShorthandExpectedPropertyShorthand.Id},
			fixed:          nil,
			declinesRepair: false,
		},
		{
			source:         "({ val: /**\n *  @returns   {number} result\n */ (val) })",
			findings:       []string{messageObjectShorthandExpectedPropertyShorthand.Id},
			fixed:          nil,
			declinesRepair: false,
		},
		{
			source:         "({ val: /**\n   *\n   * @param {string} name\n   * @returns {number}\n   */ (val) })",
			findings:       []string{messageObjectShorthandExpectedPropertyShorthand.Id},
			fixed:          nil,
			declinesRepair: false,
		},
	}

	for _, testCase := range cases {
		result := rule_testing.RunGiven(
			test,
			ObjectShorthand,
			objectShorthandFile,
			testCase.source,
			testCase.settings,
		)
		if len(result.Diagnostics) != len(testCase.findings) {
			test.Errorf("%q with %+v: expected %d findings, got %d %v",
				testCase.source, testCase.settings, len(testCase.findings),
				len(result.Diagnostics), result.MessageIds())
			continue
		}
		rule_testing.ExpectFindings(test, result, testCase.findings...)

		proposed := 0
		for _, diagnostic := range result.Diagnostics {
			proposed += len(diagnostic.Fixes)
		}
		switch {
		case testCase.declinesRepair:
			if proposed != 0 {
				test.Errorf("%q: upstream declines to repair this, so the rule must propose no fix, got %d",
					testCase.source, proposed)
			}
		case testCase.fixed != nil:
			// `RunWithOptions` does not trim, unlike `RunTyped`: the untyped harness hands the
			// rule the source exactly as written, so the expectation is the corpus string as-is.
			// prefer-arrow-callback needs the opposite because it is a typed rule.
			rule_testing.ExpectFixedSource(test, result, *testCase.fixed)
		}
	}
}
