package core

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// parameterReassignFile is where the fixtures pretend to live.
const parameterReassignFile = "/repository/source/ParamReassign.ts"

// decodedParameterOptions routes a fixture's options through the rule's own decoder.
//
// Building the struct directly would leave the decoder and its two regex lists untested, and the
// regex list is the one field whose wire shape has no upstream counterpart: upstream compiles a
// fresh pattern at every call and this compiles once and caches.
func decodedParameterOptions(test *testing.T, raw string) NoParameterReassignOptions {
	test.Helper()
	decoded, decodeNoParameterReassignOptionsError := DecodeNoParameterReassignOptions([]byte(raw))
	if decodeNoParameterReassignOptionsError != nil {
		test.Fatalf("decoding %s: %v", raw, decodeNoParameterReassignOptionsError)
	}
	return decoded
}

// The corpus is ESLint's own, extracted from the tester rather than retyped.
//
// Every case below is verbatim from `eslint/tests/lib/rules/no-param-reassign.js`: 40 valid and 38
// invalid. Extracted by evaluating the tester with a stubbed RuleTester, so no source string here
// was typed by hand.
//
// Each invalid row carries the message id, the rendered message text, and the byte offsets of the
// span, all measured by running the installed rule. The rendered text matters because this rule
// interpolates the parameter name into both messages, and an id assertion cannot see a message
// naming the wrong parameter -- which is exactly what a rule reporting at the anchor rather than at
// the occurrence would produce on a two-parameter function.
//
// The offsets are stated against the source as the harness writes it. `RunTyped` writes each fixture
// as the trimmed source plus a newline, and every case here is a single line with no leading
// whitespace, so the offsets are unshifted. That is checked rather than assumed: the assertion
// slices the same string it passed in and compares the reported text.
func TestNoParamReassignFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		sourceText  string
		options     rule.Given[NoParameterReassignOptions]
		messageId   string
		messageText string
		spanStart   int
		spanEnd     int
	}{
		{
			"function foo(bar) { bar = 13; }",
			rule.Given[NoParameterReassignOptions]{},
			"assignmentToFunctionParam",
			"Assignment to function parameter 'bar'.",
			20,
			23,
		},
		{
			"function foo(bar) { bar += 13; }",
			rule.Given[NoParameterReassignOptions]{},
			"assignmentToFunctionParam",
			"Assignment to function parameter 'bar'.",
			20,
			23,
		},
		{
			"function foo(bar) { (function() { bar = 13; })(); }",
			rule.Given[NoParameterReassignOptions]{},
			"assignmentToFunctionParam",
			"Assignment to function parameter 'bar'.",
			34,
			37,
		},
		{
			"function foo(bar) { ++bar; }",
			rule.Given[NoParameterReassignOptions]{},
			"assignmentToFunctionParam",
			"Assignment to function parameter 'bar'.",
			22,
			25,
		},
		{
			"function foo(bar) { bar++; }",
			rule.Given[NoParameterReassignOptions]{},
			"assignmentToFunctionParam",
			"Assignment to function parameter 'bar'.",
			20,
			23,
		},
		{
			"function foo(bar) { --bar; }",
			rule.Given[NoParameterReassignOptions]{},
			"assignmentToFunctionParam",
			"Assignment to function parameter 'bar'.",
			22,
			25,
		},
		{
			"function foo(bar) { bar--; }",
			rule.Given[NoParameterReassignOptions]{},
			"assignmentToFunctionParam",
			"Assignment to function parameter 'bar'.",
			20,
			23,
		},
		{
			"function foo({bar}) { bar = 13; }",
			rule.Given[NoParameterReassignOptions]{},
			"assignmentToFunctionParam",
			"Assignment to function parameter 'bar'.",
			22,
			25,
		},
		{
			"function foo([, {bar}]) { bar = 13; }",
			rule.Given[NoParameterReassignOptions]{},
			"assignmentToFunctionParam",
			"Assignment to function parameter 'bar'.",
			26,
			29,
		},
		{
			"function foo(bar) { ({bar} = {}); }",
			rule.Given[NoParameterReassignOptions]{},
			"assignmentToFunctionParam",
			"Assignment to function parameter 'bar'.",
			22,
			25,
		},
		{
			"function foo(bar) { ({x: [, bar = 0]} = {}); }",
			rule.Given[NoParameterReassignOptions]{},
			"assignmentToFunctionParam",
			"Assignment to function parameter 'bar'.",
			28,
			31,
		},
		{
			"function foo(bar) { for (bar in baz); }",
			rule.Given[NoParameterReassignOptions]{},
			"assignmentToFunctionParam",
			"Assignment to function parameter 'bar'.",
			25,
			28,
		},
		{
			"function foo(bar) { for (bar of baz); }",
			rule.Given[NoParameterReassignOptions]{},
			"assignmentToFunctionParam",
			"Assignment to function parameter 'bar'.",
			25,
			28,
		},
		{
			"function foo(bar) { bar.a = 0; }",
			rule.Configured(decodedParameterOptions(test, `{"props": true}`)),
			"assignmentToFunctionParamProp",
			"Assignment to property of function parameter 'bar'.",
			20,
			23,
		},
		{
			"function foo(bar) { bar.get(0).a = 0; }",
			rule.Configured(decodedParameterOptions(test, `{"props": true}`)),
			"assignmentToFunctionParamProp",
			"Assignment to property of function parameter 'bar'.",
			20,
			23,
		},
		{
			"function foo(bar) { delete bar.a; }",
			rule.Configured(decodedParameterOptions(test, `{"props": true}`)),
			"assignmentToFunctionParamProp",
			"Assignment to property of function parameter 'bar'.",
			27,
			30,
		},
		{
			"function foo(bar) { ++bar.a; }",
			rule.Configured(decodedParameterOptions(test, `{"props": true}`)),
			"assignmentToFunctionParamProp",
			"Assignment to property of function parameter 'bar'.",
			22,
			25,
		},
		{
			"function foo(bar) { for (bar.a in {}); }",
			rule.Configured(decodedParameterOptions(test, `{"props": true}`)),
			"assignmentToFunctionParamProp",
			"Assignment to property of function parameter 'bar'.",
			25,
			28,
		},
		{
			"function foo(bar) { for (bar.a of []); }",
			rule.Configured(decodedParameterOptions(test, `{"props": true}`)),
			"assignmentToFunctionParamProp",
			"Assignment to property of function parameter 'bar'.",
			25,
			28,
		},
		{
			"function foo(bar) { (bar ? bar : [])[0] = 1; }",
			rule.Configured(decodedParameterOptions(test, `{"props": true}`)),
			"assignmentToFunctionParamProp",
			"Assignment to property of function parameter 'bar'.",
			27,
			30,
		},
		{
			"function foo(bar) { [bar.a] = []; }",
			rule.Configured(decodedParameterOptions(test, `{"props": true}`)),
			"assignmentToFunctionParamProp",
			"Assignment to property of function parameter 'bar'.",
			21,
			24,
		},
		{
			"function foo(bar) { [bar.a] = []; }",
			rule.Configured(decodedParameterOptions(test, `{"props": true, "ignorePropertyModificationsFor": ["a"]}`)),
			"assignmentToFunctionParamProp",
			"Assignment to property of function parameter 'bar'.",
			21,
			24,
		},
		{
			"function foo(bar) { [bar.a] = []; }",
			rule.Configured(
				decodedParameterOptions(test, `{"props": true, "ignorePropertyModificationsForRegex": ["^a.*$"]}`),
			),
			"assignmentToFunctionParamProp",
			"Assignment to property of function parameter 'bar'.",
			21,
			24,
		},
		{
			"function foo(bar) { [bar.a] = []; }",
			rule.Configured(
				decodedParameterOptions(test, `{"props": true, "ignorePropertyModificationsForRegex": ["^B.*$"]}`),
			),
			"assignmentToFunctionParamProp",
			"Assignment to property of function parameter 'bar'.",
			21,
			24,
		},
		// #7mztrdd controls: the lookaround patterns that excuse in the silent table, on names they do not match. In
		// Node, /^(?!un)/u tests false on unsafe and /(?<=^my)Foo$/u tests false on yourFoo.
		{
			"function foo(unsafe) { unsafe.b = 0; }",
			rule.Configured(
				decodedParameterOptions(test, `{"props": true, "ignorePropertyModificationsForRegex": ["^(?!un)"]}`),
			),
			"assignmentToFunctionParamProp",
			"Assignment to property of function parameter 'unsafe'.",
			23,
			29,
		},
		{
			"function foo(yourFoo) { yourFoo.b = 0; }",
			rule.Configured(
				decodedParameterOptions(
					test,
					`{"props": true, "ignorePropertyModificationsForRegex": ["(?<=^my)Foo$"]}`,
				),
			),
			"assignmentToFunctionParamProp",
			"Assignment to property of function parameter 'yourFoo'.",
			24,
			31,
		},
		{
			"function foo(bar) { ({foo: bar.a} = {}); }",
			rule.Configured(decodedParameterOptions(test, `{"props": true}`)),
			"assignmentToFunctionParamProp",
			"Assignment to property of function parameter 'bar'.",
			27,
			30,
		},
		{
			"function foo(a) { ({a} = obj); }",
			rule.Configured(decodedParameterOptions(test, `{"props": true}`)),
			"assignmentToFunctionParam",
			"Assignment to function parameter 'a'.",
			20,
			21,
		},
		{
			"function foo(a) { ([...a] = obj); }",
			rule.Given[NoParameterReassignOptions]{},
			"assignmentToFunctionParam",
			"Assignment to function parameter 'a'.",
			23,
			24,
		},
		{
			"function foo(a) { ({...a} = obj); }",
			rule.Given[NoParameterReassignOptions]{},
			"assignmentToFunctionParam",
			"Assignment to function parameter 'a'.",
			23,
			24,
		},
		{
			"function foo(a) { ([...a.b] = obj); }",
			rule.Configured(decodedParameterOptions(test, `{"props": true}`)),
			"assignmentToFunctionParamProp",
			"Assignment to property of function parameter 'a'.",
			23,
			24,
		},
		{
			"function foo(a) { ({...a.b} = obj); }",
			rule.Configured(decodedParameterOptions(test, `{"props": true}`)),
			"assignmentToFunctionParamProp",
			"Assignment to property of function parameter 'a'.",
			23,
			24,
		},
		{
			"function foo(a) { for ({bar: a.b} in {}); }",
			rule.Configured(decodedParameterOptions(test, `{"props": true}`)),
			"assignmentToFunctionParamProp",
			"Assignment to property of function parameter 'a'.",
			29,
			30,
		},
		{
			"function foo(a) { for ([a.b] of []); }",
			rule.Configured(decodedParameterOptions(test, `{"props": true}`)),
			"assignmentToFunctionParamProp",
			"Assignment to property of function parameter 'a'.",
			24,
			25,
		},
		{
			"function foo(a) { a &&= b; }",
			rule.Given[NoParameterReassignOptions]{},
			"assignmentToFunctionParam",
			"Assignment to function parameter 'a'.",
			18,
			19,
		},
		{
			"function foo(a) { a ||= b; }",
			rule.Given[NoParameterReassignOptions]{},
			"assignmentToFunctionParam",
			"Assignment to function parameter 'a'.",
			18,
			19,
		},
		{
			"function foo(a) { a ??= b; }",
			rule.Given[NoParameterReassignOptions]{},
			"assignmentToFunctionParam",
			"Assignment to function parameter 'a'.",
			18,
			19,
		},
		{
			"function foo(a) { a.b &&= c; }",
			rule.Configured(decodedParameterOptions(test, `{"props": true}`)),
			"assignmentToFunctionParamProp",
			"Assignment to property of function parameter 'a'.",
			18,
			19,
		},
		{
			"function foo(a) { a.b.c ||= d; }",
			rule.Configured(decodedParameterOptions(test, `{"props": true}`)),
			"assignmentToFunctionParamProp",
			"Assignment to property of function parameter 'a'.",
			18,
			19,
		},
		{
			"function foo(a) { a[b] ??= c; }",
			rule.Configured(decodedParameterOptions(test, `{"props": true}`)),
			"assignmentToFunctionParamProp",
			"Assignment to property of function parameter 'a'.",
			18,
			19,
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.sourceText+" "+testCase.messageId, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedGiven(test, NoParameterReassign, parameterReassignFile,
				testCase.sourceText, testCase.options)
			rule_testing.ExpectFindings(test, result, testCase.messageId)

			finding := result.Diagnostics[0]

			// Equality on the rendered text, not `strings.Contains`. A predicate weaker than the
			// property it guards is not a guard, and the two messages here differ only by a phrase
			// in the middle, so a containment check on the parameter name passes for either one.
			if finding.Message.Description != testCase.messageText {
				test.Errorf("message %q, want %q", finding.Message.Description, testCase.messageText)
			}

			if finding.Range.Pos() != testCase.spanStart || finding.Range.End() != testCase.spanEnd {
				test.Errorf("reported [%d,%d), want [%d,%d)",
					finding.Range.Pos(), finding.Range.End(), testCase.spanStart, testCase.spanEnd)
			}

			// The span must be the occurrence's own identifier, which is the only assertion that
			// can see a finding of the right width in the wrong place.
			written := strings.TrimSpace(testCase.sourceText) + "\n"
			reported := written[finding.Range.Pos():finding.Range.End()]
			if !strings.HasSuffix(testCase.messageText, "'"+reported+"'.") {
				test.Errorf("span covers %q, which is not the name the message reports", reported)
			}
		})
	}
}

