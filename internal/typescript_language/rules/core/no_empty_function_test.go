package core

import (
	"encoding/json"
	"sort"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// emptyFunctionFile is where the fixtures pretend to live.
const emptyFunctionFile = "/repository/source/EmptyFunction.ts"

// decodedEmptyFunctionOptions routes a fixture's options through the rule's own decoder.
func decodedEmptyFunctionOptions(test *testing.T, raw string) rule.Given[NoEmptyFunctionOptions] {
	test.Helper()
	options, decodeNoEmptyFunctionOptionsError := DecodeNoEmptyFunctionOptions(json.RawMessage(raw))
	if decodeNoEmptyFunctionOptionsError != nil {
		test.Fatalf("the decoder refused %s: %v", raw, decodeNoEmptyFunctionOptionsError)
	}
	return rule.Configured(options)
}

// The bare row of every reporting seed in ESLint's own corpus, at
// `tests/lib/rules/no-empty-function.js`, with the rendered message text and the suggestion
// output upstream asserts for each.
//
// The vendored corpus already compares every one of upstream's 2313 rows for place and message
// id, under every allow value. It does not compare the message text or the suggestion, and that is
// what these rows hold. Neither reads the options, so each seed's bare row asserts the same name
// and the same suggestion its option variants did.
//
// The message interpolates a function name that has twenty distinct forms in this corpus, so a
// message-id assertion cannot see most of what the rule decides. The text in the rows is
// upstream's own `data` rendered through its own template.
func TestNoEmptyFunctionFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		sourceText string
		wantName   string
		wantOutput string
	}{
		{"function foo() {}", "function 'foo'", "function foo() { /* empty */ }"},
		{"var foo = function () {\n}", "function", "var foo = function () { /* empty */ }"},
		{"var foo = () => { \n\n  }", "arrow function", "var foo = () => { /* empty */ }"},
		{"var obj = {\n\tfoo() {\n\t}\n}", "method 'foo'", "var obj = {\n\tfoo() { /* empty */ }\n}"},
		{"class A { foo() { } }", "method 'foo'", "class A { foo() { /* empty */ } }"},
		{"var foo = function() {};", "function", "var foo = function() { /* empty */ };"},
		{"var obj = {foo: function() {}};", "method 'foo'", "var obj = {foo: function() { /* empty */ }};"},
		{"var foo = () => {};", "arrow function", "var foo = () => { /* empty */ };"},
		{"function* foo() {}", "generator function 'foo'", "function* foo() { /* empty */ }"},
		{"var foo = function*() {};", "generator function", "var foo = function*() { /* empty */ };"},
		{"var obj = {foo: function*() {}};", "generator method 'foo'", "var obj = {foo: function*() { /* empty */ }};"},
		{"var obj = {foo() {}};", "method 'foo'", "var obj = {foo() { /* empty */ }};"},
		{"class A {foo() {}}", "method 'foo'", "class A {foo() { /* empty */ }}"},
		{"class A {static foo() {}}", "static method 'foo'", "class A {static foo() { /* empty */ }}"},
		{"var A = class {foo() {}};", "method 'foo'", "var A = class {foo() { /* empty */ }};"},
		{"var A = class {static foo() {}};", "static method 'foo'", "var A = class {static foo() { /* empty */ }};"},
		{"var obj = {*foo() {}};", "generator method 'foo'", "var obj = {*foo() { /* empty */ }};"},
		{"class A {*foo() {}}", "generator method 'foo'", "class A {*foo() { /* empty */ }}"},
		{"class A {static *foo() {}}", "static generator method 'foo'", "class A {static *foo() { /* empty */ }}"},
		{"var A = class {*foo() {}};", "generator method 'foo'", "var A = class {*foo() { /* empty */ }};"},
		{
			"var A = class {static *foo() {}};",
			"static generator method 'foo'",
			"var A = class {static *foo() { /* empty */ }};",
		},
		{"var obj = {get foo() {}};", "getter 'foo'", "var obj = {get foo() { /* empty */ }};"},
		{"class A {get foo() {}}", "getter 'foo'", "class A {get foo() { /* empty */ }}"},
		{"class A {static get foo() {}}", "static getter 'foo'", "class A {static get foo() { /* empty */ }}"},
		{"var A = class {get foo() {}};", "getter 'foo'", "var A = class {get foo() { /* empty */ }};"},
		{
			"var A = class {static get foo() {}};",
			"static getter 'foo'",
			"var A = class {static get foo() { /* empty */ }};",
		},
		{"var obj = {set foo(value) {}};", "setter 'foo'", "var obj = {set foo(value) { /* empty */ }};"},
		{"class A {set foo(value) {}}", "setter 'foo'", "class A {set foo(value) { /* empty */ }}"},
		{
			"class A {static set foo(value) {}}",
			"static setter 'foo'",
			"class A {static set foo(value) { /* empty */ }}",
		},
		{"var A = class {set foo(value) {}};", "setter 'foo'", "var A = class {set foo(value) { /* empty */ }};"},
		{
			"var A = class {static set foo(value) {}};",
			"static setter 'foo'",
			"var A = class {static set foo(value) { /* empty */ }};",
		},
		{"class A {constructor() {}}", "constructor", "class A {constructor() { /* empty */ }}"},
		{"var A = class {constructor() {}};", "constructor", "var A = class {constructor() { /* empty */ }};"},
		{
			"const foo = { async method() {} }",
			"async method 'method'",
			"const foo = { async method() { /* empty */ } }",
		},
		{"async function a(){}", "async function 'a'", "async function a(){ /* empty */ }"},
		{"const foo = async function () {}", "async function", "const foo = async function () { /* empty */ }"},
		{"class Foo { async bar() {} }", "async method 'bar'", "class Foo { async bar() { /* empty */ } }"},
		{"const foo = async () => {};", "async arrow function", "const foo = async () => { /* empty */ };"},
		{"const foo = function(param: string) {};", "function", "const foo = function(param: string) { /* empty */ };"},
		{
			"const obj = {foo: function(param: string) {}};",
			"method 'foo'",
			"const obj = {foo: function(param: string) { /* empty */ }};",
		},
		{"const foo = (param: string) => {};", "arrow function", "const foo = (param: string) => { /* empty */ };"},
		{"function* foo(param: string) {}", "generator function 'foo'", "function* foo(param: string) { /* empty */ }"},
		{
			"const foo = function*(param: string) {};",
			"generator function",
			"const foo = function*(param: string) { /* empty */ };",
		},
		{
			"const obj = {foo: function*(param: string) {}};",
			"generator method 'foo'",
			"const obj = {foo: function*(param: string) { /* empty */ }};",
		},
		{"const obj = {foo(param: string) {}};", "method 'foo'", "const obj = {foo(param: string) { /* empty */ }};"},
		{"class A { foo(param: string) {} }", "method 'foo'", "class A { foo(param: string) { /* empty */ } }"},
		{"class A { private foo() {} }", "method 'foo'", "class A { private foo() { /* empty */ } }"},
		{"class A { protected foo() {} }", "method 'foo'", "class A { protected foo() { /* empty */ } }"},
		{
			"class A { static foo(param: string) {} }",
			"static method 'foo'",
			"class A { static foo(param: string) { /* empty */ } }",
		},
		{
			"class A { private static foo() {} }",
			"static method 'foo'",
			"class A { private static foo() { /* empty */ } }",
		},
		{
			"class A { protected static foo() {} }",
			"static method 'foo'",
			"class A { protected static foo() { /* empty */ } }",
		},
		{
			"const A = class {foo(param: string) {}};",
			"method 'foo'",
			"const A = class {foo(param: string) { /* empty */ }};",
		},
		{
			"const A = class {static foo(param: string) {}};",
			"static method 'foo'",
			"const A = class {static foo(param: string) { /* empty */ }};",
		},
		{
			"const A = class {private static foo() {}};",
			"static method 'foo'",
			"const A = class {private static foo() { /* empty */ }};",
		},
		{
			"const A = class {protected static foo() {}};",
			"static method 'foo'",
			"const A = class {protected static foo() { /* empty */ }};",
		},
		{"class B { @decorator() foo() {} }", "method 'foo'", "class B { @decorator() foo() { /* empty */ } }"},
		{
			"const B = class { @decorator() foo() {} }",
			"method 'foo'",
			"const B = class { @decorator() foo() { /* empty */ } }",
		},
		{
			"class B extends C { override foo() {} }",
			"method 'foo'",
			"class B extends C { override foo() { /* empty */ } }",
		},
		{
			"class B extends C { @decorator() override foo() {} }",
			"method 'foo'",
			"class B extends C { @decorator() override foo() { /* empty */ } }",
		},
		{
			"const obj = {*foo(param: string) {}};",
			"generator method 'foo'",
			"const obj = {*foo(param: string) { /* empty */ }};",
		},
		{
			"class A { *foo(param: string) {} }",
			"generator method 'foo'",
			"class A { *foo(param: string) { /* empty */ } }",
		},
		{
			"class A {static *foo(param: string) {}}",
			"static generator method 'foo'",
			"class A {static *foo(param: string) { /* empty */ }}",
		},
		{
			"class A {private static *foo() {}}",
			"static generator method 'foo'",
			"class A {private static *foo() { /* empty */ }}",
		},
		{
			"class A {protected static *foo() {}}",
			"static generator method 'foo'",
			"class A {protected static *foo() { /* empty */ }}",
		},
		{
			"const A = class {*foo(param: string) {}};",
			"generator method 'foo'",
			"const A = class {*foo(param: string) { /* empty */ }};",
		},
		{
			"const A = class {static *foo(param: string) {}};",
			"static generator method 'foo'",
			"const A = class {static *foo(param: string) { /* empty */ }};",
		},
		{"const obj = {get foo(): string {}};", "getter 'foo'", "const obj = {get foo(): string { /* empty */ }};"},
		{"class A {get foo(): string {}}", "getter 'foo'", "class A {get foo(): string { /* empty */ }}"},
		{
			"class A {static get foo(): string {}}",
			"static getter 'foo'",
			"class A {static get foo(): string { /* empty */ }}",
		},
		{
			"const A = class {get foo(): string {}};",
			"getter 'foo'",
			"const A = class {get foo(): string { /* empty */ }};",
		},
		{
			"const A = class {static get foo(): string {}};",
			"static getter 'foo'",
			"const A = class {static get foo(): string { /* empty */ }};",
		},
		{
			"class A {@decorator() get foo(): string {}}",
			"getter 'foo'",
			"class A {@decorator() get foo(): string { /* empty */ }}",
		},
		{
			"class A {@decorator() static get foo(): string {}}",
			"static getter 'foo'",
			"class A {@decorator() static get foo(): string { /* empty */ }}",
		},
		{
			"const A = class {@decorator() get foo(): string {}};",
			"getter 'foo'",
			"const A = class {@decorator() get foo(): string { /* empty */ }};",
		},
		{
			"const A = class {@decorator() static get foo(): string {}};",
			"static getter 'foo'",
			"const A = class {@decorator() static get foo(): string { /* empty */ }};",
		},
		{
			"class A extends B {override get foo(): string {}}",
			"getter 'foo'",
			"class A extends B {override get foo(): string { /* empty */ }}",
		},
		{
			"class A extends B {static override get foo(): string {}}",
			"static getter 'foo'",
			"class A extends B {static override get foo(): string { /* empty */ }}",
		},
		{
			"const A = class extends B {override get foo(): string {}};",
			"getter 'foo'",
			"const A = class extends B {override get foo(): string { /* empty */ }};",
		},
		{
			"const A = class extends B {static override get foo(): string {}};",
			"static getter 'foo'",
			"const A = class extends B {static override get foo(): string { /* empty */ }};",
		},
		{
			"const obj = {set foo(value: string) {}};",
			"setter 'foo'",
			"const obj = {set foo(value: string) { /* empty */ }};",
		},
		{"class A {set foo(value: string) {}}", "setter 'foo'", "class A {set foo(value: string) { /* empty */ }}"},
		{
			"class A {static set foo(value: string) {}}",
			"static setter 'foo'",
			"class A {static set foo(value: string) { /* empty */ }}",
		},
		{
			"const A = class {set foo(value: string) {}};",
			"setter 'foo'",
			"const A = class {set foo(value: string) { /* empty */ }};",
		},
		{
			"const A = class {static set foo(value: string) {}};",
			"static setter 'foo'",
			"const A = class {static set foo(value: string) { /* empty */ }};",
		},
		{
			"class A {@decorator() set foo(value: string) {}}",
			"setter 'foo'",
			"class A {@decorator() set foo(value: string) { /* empty */ }}",
		},
		{
			"class A {@decorator() static set foo(value: string) {}}",
			"static setter 'foo'",
			"class A {@decorator() static set foo(value: string) { /* empty */ }}",
		},
		{
			"const A = class {@decorator() set foo(value: string) {}};",
			"setter 'foo'",
			"const A = class {@decorator() set foo(value: string) { /* empty */ }};",
		},
		{
			"const A = class {@decorator() static set foo(value: string) {}};",
			"static setter 'foo'",
			"const A = class {@decorator() static set foo(value: string) { /* empty */ }};",
		},
		{
			"class A extends B {override set foo(value: string) {}}",
			"setter 'foo'",
			"class A extends B {override set foo(value: string) { /* empty */ }}",
		},
		{
			"class A extends B {static override set foo(value: string) {}}",
			"static setter 'foo'",
			"class A extends B {static override set foo(value: string) { /* empty */ }}",
		},
		{
			"const A = class extends B {override set foo(value: string) {}};",
			"setter 'foo'",
			"const A = class extends B {override set foo(value: string) { /* empty */ }};",
		},
		{
			"const A = class extends B {static override set foo(value: string) {}};",
			"static setter 'foo'",
			"const A = class extends B {static override set foo(value: string) { /* empty */ }};",
		},
		{
			"class A { constructor(param: string) {} }",
			"constructor",
			"class A { constructor(param: string) { /* empty */ } }",
		},
		{"class B { private constructor() {} }", "constructor", "class B { private constructor() { /* empty */ } }"},
		{
			"class B { protected constructor() {} }",
			"constructor",
			"class B { protected constructor() { /* empty */ } }",
		},
		{
			"const A = class {constructor(param: string) {}};",
			"constructor",
			"const A = class {constructor(param: string) { /* empty */ }};",
		},
		{
			"const B = class { private constructor() {} }",
			"constructor",
			"const B = class { private constructor() { /* empty */ } }",
		},
		{
			"const B = class { protected constructor() {} }",
			"constructor",
			"const B = class { protected constructor() { /* empty */ } }",
		},
		{
			"const foo = { async method(param: string) {} }",
			"async method 'method'",
			"const foo = { async method(param: string) { /* empty */ } }",
		},
		{"async function a(param: string){}", "async function 'a'", "async function a(param: string){ /* empty */ }"},
		{
			"const foo = async function(param: string) {}",
			"async function",
			"const foo = async function(param: string) { /* empty */ }",
		},
		{
			"class A { async foo(param: string) {} }",
			"async method 'foo'",
			"class A { async foo(param: string) { /* empty */ } }",
		},
		{
			"class A { @decorator() async foo(param: string) {} }",
			"async method 'foo'",
			"class A { @decorator() async foo(param: string) { /* empty */ } }",
		},
		{
			"class A extends B { override async foo(param: string) {} }",
			"async method 'foo'",
			"class A extends B { override async foo(param: string) { /* empty */ } }",
		},
		{
			"const foo = async (): Promise<void> => {};",
			"async arrow function",
			"const foo = async (): Promise<void> => { /* empty */ };",
		},
		{"class A { private constructor() {} }", "constructor", "class A { private constructor() { /* empty */ } }"},
		{
			"const A = class { private constructor() {} };",
			"constructor",
			"const A = class { private constructor() { /* empty */ } };",
		},
		{
			"class A { protected constructor() {} }",
			"constructor",
			"class A { protected constructor() { /* empty */ } }",
		},
		{
			"const A = class { protected constructor() {} };",
			"constructor",
			"const A = class { protected constructor() { /* empty */ } };",
		},
		{"class A { @decorator() foo() {} }", "method 'foo'", "class A { @decorator() foo() { /* empty */ } }"},
		{
			"const A = class { @decorator() foo() {} }",
			"method 'foo'",
			"const A = class { @decorator() foo() { /* empty */ } }",
		},
		{
			"class B {@decorator() get foo(): string {}}",
			"getter 'foo'",
			"class B {@decorator() get foo(): string { /* empty */ }}",
		},
		{
			"class B {@decorator() static get foo(): string {}}",
			"static getter 'foo'",
			"class B {@decorator() static get foo(): string { /* empty */ }}",
		},
		{
			"const B = class {@decorator() get foo(): string {}};",
			"getter 'foo'",
			"const B = class {@decorator() get foo(): string { /* empty */ }};",
		},
		{
			"const B = class {@decorator() static get foo(): string {}};",
			"static getter 'foo'",
			"const B = class {@decorator() static get foo(): string { /* empty */ }};",
		},
		{
			"class B {@decorator() set foo(value: string) {}}",
			"setter 'foo'",
			"class B {@decorator() set foo(value: string) { /* empty */ }}",
		},
		{
			"class B {@decorator() static set foo(value: string) {}}",
			"static setter 'foo'",
			"class B {@decorator() static set foo(value: string) { /* empty */ }}",
		},
		{
			"const B = class {@decorator() set foo(value: string) {}};",
			"setter 'foo'",
			"const B = class {@decorator() set foo(value: string) { /* empty */ }};",
		},
		{
			"const B = class {@decorator() static set foo(value: string) {}};",
			"static setter 'foo'",
			"const B = class {@decorator() static set foo(value: string) { /* empty */ }};",
		},
		{
			"class B { @decorator() async foo(param: string) {} }",
			"async method 'foo'",
			"class B { @decorator() async foo(param: string) { /* empty */ } }",
		},
		{
			"class A extends B { @decorator() override foo() {} }",
			"method 'foo'",
			"class A extends B { @decorator() override foo() { /* empty */ } }",
		},
		{
			"class B extends C {override get foo(): string {}}",
			"getter 'foo'",
			"class B extends C {override get foo(): string { /* empty */ }}",
		},
		{
			"class B extends C {static override get foo(): string {}}",
			"static getter 'foo'",
			"class B extends C {static override get foo(): string { /* empty */ }}",
		},
		{
			"const B = class extends C {override get foo(): string {}};",
			"getter 'foo'",
			"const B = class extends C {override get foo(): string { /* empty */ }};",
		},
		{
			"const B = class extends C {static override get foo(): string {}};",
			"static getter 'foo'",
			"const B = class extends C {static override get foo(): string { /* empty */ }};",
		},
		{
			"class B extends C {override set foo(value: string) {}}",
			"setter 'foo'",
			"class B extends C {override set foo(value: string) { /* empty */ }}",
		},
		{
			"class B extends C {static override set foo(value: string) {}}",
			"static setter 'foo'",
			"class B extends C {static override set foo(value: string) { /* empty */ }}",
		},
		{
			"const B = class extends C {override set foo(value: string) {}};",
			"setter 'foo'",
			"const B = class extends C {override set foo(value: string) { /* empty */ }};",
		},
		{
			"const B = class extends C {static override set foo(value: string) {}};",
			"static setter 'foo'",
			"const B = class extends C {static override set foo(value: string) { /* empty */ }};",
		},
		{
			"class B extends C { override async foo(param: string) {} }",
			"async method 'foo'",
			"class B extends C { override async foo(param: string) { /* empty */ } }",
		},
		{
			"class C extends D { @decorator() override foo() {} }",
			"method 'foo'",
			"class C extends D { @decorator() override foo() { /* empty */ } }",
		},
		{
			"class A extends B { override foo() {} }",
			"method 'foo'",
			"class A extends B { override foo() { /* empty */ } }",
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.sourceText, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, NoEmptyFunction, emptyFunctionFile, testCase.sourceText)
			rule_testing.ExpectFindings(test, result, "unexpected")

			// Equality on the rendered text, not a prefix: the interpolated name is most of what
			// this rule decides and a weaker predicate would not be a guard.
			wantText := "Unexpected empty " + testCase.wantName + "."
			if got := result.Diagnostics[0].Message.Description; got != wantText {
				test.Errorf("rendered:\n  %q\nwant:\n  %q", got, wantText)
			}

			// The harness applies a fix but not a suggestion, so the applier is hand-rolled. The
			// expectation is transformed the way `RunWithOptions` did not transform the input:
			// `Run` does not trim, so upstream's output is compared as written.
			suggestions := result.Diagnostics[0].Suggestions
			if len(suggestions) != 1 {
				test.Fatalf("offered %d suggestions, want 1", len(suggestions))
			}
			if suggestions[0].Message.Id != "suggestComment" {
				test.Errorf("suggestion is %q, want %q", suggestions[0].Message.Id, "suggestComment")
			}
			if got := applyEmptyFunctionSuggestion(
				test,
				result.SourceFile.Text(),
				suggestions[0],
			); got != testCase.wantOutput {
				test.Errorf("applying the suggestion produced:\n  %q\nwant:\n  %q", got, testCase.wantOutput)
			}
		})
	}
}

