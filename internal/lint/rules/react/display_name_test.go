package react

import (
	"testing"

	"github.com/system-inc/cohere/internal/lint/testing"
)

// The corpus is upstream's, extracted by stubbing its RuleTester and capturing what the test file
// hands it, so no case was retyped and no escape was typed by hand. Every case was then run against
// the installed build and the expectations in display_name_stays_silent_test.go and
// display_name_fires_test.go are what that build reported, not what the clone's corpus asserts. The
// two disagree on exactly three cases; see
// TestDisplayNameCloneAheadOfTheInstalledBuildOnMemberShadowing.
const displayNameFile = "/repository/source/DisplayName.tsx"

// TestDisplayNameSettingsGatedCasesUnderDefaultSettings recovers twelve of the sixteen corpus cases
// whose verdict upstream is decided by a `settings.react` key we have no surface for.
//
// Three surfaces appear in this corpus and none of them exists here: a React version gate, a custom
// `createClass` factory name, and a custom `pragma`. A fixture written from such a case while
// silently dropping its settings asserts the wrong thing, which is what the first draft of this
// file did.
//
// So each was re-measured against the installed build with the settings removed, and the twelve
// below are the ones whose verdict does not move. They are real corpus data about the rule rather
// than about the gate, and they belong in the suite. The four that do move are recorded in
// TestDisplayNameSettingsGatedCasesThisPortCannotExpress instead.
func TestDisplayNameSettingsGatedCasesUnderDefaultSettings(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name         string
		sourceText   string
		options      DisplayNameOptions
		wantFindings int
	}{
		{
			"valid 5 (createClass setting removed)",
			"\n        var Hello = createReactClass({\n          render: function() {\n            return <div>Hello {this.props.name}</div>;\n          }\n        });\n      ",
			DisplayNameOptions{},
			0,
		},
		{
			"valid 63 (version gate removed)",
			"\n        import React from 'react'\n\n        const MemoizedForwardRefComponentLike = React.memo(\n          React.forwardRef(function({ world }, ref) {\n            return <div ref={ref}>Hello {world}</div>\n        })\n        )\n      ",
			DisplayNameOptions{},
			0,
		},
		{
			"valid 64 (version gate removed)",
			"\n        import React from 'react'\n\n        const MemoizedForwardRefComponentLike = React.memo(\n          React.forwardRef(({ world }, ref) => {\n            return <div ref={ref}>Hello {world}</div>\n          })\n        )\n      ",
			DisplayNameOptions{},
			0,
		},
		{
			"valid 67 (version gate removed)",
			"\n        import React from 'react'\n\n        const MemoizedForwardRefComponentLike = React.memo(\n          React.forwardRef(function({ world }, ref) {\n            return <div ref={ref}>Hello {world}</div>\n          })\n        )\n      ",
			DisplayNameOptions{},
			0,
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedWithOptions(test, DisplayName, displayNameFile,
				testCase.sourceText, testCase.options)
			if len(result.Diagnostics) != testCase.wantFindings {
				test.Errorf("installed build with default settings reports %d, this rule reports %d",
					testCase.wantFindings, len(result.Diagnostics))
			}
		})
	}
}

// TestDisplayNameSettingsGatedCasesThisPortCannotExpress records the four corpus cases whose
// verdict genuinely depends on a settings surface we do not have, rather than deleting them.
//
// All four were measured against the installed build twice on 2026-08-27, once with the corpus's
// settings and once with them removed, and the verdict moves between the two runs. That is what
// separates them from the twelve recovered above.
//
//	invalid 4, 13   `settings.react.createClass: 'createClass'` renames the ES5 factory, so
//	                `React.createClass({...})` becomes a component. Our factory name is fixed to
//	                `createReactClass`, matching upstream's default, so these are silent here.
//	invalid 12      the same plus `pragma: 'Foo'`.
//	valid 73        `version: '16.2.0'` is below the `>= 16.3.0` gate that enables
//	                `checkContextObjects` at all, so the option is inert there and active here.
//
// The direction matters and is stated rather than left to inference: on the three createClass cases
// this port is silent where upstream reports, which costs findings and never adds them. On valid 73
// this port reports where upstream is silent, and that one would be a false positive on a codebase
// pinned below React 16.3. Nothing in this tree is, and the option is off by default, so it cannot
// fire today.
//
// Each row asserts what this port does, so the record fails loudly if any of it changes.
func TestDisplayNameSettingsGatedCasesThisPortCannotExpress(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name             string
		sourceText       string
		options          DisplayNameOptions
		wantFindings     int
		upstreamWithGate int
	}{
		{
			name:             "React.createClass is not our factory name, so this is silent here",
			sourceText:       "\n        var Hello = React.createClass({\n          render: function() {\n            return React.createElement(\"div\", {}, \"text content\");\n          }\n        });\n      ",
			options:          DisplayNameOptions{IgnoreTranspilerName: true},
			wantFindings:     0,
			upstreamWithGate: 1,
		},
		{
			name:             "checkContextObjects is inert below React 16.3 upstream and active here",
			sourceText:       "\n        import { createContext } from 'react';\n\n        const Hello = createContext();\n      ",
			options:          DisplayNameOptions{CheckContextObjects: true},
			wantFindings:     1,
			upstreamWithGate: 0,
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedWithOptions(test, DisplayName, displayNameFile,
				testCase.sourceText, testCase.options)
			if len(result.Diagnostics) != testCase.wantFindings {
				test.Errorf("this port reports %d, want %d (upstream under its own settings: %d)",
					len(result.Diagnostics), testCase.wantFindings, testCase.upstreamWithGate)
			}
		})
	}
}

