package react

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/lint/testing"
)

// noTyposFile is where the fixtures pretend to live.
//
// A `.tsx` name because several cases carry JSX. There is no file gate, and
// `TestNoTyposHasNoFileGate` reports in a `.ts` file too.
const noTyposFile = "/repository/source/NoTypos.tsx"

// The corpus is `eslint-plugin-react`'s own, extracted rather than retyped.
//
// `/tmp/lint-sources/eslint-plugin-react/tests/lib/rules/no-typos.js` holds 43 valid and 53 invalid
// cases. Every string in TestNoTyposFires and TestNoTyposStaysSilent was pulled out of that file by
// loading it with a stubbed `RuleTester` and serializing the captured object to JSON, then emitted
// into their tables by a generator. No case was typed by hand.
//
// All 96 were run against the installed build, 7.37.5, through the ESLint Linter API with the
// TypeScript parser, and the two authorities agreed on 95.
//
// # The one case they disagree about is held back, and the cause is an ESLint version
//
// `/** @extends React.Component */ class MyComponent extends BaseComponent {}` followed by
// `MyComponent.PROPTYPES = {}` is asserted as reporting in the clone and is silent on the installed
// build. The cause is `componentUtil.isExplicitComponent`, which calls `sourceCode.getJSDocComment`;
// that method was removed in ESLint 9, so the branch cannot fire any more. Measured under both the
// TypeScript parser and the default one, with a control confirming the same class reports when it
// extends `React.Component` for real. Recorded in `TestNoTyposJsDocComponentAnnotationIsNotHonored`
// rather than dropped, so the whole corpus stays accounted for.
//
// # The invalid table asserts the rendered text as well as the id
//
// Four of the eight ids interpolate a name, and two of those interpolate two, so an id assertion
// alone cannot see a message naming the wrong thing. The fourth column is the exact string the
// installed build rendered, captured in the same run that verified the ids, and it is asserted as a
// substring because this port rewrites the wording while keeping the interpolated values.

// runNoTypos drives the rule on an untyped program.
//
// `Run` rather than `RunTyped`: every question is syntactic. The one place upstream resolves a name
// through its registry is the member-assignment arm, and that is reproduced by searching the file
// for the declaration rather than by asking the checker, because the registry is doing the same
// thing. `TestNoTyposNeedsNoChecker` pins that both harnesses agree.
func runNoTypos(test *testing.T, sourceText string) rule_testing.Result {
	test.Helper()
	return rule_testing.Run(test, NoTypos, noTyposFile, sourceText)
}

// TestNoTyposJsDocComponentAnnotationIsNotHonored records the one corpus case held back.
//
// The clone asserts that a class annotated `/** @extends React.Component */` counts as a component,
// so a mis-cased static property on it reports. The installed build is silent, because
// `componentUtil.isExplicitComponent` reads the annotation through `sourceCode.getJSDocComment` and
// that method was removed in ESLint 9.
//
// Measured under the TypeScript parser and the default parser, both silent, with the control below
// confirming the same shape reports when the class extends `React.Component` for real. So the
// silence is the annotation path being dead rather than anything else declining, and silence is what
// this port produces.
func TestNoTyposJsDocComponentAnnotationIsNotHonored(test *testing.T) {
	test.Parallel()

	const annotated = "/** @extends React.Component */\nclass MyComponent extends BaseComponent {}\nMyComponent.PROPTYPES = {};\n"
	rule_testing.ExpectClean(test, runNoTypos(test, annotated))

	// The control. Without it, the silence above would be indistinguishable from a rule that cannot
	// see a member assignment at all.
	const real = "declare const React: any;\nclass MyComponent extends React.Component {}\nMyComponent.PROPTYPES = {};\n"
	rule_testing.ExpectFindings(test, runNoTypos(test, real), "typoStaticClassProp")
}