// applyEmptyFunctionSuggestion replays a suggestion's fixes into the source, back to front.
//
// Same ordering the fix pass and `rule_testing.ExpectFixedSource` use, and for the same reason.
// `rule_testing` has no suggestion support at all, so this lives here.
func applyEmptyFunctionSuggestion(test *testing.T, source string, suggestion rule.Suggestion) string {
	test.Helper()
	if len(suggestion.Fixes) == 0 {
		test.Fatalf("suggestion %q carries no fixes", suggestion.Message.Id)
	}
	ordered := make([]rule.Fix, len(suggestion.Fixes))
	copy(ordered, suggestion.Fixes)
	sort.Slice(ordered, func(first, second int) bool {
		return ordered[first].Range.Pos() > ordered[second].Range.Pos()
	})
	fixed := source
	for _, fix := range ordered {
		if fix.Range.Pos() < 0 || fix.Range.End() > len(fixed) || fix.Range.Pos() > fix.Range.End() {
			test.Fatalf("fix range [%d,%d) is outside the source, which is a defect in the rule",
				fix.Range.Pos(), fix.Range.End())
		}
		fixed = fixed[:fix.Range.Pos()] + fix.Text + fixed[fix.Range.End():]
	}
	return fixed
}

// The decoder is the line with no upstream counterpart. `allow` defaults to an empty list, so
// the zero value happens to be right, and the fallback is written out anyway so a later default
// change cannot silently switch every kind off.
func TestDecodeNoEmptyFunctionOptions(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name string
		raw  string
		want []string
	}{
		{"empty input allows nothing", "", nil},
		{"an empty object allows nothing", "{}", nil},
		{"an explicit empty list", `{"allow": []}`, nil},
		{"one kind", `{"allow": ["functions"]}`, []string{"functions"}},
		{"several kinds", `{"allow": ["getters", "setters"]}`, []string{"getters", "setters"}},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			decoded, decodeNoEmptyFunctionOptionsError := DecodeNoEmptyFunctionOptions(json.RawMessage(testCase.raw))
			if decodeNoEmptyFunctionOptionsError != nil {
				test.Fatalf("the decoder refused %q: %v", testCase.raw, decodeNoEmptyFunctionOptionsError)
			}
			if strings.Join(decoded.Allow, ",") != strings.Join(testCase.want, ",") {
				test.Errorf("allow decodes to %v, want %v", decoded.Allow, testCase.want)
			}
		})
	}
}