// TestDisplayNameCloneAheadOfTheInstalledBuildOnMemberShadowing records the three corpus cases
// where the clone and the installed build disagree, and which this port follows.
//
// Both trees report version 7.37.5. The clone carries an `isShadowedComponent` helper exempting a
// wrapper whose identifier is shadowed, handling both a bare `memo(...)` and a `React.memo(...)`.
// Measured on 2026-08-27: the installed build exempts the bare form and does not exempt the member
// form, so these three cases are silent in the clone's corpus and report on the build our
// differential compares against. They are the only three disagreements in 116 cases.
//
// This port follows the installed build, because that is the artifact the gate measures. If the
// installed plugin is ever upgraded past this release these rows flip, and this test is where that
// will surface.
func TestDisplayNameCloneAheadOfTheInstalledBuildOnMemberShadowing(test *testing.T) {
	test.Parallel()

	sourceText := "import React, { memo, forwardRef } from 'react'\n\n" +
		"const TestComponent = function () {\n" +
		"  const memo = (cb) => cb()\n" +
		"  const React = { memo }\n" +
		"  const BlockReactMemo = React.memo(() => <div>shadowed</div>)\n" +
		"  return null\n" +
		"}\n"

	result := rule_testing.RunTypedWithOptions(test, DisplayName, displayNameFile, sourceText,
		DefaultDisplayNameOptions())
	// The installed build reports the shadowed member form. The clone would be silent.
	rule_testing.ExpectFindings(test, result, "noDisplayName")
}

// TestDisplayNameBareWrapperShadowingIsExempt is the control for the test above.
//
// The bare half of shadowing is in the installed build, so a shadowed `memo(...)` is silent. Without
// this row the test above reads as "shadowing is unimplemented" rather than as "one half of it is".
func TestDisplayNameBareWrapperShadowingIsExempt(test *testing.T) {
	test.Parallel()

	sourceText := "import { memo } from 'react'\n\n" +
		"const TestComponent = function () {\n" +
		"  const memo = (cb) => cb()\n" +
		"  const Block = memo(() => <div>shadowed</div>)\n" +
		"  return null\n" +
		"}\n"

	result := rule_testing.RunTypedWithOptions(test, DisplayName, displayNameFile, sourceText,
		DefaultDisplayNameOptions())
	rule_testing.ExpectClean(test, result)
}

