package core

import (
	"testing"

	"github.com/system-inc/cohere/internal/lint/rule"
	rule_testing "github.com/system-inc/cohere/internal/lint/testing"
)

// objectShorthandFile is where the fixtures pretend to live.
const objectShorthandFile = "/repository/source/ObjectShorthand.ts"

// objectShorthandOf builds the settings a config carrying this option would decode to.
//
// The argument is the option list as JSON text, exactly the bytes the config layer hands the
// decoder, so the fixtures exercise the three-shape `anyOf` decoder rather than bypassing it.
func objectShorthandOf(optionJson string) rule.Given[ObjectShorthandSettings] {
	settings, decodeObjectShorthandOptionsError := DecodeObjectShorthandOptions([]byte(optionJson))
	if decodeObjectShorthandOptionsError != nil {
		panic(decodeObjectShorthandOptionsError)
	}
	return rule.Configured(settings)
}

// TestObjectShorthandStaysSilent carries upstream's clean cases.
func TestObjectShorthandStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		source   string
		settings rule.Given[ObjectShorthandSettings]
	}{
		{source: "var x = {y() {}}"},
		{source: "var x = {y}"},
		{source: "var x = {a: b}"},
		{source: "var x = {a: 'a'}"},
		{source: "var x = {'a': 'a'}"},
		{source: "var x = {'a': b}"},
		{source: "var x = {y(x) {}}"},
		{source: "var {x,y,z} = x"},
		{source: "var {x: {y}} = z"},
		{source: "var x = {*x() {}}"},
		{source: "var x = {x: y}"},
		{source: "var x = {x: y, y: z}"},
		{source: "var x = {x: y, y: z, z: 'z'}"},
		{source: "var x = {x() {}, y: z, l(){}}"},
		{source: "var x = {x: y, y: z, a: b}"},
		{source: "var x = {x: y, y: z, 'a': b}"},
		{source: "var x = {x: y, y() {}, z: a}"},
		{source: "var x = {[y]: y}"},
		{source: "doSomething({x: y})"},
		{source: "doSomething({'x': y})"},
		{source: "doSomething({x: 'x'})"},
		{source: "doSomething({'x': 'x'})"},
		{source: "doSomething({y() {}})"},
		{source: "doSomething({x: y, y() {}})"},
		{source: "doSomething({y() {}, z: a})"},
		{source: "!{ a: function a(){} };"},
		{source: "var x = {y: (x)=>x}"},
		{source: "doSomething({y: (x)=>x})"},
		{source: "var x = {y: (x)=>x, y: a}"},
		{source: "doSomething({x, y: (x)=>x})"},
		{source: "({ foo: x => { return; }})"},
		{source: "({ foo: (x) => { return; }})"},
		{source: "({ foo: () => { return; }})"},
		{source: "var x = {get y() {}}"},
		{source: "var x = {set y(z) {}}"},
		{source: "var x = {get y() {}, set y(z) {}}"},
		{source: "doSomething({get y() {}})"},
		{source: "doSomething({set y(z) {}})"},
		{source: "doSomething({get y() {}, set y(z) {}})"},
		{source: "var x = {[y]: y}", settings: objectShorthandOf("[\"properties\"]")},
		{source: "var x = {['y']: 'y'}", settings: objectShorthandOf("[\"properties\"]")},
		{source: "var x = {['y']: y}", settings: objectShorthandOf("[\"properties\"]")},
		{source: "var x = {[y]() {}}", settings: objectShorthandOf("[\"methods\"]")},
		{source: "var x = {[y]: function x() {}}", settings: objectShorthandOf("[\"methods\"]")},
		{source: "var x = {[y]: y}", settings: objectShorthandOf("[\"methods\"]")},
		{source: "var x = {y() {}}", settings: objectShorthandOf("[\"methods\"]")},
		{source: "var x = {x, y() {}, a:b}", settings: objectShorthandOf("[\"methods\"]")},
		{source: "var x = {y}", settings: objectShorthandOf("[\"properties\"]")},
		{source: "var x = {y: {b}}", settings: objectShorthandOf("[\"properties\"]")},
		{source: "var x = {a: n, c: d, f: g}", settings: objectShorthandOf("[\"never\"]")},
		{source: "var x = {a: function(){}, b: {c: d}}", settings: objectShorthandOf("[\"never\"]")},
		{
			source:   "var x = {ConstructorFunction: function(){}, a: b}",
			settings: objectShorthandOf("[\"always\", {\"ignoreConstructors\": true}]"),
		},
		{
			source:   "var x = {_ConstructorFunction: function(){}, a: b}",
			settings: objectShorthandOf("[\"always\", {\"ignoreConstructors\": true}]"),
		},
		{
			source:   "var x = {$ConstructorFunction: function(){}, a: b}",
			settings: objectShorthandOf("[\"always\", {\"ignoreConstructors\": true}]"),
		},
		{
			source:   "var x = {__ConstructorFunction: function(){}, a: b}",
			settings: objectShorthandOf("[\"always\", {\"ignoreConstructors\": true}]"),
		},
		{
			source:   "var x = {_0ConstructorFunction: function(){}, a: b}",
			settings: objectShorthandOf("[\"always\", {\"ignoreConstructors\": true}]"),
		},
		{
			source:   "var x = {notConstructorFunction(){}, b: c}",
			settings: objectShorthandOf("[\"always\", {\"ignoreConstructors\": true}]"),
		},
		{
			source:   "var x = {ConstructorFunction: function(){}, a: b}",
			settings: objectShorthandOf("[\"methods\", {\"ignoreConstructors\": true}]"),
		},
		{
			source:   "var x = {_ConstructorFunction: function(){}, a: b}",
			settings: objectShorthandOf("[\"methods\", {\"ignoreConstructors\": true}]"),
		},
		{
			source:   "var x = {$ConstructorFunction: function(){}, a: b}",
			settings: objectShorthandOf("[\"methods\", {\"ignoreConstructors\": true}]"),
		},
		{
			source:   "var x = {__ConstructorFunction: function(){}, a: b}",
			settings: objectShorthandOf("[\"methods\", {\"ignoreConstructors\": true}]"),
		},
		{
			source:   "var x = {_0ConstructorFunction: function(){}, a: b}",
			settings: objectShorthandOf("[\"methods\", {\"ignoreConstructors\": true}]"),
		},
		{
			source:   "var x = {notConstructorFunction(){}, b: c}",
			settings: objectShorthandOf("[\"methods\", {\"ignoreConstructors\": true}]"),
		},
		{source: "var x = {ConstructorFunction: function(){}, a: b}", settings: objectShorthandOf("[\"never\"]")},
		{source: "var x = {notConstructorFunction: function(){}, b: c}", settings: objectShorthandOf("[\"never\"]")},
		{
			source:   "var x = { foo: function() {}  }",
			settings: objectShorthandOf("[\"always\", {\"methodsIgnorePattern\": \"^foo$\"}]"),
		},
		{
			source:   "var x = { foo: function() {}  }",
			settings: objectShorthandOf("[\"methods\", {\"methodsIgnorePattern\": \"^foo$\"}]"),
		},
		{
			source:   "var x = { foo: function*() {}  }",
			settings: objectShorthandOf("[\"always\", {\"methodsIgnorePattern\": \"^foo$\"}]"),
		},
		{
			source:   "var x = { foo: async function() {}  }",
			settings: objectShorthandOf("[\"always\", {\"methodsIgnorePattern\": \"^foo$\"}]"),
		},
		{source: "var x = { foo: () => { return 5; }  }", settings: objectShorthandOf(
			"[\"always\", {\"methodsIgnorePattern\": \"^foo$\", \"avoidExplicitReturnArrows\": true}]",
		)},
		{
			source:   "var x = { 'foo': function() {}  }",
			settings: objectShorthandOf("[\"always\", {\"methodsIgnorePattern\": \"^foo$\"}]"),
		},
		{
			source:   "var x = { ['foo']: function() {}  }",
			settings: objectShorthandOf("[\"always\", {\"methodsIgnorePattern\": \"^foo$\"}]"),
		},
		{
			source:   "var x = { 123: function() {}  }",
			settings: objectShorthandOf("[\"always\", {\"methodsIgnorePattern\": \"^123$\"}]"),
		},
		{
			source:   "var x = { afoob: function() {}  }",
			settings: objectShorthandOf("[\"always\", {\"methodsIgnorePattern\": \"foo\"}]"),
		},
		{
			source:   "var x = { afoob: function() {}  }",
			settings: objectShorthandOf("[\"always\", {\"methodsIgnorePattern\": \"^.foo.$\"}]"),
		},
		{
			source:   "var x = { '\U0001f44dfoo\U0001f44d': function() {}  }",
			settings: objectShorthandOf("[\"always\", {\"methodsIgnorePattern\": \"^.foo.$\"}]"),
		},
		// #7mztrdd: a pattern is read as JavaScript reads it, `new RegExp(pattern, "u")`. RE2 refuses a lookahead and a
		// lookbehind, so these did not even decode; in Node both test true on afoob. RE2's `\s` is ASCII only, while in
		// Node new RegExp("^foo\\sbar$", "u") tests true on "foo\u00a0bar".
		{
			source:   "var x = { afoob: function() {}  }",
			settings: objectShorthandOf("[\"always\", {\"methodsIgnorePattern\": \"^a(?=foob)\"}]"),
		},
		{
			source:   "var x = { afoob: function() {}  }",
			settings: objectShorthandOf("[\"always\", {\"methodsIgnorePattern\": \"(?<=a)foob$\"}]"),
		},
		{
			source:   "var x = { 'foo\u00a0bar': function() {}  }",
			settings: objectShorthandOf("[\"always\", {\"methodsIgnorePattern\": \"^foo\\\\sbar$\"}]"),
		},
		{source: "var x = {'a': function(){}}", settings: objectShorthandOf("[\"always\", {\"avoidQuotes\": true}]")},
		{
			source:   "var x = {['a']: function(){}}",
			settings: objectShorthandOf("[\"methods\", {\"avoidQuotes\": true}]"),
		},
		{source: "var x = {'y': y}", settings: objectShorthandOf("[\"properties\", {\"avoidQuotes\": true}]")},
		{source: "let {a, b} = o;", settings: objectShorthandOf("[\"never\"]")},
		{source: "var x = {foo: foo, bar: bar, ...baz}", settings: objectShorthandOf("[\"never\"]")},
		{source: "var x = {a: a, b: b}", settings: objectShorthandOf("[\"consistent\"]")},
		{source: "var x = {a: b, c: d, f: g}", settings: objectShorthandOf("[\"consistent\"]")},
		{source: "var x = {a, b}", settings: objectShorthandOf("[\"consistent\"]")},
		{source: "var x = {a, b, get test() { return 1; }}", settings: objectShorthandOf("[\"consistent\"]")},
		{source: "var x = {...bar}", settings: objectShorthandOf("[\"consistent-as-needed\"]")},
		{source: "var x = {foo, bar, ...baz}", settings: objectShorthandOf("[\"consistent\"]")},
		{source: "var x = {bar: baz, ...qux}", settings: objectShorthandOf("[\"consistent\"]")},
		{source: "var x = {...foo, bar: bar, baz: baz}", settings: objectShorthandOf("[\"consistent\"]")},
		{source: "var x = {a, b}", settings: objectShorthandOf("[\"consistent-as-needed\"]")},
		{source: "var x = {a, b, get test(){return 1;}}", settings: objectShorthandOf("[\"consistent-as-needed\"]")},
		{source: "var x = {0: 'foo'}", settings: objectShorthandOf("[\"consistent-as-needed\"]")},
		{source: "var x = {'key': 'baz'}", settings: objectShorthandOf("[\"consistent-as-needed\"]")},
		{source: "var x = {foo: 'foo'}", settings: objectShorthandOf("[\"consistent-as-needed\"]")},
		{source: "var x = {[foo]: foo}", settings: objectShorthandOf("[\"consistent-as-needed\"]")},
		{source: "var x = {foo: function foo() {}}", settings: objectShorthandOf("[\"consistent-as-needed\"]")},
		{source: "var x = {[foo]: 'foo'}", settings: objectShorthandOf("[\"consistent-as-needed\"]")},
		{source: "var x = {bar, ...baz}", settings: objectShorthandOf("[\"consistent-as-needed\"]")},
		{source: "var x = {bar: baz, ...qux}", settings: objectShorthandOf("[\"consistent-as-needed\"]")},
		{source: "var x = {...foo, bar, baz}", settings: objectShorthandOf("[\"consistent-as-needed\"]")},
		{
			source:   "({ x: () => foo })",
			settings: objectShorthandOf("[\"always\", {\"avoidExplicitReturnArrows\": false}]"),
		},
		{
			source:   "({ x: () => { return; } })",
			settings: objectShorthandOf("[\"always\", {\"avoidExplicitReturnArrows\": false}]"),
		},
		{
			source:   "({ x: () => foo })",
			settings: objectShorthandOf("[\"always\", {\"avoidExplicitReturnArrows\": true}]"),
		},
		{
			source:   "({ x() { return; } })",
			settings: objectShorthandOf("[\"always\", {\"avoidExplicitReturnArrows\": true}]"),
		},
		{
			source:   "({ x() { return; }, y() { return; } })",
			settings: objectShorthandOf("[\"always\", {\"avoidExplicitReturnArrows\": true}]"),
		},
		{
			source:   "({ x() { return; }, y: () => foo })",
			settings: objectShorthandOf("[\"always\", {\"avoidExplicitReturnArrows\": true}]"),
		},
		{
			source:   "({ x: () => foo, y() { return; } })",
			settings: objectShorthandOf("[\"always\", {\"avoidExplicitReturnArrows\": true}]"),
		},
		{
			source:   "({ x: () => { this; } })",
			settings: objectShorthandOf("[\"always\", {\"avoidExplicitReturnArrows\": true}]"),
		},
		{
			source:   "function foo() { ({ x: () => { arguments; } }) }",
			settings: objectShorthandOf("[\"always\", {\"avoidExplicitReturnArrows\": true}]"),
		},
		{
			source:   "\n                class Foo extends Bar {\n                  constructor() {\n                      var foo = { x: () => { super(); } };\n                  }\n              }\n            ",
			settings: objectShorthandOf("[\"always\", {\"avoidExplicitReturnArrows\": true}]"),
		},
		{
			source:   "\n                class Foo extends Bar {\n                    baz() {\n                        var foo = { x: () => { super.baz(); } };\n                    }\n                }\n            ",
			settings: objectShorthandOf("[\"always\", {\"avoidExplicitReturnArrows\": true}]"),
		},
		{
			source:   "\n                function foo() {\n                    var x = { x: () => { new.target; } };\n                }\n            ",
			settings: objectShorthandOf("[\"always\", {\"avoidExplicitReturnArrows\": true}]"),
		},
		{
			source:   "\n                function foo() {\n                    var x = {\n                        x: () => {\n                            var y = () => { this; };\n                        }\n                    };\n                }\n            ",
			settings: objectShorthandOf("[\"always\", {\"avoidExplicitReturnArrows\": true}]"),
		},
		{
			source:   "\n                function foo() {\n                    var x = {\n                        x: () => {\n                            var y = () => { this; };\n                            function foo() { this; }\n                        }\n                    };\n                }\n            ",
			settings: objectShorthandOf("[\"always\", {\"avoidExplicitReturnArrows\": true}]"),
		},
		{
			source:   "\n                function foo() {\n                    var x = {\n                        x: () => {\n                            return { y: () => { this; } };\n                        }\n                    };\n                }\n            ",
			settings: objectShorthandOf("[\"always\", {\"avoidExplicitReturnArrows\": true}]"),
		},
		{
			source:   "({ [foo.bar]: () => {} })",
			settings: objectShorthandOf("[\"always\", {\"ignoreConstructors\": true}]"),
		},
		{source: "({ val: /** @type {number} */ (val) })"},
		{source: "({ 'prop': /** @type {string} */ (prop) })"},
		{source: "({ val: /**\n * @type {number}\n */ (val) })"},
		{source: "({ val: /**\n  * @type {number}\n  */ (val) })"},
		{source: "({ val: /**\n   * @type {number}\n   */ (val) })"},
		{source: "({ val: /**\n\t* @type {number}\n\t*/ (val) })"},
		{source: "({ val: /**\n\t * @type {number}\n\t */ (val) })"},
		{source: "({ val: /**\n  *  @type   {number}  \n  */ (val) })"},
		{source: "({ val: /**\n *  @type   {string} myParam\n */ (val) })"},
		{source: "({ val: /**\n  *  @type   {Object} options\n  */ (val) })"},
		{source: "({ val: /**\n\t *\t@type\t{Array}\n\t */ (val) })"},
		{source: "({ val: /**\n   *\n   * @type {Function}\n   * @param {string} name\n   */ (val) })"},
	}

	for _, testCase := range cases {
		result := rule_testing.RunGiven(
			test,
			ObjectShorthand,
			objectShorthandFile,
			testCase.source,
			testCase.settings,
		)
		if len(result.Diagnostics) != 0 {
			test.Errorf("%q with %+v: expected no findings, got %d: %v",
				testCase.source, testCase.settings, len(result.Diagnostics), result.MessageIds())
			continue
		}
		rule_testing.ExpectClean(test, result)
	}
}

