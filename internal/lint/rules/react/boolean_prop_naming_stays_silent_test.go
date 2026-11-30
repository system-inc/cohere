package react

import (
	"testing"

	"github.com/system-inc/cohere/internal/lint/testing"
)

func TestBooleanPropNamingStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name, sourceText string
		options          BooleanPropNamingOptions
	}{
		{
			"upstream valid 0",
			"\n        var Hello = createReactClass({\n          propTypes: {isSomething: PropTypes.bool, hasValue: PropTypes.bool},\n          render: function() { return <div />; }\n        });\n      ",
			BooleanPropNamingOptions{
				Rule:           "^(is|has)[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
		},
		{
			"upstream valid 1",
			"\n        var Hello = createReactClass({\n          propTypes: {isSomething: PropTypes.bool},\n          render: function() { return <div />; }\n        });\n      ",
			BooleanPropNamingOptions{
				Rule:           "^is[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
		},
		{
			"upstream valid 2",
			"\n        var Hello = createReactClass({\n          propTypes: {isSomething: React.PropTypes.bool},\n          render: function() { return <div />; }\n        });\n      ",
			BooleanPropNamingOptions{
				Rule:           "^is[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
		},
		{
			"upstream valid 5",
			"\n        class Hello extends React.Component {\n          render () { return <div />; }\n        }\n        Hello.propTypes = {isSomething: PropTypes.bool}\n      ",
			BooleanPropNamingOptions{
				Rule:           "^is[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
		},
		{
			"upstream valid 6",
			"\n        class Hello extends React.Component {\n          render () { return <div />; }\n        }\n        Hello.propTypes = wrap({ a: PropTypes.bool })\n      ",
			BooleanPropNamingOptions{
				Rule:           "^is[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
		},
		{
			"upstream valid 7",
			"\n        class Hello extends React.Component {\n          render () { return <div />; }\n        }\n        Hello.propTypes = {something: PropTypes.any}\n      ",
			BooleanPropNamingOptions{
				Rule:           "^is[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
		},
		{
			"upstream valid 8",
			"\n        class Hello extends Component {\n          render () { return <div />; }\n        }\n        Hello.propTypes = {isSomething: PropTypes.bool}\n      ",
			BooleanPropNamingOptions{
				Rule:           "^is[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
		},
		{
			"upstream valid 9",
			"\n        class Hello extends React.Component {\n          static propTypes = {isSomething: PropTypes.bool};\n          render () { return <div />; }\n        }\n      ",
			BooleanPropNamingOptions{
				Rule:           "^is[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
		},
		{
			"upstream valid 10",
			"\n        const spreadProps = { aSpreadProp: PropTypes.string };\n        class Hello extends React.Component {\n          static propTypes = {isSomething: PropTypes.bool, ...spreadProps};\n          render () { return <div />; }\n        }\n      ",
			BooleanPropNamingOptions{
				Rule:           "^is[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
		},
		{
			"upstream valid 11",
			"\n        const spreadProps = { aSpreadProp: PropTypes.string };\n        class Hello extends Component {\n          render () { return <div />; }\n        }\n        Hello.propTypes = {isSomething: PropTypes.bool, ...spreadProps}\n      ",
			BooleanPropNamingOptions{
				Rule:           "^is[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
		},
		{
			"upstream valid 12",
			"\n        class Hello extends React.Component {\n          static propTypes = {isSomething: React.PropTypes.bool};\n          render () { return <div />; }\n        }\n      ",
			BooleanPropNamingOptions{
				Rule:           "^is[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
		},
		{
			"upstream valid 13",
			"\n        class Hello extends React.Component {\n          static propTypes = {something: PropTypes.any};\n          render () { return <div />; }\n        }\n      ",
			BooleanPropNamingOptions{
				Rule:           "^is[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
		},
		{
			"upstream valid 16",
			"\n        var Hello = ({isSomething}) => { return <div /> }\n        Hello.propTypes = {isSomething: PropTypes.bool};\n      ",
			BooleanPropNamingOptions{
				Rule:           "^is[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
		},
		{
			"upstream valid 18",
			"\n        class Hello extends React.Component {\n          static propTypes = {\n            isSomething: PropTypes.mutuallyExclusiveTrueProps,\n            something: PropTypes.bool\n          };\n          render () { return <div />; }\n        }\n      ",
			BooleanPropNamingOptions{
				Rule:           "^is[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"mutuallyExclusiveTrueProps"},
				ValidateNested: false,
				Message:        "",
			},
		},
		{
			"upstream valid 19",
			"\n        class Hello extends React.Component {\n          static propTypes = {\n            isSomething: mutuallyExclusiveTrueProps,\n            isSomethingElse: bool\n          };\n          render () { return <div />; }\n        }\n      ",
			BooleanPropNamingOptions{
				Rule:           "^is[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool", "mutuallyExclusiveTrueProps"},
				ValidateNested: false,
				Message:        "",
			},
		},
		{"upstream valid 20", "\n        var x = {a: 1}\n        var y = {...x}\n      ", BooleanPropNamingOptions{
			Rule:           "^is[A-Z]([A-Za-z0-9]?)+",
			PropTypeNames:  []string{"bool"},
			ValidateNested: false,
			Message:        "",
		}},
		{
			"upstream valid 22",
			"\n      function Card(props) {\n        return <div>{props.showScore ? 'yeh' : 'no'}</div>;\n      }\n      Card.propTypes = merge({}, Card.propTypes, {\n          showScore: PropTypes.bool\n      });",
			BooleanPropNamingOptions{
				Rule:           "^(is|has)[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
		},
		{
			"upstream valid 23",
			"\n        var Hello = createReactClass({\n          propTypes: {isSomething: PropTypes.bool.isRequired, hasValue: PropTypes.bool.isRequired},\n          render: function() { return <div />; }\n        });\n      ",
			BooleanPropNamingOptions{
				Rule:           "^(is|has)[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
		},
		{
			"upstream valid 24",
			"\n        class Hello extends React.Component {\n          static propTypes = {\n            isSomething: PropTypes.bool.isRequired,\n            hasValue: PropTypes.bool.isRequired\n          };\n\n          render() {\n            return (\n              <div />\n            );\n          }\n        }\n      ",
			BooleanPropNamingOptions{
				Rule:           "^(is|has)[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
		},
		{
			"upstream valid 25",
			"\n        class Hello extends React.Component {\n          render() {\n            return (\n              <div />\n            );\n          }\n        }\n\n        Hello.propTypes = {\n          isSomething: PropTypes.bool.isRequired,\n          hasValue: PropTypes.bool.isRequired\n        }\n      ",
			BooleanPropNamingOptions{
				Rule:           "^(is|has)[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
		},
		{
			"upstream valid 26",
			"\n        var Hello = createReactClass({\n          propTypes: {something: PropTypes.shape({}).isRequired},\n          render: function() { return <div />; }\n        });\n      ",
			BooleanPropNamingOptions{
				Rule:           "^is[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
		},
		{
			"upstream valid 28",
			"\n        class Hello extends React.Component {\n          render() {\n            return (\n              <div />\n            );\n          }\n        }\n\n        Hello.propTypes = {\n          isSomething: PropTypes.bool.isRequired,\n          nested: PropTypes.shape({\n            isWorking: PropTypes.bool\n          })\n        };\n      ",
			BooleanPropNamingOptions{
				Rule:           "^(is|has)[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
		},
		{
			"upstream valid 29",
			"\n        class Hello extends React.Component {\n          render() {\n            return (\n              <div />\n            );\n          }\n        }\n\n        Hello.propTypes = {\n          isSomething: PropTypes.bool.isRequired,\n          nested: PropTypes.shape({\n            nested: PropTypes.shape({\n              isWorking: PropTypes.bool\n            })\n          })\n        };\n      ",
			BooleanPropNamingOptions{
				Rule:           "^is[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: true,
				Message:        "",
			},
		},
		{
			"upstream valid 30",
			"\n        type TestFNType = {\n          isEnabled: boolean\n        }\n        const HelloNew = (props: TestFNType) => { return <div /> };\n      ",
			BooleanPropNamingOptions{
				Rule:           "^is[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
		},
		{
			"upstream valid 31",
			"\n        type Props = {\n          isEnabled: boolean\n        } & OtherProps\n        const HelloNew = (props: Props) => { return <div /> };\n      ",
			BooleanPropNamingOptions{
				Rule:           "^is[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
		},
		{
			"upstream valid 32",
			"\n        type Props = {\n          isEnabled: boolean\n        } & {\n          hasLOL: boolean\n        } & OtherProps\n        const HelloNew = (props: Props) => { return <div /> };\n      ",
			BooleanPropNamingOptions{
				Rule:           "(is|has)[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
		},
		{
			"upstream valid 33",
			"\n        type Props = {\n          isEnabled: boolean\n        }\n\n        const HelloNew: React.FC<Props> = (props) => { return <div /> };\n      ",
			BooleanPropNamingOptions{
				Rule:           "^is[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
		},
		{
			"upstream valid 34",
			"\n        type Props = {\n          isEnabled: boolean\n        } & {\n          hasLOL: boolean\n        }\n\n        const HelloNew: React.FC<Props> = (props) => { return <div /> };\n      ",
			BooleanPropNamingOptions{
				Rule:           "^(is|has)[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
		},
		{
			"upstream valid 35",
			"\n        type Props = {\n          isEnabled: boolean\n        } | {\n          hasLOL: boolean\n        }\n\n        const HelloNew = (props: Props) => { return <div /> };\n      ",
			BooleanPropNamingOptions{
				Rule:           "^(is|has)[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
		},
		{
			"upstream valid 36",
			"\n        type Props = {\n          isEnabled: boolean\n        } & ({\n          hasLOL: boolean\n        } | {\n          isLOL: boolean\n        })\n\n        const HelloNew = (props: Props) => { return <div /> };\n      ",
			BooleanPropNamingOptions{
				Rule:           "^(is|has)[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
		},
		{
			"upstream valid 37",
			"\n        export const DataRow = (props: { label: string; value: string; } & React.HTMLAttributes<HTMLDivElement>) => {\n            const { label, value, ...otherProps } = props;\n            return (\n                <div {...otherProps}>\n                    <span>{label}</span>\n                    <span>{value}</span>\n                </div>\n            );\n        };\n      ",
			BooleanPropNamingOptions{
				Rule:           "(^(is|has|should|without)[A-Z]([A-Za-z0-9]?)+|disabled|required|checked|defaultChecked)",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
		},
		{
			"upstream valid 38",
			"\n        // Strip @jsx comments, see https://github.com/microsoft/fluentui/issues/29126\n        const resultCode = result.code\n          .replace('/** @jsxRuntime automatic */', '')\n          .replace('/** @jsxImportSource @fluentui/react-jsx-runtime */', '');\n      ",
			BooleanPropNamingOptions{
				Rule:           "^(is|has)[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
		},
		// #7mztrdd: the pattern is read as JavaScript reads it, `new RegExp(config.rule)`. RE2 refuses a
		// lookahead and a lookbehind, so these did not even compile. In Node /^(?=is[A-Z])/ and
		// /(?<=^is)[A-Z]/ both test true on isSomething.
		{
			"a lookahead pattern passes a matching name",
			"\n        class Hello extends React.Component {\n          render () { return <div />; }\n        }\n        Hello.propTypes = {isSomething: PropTypes.bool}\n      ",
			BooleanPropNamingOptions{
				Rule:           "^(?=is[A-Z])",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
		},
		{
			"a lookbehind pattern passes a matching name",
			"\n        class Hello extends React.Component {\n          render () { return <div />; }\n        }\n        Hello.propTypes = {isSomething: PropTypes.bool}\n      ",
			BooleanPropNamingOptions{
				Rule:           "(?<=^is)[A-Z]",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedWithOptions(
				test,
				BooleanPropNaming,
				booleanPropNamingFile,
				testCase.sourceText,
				testCase.options,
			)
			rule_testing.ExpectClean(test, result)
		})
	}
}