// The clean cases are the whole discrimination, and four of them are textually indistinguishable
// from failing ones: what separates them is which binding the name resolves to.
func TestNoParamReassignStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		sourceText string
		options    rule.Given[NoParameterReassignOptions]
	}{
		{"function foo(a) { var b = a; }", rule.Given[NoParameterReassignOptions]{}},
		{"function foo(a) { for (b in a); }", rule.Given[NoParameterReassignOptions]{}},
		{"function foo(a) { for (b of a); }", rule.Given[NoParameterReassignOptions]{}},
		{"function foo(a) { a.prop = 'value'; }", rule.Given[NoParameterReassignOptions]{}},
		{"function foo(a) { for (a.prop in obj); }", rule.Given[NoParameterReassignOptions]{}},
		{"function foo(a) { for (a.prop of arr); }", rule.Given[NoParameterReassignOptions]{}},
		{"function foo(a) { (function() { var a = 12; a++; })(); }", rule.Given[NoParameterReassignOptions]{}},
		{"function foo() { someGlobal = 13; }", rule.Given[NoParameterReassignOptions]{}},
		{"function foo() { someGlobal = 13; }", rule.Given[NoParameterReassignOptions]{}},
		{"function foo(a) { a.b = 0; }", rule.Given[NoParameterReassignOptions]{}},
		{"function foo(a) { delete a.b; }", rule.Given[NoParameterReassignOptions]{}},
		{"function foo(a) { ++a.b; }", rule.Given[NoParameterReassignOptions]{}},
		{"function foo(a) { [a.b] = []; }", rule.Given[NoParameterReassignOptions]{}},
		{"function foo(a) { bar(a.b).c = 0; }", rule.Configured(decodedParameterOptions(test, `{"props": true}`))},
		{"function foo(a) { data[a.b] = 0; }", rule.Configured(decodedParameterOptions(test, `{"props": true}`))},
		{"function foo(a) { +a.b; }", rule.Configured(decodedParameterOptions(test, `{"props": true}`))},
		{
			"function foo(a) { (a ? [] : [])[0] = 1; }",
			rule.Configured(decodedParameterOptions(test, `{"props": true}`)),
		},
		{
			"function foo(a) { (a.b ? [] : [])[0] = 1; }",
			rule.Configured(decodedParameterOptions(test, `{"props": true}`)),
		},
		{
			"function foo(a) { a.b = 0; }",
			rule.Configured(decodedParameterOptions(test, `{"props": true, "ignorePropertyModificationsFor": ["a"]}`)),
		},
		{
			"function foo(a) { ++a.b; }",
			rule.Configured(decodedParameterOptions(test, `{"props": true, "ignorePropertyModificationsFor": ["a"]}`)),
		},
		{
			"function foo(a) { delete a.b; }",
			rule.Configured(decodedParameterOptions(test, `{"props": true, "ignorePropertyModificationsFor": ["a"]}`)),
		},
		{
			"function foo(a) { for (a.b in obj); }",
			rule.Configured(decodedParameterOptions(test, `{"props": true, "ignorePropertyModificationsFor": ["a"]}`)),
		},
		{
			"function foo(a) { for (a.b of arr); }",
			rule.Configured(decodedParameterOptions(test, `{"props": true, "ignorePropertyModificationsFor": ["a"]}`)),
		},
		{
			"function foo(a, z) { a.b = 0; x.y = 0; }",
			rule.Configured(
				decodedParameterOptions(test, `{"props": true, "ignorePropertyModificationsFor": ["a", "x"]}`),
			),
		},
		{
			"function foo(a) { a.b.c = 0;}",
			rule.Configured(decodedParameterOptions(test, `{"props": true, "ignorePropertyModificationsFor": ["a"]}`)),
		},
		{
			"function foo(aFoo) { aFoo.b = 0; }",
			rule.Configured(
				decodedParameterOptions(test, `{"props": true, "ignorePropertyModificationsForRegex": ["^a.*$"]}`),
			),
		},
		{
			"function foo(aFoo) { ++aFoo.b; }",
			rule.Configured(
				decodedParameterOptions(test, `{"props": true, "ignorePropertyModificationsForRegex": ["^a.*$"]}`),
			),
		},
		{
			"function foo(aFoo) { delete aFoo.b; }",
			rule.Configured(
				decodedParameterOptions(test, `{"props": true, "ignorePropertyModificationsForRegex": ["^a.*$"]}`),
			),
		},
		{
			"function foo(a, z) { aFoo.b = 0; x.y = 0; }",
			rule.Configured(
				decodedParameterOptions(
					test,
					`{"props": true, "ignorePropertyModificationsForRegex": ["^a.*$", "^x.*$"]}`,
				),
			),
		},
		{
			"function foo(aFoo) { aFoo.b.c = 0;}",
			rule.Configured(
				decodedParameterOptions(test, `{"props": true, "ignorePropertyModificationsForRegex": ["^a.*$"]}`),
			),
		},
		// #7mztrdd: a pattern is read as JavaScript reads it, `new RegExp(pattern, "u")`. RE2 refuses a lookahead and a
		// lookbehind, so these were dropped and the write reported; in Node /^(?!un)/u tests true on safe and
		// /(?<=^my)Foo$/u tests true on myFoo.
		{
			"function foo(safe) { safe.b = 0; }",
			rule.Configured(
				decodedParameterOptions(test, `{"props": true, "ignorePropertyModificationsForRegex": ["^(?!un)"]}`),
			),
		},
		{
			"function foo(myFoo) { myFoo.b = 0; }",
			rule.Configured(
				decodedParameterOptions(
					test,
					`{"props": true, "ignorePropertyModificationsForRegex": ["(?<=^my)Foo$"]}`,
				),
			),
		},
		{
			"function foo(a) { ({ [a]: variable } = value) }",
			rule.Configured(decodedParameterOptions(test, `{"props": true}`)),
		},
		{"function foo(a) { ([...a.b] = obj); }", rule.Configured(decodedParameterOptions(test, `{"props": false}`))},
		{"function foo(a) { ({...a.b} = obj); }", rule.Configured(decodedParameterOptions(test, `{"props": false}`))},
		{
			"function foo(a) { for (obj[a.b] in obj); }",
			rule.Configured(decodedParameterOptions(test, `{"props": true}`)),
		},
		{
			"function foo(a) { for (obj[a.b] of arr); }",
			rule.Configured(decodedParameterOptions(test, `{"props": true}`)),
		},
		{"function foo(a) { for (bar in a.b); }", rule.Configured(decodedParameterOptions(test, `{"props": true}`))},
		{"function foo(a) { for (bar of a.b); }", rule.Configured(decodedParameterOptions(test, `{"props": true}`))},
		{
			"function foo(a) { for (bar in baz) a.b; }",
			rule.Configured(decodedParameterOptions(test, `{"props": true}`)),
		},
		{
			"function foo(a) { for (bar of baz) a.b; }",
			rule.Configured(decodedParameterOptions(test, `{"props": true}`)),
		},
		{"function foo(bar, baz) { bar.a = true; baz.b = false; }", rule.Configured(decodedParameterOptions(
			test,
			`{"props": true, "ignorePropertyModificationsForRegex": ["^(foo|bar)$"], "ignorePropertyModificationsFor": ["baz"]}`,
		))},

		// A catch binding spelled like the parameter, which is not it.
		{"function foo(a) { try {} catch (a) { a = 1; } }", rule.Given[NoParameterReassignOptions]{}},

		// A property named like the parameter, on some other object. `WritesToBinding` declines the
		// name side of a property access, and this is the shape that reaches that guard.
		{"function foo(a) { other.a = 1; }", rule.Given[NoParameterReassignOptions]{}},

		// A label and an object literal key spelled like the parameter.
		{"function foo(a) { a: for(;;) break a; }", rule.Given[NoParameterReassignOptions]{}},
		{"function foo(a) { var o = { a: 1 }; }", rule.Given[NoParameterReassignOptions]{}},

		// A parameter property on the right of an assignment, which is a read of it rather than a
		// write through it. The corpus writes every clean shape where the parameter is read to
		// decide where a write lands and never the plainer one where it is simply the value being
		// read, so a climb that forgot which side of the assignment it came up passes all 78
		// imported cases and reports all three of these. Found by a mutant; measured silent.
		{"function foo(a) { x = a.b; }", rule.Configured(decodedParameterOptions(test, `{"props": true}`))},
		{"function foo(a) { x.y = a.b; }", rule.Configured(decodedParameterOptions(test, `{"props": true}`))},
		{"function foo(a) { x += a.b; }", rule.Configured(decodedParameterOptions(test, `{"props": true}`))},
		{"function foo(a) { var x = a.b; }", rule.Configured(decodedParameterOptions(test, `{"props": true}`))},

		// `props` off is the default, so a property write is clean unless the option turns it on.
		// The corpus writes this shape under an explicit `false` and never under an absent option,
		// which is the shape the live config actually produces.
		{"function foo(a) { a.b = 0; }", rule.Given[NoParameterReassignOptions]{}},
		{"function foo(a) { ++a.b; }", rule.Given[NoParameterReassignOptions]{}},
	}

	for _, testCase := range cases {
		test.Run(testCase.sourceText, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, rule_testing.RunTypedGiven(test, NoParameterReassign,
				parameterReassignFile, testCase.sourceText, testCase.options))
		})
	}
}

