package core

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// classMethodsUseThisFile is where the fixtures pretend to live.
//
// A `.ts` name: this rule has no file gate, and nothing in its corpus is JSX.
const classMethodsUseThisFile = "/repository/source/ClassMethodsUseThis.ts"

// classMethodsUseThisCase is one row of upstream's corpus.
type classMethodsUseThisCase struct {
	// name is the corpus list and index the row came from, so a failure names a case that
	// can be found in upstream's own file rather than a number local to this table.
	name string

	// source is upstream's `code`, byte for byte.
	source string

	// options is the raw JSON of upstream's options object, routed through the rule's own
	// exported decoder rather than built as a struct, so the decoder's defaults and its
	// empty-input path are under test.
	options string

	// ids are the message ids upstream produced for this input, in order.
	ids []string
}

// classMethodsUseThisFiresCases are the rows upstream reports on.
var classMethodsUseThisFiresCases = []classMethodsUseThisCase{
	{
		name:    "invalid-0",
		source:  "class A { foo() {} }",
		options: "",
		ids:     []string{"missingThis"},
	},
	{
		name:    "invalid-1",
		source:  "class A { foo() {/**this**/} }",
		options: "",
		ids:     []string{"missingThis"},
	},
	{
		name:    "invalid-2",
		source:  "class A { foo() {var a = function () {this};} }",
		options: "",
		ids:     []string{"missingThis"},
	},
	{
		name:    "invalid-3",
		source:  "class A { foo() {var a = function () {var b = function(){this}};} }",
		options: "",
		ids:     []string{"missingThis"},
	},
	{
		name:    "invalid-4",
		source:  "class A { foo() {window.this} }",
		options: "",
		ids:     []string{"missingThis"},
	},
	{
		name:    "invalid-5",
		source:  "class A { foo() {that.this = 'this';} }",
		options: "",
		ids:     []string{"missingThis"},
	},
	{
		name:    "invalid-6",
		source:  "class A { foo() { () => undefined; } }",
		options: "",
		ids:     []string{"missingThis"},
	},
	{
		name:    "invalid-7",
		source:  "class A { foo() {} bar() {} }",
		options: "{\"exceptMethods\": [\"bar\"]}",
		ids:     []string{"missingThis"},
	},
	{
		name:    "invalid-8",
		source:  "class A { foo() {} hasOwnProperty() {} }",
		options: "{\"exceptMethods\": [\"foo\"]}",
		ids:     []string{"missingThis"},
	},
	{
		name:    "invalid-9",
		source:  "class A { [foo]() {} }",
		options: "{\"exceptMethods\": [\"foo\"]}",
		ids:     []string{"missingThis"},
	},
	{
		name:    "invalid-10",
		source:  "class A { #foo() { } foo() {} #bar() {} }",
		options: "{\"exceptMethods\": [\"#foo\"]}",
		ids:     []string{"missingThis", "missingThis"},
	},
	{
		name:    "invalid-11",
		source:  "class A { foo(){} 'bar'(){} 123(){} [`baz`](){} [a](){} [f(a)](){} get quux(){} set[a](b){} *quuux(){} }",
		options: "",
		ids: []string{
			"missingThis",
			"missingThis",
			"missingThis",
			"missingThis",
			"missingThis",
			"missingThis",
			"missingThis",
			"missingThis",
			"missingThis",
		},
	},
	{
		name:    "invalid-12",
		source:  "class A { foo = function() {} }",
		options: "",
		ids:     []string{"missingThis"},
	},
	{
		name:    "invalid-13",
		source:  "class A { foo = () => {} }",
		options: "",
		ids:     []string{"missingThis"},
	},
	{
		name:    "invalid-14",
		source:  "class A { #foo = function() {} }",
		options: "",
		ids:     []string{"missingThis"},
	},
	{
		name:    "invalid-15",
		source:  "class A { #foo = () => {} }",
		options: "",
		ids:     []string{"missingThis"},
	},
	{
		name:    "invalid-16",
		source:  "class A { #foo() {} }",
		options: "",
		ids:     []string{"missingThis"},
	},
	{
		name:    "invalid-17",
		source:  "class A { get #foo() {} }",
		options: "",
		ids:     []string{"missingThis"},
	},
	{
		name:    "invalid-18",
		source:  "class A { set #foo(x) {} }",
		options: "",
		ids:     []string{"missingThis"},
	},
	{
		name:    "invalid-19",
		source:  "class A { foo () { return class { foo = this }; } }",
		options: "",
		ids:     []string{"missingThis"},
	},
	{
		name:    "invalid-20",
		source:  "class A { foo () { return function () { foo = this }; } }",
		options: "",
		ids:     []string{"missingThis"},
	},
	{
		name:    "invalid-21",
		source:  "class A { foo () { return class { static { this; } } } }",
		options: "",
		ids:     []string{"missingThis"},
	},
}

