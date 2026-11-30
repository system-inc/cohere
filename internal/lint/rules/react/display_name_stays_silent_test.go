package react

import (
	"testing"

	"github.com/system-inc/cohere/internal/lint/testing"
)

func TestDisplayNameStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name, sourceText string
		options          DisplayNameOptions
	}{
		{
			"upstream valid 1",
			"\n        import React, { memo, forwardRef } from 'react'\n\n        const Test1 = function (memo) {\n          return memo(() => <div>param shadowed</div>)\n        }\n\n        const Test2 = function ({ forwardRef }) {\n          return forwardRef(() => <div>destructured param</div>)\n        }\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
		},
		{
			"upstream valid 4",
			"\n        var Hello = createReactClass({\n          displayName: 'Hello',\n          render: function() {\n            return <div>Hello {this.props.name}</div>;\n          }\n        });\n      ",
			DisplayNameOptions{IgnoreTranspilerName: true, CheckContextObjects: false},
		},
		{
			"upstream valid 6",
			"\n        class Hello extends React.Component {\n          render() {\n            return <div>Hello {this.props.name}</div>;\n          }\n        }\n        Hello.displayName = 'Hello'\n      ",
			DisplayNameOptions{IgnoreTranspilerName: true, CheckContextObjects: false},
		},
		{
			"upstream valid 7",
			"\n        class Hello {\n          render() {\n            return 'Hello World';\n          }\n        }\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
		},
		{
			"upstream valid 8",
			"\n        class Hello extends Greetings {\n          static text = 'Hello World';\n          render() {\n            return Hello.text;\n          }\n        }\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
		},
		{
			"upstream valid 9",
			"\n        class Hello {\n          method;\n        }\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
		},
		{
			"upstream valid 10",
			"\n        class Hello extends React.Component {\n          static get displayName() {\n            return 'Hello';\n          }\n          render() {\n            return <div>Hello {this.props.name}</div>;\n          }\n        }\n      ",
			DisplayNameOptions{IgnoreTranspilerName: true, CheckContextObjects: false},
		},
		{
			"upstream valid 11",
			"\n        class Hello extends React.Component {\n          static displayName = 'Widget';\n          render() {\n            return <div>Hello {this.props.name}</div>;\n          }\n        }\n      ",
			DisplayNameOptions{IgnoreTranspilerName: true, CheckContextObjects: false},
		},
		{
			"upstream valid 12",
			"\n        var Hello = createReactClass({\n          render: function() {\n            return <div>Hello {this.props.name}</div>;\n          }\n        });\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
		},
		{
			"upstream valid 13",
			"\n        class Hello extends React.Component {\n          render() {\n            return <div>Hello {this.props.name}</div>;\n          }\n        }\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
		},
		{
			"upstream valid 14",
			"\n        export default class Hello {\n          render() {\n            return <div>Hello {this.props.name}</div>;\n          }\n        }\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
		},
		{
			"upstream valid 15",
			"\n        var Hello;\n        Hello = createReactClass({\n          render: function() {\n            return <div>Hello {this.props.name}</div>;\n          }\n        });\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
		},
		{
			"upstream valid 16",
			"\n        module.exports = createReactClass({\n          \"displayName\": \"Hello\",\n          \"render\": function() {\n            return <div>Hello {this.props.name}</div>;\n          }\n        });\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
		},
		{
			"upstream valid 17",
			"\n        var Hello = createReactClass({\n          displayName: 'Hello',\n          render: function() {\n            let { a, ...b } = obj;\n            let c = { ...d };\n            return <div />;\n          }\n        });\n      ",
			DisplayNameOptions{IgnoreTranspilerName: true, CheckContextObjects: false},
		},
		{
			"upstream valid 18",
			"\n        export default class {\n          render() {\n            return <div>Hello {this.props.name}</div>;\n          }\n        }\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
		},
		{
			"upstream valid 19",
			"\n        export const Hello = React.memo(function Hello() {\n          return <p />;\n        })\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
		},
		{
			"upstream valid 20",
			"\n        var Hello = function() {\n          return <div>Hello {this.props.name}</div>;\n        }\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
		},
		{
			"upstream valid 21",
			"\n        function Hello() {\n          return <div>Hello {this.props.name}</div>;\n        }\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
		},
		{
			"upstream valid 22",
			"\n        var Hello = () => {\n          return <div>Hello {this.props.name}</div>;\n        }\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
		},
		{
			"upstream valid 23",
			"\n        module.exports = function Hello() {\n          return <div>Hello {this.props.name}</div>;\n        }\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
		},
		{
			"upstream valid 24",
			"\n        function Hello() {\n          return <div>Hello {this.props.name}</div>;\n        }\n        Hello.displayName = 'Hello';\n      ",
			DisplayNameOptions{IgnoreTranspilerName: true, CheckContextObjects: false},
		},
		{
			"upstream valid 25",
			"\n        var Hello = () => {\n          return <div>Hello {this.props.name}</div>;\n        }\n        Hello.displayName = 'Hello';\n      ",
			DisplayNameOptions{IgnoreTranspilerName: true, CheckContextObjects: false},
		},
		{
			"upstream valid 26",
			"\n        var Hello = function() {\n          return <div>Hello {this.props.name}</div>;\n        }\n        Hello.displayName = 'Hello';\n      ",
			DisplayNameOptions{IgnoreTranspilerName: true, CheckContextObjects: false},
		},
		{
			"upstream valid 27",
			"\n        var Mixins = {\n          Greetings: {\n            Hello: function() {\n              return <div>Hello {this.props.name}</div>;\n            }\n          }\n        }\n        Mixins.Greetings.Hello.displayName = 'Hello';\n      ",
			DisplayNameOptions{IgnoreTranspilerName: true, CheckContextObjects: false},
		},
		{
			"upstream valid 28",
			"\n        var Hello = createReactClass({\n          render: function() {\n            return <div>{this._renderHello()}</div>;\n          },\n          _renderHello: function() {\n            return <span>Hello {this.props.name}</span>;\n          }\n        });\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
		},
		{
			"upstream valid 29",
			"\n        var Hello = createReactClass({\n          displayName: 'Hello',\n          render: function() {\n            return <div>{this._renderHello()}</div>;\n          },\n          _renderHello: function() {\n            return <span>Hello {this.props.name}</span>;\n          }\n        });\n      ",
			DisplayNameOptions{IgnoreTranspilerName: true, CheckContextObjects: false},
		},
		{
			"upstream valid 30",
			"\n        const Mixin = {\n          Button() {\n            return (\n              <button />\n            );\n          }\n        };\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
		},
		{
			"upstream valid 31",
			"\n        var obj = {\n          pouf: function() {\n            return any\n          }\n        };\n      ",
			DisplayNameOptions{IgnoreTranspilerName: true, CheckContextObjects: false},
		},
		{
			"upstream valid 32",
			"\n        var obj = {\n          pouf: function() {\n            return any\n          }\n        };\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
		},
		{
			"upstream valid 33",
			"\n        export default {\n          renderHello() {\n            let {name} = this.props;\n            return <div>{name}</div>;\n          }\n        };\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
		},
		{
			"upstream valid 35",
			"\n        import React, {Component} from \"react\";\n        function someDecorator(ComposedComponent) {\n          return class MyDecorator extends Component {\n            render() {return <ComposedComponent {...this.props} />;}\n          };\n        }\n        module.exports = someDecorator;\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
		},
		{
			"upstream valid 36",
			"\n        import React, {createElement} from \"react\";\n        const SomeComponent = (props) => {\n          const {foo, bar} = props;\n          return someComponentFactory({\n            onClick: () => foo(bar(\"x\"))\n          });\n        };\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
		},
		{
			"upstream valid 37",
			"\n        const element = (\n          <Media query={query} render={() => {\n            renderWasCalled = true\n            return <div/>\n          }}/>\n        )\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
		},
		{
			"upstream valid 38",
			"\n        const element = (\n          <Media query={query} render={function() {\n            renderWasCalled = true\n            return <div/>\n          }}/>\n        )\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
		},
		{
			"upstream valid 39",
			"\n        module.exports = {\n          createElement: tagName => document.createElement(tagName)\n        };\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
		},
		{
			"upstream valid 40",
			"\n        const { createElement } = document;\n        createElement(\"a\");\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
		},
		{
			"upstream valid 41",
			"\n        import React from 'react'\n        import { string } from 'prop-types'\n\n        function Component({ world }) {\n          return <div>Hello {world}</div>\n        }\n\n        Component.propTypes = {\n          world: string,\n        }\n\n        export default React.memo(Component)\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
		},
		{
			"upstream valid 42",
			"\n        import React from 'react'\n\n        const ComponentWithMemo = React.memo(function Component({ world }) {\n          return <div>Hello {world}</div>\n        })\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
		},
		{
			"upstream valid 43",
			"\n        import React from 'react';\n\n        const Hello = React.memo(function Hello() {\n          return;\n        });\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
		},
		{
			"upstream valid 44",
			"\n        import React from 'react'\n\n        const ForwardRefComponentLike = React.forwardRef(function ComponentLike({ world }, ref) {\n          return <div ref={ref}>Hello {world}</div>\n        })\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
		},
		{
			"upstream valid 45",
			"\n        function F() {\n          let items = [];\n          let testData = [\n            {a: \"test1\", displayName: \"test2\"}, {a: \"test1\", displayName: \"test2\"}];\n          for (let item of testData) {\n              items.push({a: item.a, b: item.displayName});\n          }\n          return <div>{items}</div>;\n        }\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
		},
		{
			"upstream valid 47",
			"\n        const x = {\n          title: \"URL\",\n          dataIndex: \"url\",\n          key: \"url\",\n          render: url => (\n            <a href={url} target=\"_blank\" rel=\"noopener noreferrer\">\n              <p>lol</p>\n            </a>\n          )\n        }\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
		},
		{
			"upstream valid 48",
			"\n        const renderer = a => function Component(listItem) {\n          return <div>{a} {listItem}</div>;\n        };\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
		},
		{
			"upstream valid 49",
			"\n        const Comp = React.forwardRef((props, ref) => <main />);\n        Comp.displayName = 'MyCompName';\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
		},
		{
			"upstream valid 51",
			"\n        function Test() {\n          const data = [\n            {\n              name: 'Bob',\n            },\n          ];\n\n          const columns = [\n            {\n              Header: 'Name',\n              accessor: 'name',\n              Cell: ({ value }) => <div>{value}</div>,\n            },\n          ];\n\n          return <ReactTable columns={columns} data={data} />;\n        }\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
		},
		{
			"upstream valid 52",
			"\n        const f = (a) => () => {\n          if (a) {\n            return null;\n          }\n          return 1;\n        };\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
		},
		{
			"upstream valid 53",
			"\n        class Test {\n          render() {\n            const data = [\n              {\n                name: 'Bob',\n              },\n            ];\n\n            const columns = [\n              {\n                Header: 'Name',\n                accessor: 'name',\n                Cell: ({ value }) => <div>{value}</div>,\n              },\n            ];\n\n            return <ReactTable columns={columns} data={data} />;\n          }\n        }\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
		},
		{
			"upstream valid 54",
			"\n        export const demo = (a) => (b) => {\n          if (a == null) return null;\n          return b;\n        }\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
		},
		{
			"upstream valid 55",
			"\n        let demo = null;\n        demo = (a) => {\n          if (a == null) return null;\n          return f(a);\n        };",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
		},
		{
			"upstream valid 56",
			"\n        obj._property = (a) => {\n          if (a == null) return null;\n          return f(a);\n        };\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
		},
		{
			"upstream valid 57",
			"\n        _variable = (a) => {\n          if (a == null) return null;\n          return f(a);\n        };\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
		},
		{
			"upstream valid 58",
			"\n        demo = () => () => null;\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
		},
		{
			"upstream valid 59",
			"\n        demo = {\n          property: () => () => null\n        }\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
		},
		{
			"upstream valid 60",
			"\n        demo = function() {return function() {return null;};};\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
		},
		{
			"upstream valid 61",
			"\n        demo = {\n          property: function() {return function() {return null;};}\n        }\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
		},
		{
			"upstream valid 62",
			"\n        function MyComponent(props) {\n          return <b>{props.name}</b>;\n        }\n\n        const MemoizedMyComponent = React.memo(\n          MyComponent,\n          (prevProps, nextProps) => prevProps.name === nextProps.name\n        )\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: false},
		},
		{
			"upstream valid 68",
			"\n        import React from 'react';\n\n        const Hello = React.createContext();\n        Hello.displayName = \"HelloContext\"\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: true},
		},
		{
			"upstream valid 69",
			"\n        import { createContext } from 'react';\n\n        const Hello = createContext();\n        Hello.displayName = \"HelloContext\"\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: true},
		},
		{
			"upstream valid 70",
			"\n        import { createContext } from 'react';\n\n        const Hello = createContext();\n\n        const obj = {};\n        obj.displayName = \"False positive\";\n\n        Hello.displayName = \"HelloContext\"\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: true},
		},
		{
			"upstream valid 71",
			"\n        import * as React from 'react';\n\n        const Hello = React.createContext();\n\n        const obj = {};\n        obj.displayName = \"False positive\";\n\n        Hello.displayName = \"HelloContext\";\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: true},
		},
		{
			"upstream valid 72",
			"\n        const obj = {};\n        obj.displayName = \"False positive\";\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: true},
		},
		{
			"upstream valid 75",
			"\n        import { createContext } from 'react';\n\n        let Hello;\n        Hello = createContext();\n        Hello.displayName = \"HelloContext\";\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: true},
		},
		{
			"upstream valid 77",
			"\n        import { createContext } from 'react';\n\n        var Hello;\n        Hello = createContext();\n        Hello.displayName = \"HelloContext\";\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: true},
		},
		{
			"upstream valid 78",
			"\n        import { createContext } from 'react';\n\n        var Hello;\n        Hello = React.createContext();\n        Hello.displayName = \"HelloContext\";\n      ",
			DisplayNameOptions{IgnoreTranspilerName: false, CheckContextObjects: true},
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
			rule_testing.ExpectClean(test, result)
		})
	}
}