// TestNoTyposImportBindingsGateThePropTypeArms pins the guard that makes two ids inert.
//
// `checkValidProp` returns immediately when neither package name is known, so a file that imports
// neither `prop-types` nor `react` produces no prop-type findings however misspelled it is. That is
// upstream's guard and it is easy to drop, because the corpus imports one of the two in nearly every
// case. Every verdict measured on the installed build.
//
// The source-order rows are the reason this rule walks the file rather than registering per-kind
// listeners: upstream sets the binding as ESLint reaches the import, so a propTypes object written
// above the import sees no binding.
func TestNoTyposImportBindingsGateThePropTypeArms(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		wantIds    []string
	}{
		{
			"with a prop-types import the typo reports",
			"import PropTypes from 'prop-types';\ndeclare const React: any;\nclass Foo extends React.Component {}\nFoo.propTypes = { a: PropTypes.strng };\n",
			[]string{"typoPropType"},
		},
		{
			"with NO import at all the same typo is silent",
			"declare const PropTypes: any;\ndeclare const React: any;\nclass Foo extends React.Component {}\nFoo.propTypes = { a: PropTypes.strng };\n",
			nil,
		},
		{
			"an import written BELOW the usage does not bind it",
			"declare const React: any;\nclass Foo extends React.Component {}\nFoo.propTypes = { a: PropTypes.strng };\nimport PropTypes from 'prop-types';\n",
			nil,
		},
		{
			"the react namespace binds the pre-15.5 spelling",
			"import React from 'react';\nclass Foo extends React.Component {}\nFoo.propTypes = { a: React.PropTypes.strng };\n",
			[]string{"typoPropType"},
		},
		{
			"a named PropTypes specifier from react binds the bare name",
			"import { PropTypes } from 'react';\ndeclare const React: any;\nclass Foo extends React.Component {}\nFoo.propTypes = { a: PropTypes.strng };\n",
			[]string{"typoPropType"},
		},
		{
			"a renamed PropTypes specifier binds the local name",
			"import { PropTypes as PT } from 'react';\ndeclare const React: any;\nclass Foo extends React.Component {}\nFoo.propTypes = { a: PT.strng };\n",
			[]string{"typoPropType"},
		},
		// The rows above cannot see the import guard on their own, and a mutant deleting it survived
		// them: with no import both the guard and `isPropTypesPackage` decline, so both versions
		// reach silence by different routes. The three below separate them. A chain qualifier
		// reached through a call never consults `isPropTypesPackage` at all, so the import guard is
		// the only thing deciding, and it flips on whether either package has been named.
		{
			"a call-chain typo is silent with no import",
			"declare function something(): any;\ndeclare const React: any;\nclass Foo extends React.Component {}\nFoo.propTypes = { a: something().isRequird };\n",
			nil,
		},
		{
			"the same typo reports once react is imported",
			"import React from 'react';\ndeclare function something(): any;\nclass Foo extends React.Component {}\nFoo.propTypes = { a: something().isRequird };\n",
			[]string{"typoPropTypeChain"},
		},
		{
			"and reports once prop-types is imported",
			"import PropTypes from 'prop-types';\ndeclare function something(): any;\ndeclare const React: any;\nclass Foo extends React.Component {}\nFoo.propTypes = { a: something().isRequird };\n",
			[]string{"typoPropTypeChain"},
		},
		{
			"a side-effect prop-types import reports its own id",
			"import 'prop-types';\n",
			[]string{"noPropTypesBinding"},
		},
		{
			"a side-effect react import reports its own id",
			"import 'react';\n",
			[]string{"noReactBinding"},
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test, runNoTypos(test, testCase.sourceText), testCase.wantIds...)
		})
	}
}