// classMethodsUseThisSilentCases are the rows upstream is clean on.
var classMethodsUseThisSilentCases = []classMethodsUseThisCase{
	{
		name:    "valid-0",
		source:  "class A { constructor() {} }",
		options: "",
	},
	{
		name:    "valid-1",
		source:  "class A { foo() {this} }",
		options: "",
	},
	{
		name:    "valid-2",
		source:  "class A { foo() {this.bar = 'bar';} }",
		options: "",
	},
	{
		name:    "valid-3",
		source:  "class A { foo() {bar(this);} }",
		options: "",
	},
	{
		name:    "valid-4",
		source:  "class A extends B { foo() {super.foo();} }",
		options: "",
	},
	{
		name:    "valid-5",
		source:  "class A { foo() { if(true) { return this; } } }",
		options: "",
	},
	{
		name:    "valid-6",
		source:  "class A { static foo() {} }",
		options: "",
	},
	{
		name:    "valid-7",
		source:  "({ a(){} });",
		options: "",
	},
	{
		name:    "valid-8",
		source:  "class A { foo() { () => this; } }",
		options: "",
	},
	{
		name:    "valid-9",
		source:  "({ a: function () {} });",
		options: "",
	},
	{
		name:    "valid-10",
		source:  "class A { foo() {this} bar() {} }",
		options: "{\"exceptMethods\": [\"bar\"]}",
	},
	{
		name:    "valid-11",
		source:  "class A { \"foo\"() { } }",
		options: "{\"exceptMethods\": [\"foo\"]}",
	},
	{
		name:    "valid-12",
		source:  "class A { 42() { } }",
		options: "{\"exceptMethods\": [\"42\"]}",
	},
	{
		name:    "valid-13",
		source:  "class A { foo = function() {this} }",
		options: "",
	},
	{
		name:    "valid-14",
		source:  "class A { foo = () => {this} }",
		options: "",
	},
	{
		name:    "valid-15",
		source:  "class A { foo = () => {super.toString} }",
		options: "",
	},
	{
		name:    "valid-16",
		source:  "class A { static foo = function() {} }",
		options: "",
	},
	{
		name:    "valid-17",
		source:  "class A { static foo = () => {} }",
		options: "",
	},
	{
		name:    "valid-18",
		source:  "class A { #bar() {} }",
		options: "{\"exceptMethods\": [\"#bar\"]}",
	},
	{
		name:    "valid-19",
		source:  "class A { foo = function () {} }",
		options: "{\"enforceForClassFields\": false}",
	},
	{
		name:    "valid-20",
		source:  "class A { foo = () => {} }",
		options: "{\"enforceForClassFields\": false}",
	},
	{
		name:    "valid-21",
		source:  "class A { foo() { return class { [this.foo] = 1 }; } }",
		options: "",
	},
	{
		name:    "valid-22",
		source:  "class A { static {} }",
		options: "",
	},
}