// A concise arrow body, which is the one place the climb reaches a function with no statement first.
//
// Every other shape puts a statement between the expression and its function, and the statement stops
// the climb, so the function-scope half of the stop set is never asked. A concise arrow has no
// statement at all: `(a) => a.b = 1` climbs from the identifier through the property access and the
// assignment straight to the arrow. Found by a mutant that removed the whole function-scope arm and
// survived all 78 corpus cases, then reachability confirmed by walking the parse rather than argued.
//
// The silent half is the load-bearing one. `(a) => a.b` reaches the same arrow with nothing to
// report, so a stop set that never stopped would answer the same way here; what separates them is
// that without the arm the climb runs off the top of the tree, and the arm is what makes the walk
// terminate at the right boundary rather than by exhausting parents.
func TestNoParamReassignStopsAtAConciseArrowBody(test *testing.T) {
	test.Parallel()

	reporting := []struct {
		sourceText string
		messageId  string
		options    rule.Given[NoParameterReassignOptions]
	}{
		{"const f = (a) => a.b = 1;", "assignmentToFunctionParamProp",
			rule.Configured(decodedParameterOptions(test, `{"props": true}`))},
		{"const f = (a) => a.b++;", "assignmentToFunctionParamProp",
			rule.Configured(decodedParameterOptions(test, `{"props": true}`))},
		{"const f = (a) => delete a.b;", "assignmentToFunctionParamProp",
			rule.Configured(decodedParameterOptions(test, `{"props": true}`))},
		{"const f = (a) => (a.b, a.c = 1);", "assignmentToFunctionParamProp",
			rule.Configured(decodedParameterOptions(test, `{"props": true}`))},
		{"const f = (a) => a = 1;", "assignmentToFunctionParam", rule.Given[NoParameterReassignOptions]{}},
	}
	for _, testCase := range reporting {
		test.Run(testCase.sourceText, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test, rule_testing.RunTypedGiven(test, NoParameterReassign,
				parameterReassignFile, testCase.sourceText, testCase.options), testCase.messageId)
		})
	}

	test.Run("a concise arrow that merely reads", func(test *testing.T) {
		test.Parallel()
		rule_testing.ExpectClean(
			test,
			rule_testing.RunTypedWithOptions(test, NoParameterReassign, parameterReassignFile,
				"const f = (a) => a.b;", decodedParameterOptions(test, `{"props": true}`)),
		)
	})

	// The case where the function-scope arm changes the verdict rather than only where the walk
	// stops. Everything above reaches a statement or a declaration eventually, so removing the arm
	// moves where the climb ends without moving what it answers -- both routes reach the same
	// silence, which is why the first fixtures written for this mutant did not kill it.
	//
	// Here the parameter is read inside a nested arrow whose whole value is then written through.
	// Without the arm the climb escapes the arrow, reaches the assignment outside it, and reports a
	// write through a parameter that is only being closed over. Measured silent upstream.
	silentAcrossAFunctionBoundary := []string{
		"function foo(a) { ((b) => a).c = 1; }",
		"function foo(a) { (function() { return a; }).c = 1; }",
		"function foo(a) { [(b) => a][0] = 1; }",
		"function foo(a) { x = ((a) => a).b; }",
	}
	for _, sourceText := range silentAcrossAFunctionBoundary {
		test.Run(sourceText, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, rule_testing.RunTypedWithOptions(test, NoParameterReassign,
				parameterReassignFile, sourceText, decodedParameterOptions(test, `{"props": true}`)))
		})
	}
}

