package react

import (
	"testing"

	"github.com/system-inc/cohere/internal/lint/testing"
)

func TestStaticPropertyPlacementFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name, sourceText, rawOptions string
		messageIds                   []string
	}{
		{
			"upstream invalid 0",
			"\n        class MyComponent extends React.Component {\n          render() {\n            return null;\n          }\n        }\n\n        MyComponent.childContextTypes = {\n          name: PropTypes.string.isRequired\n        }\n\n        MyComponent.contextTypes = {\n          name: PropTypes.string.isRequired\n        }\n\n        MyComponent.contextType = MyContext;\n\n        MyComponent.displayName = \"Hello\";\n\n        MyComponent.defaultProps = {\n          name: 'Bob'\n        }\n\n        MyComponent.propTypes = {\n          name: PropTypes.string.isRequired\n        }\n      ",
			"",
			[]string{
				"notStaticClassProp",
				"notStaticClassProp",
				"notStaticClassProp",
				"notStaticClassProp",
				"notStaticClassProp",
				"notStaticClassProp",
			},
		},
		{
			"upstream invalid 1",
			"\n        class MyComponent extends React.Component {\n          render() {\n            return null;\n          }\n        }\n\n        MyComponent.childContextTypes = {\n          name: PropTypes.string.isRequired\n        }\n\n        MyComponent.contextTypes = {\n          name: PropTypes.string.isRequired\n        }\n\n        MyComponent.contextType = MyContext;\n\n        MyComponent.displayName = \"Hello\";\n\n        MyComponent.defaultProps = {\n          name: 'Bob'\n        }\n\n        MyComponent.propTypes = {\n          name: PropTypes.string.isRequired\n        }\n      ",
			"[\"property assignment\", {\"childContextTypes\": \"static public field\", \"contextTypes\": \"static public field\", \"contextType\": \"static public field\", \"displayName\": \"static public field\", \"defaultProps\": \"static public field\", \"propTypes\": \"static public field\"}]",
			[]string{
				"notStaticClassProp",
				"notStaticClassProp",
				"notStaticClassProp",
				"notStaticClassProp",
				"notStaticClassProp",
				"notStaticClassProp",
			},
		},
		{
			"upstream invalid 2",
			"\n        class MyComponent extends React.Component {\n          static get childContextTypes() {\n            return {\n              something: PropTypes.bool\n            };\n          }\n\n          static get contextTypes() {\n            return {\n              something: PropTypes.bool\n            };\n          }\n\n          static get contextType() {\n            return MyContext;\n          }\n\n          static get displayName() {\n            return \"Hello\";\n          }\n\n          static get defaultProps() {\n            return {\n              something: PropTypes.bool\n            };\n          }\n\n          static get propTypes() {\n            return {\n              something: PropTypes.bool\n            };\n          }\n        }\n      ",
			"",
			[]string{
				"notStaticClassProp",
				"notStaticClassProp",
				"notStaticClassProp",
				"notStaticClassProp",
				"notStaticClassProp",
				"notStaticClassProp",
			},
		},
		{
			"upstream invalid 3",
			"\n        class MyComponent extends React.Component {\n          static get childContextTypes() {\n            return {\n              something: PropTypes.bool\n            };\n          }\n\n          static get contextTypes() {\n            return {\n              something: PropTypes.bool\n            };\n          }\n\n          static get contextType() {\n            return MyContext;\n          }\n\n          static get displayName() {\n            return \"Hello\";\n          }\n\n          static get defaultProps() {\n            return {\n              something: PropTypes.bool\n            };\n          }\n\n          static get propTypes() {\n            return {\n              something: PropTypes.bool\n            };\n          }\n        }\n      ",
			"[\"property assignment\", {\"childContextTypes\": \"static public field\", \"contextTypes\": \"static public field\", \"contextType\": \"static public field\", \"displayName\": \"static public field\", \"defaultProps\": \"static public field\", \"propTypes\": \"static public field\"}]",
			[]string{
				"notStaticClassProp",
				"notStaticClassProp",
				"notStaticClassProp",
				"notStaticClassProp",
				"notStaticClassProp",
				"notStaticClassProp",
			},
		},
		{
			"upstream invalid 4",
			"\n        class MyComponent extends React.Component {\n          static childContextTypes = {\n            something: PropTypes.bool\n          };\n\n          static contextTypes = {\n            something: PropTypes.bool\n          };\n\n          static contextType = MyContext;\n\n          static displayName = \"Hello\";\n\n          static defaultProps = {\n            something: 'Bob'\n          };\n\n          static propTypes = {\n            something: PropTypes.bool\n          };\n        }\n      ",
			"[\"property assignment\"]",
			[]string{
				"declareOutsideClass",
				"declareOutsideClass",
				"declareOutsideClass",
				"declareOutsideClass",
				"declareOutsideClass",
				"declareOutsideClass",
			},
		},
		{
			"upstream invalid 5",
			"\n        class MyComponent extends React.Component {\n          static childContextTypes = {\n            something: PropTypes.bool\n          };\n\n          static contextTypes = {\n            something: PropTypes.bool\n          };\n\n          static contextType = MyContext;\n\n          static displayName = \"Hello\";\n\n          static defaultProps = {\n            something: 'Bob'\n          };\n\n          static propTypes = {\n            something: PropTypes.bool\n          };\n        }\n      ",
			"[\"static public field\", {\"childContextTypes\": \"property assignment\", \"contextTypes\": \"property assignment\", \"contextType\": \"property assignment\", \"displayName\": \"property assignment\", \"defaultProps\": \"property assignment\", \"propTypes\": \"property assignment\"}]",
			[]string{
				"declareOutsideClass",
				"declareOutsideClass",
				"declareOutsideClass",
				"declareOutsideClass",
				"declareOutsideClass",
				"declareOutsideClass",
			},
		},
		{
			"upstream invalid 6",
			"\n        class MyComponent extends React.Component {\n          static get childContextTypes() {\n            return {\n              something: PropTypes.bool\n            };\n          }\n\n          static get contextTypes() {\n            return {\n              something: PropTypes.bool\n            };\n          }\n\n          static get contextType() {\n            return MyContext;\n          }\n\n          static get displayName() {\n            return \"Hello\";\n          }\n\n          static get defaultProps() {\n            return {\n              something: PropTypes.bool\n            };\n          }\n\n          static get propTypes() {\n            return {\n              something: PropTypes.bool\n            };\n          }\n        }\n      ",
			"[\"property assignment\"]",
			[]string{
				"declareOutsideClass",
				"declareOutsideClass",
				"declareOutsideClass",
				"declareOutsideClass",
				"declareOutsideClass",
				"declareOutsideClass",
			},
		},
		{
			"upstream invalid 7",
			"\n        class MyComponent extends React.Component {\n          static get childContextTypes() {\n            return {\n              something: PropTypes.bool\n            };\n          }\n\n          static get contextTypes() {\n            return {\n              something: PropTypes.bool\n            };\n          }\n\n          static get contextType() {\n            return MyContext;\n          }\n\n          static get displayName() {\n            return \"Hello\";\n          }\n\n          static get defaultProps() {\n            return {\n              something: PropTypes.bool\n            };\n          }\n\n          static get propTypes() {\n            return {\n              something: PropTypes.bool\n            };\n          }\n        }\n      ",
			"[\"static getter\", {\"childContextTypes\": \"property assignment\", \"contextTypes\": \"property assignment\", \"contextType\": \"property assignment\", \"displayName\": \"property assignment\", \"defaultProps\": \"property assignment\", \"propTypes\": \"property assignment\"}]",
			[]string{
				"declareOutsideClass",
				"declareOutsideClass",
				"declareOutsideClass",
				"declareOutsideClass",
				"declareOutsideClass",
				"declareOutsideClass",
			},
		},
		{
			"upstream invalid 8",
			"\n        class MyComponent extends React.Component {\n          static childContextTypes = {\n            something: PropTypes.bool\n          };\n\n          static contextTypes = {\n            something: PropTypes.bool\n          };\n\n          static contextType = MyContext;\n\n          static displayName = \"Hello\";\n\n          static defaultProps = {\n            something: 'Bob'\n          };\n\n          static propTypes = {\n            something: PropTypes.bool\n          };\n        }\n      ",
			"[\"static getter\"]",
			[]string{
				"notGetterClassFunc",
				"notGetterClassFunc",
				"notGetterClassFunc",
				"notGetterClassFunc",
				"notGetterClassFunc",
				"notGetterClassFunc",
			},
		},
		{
			"upstream invalid 9",
			"\n        class MyComponent extends React.Component {\n          static childContextTypes = {\n            something: PropTypes.bool\n          };\n\n          static contextTypes = {\n            something: PropTypes.bool\n          };\n\n          static contextType = MyContext;\n\n          static displayName = \"Hello\";\n\n          static defaultProps = {\n            something: 'Bob'\n          };\n\n          static propTypes = {\n            something: PropTypes.bool\n          };\n        }\n      ",
			"[\"static public field\", {\"childContextTypes\": \"static getter\", \"contextTypes\": \"static getter\", \"contextType\": \"static getter\", \"displayName\": \"static getter\", \"defaultProps\": \"static getter\", \"propTypes\": \"static getter\"}]",
			[]string{
				"notGetterClassFunc",
				"notGetterClassFunc",
				"notGetterClassFunc",
				"notGetterClassFunc",
				"notGetterClassFunc",
				"notGetterClassFunc",
			},
		},
		{
			"upstream invalid 10",
			"\n        class MyComponent extends React.Component {\n          render() {\n            return null;\n          }\n        }\n\n        MyComponent.childContextTypes = {\n          name: PropTypes.string.isRequired\n        }\n\n        MyComponent.contextTypes = {\n          name: PropTypes.string.isRequired\n        }\n\n        MyComponent.contextType = MyContext;\n\n        MyComponent.displayName = \"Hello\";\n\n        MyComponent.defaultProps = {\n          name: 'Bob'\n        }\n\n        MyComponent.propTypes = {\n          name: PropTypes.string.isRequired\n        }\n      ",
			"[\"static getter\"]",
			[]string{
				"notGetterClassFunc",
				"notGetterClassFunc",
				"notGetterClassFunc",
				"notGetterClassFunc",
				"notGetterClassFunc",
				"notGetterClassFunc",
			},
		},
		{
			"upstream invalid 11",
			"\n        class MyComponent extends React.Component {\n          render() {\n            return null;\n          }\n        }\n\n        MyComponent.childContextTypes = {\n          name: PropTypes.string.isRequired\n        }\n\n        MyComponent.contextTypes = {\n          name: PropTypes.string.isRequired\n        }\n\n        MyComponent.contextType = MyContext;\n\n        MyComponent.displayName = \"Hello\";\n\n        MyComponent.defaultProps = {\n          name: 'Bob'\n        }\n\n        MyComponent.propTypes = {\n          name: PropTypes.string.isRequired\n        }\n      ",
			"[\"property assignment\", {\"childContextTypes\": \"static getter\", \"contextTypes\": \"static getter\", \"contextType\": \"static getter\", \"displayName\": \"static getter\", \"defaultProps\": \"static getter\", \"propTypes\": \"static getter\"}]",
			[]string{
				"notGetterClassFunc",
				"notGetterClassFunc",
				"notGetterClassFunc",
				"notGetterClassFunc",
				"notGetterClassFunc",
				"notGetterClassFunc",
			},
		},
		{
			"upstream invalid 12",
			"\n        class MyComponent extends React.Component {\n          static childContextTypes = {\n            name: PropTypes.string.isRequired\n          }\n\n          static contextTypes = {\n            name: PropTypes.string.isRequired\n          }\n\n          static contextType = MyContext;\n\n          static get displayName() {\n            return \"Hello\";\n          }\n        }\n\n        MyComponent.defaultProps = {\n          name: 'Bob'\n        }\n\n        MyComponent.propTypes = {\n          name: PropTypes.string.isRequired\n        }\n      ",
			"[\"property assignment\", {\"defaultProps\": \"static getter\", \"propTypes\": \"static public field\", \"displayName\": \"static public field\"}]",
			[]string{
				"declareOutsideClass",
				"declareOutsideClass",
				"declareOutsideClass",
				"notStaticClassProp",
				"notGetterClassFunc",
				"notStaticClassProp",
			},
		},
		{
			"upstream invalid 13",
			"\n        class MyComponent extends React.Component {\n          static childContextTypes = {\n            name: PropTypes.string.isRequired\n          }\n\n          static contextTypes = {\n            name: PropTypes.string.isRequired\n          }\n\n          static contextType = MyContext;\n\n          static get displayName() {\n            return \"Hello\";\n          }\n        }\n\n        MyComponent.defaultProps = {\n          name: 'Bob'\n        }\n\n        MyComponent.propTypes = {\n          name: PropTypes.string.isRequired\n        }\n      ",
			"[\"static getter\", {\"childContextTypes\": \"property assignment\", \"contextTypes\": \"property assignment\", \"contextType\": \"property assignment\", \"displayName\": \"property assignment\"}]",
			[]string{
				"declareOutsideClass",
				"declareOutsideClass",
				"declareOutsideClass",
				"declareOutsideClass",
				"notGetterClassFunc",
				"notGetterClassFunc",
			},
		},
		{
			"upstream invalid 14",
			"\n        class MyComponent extends React.Component {\n          static childContextTypes = {\n            name: PropTypes.string.isRequired\n          }\n\n          static contextTypes = {\n            name: PropTypes.string.isRequired\n          }\n\n          static contextType = MyContext;\n\n          static get displayName() {\n            return \"Hello\";\n          }\n        }\n\n        const OtherComponent = () => (<div>Hello</div>);\n\n        OtherComponent.defaultProps = {\n          name: 'Bob'\n        }\n\n        OtherComponent.propTypes = {\n          name: PropTypes.string.isRequired\n        }\n      ",
			"[\"property assignment\", {\"defaultProps\": \"static public field\", \"propTypes\": \"static getter\"}]",
			[]string{"declareOutsideClass", "declareOutsideClass", "declareOutsideClass", "declareOutsideClass"},
		},
		{
			"upstream invalid 15",
			"\n        class MyComponent extends React.Component {\n          static childContextTypes = {\n            name: PropTypes.string.isRequired\n          }\n\n          static contextTypes = {\n            name: PropTypes.string.isRequired\n          }\n\n          static contextType = MyContext;\n\n          static displayName = \"Hello\";\n        }\n\n        class OtherComponent extends React.Component {\n          static contextTypes = {\n            name: PropTypes.string.isRequired\n          }\n\n          static defaultProps = {\n            name: 'Bob'\n          }\n\n          static propTypes = {\n            name: PropTypes.string.isRequired\n          }\n\n          static get displayName() {\n            return \"Hello\";\n          }\n        }\n      ",
			"[\"property assignment\"]",
			[]string{
				"declareOutsideClass",
				"declareOutsideClass",
				"declareOutsideClass",
				"declareOutsideClass",
				"declareOutsideClass",
				"declareOutsideClass",
				"declareOutsideClass",
				"declareOutsideClass",
			},
		},
		{
			"upstream invalid 16",
			"\n        class MyComponent extends React.Component {\n          displayName = 'Foo';\n        }\n      ",
			"[\"static public field\"]",
			[]string{"notStaticClassProp"},
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedWithOptions(test, StaticPropertyPlacement,
				staticPropertyPlacementFile, testCase.sourceText,
				staticPropertyPlacementDecode(test, testCase.rawOptions))
			rule_testing.ExpectFindings(test, result, testCase.messageIds...)
		})
	}
}