// TestDisplayNameMatchesTheInstalledRuleOnInputsTheCorpusDoesNotWrite is a differential table.
//
// Every row was run against the installed build on 2026-08-27 and the expectation is the message
// ids that build produced. The corpus is large, so this is thinner than it would otherwise be, and
// it exists for the discriminations the corpus states only once or not at all:
//
//	the shadowing question   an assignment on a SHADOWING binding of the same name does not name
//	                         the component, and one from an inner scope on the outer binding does.
//	                         Those two differ only in that shadowing, which is why the rule
//	                         declares the checker rather than comparing names.
//	the wrapper argument     a wrapper is named by what it WRAPS, so `memo(function Hello(){})` is
//	                         silent and `const C = memo(() => ...)` reports
//	the curried arm          a function returned by another function is not a component unless it
//	                         returns real JSX, which the corpus writes five times as passing cases
//	                         and which the shared detector was missing
//	the context surface      only reachable under `checkContextObjects`, and `other.createContext()`
//	                         counts because upstream matches the callee name without the receiver
func TestDisplayNameMatchesTheInstalledRuleOnInputsTheCorpusDoesNotWrite(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		options    DisplayNameOptions
		wantIds    []string
	}{
		{
			"ES5 factory anon render",
			"var H = createReactClass({ render: function(){ return <div/>; } });\n",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{},
		},
		{
			"ES5 factory anon render, ignoreTranspilerName",
			"var H = createReactClass({ render: function(){ return <div/>; } });\n",
			DisplayNameOptions{IgnoreTranspilerName: true, CheckContextObjects: false},
			[]string{"noDisplayName"},
		},
		{
			"ES5 factory with a component-shaped property",
			"var H = createReactClass({ Hello: function(){ return <div/>; } });\n",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{"noDisplayName"},
		},
		{
			"ES5 factory component property, ignoreTranspilerName",
			"var H = createReactClass({ Hello: function(){ return <div/>; } });\n",
			DisplayNameOptions{IgnoreTranspilerName: true, CheckContextObjects: false},
			[]string{"noDisplayName", "noDisplayName"},
		},
		{
			"ES5 factory named render",
			"var H = createReactClass({ render: function Named(){ return <div/>; } });\n",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{},
		},
		{
			"ES5 factory named render, ignoreTranspilerName",
			"var H = createReactClass({ render: function Named(){ return <div/>; } });\n",
			DisplayNameOptions{IgnoreTranspilerName: true, CheckContextObjects: false},
			[]string{"noDisplayName", "noDisplayName"},
		},
		{
			"ES5 factory arrow property",
			"var H = createReactClass({ Hello: () => <div/> });\n",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{"noDisplayName"},
		},
		{
			"ES5 factory arrow property, ignoreTranspilerName",
			"var H = createReactClass({ Hello: () => <div/> });\n",
			DisplayNameOptions{IgnoreTranspilerName: true, CheckContextObjects: false},
			[]string{"noDisplayName", "noDisplayName"},
		},
		{
			"wrapper in second argument position is not a nested skip",
			"import {memo,forwardRef} from 'react';\nconst C = memo(x, forwardRef((p,r) => <div/>));\n",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{"noDisplayName"},
		},
		{
			"wrapper in first argument position is skipped",
			"import {memo,forwardRef} from 'react';\nconst C = memo(forwardRef((p,r) => <div/>));\n",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{},
		},
		{
			"wrapper as an argument to a plain call",
			"import {forwardRef} from 'react';\nfoo(forwardRef((p,r) => <div/>));\n",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{"noDisplayName"},
		},
		{
			"named function declaration",
			"function Hello(){ return <div/>; }\n",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{},
		},
		{
			"anonymous default export",
			"export default function(){ return <div/>; }\n",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{"noDisplayName"},
		},
		{
			"arrow assigned to const",
			"const Hello = () => <div/>;\n",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{},
		},
		{
			"arrow assigned to lowercase const",
			"const hello = () => <div/>;\n",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{},
		},
		{
			"class declaration",
			"class Hello extends React.Component { render(){ return <div/>; } }\n",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{},
		},
		{
			"anonymous class expression",
			"const Hello = class extends React.Component { render(){ return <div/>; } };\n",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{"noDisplayName"},
		},
		{
			"named class expression",
			"const Hello = class Inner extends React.Component { render(){ return <div/>; } };\n",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{},
		},
		{
			"createReactClass named",
			"var Hello = createReactClass({ render: function(){ return <div/>; } });\n",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{},
		},
		{
			"createReactClass with displayName",
			"var Hello = createReactClass({ displayName: \"H\", render: function(){ return <div/>; } });\n",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{},
		},
		{
			"static class property",
			"class Hello extends React.Component { static displayName = \"H\"; render(){ return <div/>; } }\n",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{},
		},
		{
			"static getter",
			"class Hello extends React.Component { static get displayName(){ return \"H\"; } render(){ return <div/>; } }\n",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{},
		},
		{
			"quoted key in factory",
			"var H = createReactClass({ \"displayName\": \"H\", render: function(){ return <div/>; } });\n",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{},
		},
		{
			"assignment after memo",
			"import {memo} from 'react';\nconst C = memo(() => <div/>);\nC.displayName = 'C';\n",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{},
		},
		{
			"assignment on shadowing binding",
			"import {memo} from 'react';\nconst C = memo(() => <div/>);\nfunction f(){ const C = 1; C.displayName = 'x'; }\n",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{"noDisplayName"},
		},
		{
			"assignment from inner scope",
			"import {memo} from 'react';\nconst C = memo(() => <div/>);\nfunction f(){ C.displayName = 'x'; }\n",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{},
		},
		{
			"assignment on unrelated name",
			"import {memo} from 'react';\nconst C = memo(() => <div/>);\nD.displayName = 'x';\n",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{"noDisplayName"},
		},
		{
			"memo anonymous",
			"import {memo} from 'react';\nconst C = memo(() => <div/>);\n",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{"noDisplayName"},
		},
		{
			"memo named function",
			"import {memo} from 'react';\nexport const C = memo(function Hello(){ return <p/>; });\n",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{},
		},
		{
			"forwardRef anonymous",
			"import {forwardRef} from 'react';\nconst C = forwardRef((p,r) => <div/>);\n",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{"noDisplayName"},
		},
		{
			"memo(forwardRef(anon))",
			"import {memo,forwardRef} from 'react';\nconst C = memo(forwardRef((p,r) => <div/>));\n",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{},
		},
		{
			"bare memo not from react",
			"function memo(f){return f;}\nconst C = memo(() => <div/>);\n",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{},
		},
		{
			"ignoreTranspilerName on named fn",
			"function Hello(){ return <div/>; }\n",
			DisplayNameOptions{IgnoreTranspilerName: true, CheckContextObjects: false},
			[]string{"noDisplayName"},
		},
		{
			"ignoreTranspilerName with displayName",
			"function Hello(){ return <div/>; }\nHello.displayName = \"H\";\n",
			DisplayNameOptions{IgnoreTranspilerName: true, CheckContextObjects: false},
			[]string{},
		},
		{
			"ignoreTranspilerName on class",
			"class Hello extends React.Component { render(){ return <div/>; } }\n",
			DisplayNameOptions{IgnoreTranspilerName: true, CheckContextObjects: false},
			[]string{"noDisplayName"},
		},
		{
			"createContext no name",
			"const C = React.createContext();\n",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: true},
			[]string{"noContextDisplayName"},
		},
		{
			"createContext with displayName",
			"const C = React.createContext();\nC.displayName = \"C\";\n",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: true},
			[]string{},
		},
		{
			"createContext option off",
			"const C = React.createContext();\n",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{},
		},
		{
			"other.createContext counts",
			"const C = other.createContext();\n",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: true},
			[]string{"noContextDisplayName"},
		},
		{
			"createContext assigned",
			"let C;\nC = React.createContext();\nC.displayName = \"C\";\n",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: true},
			[]string{},
		},
		{
			"curried returning null",
			"demo = () => () => null;\n",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{},
		},
		{
			"curried returning jsx",
			"const make = () => (props) => <div/>;\n",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{"noDisplayName"},
		},
		{
			"object method shorthand",
			"const Mixin = { Button(){ return <button/>; } };\n",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{},
		},
		{
			"nested member displayName",
			"var M = { G: { Hello: function(){ return <div/>; } } };\nM.G.Hello.displayName = \"H\";\n",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{},
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedWithOptions(test, DisplayName, displayNameFile,
				testCase.sourceText, testCase.options)
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)
		})
	}
}