// A postfix update through a parameter, which the corpus writes only in its prefix form.
//
// Upstream's tree gives both fixities one node type and its rule answers true for that type without
// looking at the operator; ours gives them two kinds, so the postfix one is a separate arm that no
// imported case reaches. Found by a mutant that neutralised it and survived all 78 corpus cases.
func TestNoParamReassignSeesPostfixUpdates(test *testing.T) {
	test.Parallel()

	cases := []string{
		"function foo(a) { a.b++; }",
		"function foo(a) { a.b--; }",

		// The same update used as a value, which is the shape where the climb has to answer before
		// it reaches the enclosing assignment.
		"function foo(a) { x = a.b++; }",
	}
	for _, sourceText := range cases {
		test.Run(sourceText, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test, rule_testing.RunTypedWithOptions(test, NoParameterReassign,
				parameterReassignFile, sourceText, decodedParameterOptions(test, `{"props": true}`)),
				"assignmentToFunctionParamProp")
		})
	}
}

// A parameter written through a cast is the parameter reassigned, with or without `props`, as ESLint reports it. Read
// as a property's write it would be silent without `props`, and carry the property's message with it. A member
// written through a cast is still the property's.
func TestNoParamReassignSeesAWriteThroughACast(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name    string
		source  string
		options string
		wantId  string
	}{
		{"the parameter", "function foo(a: unknown) { (a as unknown) = 1; }", `{}`, "assignmentToFunctionParam"},
		{"the parameter, with props", "function foo(a: unknown) { (a as unknown) = 1; }", `{"props": true}`,
			"assignmentToFunctionParam"},
		{"a member", "function foo(a: { b: unknown }) { (a.b as unknown) = 1; }", `{"props": true}`,
			"assignmentToFunctionParamProp"},
		{"a member of a cast", "function foo(a: unknown) { (a as { b: unknown }).b = 1; }", `{"props": true}`,
			"assignmentToFunctionParamProp"},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(
				test,
				rule_testing.RunTypedWithOptions(test, NoParameterReassign,
					parameterReassignFile, testCase.source, decodedParameterOptions(test, testCase.options)),
				testCase.wantId,
			)
		})
	}
}

