package react

import (
	"testing"

	"github.com/system-inc/cohere/internal/lint/testing"
)

// TestNoTyposStaysSilent runs upstream's clean cases.
func TestNoTyposStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
	}{
		{
			"upstream valid-0",
			"\n          import createReactClass from 'create-react-class'\n          function hello (extra = {}) {\n            return createReactClass({\n              noteType: 'hello',\n              renderItem () {\n                return null\n              },\n              ...extra\n            })\n          }\n      ",
		},
		{
			"upstream valid-1",
			"\n        class First {\n          static PropTypes = {key: \"myValue\"};\n          static ContextTypes = {key: \"myValue\"};\n          static ChildContextTypes = {key: \"myValue\"};\n          static DefaultProps = {key: \"myValue\"};\n        }\n      ",
		},
		{
			"upstream valid-2",
			"\n        class First {}\n        First.PropTypes = {key: \"myValue\"};\n        First.ContextTypes = {key: \"myValue\"};\n        First.ChildContextTypes = {key: \"myValue\"};\n        First.DefaultProps = {key: \"myValue\"};\n      ",
		},
		{
			"upstream valid-3",
			"\n        class First extends React.Component {\n          static propTypes = {key: \"myValue\"};\n          static contextTypes = {key: \"myValue\"};\n          static childContextTypes = {key: \"myValue\"};\n          static defaultProps = {key: \"myValue\"};\n        }\n      ",
		},
		{
			"upstream valid-4",
			"\n        class First extends React.Component {}\n        First.propTypes = {key: \"myValue\"};\n        First.contextTypes = {key: \"myValue\"};\n        First.childContextTypes = {key: \"myValue\"};\n        First.defaultProps = {key: \"myValue\"};\n      ",
		},
		{
			"upstream valid-5",
			"\n        class MyClass {\n          propTypes = {key: \"myValue\"};\n          contextTypes = {key: \"myValue\"};\n          childContextTypes = {key: \"myValue\"};\n          defaultProps = {key: \"myValue\"};\n        }\n      ",
		},
		{
			"upstream valid-6",
			"\n        class MyClass {\n          PropTypes = {key: \"myValue\"};\n          ContextTypes = {key: \"myValue\"};\n          ChildContextTypes = {key: \"myValue\"};\n          DefaultProps = {key: \"myValue\"};\n        }\n      ",
		},
		{
			"upstream valid-7",
			"\n        class MyClass {\n          proptypes = {key: \"myValue\"};\n          contexttypes = {key: \"myValue\"};\n          childcontextypes = {key: \"myValue\"};\n          defaultprops = {key: \"myValue\"};\n        }\n      ",
		},
		{
			"upstream valid-8",
			"\n        class MyClass {\n          static PropTypes() {};\n          static ContextTypes() {};\n          static ChildContextTypes() {};\n          static DefaultProps() {};\n        }\n      ",
		},
		{
			"upstream valid-9",
			"\n        class MyClass {\n          static proptypes() {};\n          static contexttypes() {};\n          static childcontexttypes() {};\n          static defaultprops() {};\n        }\n      ",
		},
		{
			"upstream valid-10",
			"\n        class MyClass {}\n        MyClass.prototype.PropTypes = function() {};\n        MyClass.prototype.ContextTypes = function() {};\n        MyClass.prototype.ChildContextTypes = function() {};\n        MyClass.prototype.DefaultProps = function() {};\n      ",
		},
		{
			"upstream valid-11",
			"\n        class MyClass {}\n        MyClass.PropTypes = function() {};\n        MyClass.ContextTypes = function() {};\n        MyClass.ChildContextTypes = function() {};\n        MyClass.DefaultProps = function() {};\n      ",
		},
		{
			"upstream valid-12",
			"\n        function MyRandomFunction() {}\n        MyRandomFunction.PropTypes = {};\n        MyRandomFunction.ContextTypes = {};\n        MyRandomFunction.ChildContextTypes = {};\n        MyRandomFunction.DefaultProps = {};\n      ",
		},
		{
			"upstream valid-13",
			"\n        class First extends React.Component {}\n        First[\"prop\" + \"Types\"] = {};\n        First[\"context\" + \"Types\"] = {};\n        First[\"childContext\" + \"Types\"] = {};\n        First[\"default\" + \"Props\"] = {};\n      ",
		},
		{
			"upstream valid-14",
			"\n        class First extends React.Component {}\n        First[\"PROP\" + \"TYPES\"] = {};\n        First[\"CONTEXT\" + \"TYPES\"] = {};\n        First[\"CHILDCONTEXT\" + \"TYPES\"] = {};\n        First[\"DEFAULT\" + \"PROPS\"] = {};\n      ",
		},
		{
			"upstream valid-15",
			"\n        const propTypes = \"PROPTYPES\"\n        const contextTypes = \"CONTEXTTYPES\"\n        const childContextTypes = \"CHILDCONTEXTTYPES\"\n        const defaultProps = \"DEFAULTPROPS\"\n\n        class First extends React.Component {}\n        First[propTypes] = {};\n        First[contextTypes] = {};\n        First[childContextTypes] = {};\n        First[defaultProps] = {};\n      ",
		},
		{
			"upstream valid-16",
			"\n        class Hello extends React.Component {\n          static getDerivedStateFromProps() { }\n          componentWillMount() { }\n          componentDidMount() { }\n          componentWillReceiveProps() { }\n          shouldComponentUpdate() { }\n          componentWillUpdate() { }\n          componentDidUpdate() { }\n          componentWillUnmount() { }\n          render() {\n            return <div>Hello {this.props.name}</div>;\n          }\n        }\n      ",
		},
		{
			"upstream valid-17",
			"\n        class Hello extends React.Component {\n          \"componentDidMount\"() { }\n          \"my-method\"() { }\n        }\n      ",
		},
		{
			"upstream valid-18",
			"\n        class MyClass {\n          componentWillMount() { }\n          componentDidMount() { }\n          componentWillReceiveProps() { }\n          shouldComponentUpdate() { }\n          componentWillUpdate() { }\n          componentDidUpdate() { }\n          componentWillUnmount() { }\n          render() { }\n        }\n      ",
		},
		{
			"upstream valid-19",
			"\n        class MyClass {\n          componentwillmount() { }\n          componentdidmount() { }\n          componentwillreceiveprops() { }\n          shouldcomponentupdate() { }\n          componentwillupdate() { }\n          componentdidupdate() { }\n          componentwillUnmount() { }\n          render() { }\n        }\n      ",
		},
		{
			"upstream valid-20",
			"\n        class MyClass {\n          Componentwillmount() { }\n          Componentdidmount() { }\n          Componentwillreceiveprops() { }\n          Shouldcomponentupdate() { }\n          Componentwillupdate() { }\n          Componentdidupdate() { }\n          ComponentwillUnmount() { }\n          Render() { }\n        }\n      ",
		},
		{
			"upstream valid-21",
			"\n        function test(b) {\n          return a.bind(b);\n        }\n        function a() {}\n      ",
		},
		{
			"upstream valid-22",
			"\n        import PropTypes from \"prop-types\";\n        class Component extends React.Component {};\n        Component.propTypes = {\n          a: PropTypes.number.isRequired\n        }\n      ",
		},
		{
			"upstream valid-23",
			"\n        import PropTypes from \"prop-types\";\n        class Component extends React.Component {};\n        Component.propTypes = {\n          e: PropTypes.shape({\n            ea: PropTypes.string,\n          })\n        }\n      ",
		},
		{
			"upstream valid-24",
			"\n        import PropTypes from \"prop-types\";\n        class Component extends React.Component {};\n        Component.propTypes = {\n          a: PropTypes.string,\n          b: PropTypes.string.isRequired,\n          c: PropTypes.shape({\n            d: PropTypes.string,\n            e: PropTypes.number.isRequired,\n          }).isRequired\n        }\n      ",
		},
		{
			"upstream valid-25",
			"\n        import PropTypes from \"prop-types\";\n        class Component extends React.Component {};\n        Component.propTypes = {\n          a: PropTypes.oneOfType([\n            PropTypes.string,\n            PropTypes.number\n          ])\n        }\n      ",
		},
		{
			"upstream valid-26",
			"\n        import PropTypes from \"prop-types\";\n        class Component extends React.Component {};\n        Component.propTypes = {\n          a: PropTypes.oneOf([\n            'hello',\n            'hi'\n          ])\n        }\n      ",
		},
		{
			"upstream valid-27",
			"\n        import PropTypes from \"prop-types\";\n        class Component extends React.Component {};\n        Component.childContextTypes = {\n          a: PropTypes.string,\n          b: PropTypes.string.isRequired,\n          c: PropTypes.shape({\n            d: PropTypes.string,\n            e: PropTypes.number.isRequired,\n          }).isRequired\n        }\n      ",
		},
		{
			"upstream valid-28",
			"\n        import PropTypes from \"prop-types\";\n        class Component extends React.Component {};\n        Component.contextTypes = {\n          a: PropTypes.string,\n          b: PropTypes.string.isRequired,\n          c: PropTypes.shape({\n            d: PropTypes.string,\n            e: PropTypes.number.isRequired,\n          }).isRequired\n        }\n      ",
		},
		{
			"upstream valid-29",
			"\n        import PropTypes from 'prop-types'\n        import * as MyPropTypes from 'lib/my-prop-types'\n        class Component extends React.Component {};\n        Component.propTypes = {\n          a: PropTypes.string,\n          b: MyPropTypes.MYSTRING,\n          c: MyPropTypes.MYSTRING.isRequired,\n        }\n      ",
		},
		{
			"upstream valid-30",
			"\n        import PropTypes from \"prop-types\"\n        import * as MyPropTypes from 'lib/my-prop-types'\n        class Component extends React.Component {};\n        Component.propTypes = {\n          b: PropTypes.string,\n          a: MyPropTypes.MYSTRING,\n        }\n      ",
		},
		{
			"upstream valid-31",
			"\n        import CustomReact from \"react\"\n        class Component extends React.Component {};\n        Component.propTypes = {\n          b: CustomReact.PropTypes.string,\n        }\n      ",
		},
		{
			"upstream valid-32",
			"\n        class Component extends React.Component {};\n        Component.propTypes = {\n          a: PropTypes.shape(),\n        };\n        Component.contextTypes = {\n          a: PropTypes.shape(),\n        };\n      ",
		},
		{
			"upstream valid-33",
			"\n        const fn = (err, res) => {\n          const { body: data = {} } = { ...res };\n          data.time = data.time || {};\n        };\n      ",
		},
		{
			"upstream valid-34",
			"\n        class Component extends React.Component {};\n        Component.propTypes = {\n          b: string.isRequired,\n          c: PropTypes.shape({\n            d: number.isRequired,\n          }).isRequired\n        }\n      ",
		},
		{
			"upstream valid-35",
			"\n        import React from 'react';\n        import PropTypes from 'prop-types';\n        const Component = React.createReactClass({\n          propTypes: {\n            a: PropTypes.string.isRequired,\n            b: PropTypes.shape({\n              c: PropTypes.number\n            }).isRequired\n          }\n        });\n      ",
		},
		{
			"upstream valid-36",
			"\n        import React from 'react';\n        import PropTypes from 'prop-types';\n        const Component = React.createReactClass({\n          childContextTypes: {\n            a: PropTypes.bool,\n            b: PropTypes.array,\n            c: PropTypes.func,\n            d: PropTypes.object,\n          }\n        });\n      ",
		},
		{
			"upstream valid-37",
			"\n        import React from 'react';\n        const Component = React.createReactClass({\n          propTypes: {},\n          childContextTypes: {},\n          contextTypes: {},\n          componentWillMount() { },\n          componentDidMount() { },\n          componentWillReceiveProps() { },\n          shouldComponentUpdate() { },\n          componentWillUpdate() { },\n          componentDidUpdate() { },\n          componentWillUnmount() { },\n          render() {\n            return <div>Hello {this.props.name}</div>;\n          }\n        });\n      ",
		},
		{
			"upstream valid-38",
			"\n        import { string, element } from \"prop-types\";\n\n        class Sample extends React.Component {\n          render() { return null; }\n        }\n\n        Sample.propTypes = {\n          title: string.isRequired,\n          body: element.isRequired\n        };\n      ",
		},
		{
			"upstream valid-39",
			"\n        import React from 'react';\n\n        const A = { B: 'C' };\n\n        export default class MyComponent extends React.Component {\n          [A.B] () {\n            return null\n          }\n        }\n      ",
		},
		{
			"upstream valid-40",
			"\n        const MyComponent = React.forwardRef((props, ref) => <div />);\n        MyComponent.defaultProps = { value: \"\" };\n      ",
		},
		{
			"upstream valid-41",
			"\n        import styled from \"styled-components\";\n\n        const MyComponent = styled.div;\n        MyComponent.defaultProps = { value: \"\" };\n      ",
		},
		{
			"upstream valid-42",
			"\n        class Editor extends React.Component {\n            #somethingPrivate() {\n              // ...\n            }\n\n            render() {\n            const { value = '' } = this.props;\n\n            return (\n              <textarea>\n                {value}\n              </textarea>\n            );\n          }\n        }\n      ",
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runNoTypos(test, testCase.sourceText))
		})
	}
}