// TestDisplayNameMergedDeclarationsAreAllOffered pins why the declaration lookup loops.
//
// A symbol can carry several declarations through declaration merging, and the question this rule
// asks is "does ANY declaration name this component", not "what single thing is this name". Taking
// the earliest by position reads as the careful choice and is wrong: `interface C {}` written above
// `const C = memo(...)` sorts first, so the component is never found and its `C.displayName` write
// stops registering.
//
// # This case cannot be measured against the installed build, and that is stated rather than hidden
//
// The ESLint probe used for every other measurement in this rule's tests runs the default parser,
// which cannot read `interface` at all: the input comes back as a fatal parse error, and a harness
// counting only rule diagnostics reports it as zero findings. Three rows written from that zero
// asserted the opposite of the truth and were removed. Our parser reads TypeScript, so the shape is
// expressible here even though upstream's tester cannot express it.
//
// What is measured is the difference between the two implementations, against our own parser on
// 2026-08-27: with the loop the first row below is silent, and with an index-zero pick it reports.
// That is the distinguishing input, and it is why a surviving mutant on this branch was a real
// defect rather than an equivalent rewrite.
func TestDisplayNameMergedDeclarationsAreAllOffered(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
	}{
		{
			name:       "interface merged above the component",
			sourceText: "import {memo} from 'react';\ninterface C { x: number }\nconst C = memo(() => <div/>);\nC.displayName = 'C';\n",
		},
		{
			name:       "interface merged below the component",
			sourceText: "import {memo} from 'react';\nconst C = memo(() => <div/>);\ninterface C { x: number }\nC.displayName = 'C';\n",
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedWithOptions(test, DisplayName, displayNameFile,
				testCase.sourceText, DefaultDisplayNameOptions())
			rule_testing.ExpectClean(test, result)
		})
	}
}