// A write inside a parameter's default value reports, and the parameter's own binding does not.
//
// The corpus writes neither shape, and the obvious reading of upstream -- that it walks the body --
// loses all of the reporting half. It excludes only the reference that is the declaration, through
// the initialization flag on it, so everything else in the parameter list is an ordinary reference.
// Found by a mutant that widened the search from the body to the whole function and survived every
// fixture; measured against the installed rule on the five shapes below.
func TestNoParamReassignSeesIntoParameterDefaults(test *testing.T) {
	test.Parallel()

	reporting := []struct {
		sourceText string
		messageId  string
		options    rule.Given[NoParameterReassignOptions]
	}{
		{"function foo(a, b = (a = 1)) { }", "assignmentToFunctionParam", rule.Given[NoParameterReassignOptions]{}},
		{"function foo(a = (a = 1)) { }", "assignmentToFunctionParam", rule.Given[NoParameterReassignOptions]{}},
		{"function foo(a, b = ++a) { }", "assignmentToFunctionParam", rule.Given[NoParameterReassignOptions]{}},
		{"function foo(a, b = (a.c = 1)) { }", "assignmentToFunctionParamProp",
			rule.Configured(decodedParameterOptions(test, `{"props": true}`))},
	}
	for _, testCase := range reporting {
		test.Run(testCase.sourceText, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test, rule_testing.RunTypedGiven(test, NoParameterReassign,
				parameterReassignFile, testCase.sourceText, testCase.options), testCase.messageId)
		})
	}

	// The silent half, and it is what keeps the widening from being a false-positive class. A
	// parameter's own binding is the declaration, and a default that merely reads another parameter
	// is a read.
	silent := []struct {
		sourceText string
		options    rule.Given[NoParameterReassignOptions]
	}{
		{"function foo(a = 1) { }", rule.Given[NoParameterReassignOptions]{}},
		{"function foo(a, b = a) { }", rule.Given[NoParameterReassignOptions]{}},
		{"function foo({a = 1}) { }", rule.Given[NoParameterReassignOptions]{}},
		{"function foo({a, b = a.c}) { }", rule.Configured(decodedParameterOptions(test, `{"props": true}`))},
	}
	for _, testCase := range silent {
		test.Run(testCase.sourceText, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, rule_testing.RunTypedGiven(test, NoParameterReassign,
				parameterReassignFile, testCase.sourceText, testCase.options))
		})
	}
}