// TestObjectShorthandRepairKeepsSignatureAndSpacing covers repair details the corpus reaches only
// partly, and which no message id can see.
//
// This rule has seven message ids and 122 corpus `output` values, and the ids were right long
// before the repairs were: eleven defects in this port produced valid source that meant something
// else, and every one was caught by an `output` rather than by a count.
//
// The rows below are the ones the corpus under-covers. Its only generic case is written with
// arrows, so the function-expression branch's handling of `<T>` is unreached by it, and a mutation
// removing that handling survived all 262 imported fixtures. Every expectation is what the
// installed ESLint 10.8.1 rule produced.
func TestObjectShorthandRepairKeepsSignatureAndSpacing(test *testing.T) {
	test.Parallel()

	cases := []struct {
		source   string
		settings rule.Given[ObjectShorthandSettings]
		fixed    string
	}{
		{
			// A generic function expression. Upstream slices from just after `function`, so the
			// type parameters and the space both survive.
			source: "({ key: function <T>(a: T): T { return a; } });",
			fixed:  "({ key <T>(a: T): T { return a; } });",
		},
		{
			source: "({ key: async function <T>(a: T): Promise<T> { return a; } });",
			fixed:  "({ async key <T>(a: T): Promise<T> { return a; } });",
		},
		{
			// A generic arrow takes the other branch, where `<T>` sits before the parameter list
			// and the arrow token has to be dropped between them.
			source:   "({ key: <T>(a: T): T => { return a; } });",
			settings: objectShorthandOf(`["always", {"avoidExplicitReturnArrows": true}]`),
			fixed:    "({ key<T>(a: T): T { return a; } });",
		},
		{
			// A single parameter written without parentheses gains them, since a method's list
			// always has them.
			source:   "({ key: arg => { return arg; } });",
			settings: objectShorthandOf(`["always", {"avoidExplicitReturnArrows": true}]`),
			fixed:    "({ key(arg) { return arg; } });",
		},
		{
			// A parenthesised value is still the value, and the repair has to cover the
			// parenthesis or it leaves a stray `)`.
			source: "({ a: (function(){ return foo; }) });",
			fixed:  "({ a(){ return foo; } });",
		},
	}

	for _, testCase := range cases {
		result := rule_testing.RunGiven(test, ObjectShorthand, objectShorthandFile,
			testCase.source, testCase.settings)
		if len(result.Diagnostics) == 0 {
			test.Errorf("%q: expected a finding, got none", testCase.source)
			continue
		}
		rule_testing.ExpectFixedSource(test, result, testCase.fixed)
	}
}