// TestNoTyposReturningJsxDecidesTheMemberArm pins upstream's isReturningJSX.
//
// The member-assignment arm accepts a class component or a non-class whose own body returns JSX.
// That predicate is narrower than it sounds and the corpus barely exercises it. Every row measured
// on the installed build before it was written here.
//
// The last row is the one a port is most likely to get wrong: JSX inside a nested callback belongs
// to that callback, not to the enclosing function, so a component that only maps over items and
// returns null does not count.
func TestNoTyposReturningJsxDecidesTheMemberArm(test *testing.T) {
	test.Parallel()

	const preamble = "import PropTypes from 'prop-types';\ndeclare const items: any[];\n"
	cases := []struct {
		name       string
		sourceText string
		wantIds    []string
	}{
		{
			"a function returning JSX counts",
			preamble + "function Foo() { return <div/>; }\nFoo.PropTypes = {};\n",
			[]string{"typoStaticClassProp"},
		},
		{
			"an arrow with an implicit JSX body counts",
			preamble + "const Foo = () => <div/>;\nFoo.PropTypes = {};\n",
			[]string{"typoStaticClassProp"},
		},
		{
			"a function returning null does NOT count",
			preamble + "function Foo() { return null; }\nFoo.PropTypes = {};\n",
			nil,
		},
		{
			"a function returning a string does NOT count",
			preamble + "function Foo() { return 'x'; }\nFoo.PropTypes = {};\n",
			nil,
		},
		{"a function returning nothing does NOT count", preamble + "function Foo() { }\nFoo.PropTypes = {};\n", nil},
		{
			"there is no name gate, lowercase counts too",
			preamble + "function foo() { return <div/>; }\nfoo.PropTypes = {};\n",
			[]string{"typoStaticClassProp"},
		},
		{
			"a nested return counts",
			preamble +
				"declare const x: boolean;\nfunction Foo() { if(x) { return <div/>; } return null; }\nFoo.PropTypes = {};\n",
			[]string{"typoStaticClassProp"},
		},
		// Parenthesized returns. Upstream's parser folds parentheses away so these reach its JSX
		// test as bare elements; ours keeps them, and without an unwrapping loop eight of the
		// corpus's own reporting cases went silent, because wrapping a returned element in
		// parentheses is how a multi-line component is ordinarily written. The double form is why
		// the unwrap is a loop rather than one step.
		{
			"a parenthesized JSX return counts",
			preamble + "function Foo() { return (<div/>); }\nFoo.PropTypes = {};\n",
			[]string{"typoStaticClassProp"},
		},
		{
			"a doubly parenthesized JSX return counts",
			preamble + "function Foo() { return ((<div/>)); }\nFoo.PropTypes = {};\n",
			[]string{"typoStaticClassProp"},
		},
		{
			"a parenthesized non-JSX return still does not",
			preamble + "function Foo() { return (null); }\nFoo.PropTypes = {};\n",
			nil,
		},
		{
			"JSX only inside a callback does NOT count",
			preamble + "function Foo() { items.map(() => <div/>); return null; }\nFoo.PropTypes = {};\n",
			nil,
		},
		// The row above cannot see the nested-function skip, and a mutant removing it survived: an
		// arrow's JSX is a concise body rather than a return statement, so the walk never meets a
		// return there and both versions reach silence. These two carry an explicit `return` inside
		// a nested function, which is the only shape where the skip alone decides. Both measured
		// silent on the installed build.
		{
			"a nested function DECLARATION returning JSX does not count",
			preamble + "function Foo() { function Inner() { return <div/>; } return null; }\nFoo.PropTypes = {};\n",
			nil,
		},
		{"a nested function EXPRESSION returning JSX does not count", preamble +
			"function Foo() { const f = function() { return <div/>; }; return null; }\nFoo.PropTypes = {};\n", nil},
		{
			"a correct spelling is clean either way",
			preamble + "function Foo() { return <div/>; }\nFoo.propTypes = {};\n",
			nil,
		},
		{"a plain object is not a component", preamble + "const foo = { a: 1 };\nfoo.PropTypes = {};\n", nil},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test, runNoTypos(test, testCase.sourceText), testCase.wantIds...)
		})
	}
}