// Class bodies, which the corpus never writes and which cost every finding inside one.
//
// Upstream registers three listeners and covers all of these without naming them, because an estree
// tree makes a method's value a plain function expression. Our parser gives each its own node kind
// with no function expression underneath, so registering only upstream's three goes silent on every
// parameter in every class. Found by a differential run, where all six of its mismatches were this.
func TestNoParamReassignReachesIntoClassBodies(test *testing.T) {
	test.Parallel()

	cases := []struct {
		sourceText string
		messageId  string
		options    rule.Given[NoParameterReassignOptions]
	}{
		{"class C { m(a) { a = 1; } }", "assignmentToFunctionParam", rule.Given[NoParameterReassignOptions]{}},
		{
			"class C { constructor(a) { a = 1; } }",
			"assignmentToFunctionParam",
			rule.Given[NoParameterReassignOptions]{},
		},
		{"class C { set x(a) { a = 1; } }", "assignmentToFunctionParam", rule.Given[NoParameterReassignOptions]{}},
		{"class C { static m(a) { a = 1; } }", "assignmentToFunctionParam", rule.Given[NoParameterReassignOptions]{}},
		{"class C { m(a) { a.b = 1; } }", "assignmentToFunctionParamProp",
			rule.Configured(decodedParameterOptions(test, `{"props": true}`))},

		// A getter takes no parameters, so it is here for the listener rather than for a finding;
		// the property write is on the setter beside it.
		{
			"class C { get x() { return 1; } set x(a) { a = 1; } }",
			"assignmentToFunctionParam",
			rule.Given[NoParameterReassignOptions]{},
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.sourceText, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedGiven(test, NoParameterReassign, parameterReassignFile,
				testCase.sourceText, testCase.options)
			rule_testing.ExpectFindings(test, result, testCase.messageId)
			if got := result.Diagnostics[0].Message.Description; got != "Assignment to function parameter 'a'." &&
				got != "Assignment to property of function parameter 'a'." {
				test.Errorf("message %q names the wrong parameter", got)
			}
		})
	}
}

