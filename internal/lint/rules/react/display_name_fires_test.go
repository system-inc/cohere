package react

import (
	"testing"

	"github.com/system-inc/cohere/internal/lint/testing"
)

func TestDisplayNameFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name, sourceText string
		options          DisplayNameOptions
		wantIds          []string
	}{
		{
			"upstream invalid 0",
			"\n        import React, { memo, forwardRef } from 'react'\n\n        const TestComponent = function () {\n          {\n            const BlockReactMemo = React.memo(() => {\n              return <div>not shadowed</div>\n            })\n\n            const BlockMemo = memo(() => {\n              return <div>not shadowed</div>\n            })\n\n            const BlockForwardRef = forwardRef((props, ref) => {\n              return `${props} ${ref}`\n            })\n          }\n\n          return null\n        }\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{"noDisplayName", "noDisplayName", "noDisplayName"},
		},
		{
			"upstream invalid 1",
			"\n        import React, { memo, forwardRef } from 'react'\n\n        const Test1 = function () {\n          const Comp = memo(() => <div>not param shadowed</div>)\n          return Comp\n        }\n\n        const Test2 = function () {\n          function innerFunction() {\n            const Comp = memo(() => <div>nested not shadowed</div>)\n            const ForwardComp = React.forwardRef(() => <div>nested</div>)\n            return [Comp, ForwardComp]\n          }\n          return innerFunction()\n        }\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{"noDisplayName", "noDisplayName", "noDisplayName"},
		},
		{
			"upstream invalid 2",
			"\n        import React, { memo, forwardRef } from 'react'\n\n        const MixedNotShadowed = function () {\n          const Comp = memo(() => {\n            return <div>not shadowed</div>\n          })\n          const ReactMemo = React.memo(() => null)\n          const ReactForward = React.forwardRef((props, ref) => {\n            return `${props} ${ref}`\n          })\n          const OtherComp = forwardRef((props, ref) => `${props} ${ref}`)\n\n          return [Comp, ReactMemo, ReactForward, OtherComp]\n        }\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{"noDisplayName", "noDisplayName", "noDisplayName", "noDisplayName"},
		},
		{
			"upstream invalid 3",
			"\n        var Hello = createReactClass({\n          render: function() {\n            return React.createElement(\"div\", {}, \"text content\");\n          }\n        });\n      ",
			DisplayNameOptions{IgnoreTranspilerName: true, CheckContextObjects: false},
			[]string{"noDisplayName"},
		},
		{
			"upstream invalid 5",
			"\n        var Hello = createReactClass({\n          render: function() {\n            return <div>Hello {this.props.name}</div>;\n          }\n        });\n      ",
			DisplayNameOptions{IgnoreTranspilerName: true, CheckContextObjects: false},
			[]string{"noDisplayName"},
		},
		{
			"upstream invalid 6",
			"\n        class Hello extends React.Component {\n          render() {\n            return <div>Hello {this.props.name}</div>;\n          }\n        }\n      ",
			DisplayNameOptions{IgnoreTranspilerName: true, CheckContextObjects: false},
			[]string{"noDisplayName"},
		},
		{
			"upstream invalid 7",
			"\n        function HelloComponent() {\n          return createReactClass({\n            render: function() {\n              return <div>Hello {this.props.name}</div>;\n            }\n          });\n        }\n        module.exports = HelloComponent();\n      ",
			DisplayNameOptions{IgnoreTranspilerName: true, CheckContextObjects: false},
			[]string{"noDisplayName"},
		},
		{
			"upstream invalid 8",
			"\n        module.exports = () => {\n          return <div>Hello {props.name}</div>;\n        }\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{"noDisplayName"},
		},
		{
			"upstream invalid 9",
			"\n        module.exports = function() {\n          return <div>Hello {props.name}</div>;\n        }\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{"noDisplayName"},
		},
		{
			"upstream invalid 10",
			"\n        module.exports = createReactClass({\n          render() {\n            return <div>Hello {this.props.name}</div>;\n          }\n        });\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{"noDisplayName"},
		},
		{
			"upstream invalid 11",
			"\n        var Hello = createReactClass({\n          _renderHello: function() {\n            return <span>Hello {this.props.name}</span>;\n          },\n          render: function() {\n            return <div>{this._renderHello()}</div>;\n          }\n        });\n      ",
			DisplayNameOptions{IgnoreTranspilerName: true, CheckContextObjects: false},
			[]string{"noDisplayName"},
		},
		{
			"upstream invalid 14",
			"\n        const Mixin = {\n          Button() {\n            return (\n              <button />\n            );\n          }\n        };\n      ",
			DisplayNameOptions{IgnoreTranspilerName: true, CheckContextObjects: false},
			[]string{"noDisplayName"},
		},
		{
			"upstream invalid 15",
			"\n        function Hof() {\n          return function () {\n            return <div />\n          }\n        }\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{"noDisplayName"},
		},
		{
			"upstream invalid 16",
			"\n        import React, { createElement } from \"react\";\n        export default (props) => {\n          return createElement(\"div\", {}, \"hello\");\n        };\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{"noDisplayName"},
		},
		{
			"upstream invalid 17",
			"\n        import React from 'react'\n\n        const ComponentWithMemo = React.memo(({ world }) => {\n          return <div>Hello {world}</div>\n        })\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{"noDisplayName"},
		},
		{
			"upstream invalid 18",
			"\n        import React from 'react'\n\n        const ComponentWithMemo = React.memo(function() {\n          return <div>Hello {world}</div>\n        })\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{"noDisplayName"},
		},
		{
			"upstream invalid 19",
			"\n        import React from 'react'\n\n        const ForwardRefComponentLike = React.forwardRef(({ world }, ref) => {\n          return <div ref={ref}>Hello {world}</div>\n        })\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{"noDisplayName"},
		},
		{
			"upstream invalid 20",
			"\n        import React from 'react'\n\n        const ForwardRefComponentLike = React.forwardRef(function({ world }, ref) {\n          return <div ref={ref}>Hello {world}</div>\n        })\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{"noDisplayName"},
		},
		{
			"upstream invalid 24",
			"\n        import React from \"react\";\n        const { createElement } = React;\n        export default (props) => {\n          return createElement(\"div\", {}, \"hello\");\n        };\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{"noDisplayName"},
		},
		{
			"upstream invalid 25",
			"\n        import React from \"react\";\n        const createElement = React.createElement;\n        export default (props) => {\n          return createElement(\"div\", {}, \"hello\");\n        };\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{"noDisplayName"},
		},
		{
			"upstream invalid 26",
			"\n        module.exports = function () {\n          function a () {}\n          const b = function b () {}\n          const c = function () {}\n          const d = () => {}\n          const obj = {\n            a: function a () {},\n            b: function b () {},\n            c () {},\n            d: () => {},\n          }\n          return React.createElement(\"div\", {}, \"text content\");\n        }\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{"noDisplayName"},
		},
		{
			"upstream invalid 27",
			"\n        module.exports = () => {\n          function a () {}\n          const b = function b () {}\n          const c = function () {}\n          const d = () => {}\n          const obj = {\n            a: function a () {},\n            b: function b () {},\n            c () {},\n            d: () => {},\n          }\n\n          return React.createElement(\"div\", {}, \"text content\");\n        }\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{"noDisplayName"},
		},
		{
			"upstream invalid 28",
			"\n        export default class extends React.Component {\n          render() {\n            function a () {}\n            const b = function b () {}\n            const c = function () {}\n            const d = () => {}\n            const obj = {\n              a: function a () {},\n              b: function b () {},\n              c () {},\n              d: () => {},\n            }\n            return <div>Hello {this.props.name}</div>;\n          }\n        }\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{"noDisplayName"},
		},
		{
			"upstream invalid 29",
			"\n        export default class extends React.PureComponent {\n          render() {\n            return <Card />;\n          }\n        }\n\n        const Card = (() => {\n          return React.memo(({ }) => (\n            <div />\n          ));\n        })();\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{"noDisplayName", "noDisplayName"},
		},
		{
			"upstream invalid 30",
			"\n        const renderer = a => listItem => (\n          <div>{a} {listItem}</div>\n        );\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
			[]string{"noDisplayName"},
		},
		{
			"upstream invalid 32",
			"\n        import React from 'react';\n\n        const Hello = React.createContext();\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: true},
			[]string{"noContextDisplayName"},
		},
		{
			"upstream invalid 33",
			"\n        import * as React from 'react';\n\n        const Hello = React.createContext();\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: true},
			[]string{"noContextDisplayName"},
		},
		{
			"upstream invalid 34",
			"\n        import { createContext } from 'react';\n\n        const Hello = createContext();\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: true},
			[]string{"noContextDisplayName"},
		},
		{
			"upstream invalid 35",
			"\n        import { createContext } from 'react';\n\n        var Hello;\n        Hello = createContext();\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: true},
			[]string{"noContextDisplayName"},
		},
		{
			"upstream invalid 36",
			"\n        import { createContext } from 'react';\n\n        var Hello;\n        Hello = React.createContext();\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: true},
			[]string{"noContextDisplayName"},
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedWithOptions(
				test,
				DisplayName,
				displayNameFile,
				testCase.sourceText,
				testCase.options,
			)
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)
		})
	}
}
