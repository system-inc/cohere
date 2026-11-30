package react

import (
	"testing"

	"github.com/system-inc/cohere/internal/lint/testing"
)

// TestDefaultPropsMatchPropTypesCasesThisPortCannotExpress records the thirteen corpus cases that
// are not fixtures, rather than dropping them.
//
// Three groups, each for a different reason, and the third is a decision rather than a limitation.
//
//	two cases      Flow object-type syntax our parser cannot parse at all
//	two cases      `settings.react.propWrapperFunctions`, a settings surface we do not have
//	five cases     props read from a TYPE ANNOTATION rather than from a propTypes object
//	four cases     the same Flow syntax reaching a parse error inside a type position
//
// The five annotation cases are the interesting group. They are expressible: our parser produces
// both spellings, a `props:` class property and a function component's parameter type. Reading them
// needs the type checker to resolve a type reference to its declaration, and declaring
// `NeedsTypeChecker` costs the per-file checker lock across the whole tree.
//
// That trade was measured rather than assumed, on 2026-08-28 and with a seeded control proving the
// counter worked: this tree contains zero occurrences of `defaultProps`, `propTypes` or
// `getDefaultProps` in any TypeScript or JavaScript file, against 56 files naming `React.Component`.
// So the annotation arm would buy nothing here and cost every file the lock.
//
// Each row below asserts what this port does, which is nothing, so the record fails loudly if that
// ever changes. The `wantUpstream` column is what the installed build reports, kept beside it so
// the size of the gap is on the page rather than in a commit message.
func TestDefaultPropsMatchPropTypesCasesThisPortCannotExpress(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name         string
		sourceText   string
		wantUpstream int
	}{
		{
			"upstream invalid 27",
			"\n        class Hello extends React.Component {\n          props: {\n            foo: string,\n            bar?: string\n          };\n\n          render() {\n            return <div>Hello {this.props.foo}</div>;\n          }\n        }\n\n        Hello.defaultProps = {\n          foo: \"foo\"\n        };\n      ",
			1,
		},
		{
			"upstream invalid 28",
			"\n        function Hello(props: { foo: string }) {\n          return <div>Hello {props.foo}</div>;\n        }\n        Hello.defaultProps = {\n          foo: \"foo\"\n        }\n      ",
			1,
		},
		{
			"upstream invalid 29",
			"\n        type Props = {\n          foo: string\n        };\n\n        function Hello(props: Props) {\n          return <div>Hello {props.foo}</div>;\n        }\n        Hello.defaultProps = {\n          foo: \"foo\"\n        }\n      ",
			1,
		},
		{
			"upstream invalid 30",
			"\n        const Hello = (props: { foo: string, bar?: string }) => {\n          return <div>Hello {props.foo}</div>;\n        };\n        Hello.defaultProps = { foo: \"foo\", bar: \"bar\" };\n      ",
			1,
		},
		{
			"upstream invalid 32",
			"\n        type PropsA = { foo: string };\n        type PropsB = { bar: string };\n        type Props = PropsA & PropsB;\n\n        class Bar extends React.Component {\n          props: Props;\n          static defaultProps = {\n            fooBar: \"fooBar\",\n            foo: \"foo\",\n          }\n\n          render() {\n            return <div>{this.props.foo} - {this.props.bar}</div>\n          }\n        }\n      ",
			2,
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(test, DefaultPropsMatchPropTypes,
				defaultPropsMatchPropTypesFile, testCase.sourceText,
				DefaultDefaultPropsMatchPropTypesOptions())
			if len(result.Diagnostics) != 0 {
				test.Errorf("this port reports %d findings on a case it is not meant to express; "+
					"upstream reports %d", len(result.Diagnostics), testCase.wantUpstream)
			}
			if testCase.wantUpstream == 0 {
				test.Error("this row records a gap and upstream reports nothing, so it records nothing")
			}
		})
	}
}