// A nested function whose own parameter shadows an outer one reports exactly once.
//
// This is the shape the corpus never writes and the one the declaration-anchor family gets wrong.
// The corpus shadows a parameter with a `var` and never with another parameter, so a port comparing
// declaration kind rather than node identity passes all 78 imported cases: two parameters are the
// same kind, so a kind test calls the inner one a match for the outer, and the write is then
// attributed to both functions and reported twice.
//
// It is a count assertion rather than a silence one, because upstream does report each of these --
// the inner function's own parameter is being reassigned. Written first as a clean case on the
// reasoning that a shadow is exempt, which is true of the binding it shadows and not of the shadow
// itself. Measured against the installed rule, which reports one finding on each.
func TestNoParamReassignAttributesAShadowedWriteToOneFunction(test *testing.T) {
	test.Parallel()

	cases := []struct {
		sourceText string
		wantName   string
	}{
		// Two parameters spelled the same, one nested inside the other's function. One finding.
		{"function foo(a) { function inner(a) { a = 1; } }", "a"},
		{"function foo(a) { const inner = (a) => { a = 1; }; }", "a"},

		// The same nesting with the write reaching the outer parameter instead, which is the case
		// that separates "attributed to the right function" from "attributed to one function".
		{"function foo(a) { function inner(b) { a = 1; } }", "a"},
	}

	for _, testCase := range cases {
		test.Run(testCase.sourceText, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(test, NoParameterReassign, parameterReassignFile,
				testCase.sourceText)
			rule_testing.ExpectFindings(test, result, "assignmentToFunctionParam")
			want := "Assignment to function parameter '" + testCase.wantName + "'."
			if got := result.Diagnostics[0].Message.Description; got != want {
				test.Errorf("message %q, want %q", got, want)
			}
		})
	}
}

// The typed harness is required, and this pins that a later revert to the plain one fails loudly.
//
// The failure without a checker is silence rather than a crash, because GetSymbolAtLocation tolerates
// a nil receiver and answers nil. That is the more dangerous of the two failure modes: every
// StaysSilent case passes vacuously and only the Fires cases notice.
func TestNoParamReassignNeedsTheTypedHarness(test *testing.T) {
	test.Parallel()

	if !NoParameterReassign.NeedsTypeChecker {
		test.Fatal("the rule stopped declaring the checker, which makes every silent fixture vacuous")
	}
	rule_testing.ExpectClean(test, rule_testing.Run(test, NoParameterReassign, parameterReassignFile,
		"function foo(bar) { bar = 13; }"))
}