// TestObjectShorthandIgnoresAccessors covers the two accessor guards, both of which survived a
// mutation sweep against all 262 imported fixtures.
//
// Upstream drops getters and setters twice over: `Property:exit` returns early on
// `node.kind === "get" || "set"`, and `checkConsistency` filters them out of its count with
// `canHaveShorthand` before comparing. The corpus writes accessors, but never beside the
// configuration that would reveal either guard, so deleting them changes nothing it can see.
//
// Every verdict is what the installed ESLint 10.8.1 rule answered:
//
//	{ get a() {} }            never                 clean -- an accessor has no longform to want
//	{ set a(v) {} }           never                 clean
//	{ get a() {} }            always                clean
//	{ get a() {}, b: b }      consistent            clean -- the accessor is not counted, so the
//	                                                object is all-longform rather than mixed
//	{ get a() {}, b }         consistent            clean -- likewise all-shorthand
//	{ get a() {}, b: b }      consistent-as-needed  1 -- `b: b` could be shorthand and is not
//
// Rows four and five are the ones that fail without the consistency filter: counting the accessor
// as shorthand makes each object look mixed and reports `unexpectedMix`. Row six is the control,
// confirming the object is still being judged rather than skipped entirely.
func TestObjectShorthandIgnoresAccessors(test *testing.T) {
	test.Parallel()

	cases := []struct {
		source   string
		mode     string
		findings []string
	}{
		{source: "var o = { get a() {} };", mode: `["never"]`},
		{source: "var o = { set a(v) {} };", mode: `["never"]`},
		{source: "var o = { get a() {} };", mode: `["always"]`},
		{source: "var o = { get a() {}, b: b };", mode: `["consistent"]`},
		{source: "var o = { get a() {}, b };", mode: `["consistent"]`},
		{
			source: "var o = { get a() {}, b: b };", mode: `["consistent-as-needed"]`,
			findings: []string{messageObjectShorthandExpectedAllPropertiesShorthanded.Id},
		},
	}

	for _, testCase := range cases {
		result := rule_testing.RunGiven(test, ObjectShorthand, objectShorthandFile,
			testCase.source, objectShorthandOf(testCase.mode))
		if len(result.Diagnostics) != len(testCase.findings) {
			test.Errorf("%q under %s: expected %d findings, got %d %v",
				testCase.source, testCase.mode, len(testCase.findings),
				len(result.Diagnostics), result.MessageIds())
			continue
		}
		if len(testCase.findings) > 0 {
			rule_testing.ExpectFindings(test, result, testCase.findings...)
		}
	}
}

