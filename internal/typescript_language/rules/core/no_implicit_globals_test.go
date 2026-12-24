package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// implicitGlobalsFile is where the fixtures pretend to live.
const implicitGlobalsFile = "/repository/source/ImplicitGlobals.ts"

// implicitGlobalsScript is the sloppy JavaScript script the leak half can still fire in.
const implicitGlobalsScript = "/repository/source/ImplicitGlobals.js"

// implicitGlobalsScriptTsConfiguration is the typed harness's project with TypeScript's own module detection
// rather than `force`, so a file with no import or export is a script, and with JavaScript allowed.
const implicitGlobalsScriptTsConfiguration = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"moduleDetection": "auto",
		"allowJs": true,
		"types": []
	},
	"include": ["**/*.ts", "**/*.js"]
}`

// implicitGlobalsSloppyScriptTsConfiguration is the same project with `strict` off, which tsgo ignores
// in deciding strictness, so a TypeScript script there is still strict (#8skx4es).
var implicitGlobalsSloppyScriptTsConfiguration = strings.Replace(
	implicitGlobalsScriptTsConfiguration, `"strict": true`, `"strict": false`, 1)

// runImplicitGlobalsAsAScript builds a typed program in which the fixture is a script: sloppy for a
// .js file, and strict for a .ts one whatever its tsconfig says.
func runImplicitGlobalsAsAScript(
	test *testing.T,
	fileName string,
	sourceText string,
	options NoImplicitGlobalsSettings,
) rule_testing.Result {
	test.Helper()
	return runImplicitGlobalsAsAScriptUnder(test, implicitGlobalsScriptTsConfiguration, fileName, sourceText, options)
}

// runImplicitGlobalsAsAScriptUnder is runImplicitGlobalsAsAScript with the project's tsconfig given.
func runImplicitGlobalsAsAScriptUnder(
	test *testing.T,
	configuration string,
	fileName string,
	sourceText string,
	options NoImplicitGlobalsSettings,
) rule_testing.Result {
	test.Helper()
	return rule_testing.RunTypedFilesWithSetupAndOptions(test, NoImplicitGlobals,
		map[string]string{fileName: sourceText}, fileName, options, func(directory string) {
			path := filepath.Join(directory, "tsconfig.json")
			if writeError := os.WriteFile(
				path,
				[]byte(configuration),
				0o644,
			); writeError != nil {
				test.Fatalf("writing the script tsconfig: %v", writeError)
			}
		})
}

// implicitGlobalsOptions routes the option through the rule's own exported decoder.
func implicitGlobalsOptions(test *testing.T, lexicalBindings bool) NoImplicitGlobalsSettings {
	test.Helper()
	raw, encodeError := json.Marshal(map[string]bool{"lexicalBindings": lexicalBindings})
	if encodeError != nil {
		test.Fatalf("could not marshal the option: %v", encodeError)
	}
	decoded, decodeNoImplicitGlobalsOptionsError := DecodeNoImplicitGlobalsOptions(raw)
	if decodeNoImplicitGlobalsOptionsError != nil {
		test.Fatalf("the decoder refused %s: %v", raw, decodeNoImplicitGlobalsOptionsError)
	}
	return decoded
}

// Each half is decided by what the file is, so the fixtures build each kind of file on purpose.
//
// The declaration halves fire only in a script, since a module has no global scope. The leak half
// fires only in sloppy code, since in strict code an assignment to an undeclared name throws, and it
// needs the checker to ask whether a name was ever declared. Three harnesses give three kinds of file:
//
//	the untyped harness               a script, with no checker, so only the declaration halves
//	the typed harness                 a module (it forces module detection), strict throughout
//	runImplicitGlobalsAsAScript       a typed script: a .js one sloppy, so both halves fire, and a
//	                                  .ts one strict whatever its tsconfig, so only declarations do
//
// Measured with controls in TestNoImplicitGlobalsReadsWhatTheFileIs below.

// The corpus is ESLint's own, imported from eslint/tests/lib/rules/no-implicit-globals.js.
//
// Upstream ships 129 pass and 116 fail. 51 pass and 33 fail are expressible here; the rest
// need eslint configuration surfaces this tool does not have, and each exclusion is counted
// rather than silently dropped:
//
//	configured globals      22 pass, 2 fail
//	/*global*/ directive    21 pass, 49 fail
//	/*exported*/ directive  20 pass, 27 fail
//	module source type      15 pass, 2 fail
//	readonly globals only   3 fail, two of them in TestNoImplicitGlobalsDeclinesRedeclarations
//
// The cases were extracted by loading upstream's tester with a stubbed RuleTester and rendering
// these literals from that JSON, so nothing was retyped. The generator refuses a case holding a
// byte outside printable ASCII.
func TestNoImplicitGlobalsFiresOnGlobalDeclarations(test *testing.T) {
	test.Parallel()

	cases := []struct {
		sourceText      string
		lexicalBindings bool
		messages        []string
	}{
		{"var foo = 1;", false, []string{"globalNonLexicalBinding"}},
		{"function foo() {}", false, []string{"globalNonLexicalBinding"}},
		{"function *foo() {}", false, []string{"globalNonLexicalBinding"}},
		{"async function foo() {}", false, []string{"globalNonLexicalBinding"}},
		{"async function *foo() {}", false, []string{"globalNonLexicalBinding"}},
		{"var foo = function() {};", false, []string{"globalNonLexicalBinding"}},
		{"var foo = function foo() {};", false, []string{"globalNonLexicalBinding"}},
		{"var foo = function*() {};", false, []string{"globalNonLexicalBinding"}},
		{"var foo = function *foo() {};", false, []string{"globalNonLexicalBinding"}},
		{"var foo = 1, bar = 2;", false, []string{"globalNonLexicalBinding", "globalNonLexicalBinding"}},
		{"const a = 1;", true, []string{"globalLexicalBinding"}},
		{"let a;", true, []string{"globalLexicalBinding"}},
		{"let a = 1;", true, []string{"globalLexicalBinding"}},
		{"class A {}", true, []string{"globalLexicalBinding"}},
		{"const a = 1; const b = 2;", true, []string{"globalLexicalBinding", "globalLexicalBinding"}},
		{"const a = 1, b = 2;", true, []string{"globalLexicalBinding", "globalLexicalBinding"}},
		{"let a, b = 1;", true, []string{"globalLexicalBinding", "globalLexicalBinding"}},
		{
			"const a = 1; let b; class C {}",
			true,
			[]string{"globalLexicalBinding", "globalLexicalBinding", "globalLexicalBinding"},
		},
		{
			"const [a, b, ...c] = [];",
			true,
			[]string{"globalLexicalBinding", "globalLexicalBinding", "globalLexicalBinding"},
		},
		{
			"let { a, foo: b, bar: { c } } = {};",
			true,
			[]string{"globalLexicalBinding", "globalLexicalBinding", "globalLexicalBinding"},
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.sourceText, func(test *testing.T) {
			test.Parallel()
			// The untyped harness, because a script is the only place these can fire.
			result := rule_testing.RunWithOptions(test, NoImplicitGlobals, implicitGlobalsFile,
				testCase.sourceText, implicitGlobalsOptions(test, testCase.lexicalBindings))
			rule_testing.ExpectFindings(test, result, testCase.messages...)
		})
	}
}

// The leak half, which asks resolution whether a name was ever declared, in the sloppy script it
// can still fire in.
//
// It is not gated on the assignment being at the top level, because a leak creates a global from a
// function too. Upstream's window.foo = function() { bar = 1; } is the case that says so: the
// assignment is inside a function and it still reports.
func TestNoImplicitGlobalsFiresOnLeaks(test *testing.T) {
	test.Parallel()

	cases := []struct {
		sourceText string
		messages   []string
	}{
		{"foo = 1", []string{"globalVariableLeak"}},
		{"foo = function() {};", []string{"globalVariableLeak"}},
		{"foo = function*() {};", []string{"globalVariableLeak"}},
		{"window.foo = function() { bar = 1; }", []string{"globalVariableLeak"}},
		{"(function() {}(foo = 1));", []string{"globalVariableLeak"}},
		{"for (foo in {});", []string{"globalVariableLeak"}},
		{"for (foo of []);", []string{"globalVariableLeak"}},
		{"window.foo = { bar() { foo = 1 } }", []string{"globalVariableLeak"}},
		{"foo = 1, bar = 2;", []string{"globalVariableLeak", "globalVariableLeak"}},
		{"foo = bar = 1", []string{"globalVariableLeak", "globalVariableLeak"}},
		{"[foo, bar] = [];", []string{"globalVariableLeak", "globalVariableLeak"}},
	}

	for _, testCase := range cases {
		test.Run(testCase.sourceText, func(test *testing.T) {
			test.Parallel()
			result := runImplicitGlobalsAsAScript(test, implicitGlobalsScript, testCase.sourceText,
				implicitGlobalsOptions(test, false))
			rule_testing.ExpectFindings(test, result, testCase.messages...)
		})
	}
}

// Two upstream cases report from both halves at once, which a sloppy script shows in one run. The
// declarations are reported first, since the declaration half runs first.
func TestNoImplicitGlobalsFiresFromBothHalves(test *testing.T) {
	test.Parallel()

	cases := []struct {
		sourceText string
		messages   []string
	}{
		{"foo = 1; var bar;", []string{"globalNonLexicalBinding", "globalVariableLeak"}},
		{"var foo = bar = 1;", []string{"globalNonLexicalBinding", "globalVariableLeak"}},
	}

	for _, testCase := range cases {
		test.Run(testCase.sourceText, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test, runImplicitGlobalsAsAScript(test, implicitGlobalsScript,
				testCase.sourceText, implicitGlobalsOptions(test, true)), testCase.messages...)
		})
	}
}

// The clean cases, which are where the rule's real discrimination lives.
//
// Most wrap a declaration in a function or a block, which is exactly the fix the messages
// recommend, so a port reporting a declaration without checking whether it is at the top level
// reports nearly all of them. The lexicalBindings rows are the other half: a global let or const
// is clean by default and reports only when the option asks.
//
// Run through the untyped harness and a sloppy typed script, because a clean case must stay clean in
// the one place both halves can fire. A case clean only where the rule cannot fire is not evidence.
func TestNoImplicitGlobalsStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		sourceText      string
		lexicalBindings bool
	}{
		{"this.foo = 1;", false},
		{"this.foo = function() {};", false},
		{"this.foo = function bar() {};", false},
		{"typeof function() {}", false},
		{"typeof function foo() {}", false},
		{"(function() {}) + (function foo() {})", false},
		{"typeof function *foo() {}", false},
		{"typeof async function foo() {}", false},
		{"typeof async function *foo() {}", false},
		{"(function() { var foo = 1; })();", false},
		{"(function() { function foo() {} })();", false},
		{"(function() { function *foo() {} })();", false},
		{"(function() { async function foo() {} })();", false},
		{"(function() { async function *foo() {} })();", false},
		{"const foo = 1; let bar; class Baz {}", false},
		{"const foo = 1; let bar; class Baz {}", false},
		{"const Array = 1; let Object; class Math {}", false},
		{"typeof class {}", true},
		{"typeof class foo {}", true},
		{"{ const foo = 1; let bar; class Baz {} }", true},
		{"(function() { const foo = 1; let bar; class Baz {} })();", true},
		{"window.foo = (function() { const bar = 1; let baz; class Quux {} return function () {} })();", true},
		{"const foo = 1;", false},
		{"let foo = 1;", false},
		{"let foo = function() {};", false},
		{"const foo = function() {};", false},
		{"class Foo {}", false},
		{"(function() { let foo = 1; })();", false},
		{"(function() { const foo = 1; })();", false},
		{"foo", false},
		{"foo + bar", false},
		{"foo(bar)", false},
		{"foo++", false},
		{"--foo", false},
		{"foo += 1", false},
		{"foo ||= 1", false},
		{"'use strict';foo = 1;", false},
		{"(function() {'use strict'; foo = 1; })();", false},
		{"{ class Foo { constructor() { bar = 1; } baz() { bar = 1; } } }", false},
		{"Foo.bar = 1;", false},
		{"Utils.foo = 1;", false},
		{"Utils.foo = function() {};", false},
		{"window.foo = 1;", false},
		{"window.foo = function() {};", false},
		{"window.foo = function foo() {};", false},
		{"self.foo = 1;", false},
		{"self.foo = function() {};", false},
		{"++foo", false},
		{"foo--", false},
		{"Array.from = 1;", false},
		{"Object['assign'] = 1;", false},
	}

	for _, testCase := range cases {
		test.Run(testCase.sourceText, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, rule_testing.RunWithOptions(test, NoImplicitGlobals,
				implicitGlobalsFile, testCase.sourceText, implicitGlobalsOptions(test, testCase.lexicalBindings)))
			rule_testing.ExpectClean(test, runImplicitGlobalsAsAScript(test, implicitGlobalsScript,
				testCase.sourceText, implicitGlobalsOptions(test, testCase.lexicalBindings)))
		})
	}
}

// The message this port declines, pinned rather than left as silence.
//
// Upstream reports redeclarationOfReadonlyGlobal for a script's `var Array`. This port reports the same place as
// the global declaration it also is, so the gap is only that the finding does not say the stronger thing.
func TestNoImplicitGlobalsDeclinesRedeclarations(test *testing.T) {
	test.Parallel()

	for _, sourceText := range []string{"var Array = 1", "var Array = 1; Array = 2;"} {
		test.Run(sourceText, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(test, NoImplicitGlobals, implicitGlobalsFile, sourceText,
				implicitGlobalsOptions(test, true))
			rule_testing.ExpectFindings(test, result, "globalNonLexicalBinding")
		})
	}
}

// What the file is decides each half, measured with controls in each kind of file.
//
// A module has no global scope and is strict, so neither half fires. A TypeScript script is strict
// whatever its tsconfig says, `strict: false` included, so its top-level var is still a global and
// reports while its assignment to an undeclared name throws and leaks nothing (#hks3djf, #jjfa7qb,
// #8skx4es).
// A sloppy JavaScript script reports both. The untyped harness has no checker, so it shows only the
// declaration half.
func TestNoImplicitGlobalsReadsWhatTheFileIs(test *testing.T) {
	test.Parallel()

	run := map[string]func(test *testing.T, sourceText string) rule_testing.Result{
		"the untyped harness": func(test *testing.T, sourceText string) rule_testing.Result {
			return rule_testing.RunWithOptions(
				test,
				NoImplicitGlobals,
				implicitGlobalsFile,
				sourceText,
				implicitGlobalsOptions(test, true),
			)
		},
		"a module": func(test *testing.T, sourceText string) rule_testing.Result {
			return rule_testing.RunTypedWithOptions(
				test,
				NoImplicitGlobals,
				implicitGlobalsFile,
				sourceText,
				implicitGlobalsOptions(test, true),
			)
		},
		"a TypeScript script": func(test *testing.T, sourceText string) rule_testing.Result {
			return runImplicitGlobalsAsAScript(
				test,
				implicitGlobalsFile,
				sourceText,
				implicitGlobalsOptions(test, true),
			)
		},
		"a TypeScript script under strict false": func(test *testing.T, sourceText string) rule_testing.Result {
			// Without the replacement the row reads the strict project and proves nothing.
			if !strings.Contains(implicitGlobalsSloppyScriptTsConfiguration, `"strict": false`) {
				test.Fatalf("the sloppy tsconfig doesn't turn strict off: %s",
					implicitGlobalsSloppyScriptTsConfiguration)
			}
			return runImplicitGlobalsAsAScriptUnder(
				test,
				implicitGlobalsSloppyScriptTsConfiguration,
				implicitGlobalsFile,
				sourceText,
				implicitGlobalsOptions(test, true),
			)
		},
		"a sloppy JavaScript script": func(test *testing.T, sourceText string) rule_testing.Result {
			return runImplicitGlobalsAsAScript(
				test,
				implicitGlobalsScript,
				sourceText,
				implicitGlobalsOptions(test, true),
			)
		},
	}
	cases := []struct {
		file       string
		sourceText string
		messages   []string
	}{
		{"the untyped harness", "var foo = 1;", []string{"globalNonLexicalBinding"}},
		{"the untyped harness", "foo = 1", nil},
		{"a module", "var foo = 1;", nil},
		{"a module", "foo = 1", nil},
		{"a TypeScript script", "var foo = 1;", []string{"globalNonLexicalBinding"}},
		{"a TypeScript script", "foo = 1", nil},
		{"a TypeScript script", "foo = 1; var bar;", []string{"globalNonLexicalBinding"}},
		// The row that discriminates: a rule reading `strict` reports a leak here, as this one did.
		{"a TypeScript script under strict false", "foo = 1", nil},
		{"a TypeScript script under strict false", "foo = 1; var bar;", []string{"globalNonLexicalBinding"}},
		{"a sloppy JavaScript script", "var foo = 1;", []string{"globalNonLexicalBinding"}},
		{"a sloppy JavaScript script", "foo = 1", []string{"globalVariableLeak"}},
		{"a sloppy JavaScript script", "foo = 1; var bar;", []string{"globalNonLexicalBinding", "globalVariableLeak"}},
		// A JavaScript module is strict by being a module, with no compiler option involved.
		{"a sloppy JavaScript script", "export {}; foo = 1", nil},
	}

	for _, testCase := range cases {
		test.Run(testCase.file+": "+testCase.sourceText, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test, run[testCase.file](test, testCase.sourceText), testCase.messages...)
		})
	}
}

// Strict mode suppresses the leak, and a class body is strict with no directive written.
//
// In strict mode an assignment to an undeclared name throws rather than creating a global, so there
// is nothing to leak. This does not appear in upstream's rule body at all: it falls out of
// eslint-scope declining to record an implicit global in a strict scope, which is why a port reading
// only the rule file misses it and reports ordinary code.
//
// The class row is the one most likely to be missed, since nothing in the source says "strict". It
// was a live false positive in this port before these cases existed. Every expectation measured
// against the installed rule.
func TestNoImplicitGlobalsIsSilentInStrictMode(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		messages   []string
	}{
		{"the control, which does leak", "foo = 1;", []string{"globalVariableLeak"}},
		{"a file level use strict", "'use strict';foo = 1;", nil},
		{"a function level use strict", "(function() {'use strict'; foo = 1; })();", nil},
		{"a class body, strict with no directive",
			"{ class Foo { constructor() { bar = 1; } baz() { bar = 1; } } }", nil},
		{"a directive that is not use strict still leaks", "'use asm';foo = 1;", []string{"globalVariableLeak"}},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test, runImplicitGlobalsAsAScript(test, implicitGlobalsScript,
				testCase.sourceText, implicitGlobalsOptions(test, false)), testCase.messages...)
		})
	}
}

// The decoder's own shapes, which no source fixture can reach.
//
// Upstream's default for lexicalBindings is `false`, so the zero value happens to be right here and
// the usual default-inversion hazard does not apply. It is decoded through a pointer anyway so an
// explicit false stays distinguishable from an absent key, and this test is what would notice if the
// default ever moved and the pointer were dropped as redundant.
func TestDecodeNoImplicitGlobalsOptions(test *testing.T) {
	test.Parallel()

	test.Run("an absent option leaves lexical bindings off", func(test *testing.T) {
		test.Parallel()
		decoded, decodeNoImplicitGlobalsOptionsError := DecodeNoImplicitGlobalsOptions(nil)
		if decodeNoImplicitGlobalsOptionsError != nil {
			test.Fatalf("the decoder refused an absent option: %v", decodeNoImplicitGlobalsOptionsError)
		}
		if decoded.LexicalBindings {
			test.Error("expected lexicalBindings to default to false")
		}
	})

	test.Run("an empty object leaves it off", func(test *testing.T) {
		test.Parallel()
		decoded, decodeNoImplicitGlobalsOptionsError := DecodeNoImplicitGlobalsOptions(json.RawMessage(`{}`))
		if decodeNoImplicitGlobalsOptionsError != nil {
			test.Fatalf("the decoder refused an empty object: %v", decodeNoImplicitGlobalsOptionsError)
		}
		if decoded.LexicalBindings {
			test.Error("expected lexicalBindings to stay false")
		}
	})

	test.Run("an explicit true turns it on", func(test *testing.T) {
		test.Parallel()
		decoded, decodeNoImplicitGlobalsOptionsError := DecodeNoImplicitGlobalsOptions(
			json.RawMessage(`{"lexicalBindings":true}`),
		)
		if decodeNoImplicitGlobalsOptionsError != nil {
			test.Fatalf("the decoder refused an explicit true: %v", decodeNoImplicitGlobalsOptionsError)
		}
		if !decoded.LexicalBindings {
			test.Error("expected lexicalBindings to be true")
		}
	})

	test.Run("a bare severity leaves the rule on its default", func(test *testing.T) {
		test.Parallel()
		// A rule configured as "error" is handed no options, which arrives at Run unconfigured
		// rather than as settings. Asserting through the rule covers the fallback inside Run,
		// which no decoder test can reach: a global const must stay clean.
		rule_testing.ExpectClean(test, rule_testing.Run(test, NoImplicitGlobals,
			implicitGlobalsFile, "const a = 1;"))
		rule_testing.ExpectFindings(test, rule_testing.Run(test, NoImplicitGlobals,
			implicitGlobalsFile, "var a = 1;"), "globalNonLexicalBinding")
	})
}

// A `var` in a script is global however deep it is written, until a function, a class's static block or a namespace
// holds it. Any other declaration belongs to its block, so it is global only where it has none but the file. Each row's
// answer and span is ESLint 10.8.1's, asked with lexicalBindings on, but for the span of a name in a pattern, where
// ESLint points at the whole declarator.
func TestNoImplicitGlobalsReadsTheScopeADeclarationLandsIn(test *testing.T) {
	test.Parallel()

	cases := []struct {
		sourceText string
		// reported is the text of each finding, none where the rule stays silent
		reported []string
	}{
		{"if (1) { var foo; }", []string{"foo"}},
		{"if (1) var foo;", []string{"foo"}},
		{"if (1) {} else { var foo; }", []string{"foo"}},
		{"{ { var foo; } }", []string{"foo"}},
		{"for (var foo in {});", []string{"foo"}},
		{"for (var foo of []);", []string{"foo"}},
		{"for (var foo = 0;;);", []string{"foo = 0"}},
		{"for (;;) { var foo; }", []string{"foo"}},
		{"while (1) { var foo; }", []string{"foo"}},
		{"do { var foo; } while (1);", []string{"foo"}},
		{"try { var a; } catch { var b; } finally { var c; }", []string{"a", "b", "c"}},
		{"try {} catch (foo) { var foo; }", []string{"foo"}},
		{"switch (1) { case 1: var a; default: var b; }", []string{"a", "b"}},
		{"x: { var foo; }", []string{"foo"}},
		{"if (1) { var { foo, bar: [baz] } = {}; }", []string{"foo", "baz"}},
		{"var foo; if (1) { var foo = 1; }", []string{"foo", "foo = 1"}},
		{"if (1) function foo() {}", []string{"function foo() {}"}},
		{"x: function foo() {}", []string{"function foo() {}"}},

		{"{ let foo; const bar = 1; class Baz {} }", nil},
		{"for (let foo of []);", nil},
		{"{ using foo = null; }", nil},
		{"for (using foo of []);", nil},
		{"try {} catch (foo) {}", nil},
		{"{ function foo() {} }", nil},
		{"switch (1) { case 1: function foo() {} }", nil},
		{"(function () { if (1) { var foo; } })();", nil},
		{"(() => { for (var foo of []); })();", nil},
		{"({ foo() { var foo; }, get bar() { var bar; return bar; } });", nil},
		{"(class { static { if (1) { var foo; } } });", nil},
		{"(class { foo = () => { var foo; }; });", nil},
		{"if (1) { var foo; } export {};", nil},
	}

	for _, testCase := range cases {
		test.Run(testCase.sourceText, func(test *testing.T) {
			test.Parallel()
			result := runImplicitGlobalsAsAScript(test, implicitGlobalsScript, testCase.sourceText,
				implicitGlobalsOptions(test, true))
			expectImplicitGlobalsReported(test, result, testCase.reported)
		})
	}

	// A namespace is TypeScript's own, so these two are asked of a TypeScript script.
	for _, sourceText := range []string{"namespace N { var foo = 1; }", "namespace N { if (1) { var foo = 1; } }"} {
		test.Run(sourceText, func(test *testing.T) {
			test.Parallel()
			result := runImplicitGlobalsAsAScript(test, implicitGlobalsFile, sourceText,
				implicitGlobalsOptions(test, true))
			expectImplicitGlobalsReported(test, result, nil)
		})
	}
}

// expectImplicitGlobalsReported holds a run's findings to the text each points at, in order, all of them for a `var` or
// a function that lands in the global scope.
func expectImplicitGlobalsReported(test *testing.T, result rule_testing.Result, reported []string) {
	test.Helper()
	source := result.SourceFile.Text()
	found := []string{}
	for _, finding := range result.Diagnostics {
		if finding.Message.Id != "globalNonLexicalBinding" {
			test.Errorf("reported %s", finding.Message.Id)
		}
		found = append(found, source[finding.Range.Pos():finding.Range.End()])
	}
	if !slices.Equal(found, reported) {
		test.Errorf("reported %q, want %q", found, reported)
	}
}

// The finding points at the declared name, not at the whole statement.
//
// Upstream reports the VariableDeclarator and the FunctionDeclaration, so a var reports on
// `foo = 1` rather than on `var foo = 1;`, and every ExpectFindings assertion above is satisfied by
// either reading.
func TestNoImplicitGlobalsPointsAtTheDeclaration(test *testing.T) {
	test.Parallel()

	result := rule_testing.RunWithOptions(test, NoImplicitGlobals, implicitGlobalsFile,
		"var foo = 1;", implicitGlobalsOptions(test, false))
	rule_testing.ExpectFindings(test, result, "globalNonLexicalBinding")
	source := result.SourceFile.Text()
	reported := source[result.Diagnostics[0].Range.Pos():result.Diagnostics[0].Range.End()]
	if reported != "foo = 1" {
		test.Errorf("expected the finding on the whole declarator, pointed at %q", reported)
	}

	leak := runImplicitGlobalsAsAScript(test, implicitGlobalsScript, "foo = 1", implicitGlobalsOptions(test, false))
	rule_testing.ExpectFindings(test, leak, "globalVariableLeak")
	leakSource := leak.SourceFile.Text()
	leakReported := leakSource[leak.Diagnostics[0].Range.Pos():leak.Diagnostics[0].Range.End()]
	if leakReported != "foo" {
		test.Errorf("expected the leak finding on the assigned name, pointed at %q", leakReported)
	}
}