// TestNoTyposAcceptsEveryPropTypesModuleKey pins the accept set, quirks included.
//
// Upstream takes `Object.keys(require('prop-types'))` wholesale, so three module helpers that are
// not prop types at all are accepted: `checkPropTypes`, `resetWarningCache`, and the package's own
// `PropTypes` self-reference. That is an accident rather than a decision, and reproducing it matters
// because narrowing the set would report where upstream is silent. Measured on the installed build.
func TestNoTyposAcceptsEveryPropTypesModuleKey(test *testing.T) {
	test.Parallel()

	const preamble = "import PropTypes from 'prop-types';\ndeclare const React: any;\nclass Foo extends React.Component {}\n"
	accepted := []string{
		"array", "bigint", "bool", "func", "number", "object", "string", "symbol",
		"any", "arrayOf", "element", "elementType", "instanceOf", "node", "objectOf",
		"oneOf", "oneOfType", "shape", "exact",
		// The three that are module helpers rather than prop types.
		"checkPropTypes", "resetWarningCache", "PropTypes",
	}
	for _, name := range accepted {
		test.Run("accepts "+name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runNoTypos(test,
				preamble+"Foo.propTypes = { a: PropTypes."+name+" };\n"))
		})
	}

	for _, name := range []string{"strng", "boolean", "Array", "func2"} {
		test.Run("rejects "+name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test, runNoTypos(test,
				preamble+"Foo.propTypes = { a: PropTypes."+name+" };\n"), "typoPropType")
		})
	}
}

// TestNoTyposRecursesThroughShapeAndOneOfType pins the two recursive arms.
//
// `shape(...)` walks its object literal and `oneOfType([...])` walks each element, and every other
// call is left alone. The corpus covers these; these rows pin the boundary, which it does not.
func TestNoTyposRecursesThroughShapeAndOneOfType(test *testing.T) {
	test.Parallel()

	const preamble = "import PropTypes from 'prop-types';\ndeclare const React: any;\nclass Foo extends React.Component {}\n"
	cases := []struct {
		name       string
		sourceText string
		wantIds    []string
	}{
		{
			"a typo inside shape reports",
			preamble + "Foo.propTypes = { a: PropTypes.shape({ b: PropTypes.strng }) };\n",
			[]string{"typoPropType"},
		},
		{
			"a typo inside oneOfType reports",
			preamble + "Foo.propTypes = { a: PropTypes.oneOfType([PropTypes.strng]) };\n",
			[]string{"typoPropType"},
		},
		{
			"a typo nested two deep reports",
			preamble + "Foo.propTypes = { a: PropTypes.shape({ b: PropTypes.shape({ c: PropTypes.strng }) }) };\n",
			[]string{"typoPropType"},
		},
		// Only three property names have their object walked, and `defaultProps` is deliberately
		// not among them: it holds values rather than validators, so a name that looks like a
		// misspelled prop type there is just data. A mutant widening the gate to every property
		// survived the rest of this suite until this row existed. Measured silent on the installed
		// build, with the three walked names beside it as controls.
		{"a defaultProps object is NOT walked", preamble + "Foo.defaultProps = { a: PropTypes.strng };\n", nil},
		{
			"a contextTypes object IS walked",
			preamble + "Foo.contextTypes = { a: PropTypes.strng };\n",
			[]string{"typoPropType"},
		},
		{
			"a childContextTypes object IS walked",
			preamble + "Foo.childContextTypes = { a: PropTypes.strng };\n",
			[]string{"typoPropType"},
		},
		{"another call is not walked", preamble + "Foo.propTypes = { a: PropTypes.instanceOf(Thing) };\n", nil},
		{
			"oneOf is not walked, its arguments are values",
			preamble + "Foo.propTypes = { a: PropTypes.oneOf(['strng']) };\n",
			nil,
		},
		{
			"a chain qualifier after shape reports",
			preamble + "Foo.propTypes = { a: PropTypes.shape({}).isRequird };\n",
			[]string{"typoPropTypeChain"},
		},
		{
			"a correct chain after shape is clean",
			preamble + "Foo.propTypes = { a: PropTypes.shape({}).isRequired };\n",
			nil,
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test, runNoTypos(test, testCase.sourceText), testCase.wantIds...)
		})
	}
}

