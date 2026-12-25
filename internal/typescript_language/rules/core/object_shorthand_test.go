package core

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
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

// ESLint's 262 cases for this rule are vendored whole in internal/typescript_language/registry's ESLint corpus, and
// TestCohereAgreesWithEsLintsCoreCorpus replays them with place, message id and fixed source,
// including the 16 whose `output: null` says the rule must not fix.
//
// These rows are what that replay cannot hold, every one taken from upstream's tester file with the
// verdict the installed ESLint 10.8.1 rule answered: the two typed-arrow cases the corpus skips as a
// custom-parser block, the methodsIgnorePattern controls for #7mztrdd, and one row for each of the
// seven message ids and for each kind of declined repair, so this file keeps an asserted case of each.
//
// The findings column carries the real id per finding rather than a repeated one: a rule reporting
// the right count under the wrong id would otherwise pass.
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
			source:         "var x = {\n  f: /* comment */ function() {\n  }\n  }",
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
			source:         "({ foo: async function () {} })",
			findings:       []string{messageObjectShorthandExpectedMethodShorthand.Id},
			fixed:          pointerTo("({ async foo () {} })"),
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
			source:         "var x = {y}",
			settings:       objectShorthandOf("[\"never\"]"),
			findings:       []string{messageObjectShorthandExpectedPropertyLongform.Id},
			fixed:          pointerTo("var x = {y: y}"),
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
			source:         "var x = {'a'(){}}",
			settings:       objectShorthandOf("[\"always\", {\"avoidQuotes\": true}]"),
			findings:       []string{messageObjectShorthandExpectedLiteralMethodLongform.Id},
			fixed:          pointerTo("var x = {'a': function(){}}"),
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
			source:         "var x = {a: a, b: b}",
			settings:       objectShorthandOf("[\"consistent-as-needed\"]"),
			findings:       []string{messageObjectShorthandExpectedAllPropertiesShorthanded.Id},
			fixed:          nil,
			declinesRepair: true,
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

// TestObjectShorthandStaysSilent carries the clean cases the corpus does not: the #7mztrdd patterns
// and the methodsIgnorePattern arrow, beside one plain row.
func TestObjectShorthandStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		source   string
		settings rule.Given[ObjectShorthandSettings]
	}{
		{source: "var x = {y}"},
		{source: "var x = { foo: () => { return 5; }  }", settings: objectShorthandOf(
			"[\"always\", {\"methodsIgnorePattern\": \"^foo$\", \"avoidExplicitReturnArrows\": true}]",
		)},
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

// An arrow whose parameters aren't written yet has a finding and no fix, since a method needs the list it would keep.
func TestObjectShorthandOffersNoFixWithoutTheParameters(test *testing.T) {
	test.Parallel()
	result := rule_testing.RunGiven(test, ObjectShorthand, objectShorthandFile, "({ key:  => { return value; } });",
		objectShorthandOf(`["always", {"avoidExplicitReturnArrows": true}]`))
	rule_testing.ExpectFindings(test, result, "expectedMethodShorthand")
	if len(result.Diagnostics[0].Fixes) != 0 {
		test.Errorf("offers a fix without the parameters: %v", result.Diagnostics[0].Fixes)
	}
}
