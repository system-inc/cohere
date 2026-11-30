package react

import (
	"testing"

	"github.com/system-inc/cohere/internal/lint/testing"
)

func TestRulesOfHooksFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name   string
		source string
		ids    []string
	}{
		{name: "upstream068", source: `
        function ComponentWithConditionalHook() {
               if (cond) {
                 useConditionalHook();
               }
             }
        `, ids: []string{"rulesOfHooksConditional"}},
		{name: "upstream069", source: `
            function useHook() {
                a && useHook1();
                b && useHook2();
            }
        `, ids: []string{"rulesOfHooksConditional", "rulesOfHooksConditional"}},
		{name: "upstream070", source: `
            function Component() {
                if (condition) {
                    // This is invalid because the hook is called conditionally
                    useHook();
                }
            }
        `, ids: []string{"rulesOfHooksConditional"}},
		{name: "upstream071", source: `
            function Component() {
                condition ? useHook() : null;
            }
        `, ids: []string{"rulesOfHooksConditional"}},
		{name: "upstream072", source: `
        function Component() {
          if (Math.random()) {
            return null;
          } else if (!useHasPermission()) {
            return <Foo />
          }
          return <Content />;
        }
        `, ids: []string{"rulesOfHooksConditional"}},
		{name: "upstream073", source: `
        function Component() {
          switch (foo) {
            case 1:
              useCaseHook();
              break;
            default:
              break;
          }
        }
        `, ids: []string{"rulesOfHooksConditional"}},
		{name: "upstream074", source: `
        function Component() {
          switch (foo) {
            case 1:
              break;
            default:
              useDefaultHook();
          }
        }
        `, ids: []string{"rulesOfHooksConditional"}},
		{name: "upstream075", source: `
            Hook.useState();
            Hook._useState();
            Hook.use42();
            Hook.useHook();
            Hook.use_hook();
        `, ids: []string{"rulesOfHooksTopLevel", "rulesOfHooksTopLevel", "rulesOfHooksTopLevel"}},
		{name: "upstream076", source: `
            class C {
                 m() {
                     This.useHook();
                     Super.useHook();
                 }
            }
        `, ids: []string{"rulesOfHooksClassComponent", "rulesOfHooksClassComponent"}},
		{name: "upstream077", source: `
            class Foo extends Component {
                render() {
                    if (cond) {
                        FooStore.useFeatureFlag();
                    }
                }
            }
        `, ids: []string{"rulesOfHooksClassComponent"}},
		{name: "upstream078", source: `
            function ComponentWithConditionalHook() {
                if (cond) {
                    Namespace.useConditionalHook();
                }
            }
        `, ids: []string{"rulesOfHooksConditional"}},
		{name: "upstream079", source: `
                function createComponent() {
                    return function ComponentWithConditionalHook() {
                        if (cond) {
                            useConditionalHook();
                        }
                    }
                }
        `, ids: []string{"rulesOfHooksConditional"}},
		{name: "upstream080", source: `
                function useHookWithConditionalHook() {
                    if (cond) {
                        useConditionalHook();
                    }
                }
        `, ids: []string{"rulesOfHooksConditional"}},
		{name: "upstream081", source: `
                function createHook() {
                    return function useHookWithConditionalHook() {
                        if (cond) {
                            useConditionalHook();
                        }
                    }
                }
        `, ids: []string{"rulesOfHooksConditional"}},
		{name: "upstream082", source: `
                function ComponentWithTernaryHook() {
                    cond ? useTernaryHook() : null;
                }
        `, ids: []string{"rulesOfHooksConditional"}},
		{name: "upstream083", source: `
                function ComponentWithHookInsideCallback() {
                    useEffect(() => {
                        useHookInsideCallback();
                    });
                }
        `, ids: []string{"rulesOfHooksCallback"}},
		{name: "upstream084", source: `
                function createComponent() {
                    return function ComponentWithHookInsideCallback() {
                        useEffect(() => {
                            useHookInsideCallback();
                        });
                    }
                }
        `, ids: []string{"rulesOfHooksCallback"}},
		{name: "upstream085", source: `
                const ComponentWithHookInsideCallback = React.forwardRef((props, ref) => {
                    useEffect(() => {
                        useHookInsideCallback();
                    });
                    return <button {...props} ref={ref} />
                });
        `, ids: []string{"rulesOfHooksCallback"}},
		{name: "upstream086", source: `
                const ComponentWithHookInsideCallback = React.memo(props => {
                    useEffect(() => {
                        useHookInsideCallback();
                    });
                    return <button {...props} />
                });
        `, ids: []string{"rulesOfHooksCallback"}},
		{name: "upstream087", source: `
                function ComponentWithHookInsideCallback() {
                    function handleClick() {
                        useState();
                    }
                }
        `, ids: []string{"rulesOfHooksNotComponent"}},
		{name: "upstream088", source: `
                function createComponent() {
                    return function ComponentWithHookInsideCallback() {
                        function handleClick() {
                            useState();
                        }
                    }
                }
        `, ids: []string{"rulesOfHooksNotComponent"}},
		{name: "upstream089", source: `
                function ComponentWithHookInsideLoop() {
                    while (cond) {
                        useHookInsideLoop();
                    }
                }
        `, ids: []string{"rulesOfHooksLoop"}},
		{name: "upstream090", source: `
            function ComponentWithHookInsideLoop() {
              do {
                useHookInsideLoop();
              } while (cond);
            }
        `, ids: []string{"rulesOfHooksLoop"}},
		{name: "upstream091", source: `
            function ComponentWithHookInsideLoop() {
              do {
                foo();
              } while (useHookInsideLoop());
            }
        `, ids: []string{"rulesOfHooksLoop"}},
		{name: "upstream092", source: `
                function renderItem() {
                    useState();
                }

                function List(props) {
                    return props.items.map(renderItem);
                }
        `, ids: []string{"rulesOfHooksNotComponent"}},
		{name: "upstream093", source: `
                function normalFunctionWithHook() {
                    useHookInsideNormalFunction();
                }
        `, ids: []string{"rulesOfHooksNotComponent"}},
		{name: "upstream094", source: `
                function _normalFunctionWithHook() {
                    useHookInsideNormalFunction();
                }
                function _useNotAHook() {
                    useHookInsideNormalFunction();
                }
        `, ids: []string{"rulesOfHooksNotComponent", "rulesOfHooksNotComponent"}},
		{name: "upstream095", source: `
                function normalFunctionWithConditionalHook() {
                    if (cond) {
                        useHookInsideNormalFunction();
                    }
                }
        `, ids: []string{"rulesOfHooksNotComponent"}},
		{name: "upstream096", source: `
                function useHookInLoops() {
                    while (a) {
                        useHook1();
                        if (b) return;
                        useHook2();
                    }
                    while (c) {
                        useHook3();
                        if (d) return;
                        useHook4();
                    }
                }
        `, ids: []string{"rulesOfHooksLoop", "rulesOfHooksLoop", "rulesOfHooksLoop", "rulesOfHooksLoop"}},
		{name: "upstream097", source: `
            function useHookInLoops() {
                while (a) {
                    useHook1();
                    if (b) continue;
                    useHook2();
                }
            }
        `, ids: []string{"rulesOfHooksLoop", "rulesOfHooksLoop"}},
		{name: "upstream098", source: `
       function useHookInLoops() {
         do {
           useHook1();
           if (a) return;
           useHook2();
         } while (b);

         do {
           useHook3();
           if (c) return;
           useHook4();
         } while (d)
       }
       `, ids: []string{"rulesOfHooksLoop", "rulesOfHooksLoop", "rulesOfHooksLoop", "rulesOfHooksLoop"}},
		{name: "upstream099", source: `
        function useHookInLoops() {
          do {
            useHook1();
            if (a) continue;
            useHook2();
          } while (b);
        }
        `, ids: []string{"rulesOfHooksLoop", "rulesOfHooksLoop"}},
		{name: "upstream100", source: `
                function useLabeledBlock() {
                    label: {
                        if (a) break label;
                        useHook();
                    }
                }
        `, ids: []string{"rulesOfHooksConditional"}},
		{name: "upstream101", source: `
            function a() { useState(); }
            const whatever = function b() { useState(); };
            const c = () => { useState(); };
            let d = () => useState();
            e = () => { useState(); };
            ({f: () => { useState(); }});
            ({g() { useState(); }});
            const {j = () => { useState(); }} = {};
            ({k = () => { useState(); }} = {});
        `, ids: []string{
			"rulesOfHooksNotComponent", "rulesOfHooksNotComponent", "rulesOfHooksNotComponent",
			"rulesOfHooksNotComponent", "rulesOfHooksNotComponent", "rulesOfHooksNotComponent",
			"rulesOfHooksNotComponent", "rulesOfHooksNotComponent",
		}},
		{name: "upstream102", source: `
                function useHook() {
                    if (a) return;
                    useState();
                }
        `, ids: []string{"rulesOfHooksConditional"}},
		{name: "upstream103", source: `
                function useHook() {
                    if (a) return;
                    if (b) {
                        console.log('true');
                    } else {
                        console.log('false');
                    }
                    useState();
                }
        `, ids: []string{"rulesOfHooksConditional"}},
		{name: "upstream104", source: `
                function useHook() {
                    if (b) {
                        console.log('true');
                    } else {
                        console.log('false');
                    }
                    if (a) return;
                    useState();
                }
        `, ids: []string{"rulesOfHooksConditional"}},
		{name: "upstream105", source: `
                function useHook() {
                    a && useHook1();
                    b && useHook2();
                }
        `, ids: []string{"rulesOfHooksConditional", "rulesOfHooksConditional"}},
		{name: "upstream106", source: `
                function useHook() {
                    try {
                        f();
                        useState();
                    } catch {}
                }
        `, ids: []string{"rulesOfHooksConditional"}},
		{name: "upstream107", source: `
                function TestChild() {
                    let captured = null;
                    try {
                        captured = useTooltipContext();
                        return null;
                    } catch (error) {
                        return null;
                    }
                }
        `, ids: []string{"rulesOfHooksConditional"}},
		{name: "upstream108", source: `
                function ComponentWithHookInsideLoop() {
                    try {
                        while (cond) {
                            useState();
                        }
                    } catch {}
                }
        `, ids: []string{"rulesOfHooksLoop"}},
		{name: "upstream109", source: `
                function Foo() {
                    try {
                        const value = 1;
                        useState(value);
                    } catch {}
                }
        `, ids: []string{"rulesOfHooksConditional"}},
		{name: "upstream110", source: `
                function useHook() {
                    try {
                        const value = f();
                        useState(value);
                    } catch {}
                }
        `, ids: []string{"rulesOfHooksConditional"}},
		{name: "upstream111", source: `
                function useHook() {
                    try {
                        f(), useState();
                    } catch {}
                }
        `, ids: []string{"rulesOfHooksConditional"}},
		{name: "upstream112", source: `
                function useHook() {
                    try {
                        throw err;
                        useState();
                    } catch {}
                }
        `, ids: []string{"rulesOfHooksConditional"}},
		{name: "upstream113", source: `
                function App({p1, p2}) {
                    try {
                        use(p1);
                    } catch (error) {
                        console.error(error);
                    }
                    use(p2);
                    return <div>App</div>;
                }
        `, ids: []string{"rulesOfHooksTryCatchUse"}},
		{name: "upstream114", source: `
                function App({p1, p2}) {
                    try {
                        doSomething();
                    } catch {
                        use(p1);
                    }
                    use(p2);
                    return <div>App</div>;
                }
        `, ids: []string{"rulesOfHooksTryCatchUse"}},
		{name: "upstream115", source: `
                function useHook({ bar }) {
                    let foo1 = bar && useState();
                    let foo2 = bar || useState();
                    let foo3 = bar ?? useState();
                }
        `, ids: []string{"rulesOfHooksConditional", "rulesOfHooksConditional", "rulesOfHooksConditional"}},
		{name: "upstream116", source: `
                const FancyButton = React.forwardRef((props, ref) => {
                    if (props.fancy) {
                        useCustomHook();
                    }
                    return <button ref={ref}>{props.children}</button>;
                });
        `, ids: []string{"rulesOfHooksConditional"}},
		{name: "upstream117", source: `
                const FancyButton = forwardRef(function(props, ref) {
                    if (props.fancy) {
                        useCustomHook();
                    }
                    return <button ref={ref}>{props.children}</button>;
                });
        `, ids: []string{"rulesOfHooksConditional"}},
		{name: "upstream118", source: `
                const MemoizedButton = memo(function(props) {
                    if (props.fancy) {
                        useCustomHook();
                    }
                    return <button>{props.children}</button>;
                });
        `, ids: []string{"rulesOfHooksConditional"}},
		{name: "upstream119", source: `
                React.unknownFunction(function notAComponent(foo, bar) {
                    useProbablyAHook(bar)
                });
        `, ids: []string{"rulesOfHooksNotComponent"}},
		{name: "upstream120", source: `
            useState();
            if (foo) {
                const foo = React.useCallback(() => {});
            }
            useCustomHook();
        `, ids: []string{"rulesOfHooksTopLevel", "rulesOfHooksTopLevel", "rulesOfHooksTopLevel"}},
		{name: "upstream121", source: `
            const {createHistory, useBasename} = require('history-2.1.2');
            const browserHistory = useBasename(createHistory)({
                basename: '/',
            });
        `, ids: []string{"rulesOfHooksTopLevel"}},
		{name: "upstream122", source: `
                class ClassComponentWithFeatureFlag extends React.Component {
                    render() {
                        if (foo) {
                            useFeatureFlag();
                        }
                    }
                }
        `, ids: []string{"rulesOfHooksClassComponent"}},
		{name: "upstream123", source: `
                class ClassComponentWithHook extends React.Component {
                    render() {
                        React.useState();
                    }
                }
        `, ids: []string{"rulesOfHooksClassComponent"}},
		{
			name:   "upstream124",
			source: `(class {useHook = () => { useState(); }});`,
			ids:    []string{"rulesOfHooksClassComponent"},
		},
		{
			name:   "upstream125",
			source: `(class {useHook() { useState(); }});`,
			ids:    []string{"rulesOfHooksClassComponent"},
		},
		{
			name:   "upstream126",
			source: `(class {h = () => { useState(); }});`,
			ids:    []string{"rulesOfHooksClassComponent"},
		},
		{name: "upstream127", source: `(class {i() { useState(); }});`, ids: []string{"rulesOfHooksClassComponent"}},
		{name: "upstream128", source: `
                async function AsyncComponent() {
                    useState();
                }
        `, ids: []string{"rulesOfHooksAsync"}},
		{name: "upstream129", source: `
                const AsyncComponent = async () => {
                    useState();
                }
        `, ids: []string{"rulesOfHooksAsync"}},
		{name: "upstream130", source: `
                async function Page() {
                  useId();
                  React.useId();
                }
        `, ids: []string{"rulesOfHooksAsync", "rulesOfHooksAsync"}},
		{name: "upstream131", source: `
                async function useAsyncHook() {
                    useState();
                }
        `, ids: []string{"rulesOfHooksAsync"}},
		{name: "upstream132", source: `
                async function notAHook() {
                  useId();
                }
        `, ids: []string{"rulesOfHooksNotComponent"}},
		{name: "upstream133", source: `
            Hook.use();
            Hook._use();
            Hook.useState();
            Hook._useState();
            Hook.use42();
            Hook.useHook();
            Hook.use_hook();
        `, ids: []string{
			"rulesOfHooksTopLevel", "rulesOfHooksTopLevel", "rulesOfHooksTopLevel", "rulesOfHooksTopLevel",
		}},
		{name: "upstream134", source: `
                function notAComponent() {
                    use(promise);
                }
        `, ids: []string{"rulesOfHooksNotComponent"}},
		{name: "upstream135", source: `
            const text = use(promise);
            function App() {
                return <Text text={text} />
            }
        `, ids: []string{"rulesOfHooksTopLevel"}},
		{name: "upstream136", source: `
            class C {
                m() {
                    use(promise);
                }
            }
        `, ids: []string{"rulesOfHooksClassComponent"}},
		{name: "upstream137", source: `
            async function AsyncComponent() {
                    use();
            }
        `, ids: []string{"rulesOfHooksAsync"}},
		{name: "upstream138", source: `
            const notAComponent = () => {
                useState();
            }
        `, ids: []string{"rulesOfHooksNotComponent"}},
		{name: "upstream139", source: `
            export default () => {
                if (isVal) {
                    useState(0);
                }
            }
        `, ids: []string{"rulesOfHooksConditional"}},
		{name: "upstream140", source: `
            export default function() {
                if (isVal) {
                    useState(0);
                }
            }
        `, ids: []string{"rulesOfHooksConditional"}},
		{name: "upstream141", source: `
            function Component() {
                return new Promise.then(() => {
                    useState();
                });
            }
        `, ids: []string{"rulesOfHooksCallback"}},
		{
			name:   "upstream142",
			source: `const MyComponent3 = makeComponent(function foo () { useHook(); });`,
			ids:    []string{"rulesOfHooksNotComponent"},
		},
		{name: "upstream143", source: `
            function Component() {
                return <Foo>{() => { useState(); }}</Foo>;
            }
        `, ids: []string{"rulesOfHooksCallback"}},
		{name: "upstream144", source: `
            function Component() {
                return <Foo>{props => { useMemo(() => {}, []); }}</Foo>;
            }
        `, ids: []string{"rulesOfHooksCallback"}},
		{name: "upstream145", source: `
            function Component() {
                return <Foo render={() => { useState(); }} />;
            }
        `, ids: []string{"rulesOfHooksCallback"}},
		{name: "upstream146", source: `
            function Component() {
                return <Foo render={props => { useCallback(() => {}, []); }} />;
            }
        `, ids: []string{"rulesOfHooksCallback"}},
		{
			name:   "upstream147",
			source: `const Foo3 = hoc(function NamedComp(props) { if (props.cond) { const [_a, _b] = useState(false); } });`,
			ids:    []string{"rulesOfHooksConditional"},
		},
		{name: "upstream150", source: `
            function MyComponent({ theme }) {
                return <Child onClick={useEffectEvent(() => {
                    showNotification(theme);
                })} />;
            }
        `, ids: []string{"rulesOfHooksEffectEventEscape"}},
		{name: "upstream157", source: `function notAComponent() {
  const onEvent = useEffectEvent(() => {});
  return onEvent;
}`, ids: []string{"rulesOfHooksNotComponent"}},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, RulesOfHooks, "component.jsx", testCase.source)
			rule_testing.ExpectFindings(test, result, testCase.ids...)
		})
	}
}