// TestNoTyposLifecycleArmsAreIndependent pins that one name can trip two judgments.
//
// A method whose lowercased name is `getderivedstatefromprops` and which is not declared `static`
// reports `staticLifecycleMethod`, and if its casing also differs it reports `typoLifecycleMethod`
// as well. Upstream emits both, in that order, which no single-id fixture can see.
func TestNoTyposLifecycleArmsAreIndependent(test *testing.T) {
	test.Parallel()

	const head = "declare const React: any;\nclass Foo extends React.Component { "
	cases := []struct {
		name       string
		sourceText string
		wantIds    []string
	}{
		{
			"correct casing without static reports only the static id",
			head + "getDerivedStateFromProps() {} }\n",
			[]string{"staticLifecycleMethod"},
		},
		{
			"wrong casing without static reports BOTH, static first",
			head + "getderivedstatefromprops() {} }\n",
			[]string{"staticLifecycleMethod", "typoLifecycleMethod"},
		},
		{
			"wrong casing WITH static reports only the typo id",
			head + "static getderivedstatefromprops() {} }\n",
			[]string{"typoLifecycleMethod"},
		},
		{
			"correct casing with static is clean",
			head + "static getDerivedStateFromProps() {} }\n",
			nil,
		},
		{
			"an instance lifecycle typo reports one id",
			head + "ComponentDidMount() {} }\n",
			[]string{"typoLifecycleMethod"},
		},
		{
			"an instance lifecycle spelled right is clean",
			head + "componentDidMount() {} }\n",
			nil,
		},
		{
			"a method that is not a lifecycle name is clean",
			head + "SomethingElse() {} }\n",
			nil,
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test, runNoTypos(test, testCase.sourceText), testCase.wantIds...)
		})
	}
}

// TestNoTyposSpans asserts where each finding points.
//
// The two casing ids point at the key, the two prop-type ids point at the offending identifier
// inside the chain, and the two lifecycle ids point at the whole member. Those are three different
// anchors that no id assertion can tell apart, and getting one wrong means underlining a whole
// method where upstream underlines one word.
func TestNoTyposSpans(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		wantTexts  []string
	}{
		{
			"a static class property points at the key",
			"declare const React: any;\nclass Foo extends React.Component { static PropTypes = {}; }",
			[]string{"PropTypes"},
		},
		{
			"a member assignment points at the property name",
			"declare const React: any;\nclass Foo extends React.Component {}\nFoo.PropTypes = {};",
			[]string{"PropTypes"},
		},
		{
			"a prop type typo points at the misspelled name",
			"import PropTypes from 'prop-types';\ndeclare const React: any;\nclass Foo extends React.Component {}\nFoo.propTypes = { a: PropTypes.strng };",
			[]string{"strng"},
		},
		{
			"a chain typo points at the qualifier",
			"import PropTypes from 'prop-types';\ndeclare const React: any;\nclass Foo extends React.Component {}\nFoo.propTypes = { a: PropTypes.string.isRequird };",
			[]string{"isRequird"},
		},
		{
			"a lifecycle typo points at the whole method",
			"declare const React: any;\nclass Foo extends React.Component { ComponentDidMount() {} }",
			[]string{"ComponentDidMount() {}"},
		},
		{
			"a createReactClass property typo points at the key",
			"declare function createReactClass(spec: any): any;\ncreateReactClass({ PropTypes: {} });",
			[]string{"PropTypes"},
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runNoTypos(test, testCase.sourceText)
			if len(result.Diagnostics) != len(testCase.wantTexts) {
				test.Fatalf("got %d findings, want %d", len(result.Diagnostics), len(testCase.wantTexts))
			}
			source := result.SourceFile.Text()
			for index, diagnostic := range result.Diagnostics {
				got := source[diagnostic.Range.Pos():diagnostic.Range.End()]
				if got != testCase.wantTexts[index] {
					test.Errorf("finding %d points at %q, want %q", index, got, testCase.wantTexts[index])
				}
			}
		})
	}
}

