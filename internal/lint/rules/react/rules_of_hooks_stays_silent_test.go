package react

import (
	"testing"

	"github.com/system-inc/cohere/internal/lint/testing"
)

// The corpus in this file and in rules_of_hooks_fires_test.go is oxc's own, copied from
// `rules_of_hooks.rs` through the extractor rather than transcribed, and verified byte against byte
// after writing. Every case keeps its upstream index so a disagreement can be looked up in one
// step.
//
// Twelve upstream diagnostics are not represented here: they belong to the `useEffectEvent`
// reference-escape family, which this port scopes out and the rule doc explains. The cases
// carrying them are omitted rather than recorded as clean, because recording them as clean would
// assert the opposite of upstream.
func TestRulesOfHooksStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name   string
		source string
	}{
		{name: "upstream000", source: `
            function ComponentWithHook() {
              useHook();
            }
        `},
		{name: "upstream001", source: `
            function ComponentWithConditionalHook() {
               if (useHook() ? good() : bad()) {
                    check();
               }
            }
        `},
		{name: "upstream002", source: `
            function Component() {
              if (!useHasPermission()) {
                return null;
              }
              return <Content />;
            }
        `},
		{name: "upstream003", source: `
            function Component() {
              return useHasPermission() ? <Content /> : null;
            }
        `},
		{name: "upstream004", source: `
            function Component() {
              return useHasPermission() && <Content />;
            }
        `},
		{name: "upstream005", source: `
            function Component() {
              if (!useHasPermission()) {
                return null;
              }
              return <Content />;
            }
        `},
		{name: "upstream006", source: `
            function Component() {
              if (useHasPermission() && isAdmin()) {
                return <AdminContent />;
              }
              return <Content />;
            }
        `},
		{name: "upstream007", source: `
            function Component() {
              return (useHasPermission() && isAdmin()) ? <AdminContent /> : <Content />;
            }
        `},
		{name: "upstream008", source: `
            function createComponentWithHook() {
              return function ComponentWithHook() {
                useHook();
              };
            }
        `},
		{name: "upstream009", source: `
            function useHookWithHook() {
              useHook();
            }
        `},
		{name: "upstream010", source: `
            function use2FAMutation() {
              return useState(null);
            }
        `},
		{name: "upstream011", source: `
            function Component() {
              use2FAMutation();
            }
        `},
		{name: "upstream012", source: `
            function use3DEngine() {
              useEffect(() => {}, []);
            }
        `},
		{name: "upstream013", source: `
            function createHook() {
              return function useHookWithHook() {
                useHook();
              }
            }
        `},
		{name: "upstream014", source: `
            function ComponentWithNormalFunction() {
              doSomething();
            }
        `},
		{name: "upstream015", source: `
            function normalFunctionWithNormalFunction() {
              doSomething();
            }
        `},
		{name: "upstream016", source: `
            function normalFunctionWithConditionalFunction() {
              if (cond) {
                doSomething();
              }
            }
        `},
		{name: "upstream017", source: `
            function functionThatStartsWithUseButIsntAHook() {
              if (cond) {
                userFetch();
              }
            }
        `},
		{name: "upstream018", source: `
            function useUnreachable() {
              return;
              useHook();
            }
        `},
		{name: "upstream019", source: `
            function useHook() { useState(); }
            const whatever = function useHook() { useState(); };
            const useHook1 = () => { useState(); };
            let useHook2 = () => useState();
            useHook2 = () => { useState(); };
            ({useHook: () => { useState(); }});
            ({useHook() { useState(); }});
            const {useHook3 = () => { useState(); }} = {};
            ({useHook = () => { useState(); }} = {});
            Namespace.useHook = () => { useState(); };
        `},
		{name: "upstream020", source: `
            function useHook() {
              useHook1();
              useHook2();
            }
        `},
		{name: "upstream021", source: `
            function createHook() {
              return function useHook() {
                useHook1();
                useHook2();
              };
            }
        `},
		{name: "upstream022", source: `
            function useHook() {
              useState() && a;
            }
        `},
		{name: "upstream023", source: `
            function useHook() {
              return useHook1() + useHook2();
            }
        `},
		{name: "upstream024", source: `
            function useHook() {
              return useHook1(useHook2());
            }
        `},
		{name: "upstream025", source: `
            const FancyButton = React.forwardRef((props, ref) => {
              useHook();
              return <button {...props} ref={ref} />
            });
        `},
		{name: "upstream026", source: `
            const FancyButton = React.forwardRef(function (props, ref) {
              useHook();
              return <button {...props} ref={ref} />
            });
        `},
		{name: "upstream027", source: `
            const FancyButton = forwardRef(function (props, ref) {
              useHook();
              return <button {...props} ref={ref} />
            });
        `},
		{name: "upstream028", source: `
            const MemoizedFunction = React.memo(props => {
              useHook();
              return <button {...props} />
            });
        `},
		{name: "upstream029", source: `
            const MemoizedFunction = memo(function (props) {
              useHook();
              return <button {...props} />
            });
        `},
		{name: "upstream030", source: `
            class C {
              m() {
                this.useHook();
                super.useHook();
              }
            }
        `},
		{name: "upstream031", source: `
            jest.useFakeTimers();
            beforeEach(() => {
              jest.useRealTimers();
            })
        `},
		{name: "upstream032", source: `
            fooState();
            _use();
            _useState();
            use_hook();
            // also valid because it's not matching the PascalCase namespace
            jest.useFakeTimer()
        `},
		{name: "upstream033", source: `
            function makeListener(instance) {
              each(pixelsWithInferredEvents, pixel => {
                if (useExtendedSelector(pixel.id) && extendedButton) {
                  foo();
                }
              });
            }
        `},
		{name: "upstream034", source: `
            React.unknownFunction((foo, bar) => {
              if (foo) {
                useNotAHook(bar)
              }
            });
        `},
		{name: "upstream035", source: `
            unknownFunction(function(foo, bar) {
              if (foo) {
                useNotAHook(bar)
              }
            });
        `},
		{name: "upstream036", source: `
            function RegressionTest() {
              const foo = cond ? a : b;
              useState();
            }
        `},
		{name: "upstream037", source: `
            function RegressionTest() {
              if (page == null) {
                throw new Error('oh no!');
              }
              useState();
            }
        `},
		{name: "upstream038", source: `
            function RegressionTest(test) {
              while (test) {
                test = update(test);
              }
              React.useLayoutEffect(() => {});
            }
        `},
		{name: "upstream039", source: `
            function RegressionTest() {
              const res = [];
              const additionalCond = true;
              for (let i = 0; i !== 10 && additionalCond; ++i ) {
                res.push(i);
              }
              React.useLayoutEffect(() => {});
            }
        `},
		{name: "upstream040", source: `
            function MyComponent() {
              // 40 conditions
              if (c) {} else {}
              if (c) {} else {}
              if (c) {} else {}
              if (c) {} else {}
              if (c) {} else {}
              if (c) {} else {}
              if (c) {} else {}
              if (c) {} else {}
              if (c) {} else {}
              if (c) {} else {}
              if (c) {} else {}
              if (c) {} else {}
              if (c) {} else {}
              if (c) {} else {}
              if (c) {} else {}
              if (c) {} else {}
              if (c) {} else {}
              if (c) {} else {}
              if (c) {} else {}
              if (c) {} else {}
              if (c) {} else {}
              if (c) {} else {}
              if (c) {} else {}
              if (c) {} else {}
              if (c) {} else {}
              if (c) {} else {}
              if (c) {} else {}
              if (c) {} else {}
              if (c) {} else {}
              if (c) {} else {}
              if (c) {} else {}
              if (c) {} else {}
              if (c) {} else {}
              if (c) {} else {}
              if (c) {} else {}
              if (c) {} else {}
              if (c) {} else {}
              if (c) {} else {}
              if (c) {} else {}
              if (c) {} else {}

              // 10 hooks
              useHook();
              useHook();
              useHook();
              useHook();
              useHook();
              useHook();
              useHook();
              useHook();
              useHook();
              useHook();
            }
        `},
		{name: "upstream041", source: `
            const useSomeHook = () => {};

            const SomeName = () => {
              const filler = FILLER ?? FILLER ?? FILLER;
              const filler2 = FILLER ?? FILLER ?? FILLER;
              const filler3 = FILLER ?? FILLER ?? FILLER;
              const filler4 = FILLER ?? FILLER ?? FILLER;
              const filler5 = FILLER ?? FILLER ?? FILLER;
              const filler6 = FILLER ?? FILLER ?? FILLER;
              const filler7 = FILLER ?? FILLER ?? FILLER;
              const filler8 = FILLER ?? FILLER ?? FILLER;

              useSomeHook();

              if (anyConditionCanEvenBeFalse) {
                return null;
              }

              return (
                <React.Fragment>
                  {FILLER ? FILLER : FILLER}
                  {FILLER ? FILLER : FILLER}
                  {FILLER ? FILLER : FILLER}
                  {FILLER ? FILLER : FILLER}
                  {FILLER ? FILLER : FILLER}
                  {FILLER ? FILLER : FILLER}
                  {FILLER ? FILLER : FILLER}
                  {FILLER ? FILLER : FILLER}
                  {FILLER ? FILLER : FILLER}
                  {FILLER ? FILLER : FILLER}
                  {FILLER ? FILLER : FILLER}
                  {FILLER ? FILLER : FILLER}
                  {FILLER ? FILLER : FILLER}
                  {FILLER ? FILLER : FILLER}
                  {FILLER ? FILLER : FILLER}
                  {FILLER ? FILLER : FILLER}
                  {FILLER ? FILLER : FILLER}
                  {FILLER ? FILLER : FILLER}
                  {FILLER ? FILLER : FILLER}
                  {FILLER ? FILLER : FILLER}
                  {FILLER ? FILLER : FILLER}
                  {FILLER ? FILLER : FILLER}
                  {FILLER ? FILLER : FILLER}
                  {FILLER ? FILLER : FILLER}
                  {FILLER ? FILLER : FILLER}
                  {FILLER ? FILLER : FILLER}
                  {FILLER ? FILLER : FILLER}
                  {FILLER ? FILLER : FILLER}
                  {FILLER ? FILLER : FILLER}
                  {FILLER ? FILLER : FILLER}
                  {FILLER ? FILLER : FILLER}
                  {FILLER ? FILLER : FILLER}
                  {FILLER ? FILLER : FILLER}
                  {FILLER ? FILLER : FILLER}
                  {FILLER ? FILLER : FILLER}
                  {FILLER ? FILLER : FILLER}
                  {FILLER ? FILLER : FILLER}
                  {FILLER ? FILLER : FILLER}
                  {FILLER ? FILLER : FILLER}
                  {FILLER ? FILLER : FILLER}
                  {FILLER ? FILLER : FILLER}
                  {FILLER ? FILLER : FILLER}
                </React.Fragment>
              );
            };
            `},
		{name: "upstream042", source: `
            function App(props) {
              const someObject = {propA: true};
              for (const propName in someObject) {
                if (propName === true) {
                } else {
                }
              }
              const [myState, setMyState] = useState(null);
            }
        `},
		{name: "upstream043", source: `
            function App() {
              const text = use(Promise.resolve('A'));
              return <Text text={text} />
            }
        `},
		{name: "upstream044", source: `
            import * as React from 'react';
            function App() {
              if (shouldShowText) {
                const text = use(query);
                const data = React.use(thing);
                const data2 = react.use(thing2);
                return <Text text={text} />
              }
              return <Text text={shouldFetchBackupText ? use(backupQuery) : "Nothing to see here"} />
            }
        `},
		{name: "upstream045", source: `
            function App() {
              let data = [];
              for (const query of queries) {
                const text = use(item);
                data.push(text);
              }
              return <Child data={data} />
            }
        `},
		{name: "upstream046", source: `
            function App() {
              const data = someCallback((x) => use(x));
              return <Child data={data} />
            }
        `},
		{name: "upstream047", source: `
            function useLabeledBlock() {
                label: {
                    useHook();
                    if (a) break label;
                }
            }
        `},
		{name: "upstream048", source: `
            export const FalsePositive = ({ editor, anchorElem, isLink, linkNodeUrl, close }: Props) => {
              // This custom hook invocation seems to trigger false positives below
              const [state, setState] = useCustomHook<State>({
                inputLinkUrl: linkNodeUrl ?? '',
                editable: !isLink,
                lastLinkUrl: '',
                lastSelection: null
              });

              const [someThing, setSomeThing] = useState(true);

              const onEdit = useCallback(() => setSomeThing(false), [inputLinkUrl, setSomeThing]);

              const updateLinkEditor = useCallback(() => {
                const rootElement = editor.getRootElement();

                if (nativeSelection.anchorNode === rootElement) {
                  let inner = rootElement;
                  while (inner.firstElementChild !== null) {
                    inner = inner.firstElementChild as HTMLElement;
                  }
                }
              }, [anchorElem, editor, setSomeThing]);

              return <div>test</div>;
            };
        `},
		{name: "upstream049", source: `
            function useLabeledBlock() {
                let x = () => {
                    if (some) {
                        noop();
                    }
                };
                useHook();
            }
        `},
		{name: "upstream050", source: `

            export const Component = () => {
                return {
                    Target: () => {
                        useEffect(() => {
                            return () => {
                                something.value = true;
                            };
                        }, []);
                        return <div></div>;
                    },
                    useTargetModule: (m) => {
                        useModule(m);
                    },
                };
            };
        `},
		{name: "upstream051", source: `
            test.beforeEach(async () => {
                timer = Sinon.useFakeTimers({
                    toFake: ['setInterval'],
                });
            });
    `},
		{name: "upstream052", source: `export default function App() {
       const [state, setState] = useState(0);

       useEffect(() => {
         console.log('Effect called');
       }, []);

       return <div>{state}</div>;
    }
    // https://github.com/toeverything/AFFiNE/blob/0ec1995addbb09fb5d4af765d84cc914b2905150/packages/frontend/core/src/hooks/use-query.ts#L46
    `},
		{name: "upstream053", source: `const createUseQuery =
    (immutable: boolean): useQueryFn =>
    (options, config) => {
        const configWithSuspense: SWRConfiguration = useMemo(
            () => ({
                suspense: true,
                ...config,
            }),
            [config],
        );

        const useSWRFn = immutable ? useSWRImutable : useSWR;
        return useSWRFn(options ? () => ['cloud', options.query.id, options.variables] : null, options ? () => fetcher(options) : null, configWithSuspense);
    };`},
		{name: "upstream054", source: `const MyComponent = makeComponent(() => { useHook(); });`},
		{name: "upstream055", source: `const MyComponent2 = makeComponent(function () { useHook(); });`},
		{name: "upstream056", source: `const MyComponent4 = makeComponent(function InnerComponent() { useHook(); });`},
		{
			name:   "upstream057",
			source: `const Foo = hoc((props) => { if (props.cond) { const [_a, _b] = useState(false); } });`,
		},
		{name: "upstream058", source: `
        async (_, use) => {
          await use();
        };
    `},
		{name: "upstream059", source: `
        function Foo() {
          try {
            f();
          } catch {}
          useState();
        }
    `},
		{name: "upstream060", source: `
            function MyComponent({ theme }) {
              const onClick = useEffectEvent(() => {
                showNotification(theme);
              });
              useEffect(() => {
                onClick();
              });
              React.useEffect(() => {
                onClick();
              });
            }
        `},
		{name: "upstream061", source: `
            function MyComponent({ theme }) {
              const onClick = useEffectEvent(() => {
                showNotification(theme);
              });
              const onClick2 = useEffectEvent(() => {
                debounce(onClick);
                debounce(() => onClick());
                debounce(() => { onClick() });
                deboucne(() => debounce(onClick));
              });
              useEffect(() => {
                let id = setInterval(() => onClick(), 100);
                return () => clearInterval(onClick);
              }, []);
              React.useEffect(() => {
                let id = setInterval(() => onClick(), 100);
                return () => clearInterval(onClick);
              }, []);
              return null;
            }
        `},
		{name: "upstream062", source: `
            function MyComponent({ theme }) {
              useEffect(() => {
                onClick();
              });
              const onClick = useEffectEvent(() => {
                showNotification(theme);
              });
            }
        `},
		{name: "upstream063", source: `
            function MyComponent({ theme }) {
              const onEvent = useEffectEvent((text) => {
                console.log(text);
              });
              useEffect(() => {
                onEvent('Hello world');
              });
              React.useEffect(() => {
                onEvent('Hello world');
              });
            }
        `},
		{name: "upstream064", source: `
            function MyComponent({ theme }) {
              const onClick = useEffectEvent(() => {
                showNotification(theme);
              });
              useLayoutEffect(() => {
                onClick();
              });
              React.useLayoutEffect(() => {
                onClick();
              });
            }
        `},
		{name: "upstream065", source: `
            function MyComponent({ theme }) {
              const onClick = useEffectEvent(() => {
                showNotification(theme);
              });
              useInsertionEffect(() => {
                onClick();
              });
              React.useInsertionEffect(() => {
                onClick();
              });
            }
        `},
		{name: "upstream066", source: `
            function MyComponent({ theme }) {
              const onClick = useEffectEvent(() => {
                showNotification(theme);
              });
              const onClick2 = useEffectEvent(() => {
                debounce(onClick);
                debounce(() => onClick());
                debounce(() => { onClick() });
                deboucne(() => debounce(onClick));
              });
              useLayoutEffect(() => {
                let id = setInterval(() => onClick(), 100);
                return () => clearInterval(onClick);
              }, []);
              React.useLayoutEffect(() => {
                let id = setInterval(() => onClick(), 100);
                return () => clearInterval(onClick);
              }, []);
              useInsertionEffect(() => {
                let id = setInterval(() => onClick(), 100);
                return () => clearInterval(onClick);
              }, []);
              React.useInsertionEffect(() => {
                let id = setInterval(() => onClick(), 100);
                return () => clearInterval(onClick);
              }, []);
              return null;
            }
        `},
		{name: "upstream067", source: `
            function notAComponent() {
                return new Promise.then(() => {
                    useState();
                });
            }
        `},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, RulesOfHooks, "component.jsx", testCase.source)
			rule_testing.ExpectClean(test, result)
		})
	}
}
