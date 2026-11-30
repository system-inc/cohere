package react

import (
	"testing"

	"github.com/system-inc/cohere/internal/lint/testing"
)

// TestForbidPropTypesStaysSilent runs the forty-eight passing cases from upstream.
//
// These are the false positives upstream already thought about. Several turn on the forbid list
// being configurable rather than on the shape of the code, which is why the option travels with
// each case rather than being applied to the table as a whole.
func TestForbidPropTypesStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		options    *ForbidPropTypesOptions
	}{
		{"valid 0 var First = createReactClass({ render: function() { return", `
        var First = createReactClass({
          render: function() {
            return <div />;
          }
        });
      `, nil},
		{"valid 1 var First = createReactClass({ propTypes: externalPropType", `
        var First = createReactClass({
          propTypes: externalPropTypes,
          render: function() {
            return <div />;
          }
        });
      `, nil},
		{"valid 2 var First = createReactClass({ propTypes: { s: PropTypes.s", `
        var First = createReactClass({
          propTypes: {
            s: PropTypes.string,
            n: PropTypes.number,
            i: PropTypes.instanceOf,
            b: PropTypes.bool
          },
          render: function() {
            return <div />;
          }
        });
      `, nil},
		{"valid 3 var First = createReactClass({ propTypes: { a: PropTypes.a", `
        var First = createReactClass({
          propTypes: {
            a: PropTypes.array
          },
          render: function() {
            return <div />;
          }
        })
      `, &ForbidPropTypesOptions{Forbid: &[]string{"any", "object"}}},
		{"valid 4 var First = createReactClass({ propTypes: { o: PropTypes.o", `
        var First = createReactClass({
          propTypes: {
            o: PropTypes.object
          },
          render: function() {
            return <div />;
          }
        });
      `, &ForbidPropTypesOptions{Forbid: &[]string{"any", "array"}}},
		{"valid 5 var First = createReactClass({ propTypes: { o: PropTypes.o", `
        var First = createReactClass({
          propTypes: {
            o: PropTypes.object,
          },
          render: function() {
            return <div />;
          }
        });
      `, &ForbidPropTypesOptions{Forbid: &[]string{"any", "array"}}},
		{"valid 6 class First extends React.Component { render() { return <d", `
        class First extends React.Component {
          render() {
            return <div />;
          }
        }
        First.propTypes = {
          a: PropTypes.string,
          b: PropTypes.string
        };
        First.propTypes.justforcheck = PropTypes.string;
      `, nil},
		{"valid 7 class First extends React.Component { render() { return <d", `
        class First extends React.Component {
          render() {
            return <div />;
          }
        }
        First.propTypes = {
          elem: PropTypes.instanceOf(HTMLElement)
        };
      `, nil},
		{"valid 8 class Hello extends React.Component { render() { return <d", `
        class Hello extends React.Component {
          render() {
            return <div>Hello</div>;
          }
        }
        Hello.propTypes = {
          "aria-controls": PropTypes.string
        };
      `, nil},
		{"valid 9 var Hello = createReactClass({ render: function() { let { ", `
        var Hello = createReactClass({
          render: function() {
            let { a, ...b } = obj;
            let c = { ...d };
            return <div />;
          }
        });
      `, nil},
		{"valid 10 var Hello = createReactClass({ propTypes: { retailer: Prop", `
        var Hello = createReactClass({
          propTypes: {
            retailer: PropTypes.instanceOf(Map).isRequired,
            requestRetailer: PropTypes.func.isRequired
          },
          render: function() {
            return <div />;
          }
        });
      `, nil},
		{"valid 11 class Test extends React.component { static propTypes = { ", `
        class Test extends React.component {
          static propTypes = {
            intl: React.propTypes.number,
            ...propTypes
          };
        }
      `, nil},
		{"valid 12 class Test extends React.component { static get propTypes(", `
        class Test extends React.component {
          static get propTypes() {
            return {
              intl: React.propTypes.number,
              ...propTypes
            };
          };
        }
      `, nil},
		{"valid 13 var First = createReactClass({ childContextTypes: external", `
        var First = createReactClass({
          childContextTypes: externalPropTypes,
          render: function() {
            return <div />;
          }
        });
      `, &ForbidPropTypesOptions{CheckContextTypes: true}},
		{"valid 14 var First = createReactClass({ childContextTypes: { s: Pro", `
        var First = createReactClass({
          childContextTypes: {
            s: PropTypes.string,
            n: PropTypes.number,
            i: PropTypes.instanceOf,
            b: PropTypes.bool
          },
          render: function() {
            return <div />;
          }
        });
      `, &ForbidPropTypesOptions{CheckContextTypes: true}},
		{"valid 15 var First = createReactClass({ childContextTypes: { a: Pro", `
        var First = createReactClass({
          childContextTypes: {
            a: PropTypes.array
          },
          render: function() {
            return <div />;
          }
        });
      `, &ForbidPropTypesOptions{Forbid: &[]string{"any", "object"}, CheckContextTypes: true}},
		{"valid 16 var First = createReactClass({ childContextTypes: { o: Pro", `
        var First = createReactClass({
          childContextTypes: {
            o: PropTypes.object
          },
          render: function() {
            return <div />;
          }
        });
      `, &ForbidPropTypesOptions{Forbid: &[]string{"any", "array"}, CheckContextTypes: true}},
		{"valid 17 var First = createReactClass({ childContextTypes: { o: Pro", `
        var First = createReactClass({
          childContextTypes: {
            o: PropTypes.object,
          },
          render: function() {
            return <div />;
          }
        });
      `, &ForbidPropTypesOptions{Forbid: &[]string{"any", "array"}, CheckContextTypes: true}},
		{"valid 18 class First extends React.Component { render() { return <d", `
        class First extends React.Component {
          render() {
            return <div />;
          }
        }
        First.childContextTypes = {
          a: PropTypes.string,
          b: PropTypes.string
        };
        First.childContextTypes.justforcheck = PropTypes.string;
      `, &ForbidPropTypesOptions{CheckContextTypes: true}},
		{"valid 19 class First extends React.Component { render() { return <d", `
        class First extends React.Component {
          render() {
            return <div />;
          }
        }
        First.childContextTypes = {
          elem: PropTypes.instanceOf(HTMLElement)
        };
      `, &ForbidPropTypesOptions{CheckContextTypes: true}},
		{"valid 20 class Hello extends React.Component { render() { return <d", `
        class Hello extends React.Component {
          render() {
            return <div>Hello</div>;
          }
        }
        Hello.childContextTypes = {
          "aria-controls": PropTypes.string
        };
      `, &ForbidPropTypesOptions{CheckContextTypes: true}},
		{"valid 21 var Hello = createReactClass({ render: function() { let { ", `
        var Hello = createReactClass({
          render: function() {
            let { a, ...b } = obj;
            let c = { ...d };
            return <div />;
          }
        });
      `, &ForbidPropTypesOptions{CheckContextTypes: true}},
		{"valid 22 var Hello = createReactClass({ childContextTypes: { retail", `
        var Hello = createReactClass({
          childContextTypes: {
            retailer: PropTypes.instanceOf(Map).isRequired,
            requestRetailer: PropTypes.func.isRequired
          },
          render: function() {
            return <div />;
          }
        });
      `, &ForbidPropTypesOptions{CheckContextTypes: true}},
		{"valid 23 class Test extends React.component { static childContextTy", `
        class Test extends React.component {
          static childContextTypes = {
            intl: React.childContextTypes.number,
            ...childContextTypes
          };
        }
      `, &ForbidPropTypesOptions{CheckContextTypes: true}},
		{"valid 24 class Test extends React.component { static get childConte", `
        class Test extends React.component {
          static get childContextTypes() {
            return {
              intl: React.childContextTypes.number,
              ...childContextTypes
            };
          };
        }
      `, &ForbidPropTypesOptions{CheckContextTypes: true}},
		{"valid 25 var First = createReactClass({ childContextTypes: external", `
        var First = createReactClass({
          childContextTypes: externalPropTypes,
          render: function() {
            return <div />;
          }
        });
      `, &ForbidPropTypesOptions{CheckChildContextTypes: true}},
		{"valid 26 var First = createReactClass({ childContextTypes: { s: Pro", `
        var First = createReactClass({
          childContextTypes: {
            s: PropTypes.string,
            n: PropTypes.number,
            i: PropTypes.instanceOf,
            b: PropTypes.bool
          },
          render: function() {
            return <div />;
          }
        });
      `, &ForbidPropTypesOptions{CheckChildContextTypes: true}},
		{"valid 27 var First = createReactClass({ childContextTypes: { a: Pro", `
        var First = createReactClass({
          childContextTypes: {
            a: PropTypes.array
          },
          render: function() {
            return <div />;
          }
        });
      `, &ForbidPropTypesOptions{Forbid: &[]string{"any", "object"}, CheckChildContextTypes: true}},
		{"valid 28 var First = createReactClass({ childContextTypes: { o: Pro", `
        var First = createReactClass({
          childContextTypes: {
            o: PropTypes.object
          },
          render: function() {
            return <div />;
          }
        });
      `, &ForbidPropTypesOptions{Forbid: &[]string{"any", "array"}, CheckChildContextTypes: true}},
		{"valid 29 var First = createReactClass({ childContextTypes: { o: Pro", `
        var First = createReactClass({
          childContextTypes: {
            o: PropTypes.object,
          },
          render: function() {
            return <div />;
          }
        });
      `, &ForbidPropTypesOptions{Forbid: &[]string{"any", "array"}, CheckChildContextTypes: true}},
		{"valid 30 class First extends React.Component { render() { return <d", `
        class First extends React.Component {
          render() {
            return <div />;
          }
        }
        First.childContextTypes = {
          a: PropTypes.string,
          b: PropTypes.string
        };
        First.childContextTypes.justforcheck = PropTypes.string;
      `, &ForbidPropTypesOptions{CheckChildContextTypes: true}},
		{"valid 31 class First extends React.Component { render() { return <d", `
        class First extends React.Component {
          render() {
            return <div />;
          }
        }
        First.childContextTypes = {
          elem: PropTypes.instanceOf(HTMLElement)
        };
      `, &ForbidPropTypesOptions{CheckChildContextTypes: true}},
		{"valid 32 class Hello extends React.Component { render() { return <d", `
        class Hello extends React.Component {
          render() {
            return <div>Hello</div>;
          }
        }
        Hello.childContextTypes = {
          "aria-controls": PropTypes.string
        };
      `, &ForbidPropTypesOptions{CheckChildContextTypes: true}},
		{"valid 33 var Hello = createReactClass({ render: function() { let { ", `
        var Hello = createReactClass({
          render: function() {
            let { a, ...b } = obj;
            let c = { ...d };
            return <div />;
          }
        });
      `, &ForbidPropTypesOptions{CheckChildContextTypes: true}},
		{"valid 34 var Hello = createReactClass({ childContextTypes: { retail", `
        var Hello = createReactClass({
          childContextTypes: {
            retailer: PropTypes.instanceOf(Map).isRequired,
            requestRetailer: PropTypes.func.isRequired
          },
          render: function() {
            return <div />;
          }
        });
      `, &ForbidPropTypesOptions{CheckChildContextTypes: true}},
		{"valid 35 class Test extends React.component { static childContextTy", `
        class Test extends React.component {
          static childContextTypes = {
            intl: React.childContextTypes.number,
            ...childContextTypes
          };
        }
      `, &ForbidPropTypesOptions{CheckChildContextTypes: true}},
		{"valid 36 class Test extends React.component { static get childConte", `
        class Test extends React.component {
          static get childContextTypes() {
            return {
              intl: React.childContextTypes.number,
              ...childContextTypes
            };
          };
        }
      `, &ForbidPropTypesOptions{CheckChildContextTypes: true}},
		{"valid 37 class TestComponent extends React.Component { static defau", `
        class TestComponent extends React.Component {
          static defaultProps = function () {
            const date = new Date();
            return {
              date
            };
          }();
        }
      `, nil},
		{"valid 38 class HeroTeaserList extends React.Component { render() { ", `
        class HeroTeaserList extends React.Component {
          render() { return null; }
        }
        HeroTeaserList.propTypes = Object.assign({
          heroIndex: PropTypes.number,
          preview: PropTypes.bool,
        }, componentApi, teaserListProps);
      `, nil},
		{"valid 39 import PropTypes from 'prop-types'; const Foo = { foo: Pro", `
        import PropTypes from "prop-types";
        const Foo = {
          foo: PropTypes.string,
        };
        const Bar = {
          bar: PropTypes.shape(Foo),
        };
      `, nil},
		{"valid 40 import yup from 'yup' const formValidation = Yup.object().", `
        import yup from "yup"
        const formValidation = Yup.object().shape({
          name: Yup.string(),
          customer_ids: Yup.array()
        });
      `, nil},
		{"valid 41 import yup from 'Yup' const validation = yup.object().shap", `
        import yup from "Yup"
        const validation = yup.object().shape({
          address: yup.object({
            city: yup.string(),
            zip: yup.string(),
          })
        })
      `, &ForbidPropTypesOptions{Forbid: &[]string{"string", "object"}}},
		{"valid 42 import yup from 'yup' Yup.array( Yup.object().shape({ valu", `
        import yup from "yup"
        Yup.array(
          Yup.object().shape({
            value: Yup.number()
          })
        )
      `, &ForbidPropTypesOptions{Forbid: &[]string{"number"}}},
		{"valid 43 import CustomPropTypes from 'prop-types'; class Component ", `
        import CustomPropTypes from "prop-types";
        class Component extends React.Component {};
        Component.propTypes = {
          a: CustomPropTypes.shape({
            b: CustomPropTypes.String,
            c: CustomPropTypes.number.isRequired,
          })
        }
      `, nil},
		{"valid 44 import CustomReact from 'react' class Component extends Re", `
        import CustomReact from "react"
        class Component extends React.Component {};
        Component.propTypes = {
          b: CustomReact.PropTypes.string,
        }
      `, nil},
		{"valid 45 import PropTypes from 'yup' class Component extends React.", `
        import PropTypes from "yup"
        class Component extends React.Component {};
        Component.propTypes = {
          b: PropTypes.array(),
        }
      `, nil},
		{"valid 46 import { PropTypes, shape, any } from 'yup' class Componen", `
        import { PropTypes, shape, any } from "yup"
        class Component extends React.Component {};
        Component.propTypes = {
          b: PropTypes.any,
        }
      `, &ForbidPropTypesOptions{Forbid: &[]string{"any"}}},
		{"valid 47 import { PropTypes } from 'not-react' class Component exte", `
        import { PropTypes } from "not-react"
        class Component extends React.Component {};
        Component.propTypes = {
          b: PropTypes.array(),
        }
      `, nil},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runForbidPropTypes(test, testCase.sourceText, testCase.options)
			rule_testing.ExpectClean(test, result)
		})
	}
}