// TestNoTyposMessagesReadAsWritten pins the interpolated text.
//
// Four ids interpolate and two of those interpolate twice, so a format slot filled with the wrong
// value passes every id assertion in this rule's tests. Asserted against literals typed here rather
// than against the rule's own constants, because comparing a diagnostic to the constant it was
// reported with is an equality whose two sides move together under mutation.
func TestNoTyposMessagesReadAsWritten(test *testing.T) {
	test.Parallel()

	propertyType := runNoTypos(test,
		"import PropTypes from 'prop-types';\ndeclare const React: any;\nclass Foo extends React.Component {}\nFoo.propTypes = { a: PropTypes.strng };\n")
	rule_testing.ExpectFindings(test, propertyType, "typoPropType")
	if !strings.Contains(propertyType.Diagnostics[0].Message.Description, "`strng` is not a prop type") {
		test.Errorf("typoPropType reads %q", propertyType.Diagnostics[0].Message.Description)
	}

	chain := runNoTypos(test,
		"import PropTypes from 'prop-types';\ndeclare const React: any;\nclass Foo extends React.Component {}\nFoo.propTypes = { a: PropTypes.string.isRequird };\n")
	rule_testing.ExpectFindings(test, chain, "typoPropTypeChain")
	if !strings.Contains(chain.Diagnostics[0].Message.Description, "`isRequird` is not it") {
		test.Errorf("typoPropTypeChain reads %q", chain.Diagnostics[0].Message.Description)
	}

	// The two-slot message. A format string reusing one value in both slots would read
	// "ComponentDidMount calls ComponentDidMount", which is exactly the defect the port brief
	// records from a rule whose 37 fixtures all agreed with a wrong message.
	lifecycle := runNoTypos(test,
		"declare const React: any;\nclass Foo extends React.Component { ComponentDidMount() {} }\n")
	rule_testing.ExpectFindings(test, lifecycle, "typoLifecycleMethod")
	description := lifecycle.Diagnostics[0].Message.Description
	if !strings.Contains(description, "`ComponentDidMount` is spelled with the wrong casing") {
		test.Errorf("typoLifecycleMethod is missing the actual name: %q", description)
	}
	if !strings.Contains(description, "React calls `componentDidMount`") {
		test.Errorf("typoLifecycleMethod is missing the expected name: %q", description)
	}

	static := runNoTypos(test,
		"declare const React: any;\nclass Foo extends React.Component { getDerivedStateFromProps() {} }\n")
	rule_testing.ExpectFindings(test, static, "staticLifecycleMethod")
	if !strings.Contains(
		static.Diagnostics[0].Message.Description,
		"`getDerivedStateFromProps` is a static lifecycle method",
	) {
		test.Errorf("staticLifecycleMethod reads %q", static.Diagnostics[0].Message.Description)
	}
}