// A value outside upstream's enum is refused rather than ignored.
//
// Upstream gets that refusal from its schema before the rule runs; there is no schema layer here.
// The kebab spellings are the interesting rows: `private-constructors` and
// `protected-constructors` are what the typescript-eslint extension accepts, and core rejects
// both. Measured: eslint 10.8.1 refuses to load a config naming either. This port is the core
// rule, so it refuses them too, and the extension is where the kebab spellings belong.
func TestDecodeNoEmptyFunctionOptionsRefusesAnUnknownKind(test *testing.T) {
	test.Parallel()

	for _, raw := range []string{
		`{"allow": ["nonsense"]}`,
		`{"allow": ["private-constructors"]}`,
		`{"allow": ["protected-constructors"]}`,
		`{"allow": ["Functions"]}`,
	} {
		test.Run(raw, func(test *testing.T) {
			test.Parallel()
			if _, decodeNoEmptyFunctionOptionsError := DecodeNoEmptyFunctionOptions(
				json.RawMessage(raw),
			); decodeNoEmptyFunctionOptionsError == nil {
				test.Errorf("the decoder accepted %s, which is outside upstream's enum", raw)
			}
		})
	}
}

// A rule configured as bare "error" reaches Run unconfigured rather than with an options struct.
func TestNoEmptyFunctionWithNilOptionsAllowsNothing(test *testing.T) {
	test.Parallel()

	rule_testing.ExpectFindings(test, rule_testing.Run(test, NoEmptyFunction,
		emptyFunctionFile, "function a() {}"), "unexpected")
	rule_testing.ExpectClean(test, rule_testing.Run(test, NoEmptyFunction,
		emptyFunctionFile, "function a() { /* empty */ }"))
}

