package react

import (
	"testing"

	"github.com/system-inc/cohere/internal/lint/testing"
)

// TestBooleanPropNamingFires asserts both the count and the rendered message of every finding. The
// message interpolates the prop name and the pattern, so a message-id assertion could not see
// an interpolation defect at all.
func TestBooleanPropNamingFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name, sourceText string
		options          BooleanPropNamingOptions
		wantMessages     []string
	}{
		{
			"upstream invalid 0",
			"\n        var Hello = createReactClass({\n          propTypes: {something: PropTypes.bool},\n          render: function() { return <div />; }\n        });\n      ",
			BooleanPropNamingOptions{
				Rule:           "^is[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
			[]string{
				"Prop name `something` doesn’t match rule `^is[A-Z]([A-Za-z0-9]?)+`",
			},
		},
		{
			"upstream invalid 1",
			"\n        var Hello = createReactClass({\n          propTypes: {something: React.PropTypes.bool},\n          render: function() { return <div />; }\n        });\n      ",
			BooleanPropNamingOptions{
				Rule:           "^is[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
			[]string{
				"Prop name `something` doesn’t match rule `^is[A-Z]([A-Za-z0-9]?)+`",
			},
		},
		{
			"upstream invalid 3",
			"\n        class Hello extends React.Component {\n          render () { return <div />; }\n        }\n        Hello.propTypes = {something: PropTypes.bool}\n      ",
			BooleanPropNamingOptions{
				Rule:           "^is[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
			[]string{
				"Prop name `something` doesn’t match rule `^is[A-Z]([A-Za-z0-9]?)+`",
			},
		},
		{
			"upstream invalid 4",
			"\n        class Hello extends Component {\n          render () { return <div />; }\n        }\n        Hello.propTypes = {something: PropTypes.bool}\n      ",
			BooleanPropNamingOptions{
				Rule:           "^is[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
			[]string{
				"Prop name `something` doesn’t match rule `^is[A-Z]([A-Za-z0-9]?)+`",
			},
		},
		{
			"upstream invalid 5",
			"\n        class Hello extends React.Component {\n          static propTypes = {something: PropTypes.bool};\n          render () { return <div />; }\n        }\n      ",
			BooleanPropNamingOptions{
				Rule:           "^is[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
			[]string{
				"Prop name `something` doesn’t match rule `^is[A-Z]([A-Za-z0-9]?)+`",
			},
		},
		{
			"upstream invalid 6",
			"\n        const spreadProps = { aSpreadProp: PropTypes.string };\n        class Hello extends Component {\n          render () { return <div />; }\n        }\n        Hello.propTypes = {something: PropTypes.bool, ...spreadProps}\n      ",
			BooleanPropNamingOptions{
				Rule:           "^is[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
			[]string{
				"Prop name `something` doesn’t match rule `^is[A-Z]([A-Za-z0-9]?)+`",
			},
		},
		{
			"upstream invalid 7",
			"\n        const spreadProps = { aSpreadProp: PropTypes.string };\n        class Hello extends React.Component {\n          static propTypes = {something: PropTypes.bool, ...spreadProps};\n          render () { return <div />; }\n        }\n      ",
			BooleanPropNamingOptions{
				Rule:           "^is[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
			[]string{
				"Prop name `something` doesn’t match rule `^is[A-Z]([A-Za-z0-9]?)+`",
			},
		},
		{
			"upstream invalid 9",
			"\n        var Hello = ({something}) => { return <div /> }\n        Hello.propTypes = {something: PropTypes.bool};\n      ",
			BooleanPropNamingOptions{
				Rule:           "^is[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
			[]string{
				"Prop name `something` doesn’t match rule `^is[A-Z]([A-Za-z0-9]?)+`",
			},
		},
		{
			"upstream invalid 10",
			"\n        type Props = {\n          something: boolean;\n        };\n        function Hello(props: Props): React.Element { return <div /> }\n      ",
			BooleanPropNamingOptions{
				Rule:           "^is[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
			[]string{
				"Prop name `something` doesn’t match rule `^is[A-Z]([A-Za-z0-9]?)+`",
			},
		},
		{
			"upstream invalid 12",
			"\n        class Hello extends React.Component {\n          static propTypes = {\n            something: PropTypes.mutuallyExclusiveTrueProps,\n            somethingElse: PropTypes.bool\n          };\n          render () { return <div />; }\n        }\n      ",
			BooleanPropNamingOptions{
				Rule:           "^is[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool", "mutuallyExclusiveTrueProps"},
				ValidateNested: false,
				Message:        "",
			},
			[]string{
				"Prop name `something` doesn’t match rule `^is[A-Z]([A-Za-z0-9]?)+`",
				"Prop name `somethingElse` doesn’t match rule `^is[A-Z]([A-Za-z0-9]?)+`",
			},
		},
		{
			"upstream invalid 13",
			"\n        class Hello extends React.Component {\n          static propTypes = {\n            something: mutuallyExclusiveTrueProps,\n            somethingElse: bool\n          };\n          render () { return <div />; }\n        }\n      ",
			BooleanPropNamingOptions{
				Rule:           "^is[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool", "mutuallyExclusiveTrueProps"},
				ValidateNested: false,
				Message:        "",
			},
			[]string{
				"Prop name `something` doesn’t match rule `^is[A-Z]([A-Za-z0-9]?)+`",
				"Prop name `somethingElse` doesn’t match rule `^is[A-Z]([A-Za-z0-9]?)+`",
			},
		},
		{
			"upstream invalid 20",
			"\n        class Hello extends React.Component {\n          render () { return <div />; }\n        }\n        Hello.propTypes = {something: PropTypes.bool}\n      ",
			BooleanPropNamingOptions{
				Rule:           "^is[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "Boolean prop names must begin with either 'is' or 'has'",
			},
			[]string{
				"Boolean prop names must begin with either 'is' or 'has'",
			},
		},
		{
			"upstream invalid 21",
			"\n        class Hello extends React.Component {\n          render () { return <div />; }\n        }\n        Hello.propTypes = {something: PropTypes.bool}\n      ",
			BooleanPropNamingOptions{
				Rule:           "^is[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "It is better if your prop ({{ propName }}) matches this pattern: ({{ pattern }})",
			},
			[]string{
				"It is better if your prop (something) matches this pattern: (^is[A-Z]([A-Za-z0-9]?)+)",
			},
		},
		// #7mztrdd, the control: in Node /^(?=is[A-Z])/ tests false on something, so the lookahead is
		// tested rather than excusing every name, and the message quotes the pattern as written.
		{
			"a lookahead pattern reports a name it does not match",
			"\n        class Hello extends React.Component {\n          render () { return <div />; }\n        }\n        Hello.propTypes = {something: PropTypes.bool}\n      ",
			BooleanPropNamingOptions{
				Rule:           "^(?=is[A-Z])",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
			[]string{
				"Prop name `something` doesn’t match rule `^(?=is[A-Z])`",
			},
		},
		{
			"upstream invalid 22",
			"\n        var Hello = createReactClass({\n          propTypes: {something: PropTypes.bool.isRequired},\n          render: function() { return <div />; }\n        });\n      ",
			BooleanPropNamingOptions{
				Rule:           "^is[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
			[]string{
				"Prop name `something` doesn’t match rule `^is[A-Z]([A-Za-z0-9]?)+`",
			},
		},
		{
			"upstream invalid 23",
			"\n        class Hello extends React.Component {\n          static propTypes = {\n            something: PropTypes.bool.isRequired\n          };\n\n          render() {\n            return (\n              <div />\n            );\n          }\n        }\n      ",
			BooleanPropNamingOptions{
				Rule:           "^is[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
			[]string{
				"Prop name `something` doesn’t match rule `^is[A-Z]([A-Za-z0-9]?)+`",
			},
		},
		{
			"upstream invalid 24",
			"\n        class Hello extends React.Component {\n          render() {\n            return (\n              <div />\n            );\n          }\n        }\n\n        Hello.propTypes = {\n          something: PropTypes.bool.isRequired\n        }\n      ",
			BooleanPropNamingOptions{
				Rule:           "^is[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
			[]string{
				"Prop name `something` doesn’t match rule `^is[A-Z]([A-Za-z0-9]?)+`",
			},
		},
		{
			"upstream invalid 26",
			"\n        class Hello extends React.Component {\n          render() {\n            return (\n              <div />\n            );\n          }\n        }\n\n        Hello.propTypes = {\n          isSomething: PropTypes.bool.isRequired,\n          nested: PropTypes.shape({\n            failingItIs: PropTypes.bool\n          })\n        };\n      ",
			BooleanPropNamingOptions{
				Rule:           "^is[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: true,
				Message:        "",
			},
			[]string{
				"Prop name `failingItIs` doesn’t match rule `^is[A-Z]([A-Za-z0-9]?)+`",
			},
		},
		{
			"upstream invalid 27",
			"\n        class Hello extends React.Component {\n          render() {\n            return (\n              <div />\n            );\n          }\n        }\n\n        Hello.propTypes = {\n          isSomething: PropTypes.bool.isRequired,\n          nested: PropTypes.shape({\n            nested: PropTypes.shape({\n              failingItIs: PropTypes.bool\n            })\n          })\n        };\n      ",
			BooleanPropNamingOptions{
				Rule:           "^is[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: true,
				Message:        "",
			},
			[]string{
				"Prop name `failingItIs` doesn’t match rule `^is[A-Z]([A-Za-z0-9]?)+`",
			},
		},
		{
			"upstream invalid 28",
			"\n      import { bool } from 'prop-types';\n        var Hello = createReactClass({\n          propTypes: {something: bool},\n          render: function() { return <div />; }\n        });\n      ",
			BooleanPropNamingOptions{
				Rule:           "^is[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: true,
				Message:        "",
			},
			[]string{
				"Prop name `something` doesn’t match rule `^is[A-Z]([A-Za-z0-9]?)+`",
			},
		},
		{
			"upstream invalid 29",
			"\n        type TestConstType = {\n          enabled: boolean\n        }\n        const HelloNew = (props: TestConstType) => { return <div /> };\n      ",
			BooleanPropNamingOptions{
				Rule:           "^is[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
			[]string{
				"Prop name `enabled` doesn’t match rule `^is[A-Z]([A-Za-z0-9]?)+`",
			},
		},
		{
			"upstream invalid 30",
			"\n        type TestFNType = {\n          enabled: boolean\n        }\n        const HelloNew = (props: TestFNType) => { return <div /> };\n      ",
			BooleanPropNamingOptions{
				Rule:           "^is[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
			[]string{
				"Prop name `enabled` doesn’t match rule `^is[A-Z]([A-Za-z0-9]?)+`",
			},
		},
		{
			"upstream invalid 31",
			"\n        type Props = {\n          enabled: boolean\n        } & OtherProps\n\n        const HelloNew = (props: Props) => { return <div /> };\n      ",
			BooleanPropNamingOptions{
				Rule:           "^is[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
			[]string{
				"Prop name `enabled` doesn’t match rule `^is[A-Z]([A-Za-z0-9]?)+`",
			},
		},
		{
			"upstream invalid 32",
			"\n        type Props = {\n          enabled: boolean\n        } & {\n          hasLOL: boolean\n        } & OtherProps\n\n        const HelloNew = (props: Props) => { return <div /> };\n      ",
			BooleanPropNamingOptions{
				Rule:           "^(is|has)[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
			[]string{
				"Prop name `enabled` doesn’t match rule `^(is|has)[A-Z]([A-Za-z0-9]?)+`",
			},
		},
		{
			"upstream invalid 33",
			"\n        type Props = {\n          enabled: boolean\n        }\n\n        const HelloNew: React.FC<Props> = (props) => { return <div /> };\n      ",
			BooleanPropNamingOptions{
				Rule:           "^is[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
			[]string{
				"Prop name `enabled` doesn’t match rule `^is[A-Z]([A-Za-z0-9]?)+`",
			},
		},
		{
			"upstream invalid 34",
			"\n        type Props = {\n          enabled: boolean\n        } & {\n          hasLOL: boolean\n        }\n\n        const HelloNew: React.FC<Props> = (props) => { return <div /> };\n      ",
			BooleanPropNamingOptions{
				Rule:           "^(is|has)[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
			[]string{
				"Prop name `enabled` doesn’t match rule `^(is|has)[A-Z]([A-Za-z0-9]?)+`",
			},
		},
		{
			"upstream invalid 35",
			"\n        type Props = {\n          enabled: boolean\n        } | {\n          hasLOL: boolean\n        }\n\n        const HelloNew = (props: Props) => { return <div /> };\n      ",
			BooleanPropNamingOptions{
				Rule:           "^(is|has)[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
			[]string{
				"Prop name `enabled` doesn’t match rule `^(is|has)[A-Z]([A-Za-z0-9]?)+`",
			},
		},
		{
			"upstream invalid 36",
			"\n        type Props = {\n          enabled: boolean\n        } & ({\n          hasLOL: boolean\n        } | {\n          lol: boolean\n        })\n\n        const HelloNew = (props: Props) => { return <div /> };\n      ",
			BooleanPropNamingOptions{
				Rule:           "^(is|has)[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
			[]string{
				"Prop name `enabled` doesn’t match rule `^(is|has)[A-Z]([A-Za-z0-9]?)+`",
				"Prop name `lol` doesn’t match rule `^(is|has)[A-Z]([A-Za-z0-9]?)+`",
			},
		},
		{
			"upstream invalid 37",
			"\n        interface TestFNType {\n          enabled: boolean\n        }\n        const HelloNew = (props: TestFNType) => { return <div /> };\n      ",
			BooleanPropNamingOptions{
				Rule:           "^is[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
			[]string{
				"Prop name `enabled` doesn’t match rule `^is[A-Z]([A-Za-z0-9]?)+`",
			},
		},
		{"upstream invalid 38", "const Hello = (props: {enabled:boolean}) => <div />;", BooleanPropNamingOptions{
			Rule:           "^(is|has)[A-Z]([A-Za-z0-9]?)+",
			PropTypeNames:  []string{"bool"},
			ValidateNested: false,
			Message:        "",
		}, []string{
			"Prop name `enabled` doesn’t match rule `^(is|has)[A-Z]([A-Za-z0-9]?)+`",
		}},
		{
			"upstream invalid 39",
			"\n        type Props = {\n          enabled: boolean\n        };\n        type BaseProps = {\n          semi: boolean\n        };\n\n        const Hello = (props: Props & BaseProps) => <div />;\n      ",
			BooleanPropNamingOptions{
				Rule:           "^(is|has)[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
			[]string{
				"Prop name `enabled` doesn’t match rule `^(is|has)[A-Z]([A-Za-z0-9]?)+`",
				"Prop name `semi` doesn’t match rule `^(is|has)[A-Z]([A-Za-z0-9]?)+`",
			},
		},
		{
			"upstream invalid 40",
			"\n        type Props = {\n          enabled: boolean\n        };\n\n        const Hello = (props: Props & {\n          semi: boolean\n        }) => <div />;\n      ",
			BooleanPropNamingOptions{
				Rule:           "^(is|has)[A-Z]([A-Za-z0-9]?)+",
				PropTypeNames:  []string{"bool"},
				ValidateNested: false,
				Message:        "",
			},
			[]string{
				"Prop name `enabled` doesn’t match rule `^(is|has)[A-Z]([A-Za-z0-9]?)+`",
				"Prop name `semi` doesn’t match rule `^(is|has)[A-Z]([A-Za-z0-9]?)+`",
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
			if len(result.Diagnostics) != len(testCase.wantMessages) {
				test.Fatalf("want %d findings, got %d", len(testCase.wantMessages), len(result.Diagnostics))
			}
			for index, diagnostic := range result.Diagnostics {
				if diagnostic.Message.Description != testCase.wantMessages[index] {
					test.Errorf(
						"finding %d renders\n  got  %q\n  want %q",
						index,
						diagnostic.Message.Description,
						testCase.wantMessages[index],
					)
				}
			}
		})
	}
}