// TestNoTyposComponentGate pins what counts as a component on each arm.
//
// A plain class is not one, and only `createReactClass` counts on the object side: the shelf's
// `react.IsEs5ComponentCall` also accepts `createClass` and the namespaced spelling, and upstream's
// `isES5Component` accepts neither because its createClass pragma defaults to `createReactClass`.
func TestNoTyposComponentGate(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		wantIds    []string
	}{
		{"a class with no heritage is not a component", "class Foo { static PropTypes = {}; }\n", nil},
		{
			"a foreign base is not a component",
			"declare const Other: any;\nclass Foo extends Other.Component { static PropTypes = {}; }\n",
			nil,
		},
		{
			"a React.Component class is",
			"declare const React: any;\nclass Foo extends React.Component { static PropTypes = {}; }\n",
			[]string{"typoStaticClassProp"},
		},
		{
			"a bare Component class is",
			"declare const Component: any;\nclass Foo extends Component { static PropTypes = {}; }\n",
			[]string{"typoStaticClassProp"},
		},
		{
			"createReactClass counts",
			"declare function createReactClass(spec: any): any;\ncreateReactClass({ PropTypes: {} });\n",
			[]string{"typoPropDeclaration"},
		},
		{
			"a bare createClass does not",
			"declare function createClass(spec: any): any;\ncreateClass({ PropTypes: {} });\n",
			nil,
		},
		{"React.createClass does not", "declare const React: any;\nReact.createClass({ PropTypes: {} });\n", nil},
		// The namespaced form of the pragma does count, and this port was silent on it at first.
		// Eleven corpus cases are written this way and every one of them caught it. The row below it
		// is the control that keeps the namespace load-bearing.
		{
			"React.createReactClass counts",
			"declare const React: any;\nReact.createReactClass({ PropTypes: {} });\n",
			[]string{"typoPropDeclaration"},
		},
		{
			"a foreign namespace on the pragma does not",
			"declare const Other: any;\nOther.createReactClass({ PropTypes: {} });\n",
			nil,
		},
		{"a bare object literal is not a component", "const x = { PropTypes: {} };\n", nil},
		{
			"a non-static class property is not checked",
			"declare const React: any;\nclass Foo extends React.Component { PropTypes = {}; }\n",
			nil,
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test, runNoTypos(test, testCase.sourceText), testCase.wantIds...)
		})
	}
}

// TestNoTyposTwoIdsForTheSameCasingError pins which id each surface produces.
//
// A class reports `typoStaticClassProp` and a createReactClass object reports `typoPropDeclaration`,
// and the two carry different text. A port collapsing them would pass every count assertion.
func TestNoTyposTwoIdsForTheSameCasingError(test *testing.T) {
	test.Parallel()

	class := runNoTypos(test,
		"declare const React: any;\nclass Foo extends React.Component { static PropTypes = {}; }\n")
	rule_testing.ExpectFindings(test, class, "typoStaticClassProp")
	if !strings.HasPrefix(class.Diagnostics[0].Message.Description, "This static property is spelled") {
		test.Errorf("class reads %q", class.Diagnostics[0].Message.Description)
	}

	object := runNoTypos(test,
		"declare function createReactClass(spec: any): any;\ncreateReactClass({ PropTypes: {} });\n")
	rule_testing.ExpectFindings(test, object, "typoPropDeclaration")
	if !strings.HasPrefix(object.Diagnostics[0].Message.Description, "This property is spelled") {
		test.Errorf("object reads %q", object.Diagnostics[0].Message.Description)
	}
}

// TestNoTyposNeedsNoChecker pins that this rule is syntactic.
func TestNoTyposNeedsNoChecker(test *testing.T) {
	test.Parallel()

	const source = "declare const React: any;\nclass Foo extends React.Component { static PropTypes = {}; }\n"
	rule_testing.ExpectFindings(test, rule_testing.Run(test, NoTypos, noTyposFile, source), "typoStaticClassProp")
	rule_testing.ExpectFindings(test, rule_testing.RunTyped(test, NoTypos, noTyposFile, source), "typoStaticClassProp")
}

// TestNoTyposHasNoFileGate reports in a `.ts` file, not only in `.tsx`.
//
// Three shipped rules in this package carried a `.tsx`-only gate that was oxc residue, each with a
// test asserting the gate, so the suite locked the bug in. This pins the opposite. The source
// carries no JSX, because JSX in a `.ts` file is a syntax error and a case that failed to parse
// would be silent for a reason unrelated to any gate.
func TestNoTyposHasNoFileGate(test *testing.T) {
	test.Parallel()

	const source = "declare const React: any;\nclass Foo extends React.Component { static PropTypes = {}; }\n"
	for _, fileName := range []string{
		"/repository/source/NoTypos.tsx",
		"/repository/source/NoTypos.ts",
	} {
		test.Run(fileName, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test, rule_testing.Run(test, NoTypos, fileName, source), "typoStaticClassProp")
		})
	}
}