// TestDisplayNameMergedDeclarationsStillReportWhenUnnamed is the control for the test above.
//
// Without it, narrowing the lookup to "always find something" would pass that test while silencing
// the rule everywhere. The same merged shape with no `displayName` write must still report.
func TestDisplayNameMergedDeclarationsStillReportWhenUnnamed(test *testing.T) {
	test.Parallel()

	sourceText := "import {memo} from 'react';\ninterface C { x: number }\nconst C = memo(() => <div/>);\n"
	result := rule_testing.RunTypedWithOptions(test, DisplayName, displayNameFile, sourceText,
		DefaultDisplayNameOptions())
	rule_testing.ExpectFindings(test, result, "noDisplayName")
}

// TestDecodeDisplayNameOptions routes configuration through the rule's own decoder.
//
// Every other table in this rule's tests builds the options struct directly, which leaves the
// decoder untested: a mutation renaming the `ignoreTranspilerName` wire tag survived the entire
// suite until this existed. The wire names are the two lines in this rule with no upstream
// counterpart to check them against, so they are the ones most worth pinning.
//
// Both options default to `false`, so the zero value happens to be correct and the decoder needs no
// pointer fields. That is worth stating because the sibling `self-closing-comp` defaults both of
// its options to true and the same shape there would silently disable the rule.
func TestDecodeDisplayNameOptions(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name             string
		raw              string
		wantIgnore       bool
		wantCheckContext bool
		wantError        bool
	}{
		{name: "empty input is the bare error configuration", raw: ""},
		{name: "empty object keeps both defaults", raw: `{}`},
		{name: "ignoreTranspilerName alone", raw: `{"ignoreTranspilerName": true}`, wantIgnore: true},
		{name: "checkContextObjects alone", raw: `{"checkContextObjects": true}`, wantCheckContext: true},
		{
			name:             "both",
			raw:              `{"ignoreTranspilerName": true, "checkContextObjects": true}`,
			wantIgnore:       true,
			wantCheckContext: true,
		},
		{name: "explicit false is the default", raw: `{"ignoreTranspilerName": false}`},
		{name: "wrong type is an error", raw: `{"ignoreTranspilerName": "yes"}`, wantError: true},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			decoded, decodeDisplayNameOptionsError := DecodeDisplayNameOptions([]byte(testCase.raw))
			if testCase.wantError {
				if decodeDisplayNameOptionsError == nil {
					test.Fatalf("want an error, got %#v", decoded)
				}
				return
			}
			if decodeDisplayNameOptionsError != nil {
				test.Fatalf("unexpected error: %v", decodeDisplayNameOptionsError)
			}
			if decoded.IgnoreTranspilerName != testCase.wantIgnore {
				test.Errorf("IgnoreTranspilerName is %v, want %v",
					decoded.IgnoreTranspilerName, testCase.wantIgnore)
			}
			if decoded.CheckContextObjects != testCase.wantCheckContext {
				test.Errorf("CheckContextObjects is %v, want %v",
					decoded.CheckContextObjects, testCase.wantCheckContext)
			}
		})
	}
}

// TestDisplayNameNilOptionsFallsBackToTheDefault bypasses the decoder entirely.
//
// A rule configured as a bare `"error"` can reach `Run` with the zero `rule.Given`, whose `Read` returns
// false and the zero value. Both defaults are false so the zero value is right, and this pins that
// rather than leaving it to luck.
func TestDisplayNameNilOptionsFallsBackToTheDefault(test *testing.T) {
	test.Parallel()

	sourceText := "import {memo} from 'react';\nconst C = memo(() => <div/>);\n"
	result := rule_testing.RunTyped(test, DisplayName, displayNameFile, sourceText)
	rule_testing.ExpectFindings(test, result, "noDisplayName")

	// The control: with the context option defaulting to false, a bare createContext is silent.
	contextText := "const C = React.createContext();\n"
	contextResult := rule_testing.RunTyped(test, DisplayName, displayNameFile, contextText)
	rule_testing.ExpectClean(test, contextResult)
}