// decodedClassMethodsUseThis routes a row's raw JSON through the rule's own exported decoder.
func decodedClassMethodsUseThis(test *testing.T, raw string) ClassMethodsUseThisOptions {
	test.Helper()
	decoded, decodeClassMethodsUseThisOptionsError := DecodeClassMethodsUseThisOptions([]byte(raw))
	if decodeClassMethodsUseThisOptionsError != nil {
		test.Fatalf("decoding options %q: %v", raw, decodeClassMethodsUseThisOptionsError)
	}
	return decoded
}

func TestClassMethodsUseThisFires(test *testing.T) {
	test.Parallel()
	for _, testCase := range classMethodsUseThisFiresCases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(test, ClassMethodsUseThis, classMethodsUseThisFile, testCase.source,
				decodedClassMethodsUseThis(test, testCase.options))
			rule_testing.ExpectFindings(test, result, testCase.ids...)
		})
	}
}

func TestClassMethodsUseThisStaysSilent(test *testing.T) {
	test.Parallel()
	for _, testCase := range classMethodsUseThisSilentCases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(test, ClassMethodsUseThis, classMethodsUseThisFile, testCase.source,
				decodedClassMethodsUseThis(test, testCase.options))
			rule_testing.ExpectClean(test, result)
		})
	}
}

// TestClassMethodsUseThisSkipsBodilessMembers covers two TypeScript shapes upstream cannot express.
//
// A member with no body cannot use `this`, so judging it is a false positive rather than a finding.
// Upstream's corpus is JavaScript and contains neither shape, so nothing imported can see this:
//
//	abstract parse(value: unknown): TOutput;   an abstract method
//	is(a: T): this;                            an overload signature, whose implementation IS judged
//
// Found by differential rather than by fixtures. Driving ESLint over the 1,163 files this rule
// touches on the real tree gave a few findings fewer than an earlier draft, and every one of the
// extras was bodiless. The overload case is the sharper half, because the same name then reports
// twice and reads as a duplicated finding rather than as a wrong verdict.
//
// After the fix the two agree on all 1,163 files with zero disagreements.
func TestClassMethodsUseThisSkipsBodilessMembers(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name    string
		source  string
		reports bool
	}{
		{
			name:    "abstract-method-is-not-judged",
			source:  "abstract class A {\n  abstract parse(value: unknown): string;\n}\n",
			reports: false,
		},
		{
			name: "overload-signatures-are-not-judged",
			// One finding, not three: the two signatures are declarations and only the
			// implementation carries a body.
			source:  "class A {\n  is(a: string): this;\n  is(a: number): this;\n  is(a: unknown): unknown { return 1; }\n}\n",
			reports: true,
		},
		{
			// The control. Without it, a rule that had stopped judging methods entirely would
			// satisfy both rows above.
			name:    "control-an-ordinary-method-still-reports",
			source:  "class A {\n  parse(value: unknown): string { return String(value); }\n}\n",
			reports: true,
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(test, ClassMethodsUseThis, classMethodsUseThisFile,
				testCase.source, decodedClassMethodsUseThis(test, ""))
			if !testCase.reports {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, "missingThis")
		})
	}
}