// A constructor carrying `override`, which upstream's corpus never writes.
//
// A mutation widening the accessor-and-method gate to accept every kind survived all 2313 of
// upstream's cases, because none of them puts a decorator or an `override` on anything but a getter, a setter
// or a method. This one does, and it separates them: upstream's regular expression over the kind
// string matches `getters`, `setters`, `methods`, `generatorMethods` and `asyncMethods`, and
// `constructors` is not in that set, so `overrideMethods` does not exempt a constructor.
//
// Measured against the installed eslint at 10.8.1 with the TypeScript parser: this reports, and the
// same class with `get foo()` in place of the constructor is clean.
func TestNoEmptyFunctionOverrideDoesNotExemptAConstructor(test *testing.T) {
	test.Parallel()

	allowOverride := decodedEmptyFunctionOptions(test, `{"allow": ["overrideMethods"]}`)

	rule_testing.ExpectFindings(test, rule_testing.RunGiven(test, NoEmptyFunction, emptyFunctionFile,
		"class A extends B { override constructor() {} }", allowOverride), "unexpected")

	// The control, and the reason the row above is about the gate rather than about `override`
	// itself: the same modifier on a getter does exempt.
	rule_testing.ExpectClean(test, rule_testing.RunGiven(test, NoEmptyFunction, emptyFunctionFile,
		"class A extends B { override get foo() {} }", allowOverride))
}
