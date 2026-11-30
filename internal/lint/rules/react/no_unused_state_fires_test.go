package react

import (
	"testing"

	"github.com/system-inc/cohere/internal/lint/testing"
)

func TestNoUnusedStateFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name, sourceText string
		messageIds       []string
	}{
		{
			"upstream invalid 0",
			"\n        var UnusedGetInitialStateTest = createReactClass({\n          getInitialState: function() {\n            return { foo: 0 };\n          },\n          render: function() {\n            return <SomeComponent />;\n          }\n        })\n      ",
			[]string{"unusedStateField"},
		},
		{
			"upstream invalid 1",
			"\n        var UnusedComputedStringLiteralKeyStateTest = createReactClass({\n          getInitialState: function() {\n            return { ['foo']: 0 };\n          },\n          render: function() {\n            return <SomeComponent />;\n          }\n        })\n      ",
			[]string{"unusedStateField"},
		},
		{
			"upstream invalid 2",
			"\n        var UnusedComputedTemplateLiteralKeyStateTest = createReactClass({\n          getInitialState: function() {\n            return { [`foo`]: 0 };\n          },\n          render: function() {\n            return <SomeComponent />;\n          }\n        })\n      ",
			[]string{"unusedStateField"},
		},
		{
			"upstream invalid 3",
			"\n        var UnusedComputedNumberLiteralKeyStateTest = createReactClass({\n          getInitialState: function() {\n            return { [123]: 0 };\n          },\n          render: function() {\n            return <SomeComponent />;\n          }\n        })\n      ",
			[]string{"unusedStateField"},
		},
		{
			"upstream invalid 4",
			"\n        var UnusedComputedBooleanLiteralKeyStateTest = createReactClass({\n          getInitialState: function() {\n            return { [true]: 0 };\n          },\n          render: function() {\n            return <SomeComponent />;\n          }\n        })\n      ",
			[]string{"unusedStateField"},
		},
		{
			"upstream invalid 5",
			"\n        var UnusedGetInitialStateMethodTest = createReactClass({\n          getInitialState() {\n            return { foo: 0 };\n          },\n          render() {\n            return <SomeComponent />;\n          }\n        })\n      ",
			[]string{"unusedStateField"},
		},
		{
			"upstream invalid 6",
			"\n        var UnusedSetStateTest = createReactClass({\n          onFooChange(newFoo) {\n            this.setState({ foo: newFoo });\n          },\n          render() {\n            return <SomeComponent />;\n          }\n        });\n      ",
			[]string{"unusedStateField"},
		},
		{
			"upstream invalid 7",
			"\n        class UnusedCtorStateTest extends React.Component {\n          constructor() {\n            this.state = { foo: 0 };\n          }\n          render() {\n            return <SomeComponent />;\n          }\n        }\n      ",
			[]string{"unusedStateField"},
		},
		{
			"upstream invalid 8",
			"\n        class UnusedSetStateTest extends React.Component {\n          onFooChange(newFoo) {\n            this.setState({ foo: newFoo });\n          }\n          render() {\n            return <SomeComponent />;\n          }\n        }\n      ",
			[]string{"unusedStateField"},
		},
		{
			"upstream invalid 9",
			"\n        class UnusedClassPropertyStateTest extends React.Component {\n          state = { foo: 0 };\n          render() {\n            return <SomeComponent />;\n          }\n        }\n      ",
			[]string{"unusedStateField"},
		},
		{
			"upstream invalid 10",
			"\n        class UnusedComputedStringLiteralKeyStateTest extends React.Component {\n          state = { ['foo']: 0 };\n          render() {\n            return <SomeComponent />;\n          }\n        }\n      ",
			[]string{"unusedStateField"},
		},
		{
			"upstream invalid 11",
			"\n        class UnusedComputedTemplateLiteralKeyStateTest extends React.Component {\n          state = { [`foo`]: 0 };\n          render() {\n            return <SomeComponent />;\n          }\n        }\n      ",
			[]string{"unusedStateField"},
		},
		{
			"upstream invalid 12",
			"\n        class UnusedComputedTemplateLiteralKeyStateTest extends React.Component {\n          state = { [`foo \\n bar`]: 0 };\n          render() {\n            return <SomeComponent />;\n          }\n        }\n      ",
			[]string{"unusedStateField"},
		},
		{
			"upstream invalid 13",
			"\n        class UnusedComputedBooleanLiteralKeyStateTest extends React.Component {\n          state = { [true]: 0 };\n          render() {\n            return <SomeComponent />;\n          }\n        }\n      ",
			[]string{"unusedStateField"},
		},
		{
			"upstream invalid 14",
			"\n        class UnusedComputedNumberLiteralKeyStateTest extends React.Component {\n          state = { [123]: 0 };\n          render() {\n            return <SomeComponent />;\n          }\n        }\n      ",
			[]string{"unusedStateField"},
		},
		{
			"upstream invalid 15",
			"\n        class UnusedComputedFloatLiteralKeyStateTest extends React.Component {\n          state = { [123.12]: 0 };\n          render() {\n            return <SomeComponent />;\n          }\n        }\n      ",
			[]string{"unusedStateField"},
		},
		{
			"upstream invalid 16",
			"\n        class UnusedStateWhenPropsAreSpreadTest extends React.Component {\n          constructor() {\n            this.state = { foo: 0 };\n          }\n          render() {\n            return <SomeComponent {...this.props} />;\n          }\n        }\n      ",
			[]string{"unusedStateField"},
		},
		{
			"upstream invalid 17",
			"\n        class AliasOutOfScopeTest extends React.Component {\n          constructor() {\n            this.state = { foo: 0 };\n          }\n          render() {\n            const state = this.state;\n            return <SomeComponent />;\n          }\n          someMethod() {\n            const outOfScope = state.foo;\n          }\n        }\n      ",
			[]string{"unusedStateField"},
		},
		{
			"upstream invalid 18",
			"\n        class MultipleErrorsTest extends React.Component {\n          constructor() {\n            this.state = {\n              foo: 0,\n              bar: 1,\n              baz: 2,\n              qux: 3,\n            };\n          }\n          render() {\n            let {state} = this;\n            return <SomeComponent baz={state.baz} qux={state.qux} />;\n          }\n        }\n      ",
			[]string{"unusedStateField", "unusedStateField"},
		},
		{
			"upstream invalid 19",
			"\n        class MultipleErrorsForSameKeyTest extends React.Component {\n          constructor() {\n            this.state = { foo: 0 };\n          }\n          onFooChange(newFoo) {\n            this.setState({ foo: newFoo });\n          }\n          render() {\n            return <SomeComponent />;\n          }\n        }\n      ",
			[]string{"unusedStateField", "unusedStateField"},
		},
		{
			"upstream invalid 20",
			"\n        class UnusedRestPropertyFieldTest extends React.Component {\n          constructor() {\n            this.state = {\n              foo: 0,\n              bar: 1,\n            };\n          }\n          render() {\n            const {bar, ...others} = this.state;\n            return <SomeComponent bar={bar} />;\n          }\n        }\n      ",
			[]string{"unusedStateField"},
		},
		{
			"upstream invalid 21",
			"\n        class UnusedStateArrowFunctionMethodTest extends React.Component {\n          constructor() {\n            this.state = { foo: 0 };\n          }\n          doSomething = () => {\n            return null;\n          }\n          render() {\n            return <SomeComponent />;\n          }\n        }\n      ",
			[]string{"unusedStateField"},
		},
		{
			"upstream invalid 23",
			"\n        class UnusedDeepDestructuringTest extends React.Component {\n          state = { foo: 0, bar: 0 };\n          render() {\n            const {state: {foo}} = this;\n            return <SomeComponent foo={foo} />;\n          }\n        }\n      ",
			[]string{"unusedStateField"},
		},
		{
			"upstream invalid 24",
			"\n        class FakePrevStateVariableTest extends Component {\n          constructor(props) {\n            super(props);\n            this.state = {\n              id: 123,\n              foo: 456\n            };\n          }\n\n          componentDidUpdate(someProps, someState) {\n            if (someState.id === someProps.id) {\n              const prevState = { foo: 789 };\n              console.log(prevState.foo);\n            }\n          }\n          render() {\n            return (\n              <h1>{this.state.selected ? 'Selected' : 'Not selected'}</h1>\n            );\n          }\n        }\n      ",
			[]string{"unusedStateField"},
		},
		{
			"upstream invalid 25",
			"\n        class UseStateParameterOfNonLifecycleTest extends Component {\n          constructor(props) {\n            super(props);\n            this.state = {\n              foo: 123,\n            };\n          }\n          nonLifecycle(someProps, someState) {\n            doStuff(someState.foo)\n          }\n          render() {\n            return (\n              <SomeComponent />\n            );\n          }\n        }\n      ",
			[]string{"unusedStateField"},
		},
		{
			"upstream invalid 26",
			"\n        class MissingStateParameterTest extends Component {\n          constructor(props) {\n            super(props);\n            this.state = {\n              id: 123\n            };\n          }\n\n          componentDidUpdate(someProps) {\n            const prevState = { id: 456 };\n            console.log(prevState.id);\n          }\n          render() {\n            return (\n              <h1>{this.state.selected ? 'Selected' : 'Not selected'}</h1>\n            );\n          }\n        }\n      ",
			[]string{"unusedStateField"},
		},
		{
			"upstream invalid 27",
			"\n        class Foo extends Component {\n          state = {\n            initial: 'foo',\n          }\n          handleChange = () => {\n            this.setState(() => ({\n              current: 'hi'\n            }));\n          }\n          render() {\n            const { current } = this.state;\n            return <div>{current}</div>\n          }\n        }\n      ",
			[]string{"unusedStateField"},
		},
		{
			"upstream invalid 28",
			"\n        wrap(class NotWorking extends React.Component {\n            state = {\n                dummy: null\n            };\n        });\n      ",
			[]string{"unusedStateField"},
		},
		{
			"upstream invalid 29",
			"\n        class Foo extends Component {\n          state = {\n            thisStateAliasPropUnused,\n            thisStateAliasRestPropUnused,\n            thisDestructStateAliasPropUnused,\n            thisDestructStateAliasRestPropUnused,\n            thisDestructStateDestructRestPropUnused,\n            thisSetStatePropUnused,\n            thisSetStateRestPropUnused,\n          } as unknown\n\n          constructor() {\n            // other methods of defining state props\n            ((this as unknown).state as unknown) = { thisStatePropUnused } as unknown;\n            ((this as unknown).setState as unknown)({ thisStateDestructPropUnused } as unknown);\n            ((this as unknown).setState as unknown)(state => ({ thisDestructStateDestructPropUnused } as unknown));\n          }\n\n          thisStateAlias() {\n            const state = (this as unknown).state as unknown;\n\n            (state as unknown).thisStateAliasProp as unknown;\n            const { ...thisStateAliasRest } = state as unknown;\n            (thisStateAliasRest as unknown).thisStateAliasRestProp as unknown;\n          }\n\n          thisDestructStateAlias() {\n            const { state } = this as unknown;\n\n            (state as unknown).thisDestructStateAliasProp as unknown;\n            const { ...thisDestructStateAliasRest } = state as unknown;\n            (thisDestructStateAliasRest as unknown).thisDestructStateAliasRestProp as unknown;\n          }\n\n          thisSetState() {\n            ((this as unknown).setState as unknown)(state => (state as unknown).thisSetStateProp as unknown);\n            ((this as unknown).setState as unknown)(({ ...thisSetStateRest }) => (thisSetStateRest as unknown).thisSetStateRestProp as unknown);\n          }\n\n          render() {\n            ((this as unknown).state as unknown).thisStateProp as unknown;\n            const { thisStateDestructProp } = (this as unknown).state as unknown;\n            const { state: { thisDestructStateDestructProp, ...thisDestructStateDestructRest } } = this as unknown;\n            (thisDestructStateDestructRest as unknown).thisDestructStateDestructRestProp as unknown;\n\n            return null;\n          }\n        }\n      ",
			[]string{
				"unusedStateField",
				"unusedStateField",
				"unusedStateField",
				"unusedStateField",
				"unusedStateField",
				"unusedStateField",
				"unusedStateField",
				"unusedStateField",
				"unusedStateField",
				"unusedStateField",
			},
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, NoUnusedState, noUnusedStateFile, testCase.sourceText)
			rule_testing.ExpectFindings(test, result, testCase.messageIds...)
		})
	}
}