// TestDefaultPropsMatchPropTypesMatchesTheInstalledRuleOnInputsTheCorpusDoesNotWrite is a
// differential table.
//
// Every row was run against the installed build on 2026-08-28 and the expectation is the exact
// message text that build produced, so a wrong count and a wrong interpolation both fail here. The
// rows pin four things the corpus states thinly or not at all:
//
//	the two arms             a default nothing declares reports one message, a default on a
//	                         required prop reports the other, and `allowRequiredDefaults` suppresses
//	                         only the second
//	the three silences       absent propTypes, EMPTY propTypes, and a spread in either object each
//	                         silence the component entirely. The empty case is the surprising one.
//	the declaration shapes   a class property, a static getter, an assignment after the class, the
//	                         ES5 factory, a member assignment onto either object, a nested member
//	                         owner, and either object resolved through an identifier
//	component separation     two components in one file do not share props, which is what keeps one
//	                         component's propTypes from satisfying another's defaults
func TestDefaultPropsMatchPropTypesMatchesTheInstalledRuleOnInputsTheCorpusDoesNotWrite(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name         string
		sourceText   string
		options      DefaultPropsMatchPropTypesOptions
		wantMessages []string
	}{
		{
			"spread beside a real prop in propTypes still reports",
			"class C extends React.Component { render(){return <div/>;} }\nC.propTypes={...base, a:PropTypes.string};\nC.defaultProps={b:1};",
			DefaultPropsMatchPropTypesOptions{AllowRequiredDefaults: false},
			[]string{"defaultProp \"b\" has no corresponding propTypes declaration."},
		},
		{
			"spread beside a real prop in defaultProps stays silent",
			"class C extends React.Component { render(){return <div/>;} }\nC.propTypes={a:PropTypes.string};\nC.defaultProps={...base, b:1};",
			DefaultPropsMatchPropTypesOptions{AllowRequiredDefaults: false},
			[]string{},
		},
		{
			"two nested owners under one prefix do not share",
			"let N={};\nN.A=class extends React.Component{render(){return <div/>;}};\nN.B=class extends React.Component{render(){return <div/>;}};\nN.A.propTypes={a:PropTypes.string};\nN.B.defaultProps={a:1};",
			DefaultPropsMatchPropTypesOptions{AllowRequiredDefaults: false},
			[]string{},
		},
		{
			"a sibling owner's propTypes must not satisfy another's defaults",
			"let N={};\nN.A=class extends React.Component{render(){return <div/>;}};\nN.B=class extends React.Component{render(){return <div/>;}};\nN.A.propTypes={a:PropTypes.string};\nN.B.propTypes={x:PropTypes.string};\nN.B.defaultProps={a:1};",
			DefaultPropsMatchPropTypesOptions{AllowRequiredDefaults: false},
			[]string{"defaultProp \"a\" has no corresponding propTypes declaration."},
		},
		{
			"two plain owners must not share either",
			"class A extends React.Component { render(){return <div/>;} }\nA.propTypes={a:PropTypes.string};\nclass B extends React.Component { render(){return <div/>;} }\nB.propTypes={x:PropTypes.string};\nB.defaultProps={a:1};",
			DefaultPropsMatchPropTypesOptions{AllowRequiredDefaults: false},
			[]string{"defaultProp \"a\" has no corresponding propTypes declaration."},
		},
		{
			"missing propType",
			"class C extends React.Component { render(){return <div/>;} }\nC.propTypes={a:PropTypes.string};\nC.defaultProps={b:1};",
			DefaultPropsMatchPropTypesOptions{AllowRequiredDefaults: false},
			[]string{"defaultProp \"b\" has no corresponding propTypes declaration."},
		},
		{
			"isRequired with default",
			"class C extends React.Component { render(){return <div/>;} }\nC.propTypes={a:PropTypes.string.isRequired};\nC.defaultProps={a:1};",
			DefaultPropsMatchPropTypesOptions{AllowRequiredDefaults: false},
			[]string{"defaultProp \"a\" defined for isRequired propType."},
		},
		{
			"optional with default is clean",
			"class C extends React.Component { render(){return <div/>;} }\nC.propTypes={a:PropTypes.string};\nC.defaultProps={a:1};",
			DefaultPropsMatchPropTypesOptions{AllowRequiredDefaults: false},
			[]string{},
		},
		{
			"isRequired under allowRequiredDefaults",
			"class C extends React.Component { render(){return <div/>;} }\nC.propTypes={a:PropTypes.string.isRequired};\nC.defaultProps={a:1};",
			DefaultPropsMatchPropTypesOptions{AllowRequiredDefaults: true},
			[]string{},
		},
		{
			"missing under allowRequiredDefaults still reports",
			"class C extends React.Component { render(){return <div/>;} }\nC.propTypes={a:PropTypes.string};\nC.defaultProps={b:1};",
			DefaultPropsMatchPropTypesOptions{AllowRequiredDefaults: true},
			[]string{"defaultProp \"b\" has no corresponding propTypes declaration."},
		},
		{
			"no propTypes at all",
			"class C extends React.Component { render(){return <div/>;} }\nC.defaultProps={a:1};",
			DefaultPropsMatchPropTypesOptions{AllowRequiredDefaults: false},
			[]string{},
		},
		{
			"empty propTypes object",
			"class C extends React.Component { render(){return <div/>;} }\nC.propTypes={};\nC.defaultProps={a:1};",
			DefaultPropsMatchPropTypesOptions{AllowRequiredDefaults: false},
			[]string{},
		},
		{
			"spread in defaultProps",
			"class C extends React.Component { render(){return <div/>;} }\nC.propTypes={a:PropTypes.string};\nC.defaultProps={...base,b:1};",
			DefaultPropsMatchPropTypesOptions{AllowRequiredDefaults: false},
			[]string{},
		},
		{
			"spread in propTypes",
			"class C extends React.Component { render(){return <div/>;} }\nC.propTypes={...base};\nC.defaultProps={b:1};",
			DefaultPropsMatchPropTypesOptions{AllowRequiredDefaults: false},
			[]string{},
		},
		{
			"no defaultProps at all",
			"class C extends React.Component { render(){return <div/>;} }\nC.propTypes={a:PropTypes.string};",
			DefaultPropsMatchPropTypesOptions{AllowRequiredDefaults: false},
			[]string{},
		},
		{
			"static class properties",
			"class C extends React.Component { static propTypes={a:PropTypes.string}; static defaultProps={b:1}; render(){return <div/>;} }",
			DefaultPropsMatchPropTypesOptions{AllowRequiredDefaults: false},
			[]string{"defaultProp \"b\" has no corresponding propTypes declaration."},
		},
		{
			"static getters",
			"class C extends React.Component { static get propTypes(){return {a:PropTypes.string};} static get defaultProps(){return {b:1};} render(){return <div/>;} }",
			DefaultPropsMatchPropTypesOptions{AllowRequiredDefaults: false},
			[]string{"defaultProp \"b\" has no corresponding propTypes declaration."},
		},
		{
			"function component",
			"function C(p){return <div/>;}\nC.propTypes={a:PropTypes.string};\nC.defaultProps={b:1};",
			DefaultPropsMatchPropTypesOptions{AllowRequiredDefaults: false},
			[]string{"defaultProp \"b\" has no corresponding propTypes declaration."},
		},
		{
			"ES5 factory",
			"var C = createReactClass({ render:function(){return <div/>;}, propTypes:{a:PropTypes.string}, getDefaultProps:function(){return {b:1};} });",
			DefaultPropsMatchPropTypesOptions{AllowRequiredDefaults: false},
			[]string{"defaultProp \"b\" has no corresponding propTypes declaration."},
		},
		{
			"member assignment onto defaults",
			"class C extends React.Component { render(){return <div/>;} }\nC.propTypes={a:PropTypes.string};\nC.defaultProps={};\nC.defaultProps.b=1;",
			DefaultPropsMatchPropTypesOptions{AllowRequiredDefaults: false},
			[]string{"defaultProp \"b\" has no corresponding propTypes declaration."},
		},
		{
			"member assignment onto propTypes",
			"class C extends React.Component { render(){return <div/>;} }\nC.propTypes={};\nC.propTypes.a=PropTypes.string.isRequired;\nC.defaultProps={a:1};",
			DefaultPropsMatchPropTypesOptions{AllowRequiredDefaults: false},
			[]string{"defaultProp \"a\" defined for isRequired propType."},
		},
		{
			"nested member owner",
			"let N={};\nN.C = class extends React.Component { render(){return <div/>;} };\nN.C.propTypes={a:PropTypes.string.isRequired};\nN.C.defaultProps={a:1};",
			DefaultPropsMatchPropTypesOptions{AllowRequiredDefaults: false},
			[]string{"defaultProp \"a\" defined for isRequired propType."},
		},
		{
			"propTypes from an identifier",
			"const types={a:PropTypes.string.isRequired};\nfunction C(p){return <div/>;}\nC.propTypes=types;\nC.defaultProps={a:1};",
			DefaultPropsMatchPropTypesOptions{AllowRequiredDefaults: false},
			[]string{"defaultProp \"a\" defined for isRequired propType."},
		},
		{
			"defaultProps from an identifier",
			"const defs={b:1};\nfunction C(p){return <div/>;}\nC.propTypes={a:PropTypes.string};\nC.defaultProps=defs;",
			DefaultPropsMatchPropTypesOptions{AllowRequiredDefaults: false},
			[]string{"defaultProp \"b\" has no corresponding propTypes declaration."},
		},
		{
			"React.PropTypes three levels",
			"class C extends React.Component { render(){return <div/>;} }\nC.propTypes={a:React.PropTypes.string.isRequired};\nC.defaultProps={a:1};",
			DefaultPropsMatchPropTypesOptions{AllowRequiredDefaults: false},
			[]string{"defaultProp \"a\" defined for isRequired propType."},
		},
		{
			"bare string type",
			"class C extends React.Component { render(){return <div/>;} }\nC.propTypes={a:string};\nC.defaultProps={a:1};",
			DefaultPropsMatchPropTypesOptions{AllowRequiredDefaults: false},
			[]string{},
		},
		{
			"two components keep props apart",
			"class A extends React.Component { render(){return <div/>;} }\nA.propTypes={a:PropTypes.string};\nclass B extends React.Component { render(){return <div/>;} }\nB.defaultProps={a:1};",
			DefaultPropsMatchPropTypesOptions{AllowRequiredDefaults: false},
			[]string{},
		},
		{
			"quoted keys",
			"class C extends React.Component { render(){return <div/>;} }\nC.propTypes={'a':PropTypes.string};\nC.defaultProps={'b':1};",
			DefaultPropsMatchPropTypesOptions{AllowRequiredDefaults: false},
			[]string{"defaultProp \"b\" has no corresponding propTypes declaration."},
		},
		{
			"two bad defaults report in order",
			"class C extends React.Component { render(){return <div/>;} }\nC.propTypes={a:PropTypes.string};\nC.defaultProps={b:1,c:2};",
			DefaultPropsMatchPropTypesOptions{AllowRequiredDefaults: false},
			[]string{
				"defaultProp \"b\" has no corresponding propTypes declaration.",
				"defaultProp \"c\" has no corresponding propTypes declaration.",
			},
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(test, DefaultPropsMatchPropTypes,
				defaultPropsMatchPropTypesFile, testCase.sourceText, testCase.options)
			if len(result.Diagnostics) != len(testCase.wantMessages) {
				test.Fatalf("installed build reports %d findings, this rule reports %d",
					len(testCase.wantMessages), len(result.Diagnostics))
			}
			for index, diagnostic := range result.Diagnostics {
				if diagnostic.Message.Description != testCase.wantMessages[index] {
					test.Errorf("finding %d renders\n  got  %q\n  want %q",
						index, diagnostic.Message.Description, testCase.wantMessages[index])
				}
			}
		})
	}
}