// TestDecodeObjectShorthandOptions pins the list shapes the config layer delivers and the ones it
// must refuse, including upstream's mode-dependent flag pairing. Every fixture above passes a list
// this file wrote, so the refusals live here.
func TestDecodeObjectShorthandOptions(test *testing.T) {
	test.Parallel()

	decoded, decodeObjectShorthandOptionsError := DecodeObjectShorthandOptions(
		[]byte(`["methods", {"ignoreConstructors": true, "avoidQuotes": true}]`),
	)
	if decodeObjectShorthandOptionsError != nil {
		test.Fatalf("a legal mode and flags were refused: %v", decodeObjectShorthandOptionsError)
	}
	if decoded.Mode != ObjectShorthandMethods || !decoded.IgnoreConstructors || !decoded.AvoidQuotes {
		test.Errorf("the second element was not read: %+v", decoded)
	}

	for _, raw := range []string{
		// A bare string, which the config layer never delivers to a list rule.
		`"always"`,
		// The nested workaround spelling.
		`[["always", {"avoidQuotes": true}]]`,
		// Flags beside a mode upstream's schema gives none.
		`["never", {"avoidQuotes": true}]`,
		`["consistent-as-needed", {"ignoreConstructors": true}]`,
		// Beside properties, only avoidQuotes.
		`["properties", {"ignoreConstructors": true}]`,
		// A key outside the four, and a third element.
		`["always", {"avoidQuote": true}]`,
		`["always", {"avoidQuotes": true}, "never"]`,
		// A mode outside the six.
		`["sometimes"]`,
	} {
		if decoded, decodeObjectShorthandOptionsError := DecodeObjectShorthandOptions(
			[]byte(raw),
		); decodeObjectShorthandOptionsError == nil {
			test.Errorf("%s decoded to %+v; it must be refused", raw, decoded)
		}
	}
}