// TestNoTyposSurvivesShapesThatWouldPanic drives shapes with pieces missing.
//
// The walk recovers per file rather than per rule, so one nil dereference here takes the file away
// from every rule in the tree, and no `ExpectFindings` fixture can see a panic.
func TestNoTyposSurvivesShapesThatWouldPanic(test *testing.T) {
	test.Parallel()

	sources := []string{
		"import 'prop-types';\nimport 'react';\n",
		"import * as PropTypes from 'prop-types';\ndeclare const React: any;\nclass Foo extends React.Component {}\nFoo.propTypes = { a: PropTypes.strng };\n",
		"declare function createReactClass(spec: any): any;\ncreateReactClass();\n",
		"declare function createReactClass(spec: any): any;\ndeclare const spread: any;\ncreateReactClass({ ...spread });\n",
		"import PropTypes from 'prop-types';\ndeclare const React: any;\nclass Foo extends React.Component {}\nFoo.propTypes = { a: PropTypes.shape() };\n",
		"import PropTypes from 'prop-types';\ndeclare const React: any;\nclass Foo extends React.Component {}\nFoo.propTypes = { a: PropTypes.oneOfType(notAnArray) };\n",
		"import PropTypes from 'prop-types';\ndeclare const React: any;\nclass Foo extends React.Component {}\nFoo.propTypes = { [computed]: PropTypes.strng };\n",
		"declare const React: any;\nclass Foo extends React.Component { #secret() {} }\n",
		"declare const React: any;\ndeclare const key: string;\nclass Foo extends React.Component { [key]() {} }\n",
		"(()=>{})();\n",
	}

	for index, sourceText := range sources {
		test.Run(string(rune('a'+index)), func(test *testing.T) {
			test.Parallel()
			runNoTypos(test, sourceText)
		})
	}
}

// TestNoTyposMemberArmAssignmentShapes pins what upstream actually requires around the member.
//
// Upstream tests `node.parent.type === 'AssignmentExpression' && node.parent.right` and nothing
// else: no left-side check, no operator check. This port had both at first, and a surviving mutant
// for each is what sent me to measure rather than reason. Two of my three checks were wrong and the
// mutants were right.
//
// The right-hand row is the surprising one: merely reading `target = Foo.PropTypes` reports, as if
// the property had been written. That reads as an upstream oversight, and it is reproduced because
// narrowing it would silence an input upstream reports and no imported fixture would notice.
//
// Every verdict below was measured on the installed build.
func TestNoTyposMemberArmAssignmentShapes(test *testing.T) {
	test.Parallel()

	const preamble = "declare const React: any;\nclass Foo extends React.Component {}\ndeclare let target: any;\ndeclare function doThing(value: any): void;\n"
	cases := []struct {
		name       string
		sourceText string
		wantIds    []string
	}{
		{"a plain assignment reports", preamble + "Foo.PropTypes = {};\n", []string{"typoStaticClassProp"}},
		{
			"a member on the RIGHT of an assignment also reports",
			preamble + "target = Foo.PropTypes;\n",
			[]string{"typoStaticClassProp"},
		},
		{"a compound assignment reports", preamble + "Foo.PropTypes ||= {};\n", []string{"typoStaticClassProp"}},
		{"a nullish assignment reports", preamble + "Foo.PropTypes ??= {};\n", []string{"typoStaticClassProp"}},
		{"a bare read is silent", preamble + "Foo.PropTypes;\n", nil},
		{"a comparison is silent", preamble + "if (Foo.PropTypes === 1) {}\n", nil},
		{"an argument is silent", preamble + "doThing(Foo.PropTypes);\n", nil},
		{"a correctly spelled assignment is silent", preamble + "Foo.propTypes = {};\n", nil},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test, runNoTypos(test, testCase.sourceText), testCase.wantIds...)
		})
	}
}