// TestClassMethodsUseThisJudgesPrivateMembersOnly covers cohere's own privateMembersOnly. With it on, a
// member written private, by TypeScript's `private` or a `#` name, is judged as upstream judges every
// member, and every other member is passed over. Each row that reports under the option is run again
// with it off, and reports there too, so the option only ever narrows what upstream reports.
func TestClassMethodsUseThisJudgesPrivateMembersOnly(test *testing.T) {
	test.Parallel()

	privateOnly := `{"privateMembersOnly": true}`
	privateOnlyIgnoringOverrides := `{"privateMembersOnly": true, "ignoreOverrideMethods": true}`
	cases := []struct {
		name    string
		source  string
		options string
		ids     []string
	}{
		{
			name:    "a private method that never touches this",
			source:  "class A {\n  private format(value: number): string { return String(value); }\n}\n",
			options: privateOnly,
			ids:     []string{"missingThis"},
		},
		{
			name:    "a hash method that never touches this",
			source:  "class A {\n  #format(value: number): string { return String(value); }\n}\n",
			options: privateOnly,
			ids:     []string{"missingThis"},
		},
		{
			name:    "a private field arrow that never touches this",
			source:  "class A {\n  private format = (value: number): string => String(value);\n}\n",
			options: privateOnly,
			ids:     []string{"missingThis"},
		},
		{
			name:    "a hash field arrow that never touches this",
			source:  "class A {\n  #format = (value: number): string => String(value);\n}\n",
			options: privateOnly,
			ids:     []string{"missingThis"},
		},
		{
			name:    "a private getter that never touches this",
			source:  "class A {\n  private get label(): string { return 'a'; }\n}\n",
			options: privateOnly,
			ids:     []string{"missingThis"},
		},
		{
			name: "a private method beside public and protected ones, reported alone",
			source: "class A {\n  format(value: number): string { return String(value); }\n" +
				"  protected parse(value: string): number { return Number(value); }\n" +
				"  private round(value: number): number { return Math.round(value); }\n}\n",
			options: privateOnly,
			ids:     []string{"missingThis"},
		},
		{
			name:    "a private method with overrides ignored, which it is not",
			source:  "class A {\n  private format(value: number): string { return String(value); }\n}\n",
			options: privateOnlyIgnoringOverrides,
			ids:     []string{"missingThis"},
		},
		{
			name:    "a public method that never touches this",
			source:  "class A {\n  format(value: number): string { return String(value); }\n}\n",
			options: privateOnly,
		},
		{
			name:    "a method written public that never touches this",
			source:  "class A {\n  public format(value: number): string { return String(value); }\n}\n",
			options: privateOnly,
		},
		{
			name:    "a protected method that never touches this",
			source:  "class A {\n  protected format(value: number): string { return String(value); }\n}\n",
			options: privateOnly,
		},
		{
			name:    "a public field arrow that never touches this",
			source:  "class A {\n  format = (value: number): string => String(value);\n}\n",
			options: privateOnly,
		},
		{
			name: "an override with overrides ignored",
			source: "class Base {\n  protected format(value: number): string { return String(value) + this; }\n}\n" +
				"class A extends Base {\n  protected override format(value: number): string { return String(value); }\n}\n",
			options: privateOnlyIgnoringOverrides,
		},
		{
			name:    "a private method using this",
			source:  "class A {\n  private prefix = 'a';\n  private format(value: number): string { return this.prefix + value; }\n}\n",
			options: privateOnly,
		},
		{
			name:    "a hash method using this",
			source:  "class A {\n  #prefix = 'a';\n  #format(value: number): string { return this.#prefix + value; }\n}\n",
			options: privateOnly,
		},
		{
			name:    "a private static method, static as upstream has it",
			source:  "class A {\n  private static format(value: number): string { return String(value); }\n}\n",
			options: privateOnly,
		},
		{
			name:    "a hash method named in exceptMethods",
			source:  "class A {\n  #format(value: number): string { return String(value); }\n}\n",
			options: `{"privateMembersOnly": true, "exceptMethods": ["#format"]}`,
		},
		{
			name:    "a public method with an underscore name, which no modifier makes private",
			source:  "class A {\n  _format(value: number): string { return String(value); }\n}\n",
			options: privateOnly,
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(test, ClassMethodsUseThis, classMethodsUseThisFile,
				testCase.source, decodedClassMethodsUseThis(test, testCase.options))
			if len(testCase.ids) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, testCase.ids...)
			// The option narrows and never adds: with it off, upstream's own verdict reports the same member.
			upstream := rule_testing.RunWithOptions(test, ClassMethodsUseThis, classMethodsUseThisFile,
				testCase.source, decodedClassMethodsUseThis(test, ""))
			if len(upstream.Diagnostics) < len(testCase.ids) {
				test.Errorf("upstream reports %d here, fewer than the option's %d", len(upstream.Diagnostics),
					len(testCase.ids))
			}
		})
	}
}