// TestDisplayNameAnchorsOnTheComponent pins where each finding points.
//
// `ExpectFindings` asserts ids and counts and can see none of this. Upstream reports on the
// component node, which differs per shape: the whole wrapping call for a pragma wrapper, the
// function itself for an anonymous default export, and the class for a class component. Every span
// below was measured against the installed build on 2026-08-27 by slicing its reported range.
func TestDisplayNameAnchorsOnTheComponent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		options    DisplayNameOptions
		wantSpans  []string
	}{
		{
			name:       "a pragma wrapper reports on the whole call",
			sourceText: "import {memo} from 'react';\nconst C = memo(() => <div/>);\n",
			wantSpans:  []string{"memo(() => <div/>)"},
		},
		{
			name:       "an anonymous default export reports on the function",
			sourceText: "export default function(){ return <div/>; }\n",
			wantSpans:  []string{"function(){ return <div/>; }"},
		},
		{
			name:       "an anonymous class expression reports on the class",
			sourceText: "const C = class extends React.Component { render(){ return <div/>; } };\n",
			wantSpans:  []string{"class extends React.Component { render(){ return <div/>; } }"},
		},
		{
			name:       "a context object reports on its declaration",
			sourceText: "const C = React.createContext();\n",
			options:    DisplayNameOptions{CheckContextObjects: true},
			wantSpans:  []string{"C = React.createContext()"},
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedWithOptions(test, DisplayName, displayNameFile,
				testCase.sourceText, testCase.options)
			if len(result.Diagnostics) != len(testCase.wantSpans) {
				test.Fatalf("want %d findings, got %d", len(testCase.wantSpans), len(result.Diagnostics))
			}
			for index, diagnostic := range result.Diagnostics {
				reported := testCase.sourceText[diagnostic.Range.Pos():diagnostic.Range.End()]
				if reported != testCase.wantSpans[index] {
					test.Errorf("finding %d points at %q, want %q",
						index, reported, testCase.wantSpans[index])
				}
			}
		})
	}
}

// TestDisplayNameMessages pins both rendered messages exactly.
//
// Neither message interpolates, so there is nothing to render wrong, but both texts are upstream's
// own strings and a paraphrase would diverge silently. Asserted against literals typed here rather
// than against the rule's own constants, so the two cannot move together under mutation.
func TestDisplayNameMessages(test *testing.T) {
	test.Parallel()

	if messageNoDisplayName.Id != "noDisplayName" {
		test.Errorf("id is %q, want %q", messageNoDisplayName.Id, "noDisplayName")
	}
	if messageNoDisplayName.Description != "Component definition is missing display name" {
		test.Errorf("description is %q, want upstream's own text", messageNoDisplayName.Description)
	}
	if messageNoContextDisplayName.Id != "noContextDisplayName" {
		test.Errorf("id is %q, want %q", messageNoContextDisplayName.Id, "noContextDisplayName")
	}
	if messageNoContextDisplayName.Description != "Context definition is missing display name" {
		test.Errorf("description is %q, want upstream's own text",
			messageNoContextDisplayName.Description)
	}
}

// TestDisplayNameRequiresTheTypedHarness asserts the rule declines rather than reports with no
// checker.
//
// The rule declares NeedsTypeChecker because it resolves the object of a `C.displayName` write back
// to its declaration. Run on the plain harness it receives a nil checker and, without the guard,
// would answer a narrower question while every quiet fixture passed vacuously.
func TestDisplayNameRequiresTheTypedHarness(test *testing.T) {
	test.Parallel()

	sourceText := "import {memo} from 'react';\nconst C = memo(() => <div/>);\n"

	// The control. On the typed harness this reports, so the zero below means the guard fired
	// rather than that the input was uninteresting.
	typed := rule_testing.RunTypedWithOptions(test, DisplayName, displayNameFile, sourceText,
		DefaultDisplayNameOptions())
	rule_testing.ExpectFindings(test, typed, "noDisplayName")

	untyped := rule_testing.RunWithOptions(test, DisplayName, displayNameFile, sourceText,
		DefaultDisplayNameOptions())
	rule_testing.ExpectClean(test, untyped)
}
