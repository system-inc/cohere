package react

import (
	"testing"

	"github.com/system-inc/cohere/internal/lint/testing"
)

// TestForbidPropTypesFires runs the forty-nine reporting cases from upstream.
func TestForbidPropTypesFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		options    *ForbidPropTypesOptions
		wantCount  int
	}{
		{"invalid 0 var First = createReactClass({ propTypes: { a: PropTypes.a", `
        var First = createReactClass({
          propTypes: {
            a: PropTypes.any
          },
          render: function() {
            return <div />;
          }
        });
      `, nil, 1},
		{"invalid 1 var First = createReactClass({ propTypes: { n: PropTypes.n", `
        var First = createReactClass({
          propTypes: {
            n: PropTypes.number
          },
          render: function() {
            return <div />;
          }
        });
      `, &ForbidPropTypesOptions{Forbid: &[]string{"number"}}, 1},
		{"invalid 2 var First = createReactClass({ propTypes: { a: PropTypes.a", `
        var First = createReactClass({
          propTypes: {
            a: PropTypes.any.isRequired
          },
          render: function() {
            return <div />;
          }
        });
      `, nil, 1},
		{"invalid 3 var First = createReactClass({ propTypes: { a: PropTypes.a", `
        var First = createReactClass({
          propTypes: {
            a: PropTypes.array
          },
          render: function() {
            return <div />;
          }
        });
      `, nil, 1},
		{"invalid 4 var First = createReactClass({ propTypes: { a: PropTypes.a", `
        var First = createReactClass({
          propTypes: {
            a: PropTypes.array.isRequired
          },
          render: function() {
            return <div />;
          }
        });
      `, nil, 1},
		{"invalid 5 var First = createReactClass({ propTypes: { a: PropTypes.o", `
        var First = createReactClass({
          propTypes: {
            a: PropTypes.object
          },
          render: function() {
            return <div />;
          }
        });
      `, nil, 1},
		{"invalid 6 var First = createReactClass({ propTypes: { a: PropTypes.o", `
        var First = createReactClass({
          propTypes: {
            a: PropTypes.object.isRequired
          },
          render: function() {
            return <div />;
          }
        });
      `, nil, 1},
		{"invalid 7 var First = createReactClass({ propTypes: { a: PropTypes.a", `
        var First = createReactClass({
          propTypes: {
            a: PropTypes.array,
            o: PropTypes.object
          },
          render: function() {
            return <div />;
          }
        });
      `, nil, 2},
		{"invalid 8 var First = createReactClass({ propTypes: { a: PropTypes.a", `
        var First = createReactClass({
          propTypes: {
            a: PropTypes.array
          },
          render: function() {
            return <div />;
          }
        });
        var Second = createReactClass({
          propTypes: {
            o: PropTypes.object
          },
          render: function() {
            return <div />;
          }
        });
      `, nil, 2},
		{"invalid 9 class First extends React.Component { render() { return <d", `
        class First extends React.Component {
          render() {
            return <div />;
          }
        }
        First.propTypes = {
            a: PropTypes.array,
            o: PropTypes.object
        };
        class Second extends React.Component {
          render() {
            return <div />;
          }
        }
        Second.propTypes = {
            a: PropTypes.array,
            o: PropTypes.object
        };
      `, nil, 4},
		{"invalid 11 import { forbidExtraProps } from 'airbnb-prop-types'; expo", `
        import { forbidExtraProps } from "airbnb-prop-types";
        export const propTypes = {dpm: PropTypes.any};
        export default function Component() {}
        Component.propTypes = propTypes;
      `, nil, 1},
		{"invalid 13 class Component extends React.Component { static propTypes", `
        class Component extends React.Component {
          static propTypes = {
            a: PropTypes.array,
            o: PropTypes.object
          };
          render() {
            return <div />;
          }
        }
      `, nil, 2},
		{"invalid 14 class Component extends React.Component { static get propT", `
        class Component extends React.Component {
          static get propTypes() {
            return {
              a: PropTypes.array,
              o: PropTypes.object
            };
          };
          render() {
            return <div />;
          }
        }
      `, nil, 2},
		{"invalid 17 var Hello = createReactClass({ propTypes: { retailer: Prop", `
        var Hello = createReactClass({
          propTypes: {
            retailer: PropTypes.instanceOf(Map).isRequired,
            requestRetailer: PropTypes.func.isRequired
          },
          render: function() {
            return <div />;
          }
        });
      `, &ForbidPropTypesOptions{Forbid: &[]string{"instanceOf"}}, 1},
		{"invalid 18 var object = PropTypes.object; var Hello = createReactClas", `
        var object = PropTypes.object;
        var Hello = createReactClass({
          propTypes: {
            retailer: object,
          },
          render: function() {
            return <div />;
          }
        });
      `, &ForbidPropTypesOptions{Forbid: &[]string{"object"}}, 1},
		{"invalid 19 var First = createReactClass({ contextTypes: { a: PropType", `
        var First = createReactClass({
          contextTypes: {
            a: PropTypes.any
          },
          render: function() {
            return <div />;
          }
        });
      `, &ForbidPropTypesOptions{CheckContextTypes: true}, 1},
		{"invalid 20 class Foo extends Component { static contextTypes = { a: P", `
        class Foo extends Component {
          static contextTypes = {
            a: PropTypes.any
          }
          render() {
            return <div />;
          }
        }
      `, &ForbidPropTypesOptions{CheckContextTypes: true}, 1},
		{"invalid 21 class Foo extends Component { static get contextTypes() { ", `
        class Foo extends Component {
          static get contextTypes() {
            return {
              a: PropTypes.any
            };
          }
          render() {
            return <div />;
          }
        }
      `, &ForbidPropTypesOptions{CheckContextTypes: true}, 1},
		{"invalid 22 class Foo extends Component { render() { return <div />; }", `
        class Foo extends Component {
          render() {
            return <div />;
          }
        }
        Foo.contextTypes = {
          a: PropTypes.any
        };
      `, &ForbidPropTypesOptions{CheckContextTypes: true}, 1},
		{"invalid 23 function Foo(props) { return <div />; } Foo.contextTypes =", `
        function Foo(props) {
          return <div />;
        }
        Foo.contextTypes = {
          a: PropTypes.any
        };
      `, &ForbidPropTypesOptions{CheckContextTypes: true}, 1},
		{"invalid 24 const Foo = (props) => { return <div />; }; Foo.contextTyp", `
        const Foo = (props) => {
          return <div />;
        };
        Foo.contextTypes = {
          a: PropTypes.any
        };
      `, &ForbidPropTypesOptions{CheckContextTypes: true}, 1},
		{"invalid 30 var Hello = createReactClass({ contextTypes: { retailer: P", `
        var Hello = createReactClass({
          contextTypes: {
            retailer: PropTypes.instanceOf(Map).isRequired,
            requestRetailer: PropTypes.func.isRequired
          },
          render: function() {
            return <div />;
          }
        });
      `, &ForbidPropTypesOptions{Forbid: &[]string{"instanceOf"}, CheckContextTypes: true}, 1},
		{"invalid 31 class Component extends React.Component { static contextTy", `
        class Component extends React.Component {
          static contextTypes = {
            retailer: PropTypes.instanceOf(Map).isRequired,
            requestRetailer: PropTypes.func.isRequired
          }
          render() {
            return <div />;
          }
        }
      `, &ForbidPropTypesOptions{Forbid: &[]string{"instanceOf"}, CheckContextTypes: true}, 1},
		{"invalid 32 class Component extends React.Component { static get conte", `
        class Component extends React.Component {
          static get contextTypes() {
            return {
              retailer: PropTypes.instanceOf(Map).isRequired,
              requestRetailer: PropTypes.func.isRequired
            };
          }
          render() {
            return <div />;
          }
        }
      `, &ForbidPropTypesOptions{Forbid: &[]string{"instanceOf"}, CheckContextTypes: true}, 1},
		{"invalid 33 class Component extends React.Component { render() { retur", `
        class Component extends React.Component {
          render() {
            return <div />;
          }
        }
        Component.contextTypes = {
          retailer: PropTypes.instanceOf(Map).isRequired,
          requestRetailer: PropTypes.func.isRequired
        };
      `, &ForbidPropTypesOptions{Forbid: &[]string{"instanceOf"}, CheckContextTypes: true}, 1},
		{"invalid 34 function Component(props) { return <div />; } Component.co", `
        function Component(props) {
          return <div />;
        }
        Component.contextTypes = {
          retailer: PropTypes.instanceOf(Map).isRequired,
          requestRetailer: PropTypes.func.isRequired
        };
      `, &ForbidPropTypesOptions{Forbid: &[]string{"instanceOf"}, CheckContextTypes: true}, 1},
		{"invalid 35 const Component = (props) => { return <div />; }; Componen", `
        const Component = (props) => {
          return <div />;
        };
        Component.contextTypes = {
          retailer: PropTypes.instanceOf(Map).isRequired,
          requestRetailer: PropTypes.func.isRequired
        }
      `, &ForbidPropTypesOptions{Forbid: &[]string{"instanceOf"}, CheckContextTypes: true}, 1},
		{"invalid 36 var First = createReactClass({ childContextTypes: { a: Pro", `
        var First = createReactClass({
          childContextTypes: {
            a: PropTypes.any
          },
          render: function() {
            return <div />;
          }
        });
      `, &ForbidPropTypesOptions{CheckChildContextTypes: true}, 1},
		{"invalid 37 class Foo extends Component { static childContextTypes = {", `
        class Foo extends Component {
          static childContextTypes = {
            a: PropTypes.any
          }
          render() {
            return <div />;
          }
        }
      `, &ForbidPropTypesOptions{CheckChildContextTypes: true}, 1},
		{"invalid 38 class Foo extends Component { static get childContextTypes", `
        class Foo extends Component {
          static get childContextTypes() {
            return {
              a: PropTypes.any
            };
          }
          render() {
            return <div />;
          }
        }
      `, &ForbidPropTypesOptions{CheckChildContextTypes: true}, 1},
		{"invalid 39 class Foo extends Component { render() { return <div />; }", `
        class Foo extends Component {
          render() {
            return <div />;
          }
        }
        Foo.childContextTypes = {
          a: PropTypes.any
        };
      `, &ForbidPropTypesOptions{CheckChildContextTypes: true}, 1},
		{"invalid 40 function Foo(props) { return <div />; } Foo.childContextTy", `
        function Foo(props) {
          return <div />;
        }
        Foo.childContextTypes = {
          a: PropTypes.any
        };
      `, &ForbidPropTypesOptions{CheckChildContextTypes: true}, 1},
		{"invalid 41 const Foo = (props) => { return <div />; }; Foo.childConte", `
        const Foo = (props) => {
          return <div />;
        };
        Foo.childContextTypes = {
          a: PropTypes.any
        };
      `, &ForbidPropTypesOptions{CheckChildContextTypes: true}, 1},
		{"invalid 47 var Hello = createReactClass({ childContextTypes: { retail", `
        var Hello = createReactClass({
          childContextTypes: {
            retailer: PropTypes.instanceOf(Map).isRequired,
            requestRetailer: PropTypes.func.isRequired
          },
          render: function() {
            return <div />;
          }
        });
      `, &ForbidPropTypesOptions{Forbid: &[]string{"instanceOf"}, CheckChildContextTypes: true}, 1},
		{"invalid 48 class Component extends React.Component { static childCont", `
        class Component extends React.Component {
          static childContextTypes = {
            retailer: PropTypes.instanceOf(Map).isRequired,
            requestRetailer: PropTypes.func.isRequired
          }
          render() {
            return <div />;
          }
        }
      `, &ForbidPropTypesOptions{Forbid: &[]string{"instanceOf"}, CheckChildContextTypes: true}, 1},
		{"invalid 49 class Component extends React.Component { render() { retur", `
        class Component extends React.Component {
          render() {
            return <div />;
          }
        }
        Component.childContextTypes = {
          retailer: PropTypes.instanceOf(Map).isRequired,
          requestRetailer: PropTypes.func.isRequired
        };
      `, &ForbidPropTypesOptions{Forbid: &[]string{"instanceOf"}, CheckChildContextTypes: true}, 1},
		{"invalid 50 function Component(props) { return <div />; } Component.ch", `
        function Component(props) {
          return <div />;
        }
        Component.childContextTypes = {
          retailer: PropTypes.instanceOf(Map).isRequired,
          requestRetailer: PropTypes.func.isRequired
        };
      `, &ForbidPropTypesOptions{Forbid: &[]string{"instanceOf"}, CheckChildContextTypes: true}, 1},
		{"invalid 51 const Component = (props) => { return <div />; }; Componen", `
        const Component = (props) => {
          return <div />;
        };
        Component.childContextTypes = {
          retailer: PropTypes.instanceOf(Map).isRequired,
          requestRetailer: PropTypes.func.isRequired
        };
      `, &ForbidPropTypesOptions{Forbid: &[]string{"instanceOf"}, CheckChildContextTypes: true}, 1},
		{"invalid 52 import { object, string } from 'prop-types'; function C({ ", `
        import { object, string } from "prop-types";
        function C({ a, b }) { return [a, b]; }
        C.propTypes = {
          a: object,
          b: string
        };
      `, &ForbidPropTypesOptions{Forbid: &[]string{"object"}}, 1},
		{"invalid 53 import { objectOf, any } from 'prop-types'; function C({ a", `
        import { objectOf, any } from "prop-types";
        function C({ a }) { return a; }
        C.propTypes = {
          a: objectOf(any)
        };
      `, &ForbidPropTypesOptions{Forbid: &[]string{"any"}}, 1},
		{"invalid 54 import { objectOf, any } from 'prop-types'; function C({ a", `
        import { objectOf, any } from "prop-types";
        function C({ a }) { return a; }
        C.propTypes = {
          a: objectOf(any)
        };
      `, &ForbidPropTypesOptions{Forbid: &[]string{"objectOf"}}, 1},
		{"invalid 55 import { shape, any } from 'prop-types'; function C({ a })", `
        import { shape, any } from "prop-types";
        function C({ a }) { return a; }
        C.propTypes = {
          a: shape({
            b: any
          })
        };
      `, &ForbidPropTypesOptions{Forbid: &[]string{"any"}}, 1},
		{"invalid 56 import { any } from 'prop-types'; function C({ a }) { retu", `
        import { any } from "prop-types";
        function C({ a }) { return a; }
        C.propTypes = {
          a: PropTypes.shape({
            b: any
          })
        };
      `, &ForbidPropTypesOptions{Forbid: &[]string{"any"}}, 1},
		{"invalid 57 var First = createReactClass({ propTypes: { s: PropTypes.s", `
        var First = createReactClass({
          propTypes: {
            s: PropTypes.shape({
              o: PropTypes.object
            })
          },
          render: function() {
            return <div />;
          }
        });
      `, nil, 1},
		{"invalid 58 import React from './React'; import { arrayOf, object } fr", `
        import React from './React';

        import { arrayOf, object } from 'prop-types';

        const App = ({ foo }) => (
          <div>
            Hello world {foo}
          </div>
        );

        App.propTypes = {
          foo: arrayOf(object)
        }

        export default App;
      `, nil, 1},
		{"invalid 59 import React from './React'; import PropTypes, { arrayOf }", `
        import React from './React';

        import PropTypes, { arrayOf } from 'prop-types';

        const App = ({ foo }) => (
          <div>
            Hello world {foo}
          </div>
        );

        App.propTypes = {
          foo: arrayOf(PropTypes.object)
        }

        export default App;
      `, nil, 1},
		{"invalid 60 import CustomPropTypes from 'prop-types'; class Component ", `
        import CustomPropTypes from "prop-types";
        class Component extends React.Component {};
        Component.propTypes = {
          a: CustomPropTypes.shape({
            b: CustomPropTypes.String,
            c: CustomPropTypes.object.isRequired,
          })
        }
      `, nil, 1},
		{"invalid 61 import { PropTypes as CustomPropTypes } from 'react'; clas", `
        import { PropTypes as CustomPropTypes } from "react";
        class Component extends React.Component {};
        Component.propTypes = {
          a: CustomPropTypes.shape({
            b: CustomPropTypes.String,
            c: CustomPropTypes.object.isRequired,
          })
        }
      `, nil, 1},
		{"invalid 62 import CustomReact from 'react' class Component extends Re", `
        import CustomReact from "react"
        class Component extends React.Component {};
        Component.propTypes = {
          b: CustomReact.PropTypes.object,
        }
      `, nil, 1},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runForbidPropTypes(test, testCase.sourceText, testCase.options)
			rule_testing.ExpectFindings(test, result, forbidPropTypesExpectedIds(testCase.wantCount)...)
		})
	}
}