// The decoder and the two allowance lists, which are the lines with no upstream counterpart.
func TestNoParamReassignOptions(test *testing.T) {
	test.Parallel()

	propertyWrite := "function foo(a) { a.b = 0; }"

	test.Run("no options, the shape the live config produces", func(test *testing.T) {
		test.Parallel()
		rule_testing.ExpectClean(test, rule_testing.RunTyped(test, NoParameterReassign,
			parameterReassignFile, propertyWrite))
	})

	test.Run("a zero-value struct declines property writes", func(test *testing.T) {
		test.Parallel()
		rule_testing.ExpectClean(test, rule_testing.RunTypedWithOptions(test, NoParameterReassign,
			parameterReassignFile, propertyWrite, NoParameterReassignOptions{}))
	})

	test.Run("empty input decodes without erroring", func(test *testing.T) {
		test.Parallel()
		decoded, decodeNoParameterReassignOptionsError := DecodeNoParameterReassignOptions(nil)
		if decodeNoParameterReassignOptionsError != nil {
			test.Fatalf("decoding empty input: %v", decodeNoParameterReassignOptionsError)
		}
		if decoded.Properties {
			test.Error("empty input decoded to props on, which widens the rule by default")
		}
	})

	test.Run("malformed input is an error", func(test *testing.T) {
		test.Parallel()
		if _, decodeNoParameterReassignOptionsError := DecodeNoParameterReassignOptions(
			[]byte("["),
		); decodeNoParameterReassignOptionsError == nil {
			test.Error("malformed options decoded without an error")
		}
	})

	test.Run("an uncompilable pattern is dropped rather than fatal", func(test *testing.T) {
		test.Parallel()
		// A divergence, stated at the rule and pinned here. Upstream builds a RegExp at every call
		// and a bad pattern throws, taking the run down; this drops it, so the name stops being
		// excused and the rule reports more. That is the visible direction rather than the one that
		// hides findings.
		options := decodedParameterOptions(test,
			`{"props": true, "ignorePropertyModificationsForRegex": ["^(unclosed"]}`)
		result := rule_testing.RunTypedWithOptions(test, NoParameterReassign, parameterReassignFile,
			propertyWrite, options)
		rule_testing.ExpectFindings(test, result, "assignmentToFunctionParamProp")
	})

	test.Run("a pattern RE2 refuses is read as JavaScript reads it", func(test *testing.T) {
		test.Parallel()
		// Each pattern is upstream's `new RegExp(pattern, "u")`. RE2 has no lookaround, so this
		// pattern used to be dropped and the write reported; now it is honoured as it is upstream
		// (#7mztrdd). In Node, /^(?!x)a$/u tests true on a, so the write to `a` is excused.
		options := decodedParameterOptions(test,
			`{"props": true, "ignorePropertyModificationsForRegex": ["^(?!x)a$"]}`)
		result := rule_testing.RunTypedWithOptions(test, NoParameterReassign, parameterReassignFile,
			propertyWrite, options)
		rule_testing.ExpectClean(test, result)
	})

	test.Run("lookahead-control", func(test *testing.T) {
		test.Parallel()
		// The same pattern on a name it does not match, so the case above proves the pattern is
		// tested rather than excusing everything. In Node, /^(?!x)a$/u tests false on xa.
		options := decodedParameterOptions(test,
			`{"props": true, "ignorePropertyModificationsForRegex": ["^(?!x)a$"]}`)
		result := rule_testing.RunTypedWithOptions(test, NoParameterReassign, parameterReassignFile,
			"function foo(xa) { xa.b = 0; }", options)
		rule_testing.ExpectFindings(test, result, "assignmentToFunctionParamProp")
	})

	test.Run("both lists apply together", func(test *testing.T) {
		test.Parallel()
		// Upstream's last valid case pairs a literal name with a pattern; this is the same pairing
		// asserted from the other side, with each list excusing a different parameter and a third
		// parameter matching neither and reporting.
		options := decodedParameterOptions(test,
			`{"props": true, "ignorePropertyModificationsFor": ["one"], "ignorePropertyModificationsForRegex": ["^tw"]}`)
		result := rule_testing.RunTypedWithOptions(test, NoParameterReassign, parameterReassignFile,
			"function foo(one, two, three) { one.a = 0; two.a = 0; three.a = 0; }", options)
		rule_testing.ExpectFindings(test, result, "assignmentToFunctionParamProp")
		got := result.Diagnostics[0].Message.Description
		if got != "Assignment to property of function parameter 'three'." {
			test.Errorf("reported %q, want the third parameter", got)
		}
	})
}

// Both messages, asserted against literals typed here rather than against the rule's own builders,
// which would move with them under mutation.
func TestNoParamReassignMessages(test *testing.T) {
	test.Parallel()

	binding := messageAssignmentToParameter("bar")
	if binding.Id != "assignmentToFunctionParam" {
		test.Errorf("binding message id is %q", binding.Id)
	}
	if binding.Description != "Assignment to function parameter 'bar'." {
		test.Errorf("binding message renders as %q", binding.Description)
	}

	property := messageAssignmentToParameterProperty("bar")
	if property.Id != "assignmentToFunctionParamProp" {
		test.Errorf("property message id is %q", property.Id)
	}
	if property.Description != "Assignment to property of function parameter 'bar'." {
		test.Errorf("property message renders as %q", property.Description)
	}
}
