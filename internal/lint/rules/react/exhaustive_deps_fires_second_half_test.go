package react

// exhaustiveDepsFiresSecondHalf is rows 98 through 176 of TestExhaustiveDepsFires.
var exhaustiveDepsFiresSecondHalf = []exhaustiveDepsFiringCase{
	{
		"function MyComponent(props) {\n          let [, setState] = useState();\n          let [, dispatch] = React.useReducer();\n          let taint = props.foo;\n\n          // Shouldn't affect anything\n          function handleChange() {}\n\n          function handleNext1(value) {\n            let value2 = value * taint;\n            setState(value2);\n            console.log('hello');\n          }\n          const handleNext2 = (value) => {\n            setState(taint(value));\n            console.log('hello');\n          };\n          let handleNext3 = function(value) {\n            console.log(taint);\n            dispatch({ type: 'x', value });\n          };\n          useEffect(() => {\n            return Store.subscribe(handleNext1);\n          }, []);\n          useLayoutEffect(() => {\n            return Store.subscribe(handleNext2);\n          }, []);\n          useMemo(() => {\n            return Store.subscribe(handleNext3);\n          }, []);\n        }",
		[]string{"exhaustiveDepsMissing", "exhaustiveDepsMissing", "exhaustiveDepsMissing"},
	},
	{
		"function MyComponent(props) {\n          let [, setState] = useState();\n          let [, dispatch] = React.useReducer();\n          let taint = props.foo;\n\n          // Shouldn't affect anything\n          const handleChange = () => {};\n\n          function handleNext1(value) {\n            let value2 = value * taint;\n            setState(value2);\n            console.log('hello');\n          }\n          const handleNext2 = (value) => {\n            setState(taint(value));\n            console.log('hello');\n          };\n          let handleNext3 = function(value) {\n            console.log(taint);\n            dispatch({ type: 'x', value });\n          };\n          useEffect(() => {\n            return Store.subscribe(handleNext1);\n          }, []);\n          useLayoutEffect(() => {\n            return Store.subscribe(handleNext2);\n          }, []);\n          useMemo(() => {\n            return Store.subscribe(handleNext3);\n          }, []);\n        }",
		[]string{"exhaustiveDepsMissing", "exhaustiveDepsMissing", "exhaustiveDepsMissing"},
	},
	{
		"function MyComponent(props) {\n          let [, setState] = useState();\n\n          function handleNext(value) {\n            setState(value);\n          }\n\n          useEffect(() => {\n            return Store.subscribe(handleNext);\n          }, [handleNext]);\n        }",
		[]string{"exhaustiveDepsConstruction"},
	},
	{
		"function MyComponent(props) {\n          let [, setState] = useState();\n\n          const handleNext = (value) => {\n            setState(value);\n          };\n\n          useEffect(() => {\n            return Store.subscribe(handleNext);\n          }, [handleNext]);\n        }",
		[]string{"exhaustiveDepsConstruction"},
	},
	{
		"function MyComponent(props) {\n          let [, setState] = useState();\n\n          const handleNext = (value) => {\n            setState(value);\n          };\n\n          useEffect(() => {\n            return Store.subscribe(handleNext);\n          }, [handleNext]);\n\n          return <div onClick={handleNext} />;\n        }",
		[]string{"exhaustiveDepsConstruction"},
	},
	{
		"function MyComponent(props) {\n          function handleNext1() {\n            console.log('hello');\n          }\n          const handleNext2 = () => {\n            console.log('hello');\n          };\n          let handleNext3 = function() {\n            console.log('hello');\n          };\n          useEffect(() => {\n            return Store.subscribe(handleNext1);\n          }, [handleNext1]);\n          useLayoutEffect(() => {\n            return Store.subscribe(handleNext2);\n          }, [handleNext2]);\n          useMemo(() => {\n            return Store.subscribe(handleNext3);\n          }, [handleNext3]);\n        }",
		[]string{"exhaustiveDepsConstruction", "exhaustiveDepsConstruction", "exhaustiveDepsConstruction"},
	},
	{
		"function MyComponent(props) {\n          function handleNext1() {\n            console.log('hello');\n          }\n          const handleNext2 = () => {\n            console.log('hello');\n          };\n          let handleNext3 = function() {\n            console.log('hello');\n          };\n          useEffect(() => {\n            handleNext1();\n            return Store.subscribe(() => handleNext1());\n          }, [handleNext1]);\n          useLayoutEffect(() => {\n            handleNext2();\n            return Store.subscribe(() => handleNext2());\n          }, [handleNext2]);\n          useMemo(() => {\n            handleNext3();\n            return Store.subscribe(() => handleNext3());\n          }, [handleNext3]);\n        }",
		[]string{"exhaustiveDepsConstruction", "exhaustiveDepsConstruction", "exhaustiveDepsConstruction"},
	},
	{
		"function MyComponent(props) {\n          function handleNext1() {\n            console.log('hello');\n          }\n          const handleNext2 = () => {\n            console.log('hello');\n          };\n          let handleNext3 = function() {\n            console.log('hello');\n          };\n          useEffect(() => {\n            handleNext1();\n            return Store.subscribe(() => handleNext1());\n          }, [handleNext1]);\n          useLayoutEffect(() => {\n            handleNext2();\n            return Store.subscribe(() => handleNext2());\n          }, [handleNext2]);\n          useMemo(() => {\n            handleNext3();\n            return Store.subscribe(() => handleNext3());\n          }, [handleNext3]);\n          return (\n            <div\n              onClick={() => {\n                handleNext1();\n                setTimeout(handleNext2);\n                setTimeout(() => {\n                  handleNext3();\n                });\n              }}\n            />\n          );\n        }",
		[]string{"exhaustiveDepsConstruction", "exhaustiveDepsConstruction", "exhaustiveDepsConstruction"},
	},
	{
		"function MyComponent(props) {\n          const handleNext1 = () => {\n            console.log('hello');\n          };\n          function handleNext2() {\n            console.log('hello');\n          }\n          useEffect(() => {\n            return Store.subscribe(handleNext1);\n            return Store.subscribe(handleNext2);\n          }, [handleNext1, handleNext2]);\n          useEffect(() => {\n            return Store.subscribe(handleNext1);\n            return Store.subscribe(handleNext2);\n          }, [handleNext1, handleNext2]);\n        }",
		[]string{
			"exhaustiveDepsConstruction",
			"exhaustiveDepsConstruction",
			"exhaustiveDepsConstruction",
			"exhaustiveDepsConstruction",
		},
	},
	{
		"function MyComponent(props) {\n          let handleNext = () => {\n            console.log('hello');\n          };\n          if (props.foo) {\n            handleNext = () => {\n              console.log('hello');\n            };\n          }\n          useEffect(() => {\n            return Store.subscribe(handleNext);\n          }, [handleNext]);\n        }",
		[]string{"exhaustiveDepsConstruction"},
	},
	{
		"function MyComponent(props) {\n          let [, setState] = useState();\n          let taint = props.foo;\n\n          function handleNext(value) {\n            let value2 = value * taint;\n            setState(value2);\n            console.log('hello');\n          }\n\n          useEffect(() => {\n            return Store.subscribe(handleNext);\n          }, [handleNext]);\n        }",
		[]string{"exhaustiveDepsConstruction"},
	},
	{
		"function Counter() {\n          let [count, setCount] = useState(0);\n\n          useEffect(() => {\n            let id = setInterval(() => {\n              setCount(count + 1);\n            }, 1000);\n            return () => clearInterval(id);\n          }, []);\n\n          return <h1>{count}</h1>;\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function Counter() {\n          let [count, setCount] = useState(0);\n          let [increment, setIncrement] = useState(0);\n\n          useEffect(() => {\n            let id = setInterval(() => {\n              setCount(count + increment);\n            }, 1000);\n            return () => clearInterval(id);\n          }, []);\n\n          return <h1>{count}</h1>;\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function Counter() {\n          let [count, setCount] = useState(0);\n          let [increment, setIncrement] = useState(0);\n\n          useEffect(() => {\n            let id = setInterval(() => {\n              setCount(count => count + increment);\n            }, 1000);\n            return () => clearInterval(id);\n          }, []);\n\n           return <h1>{count}</h1>;\n         }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function Counter() {\n          let [count, setCount] = useState(0);\n          let increment = useCustomHook();\n\n          useEffect(() => {\n            let id = setInterval(() => {\n              setCount(count => count + increment);\n            }, 1000);\n            return () => clearInterval(id);\n          }, []);\n\n          return <h1>{count}</h1>;\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function Counter({ step }) {\n          let [count, setCount] = useState(0);\n\n          function increment(x) {\n            return x + step;\n          }\n\n          useEffect(() => {\n            let id = setInterval(() => {\n              setCount(count => increment(count));\n            }, 1000);\n            return () => clearInterval(id);\n          }, []);\n\n          return <h1>{count}</h1>;\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function Counter({ step }) {\n          let [count, setCount] = useState(0);\n\n          function increment(x) {\n            return x + step;\n          }\n\n          useEffect(() => {\n            let id = setInterval(() => {\n              setCount(count => increment(count));\n            }, 1000);\n            return () => clearInterval(id);\n          }, [increment]);\n\n          return <h1>{count}</h1>;\n        }",
		[]string{"exhaustiveDepsConstruction"},
	},
	{
		"function Counter({ increment }) {\n          let [count, setCount] = useState(0);\n\n          useEffect(() => {\n            let id = setInterval(() => {\n              setCount(count => count + increment);\n            }, 1000);\n            return () => clearInterval(id);\n          }, []);\n\n          return <h1>{count}</h1>;\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function Counter() {\n          const [count, setCount] = useState(0);\n\n          function tick() {\n            setCount(count + 1);\n          }\n\n          useEffect(() => {\n            let id = setInterval(() => {\n              tick();\n            }, 1000);\n            return () => clearInterval(id);\n          }, []);\n\n          return <h1>{count}</h1>;\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function Podcasts() {\n          useEffect(() => {\n            alert(podcasts);\n          }, []);\n          let [podcasts, setPodcasts] = useState(null);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function Podcasts({ fetchPodcasts, id }) {\n          let [podcasts, setPodcasts] = useState(null);\n          useEffect(() => {\n            fetchPodcasts(id).then(setPodcasts);\n          }, [id]);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function Podcasts({ api: { fetchPodcasts }, id }) {\n          let [podcasts, setPodcasts] = useState(null);\n          useEffect(() => {\n            fetchPodcasts(id).then(setPodcasts);\n          }, [id]);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function Podcasts({ fetchPodcasts, fetchPodcasts2, id }) {\n          let [podcasts, setPodcasts] = useState(null);\n          useEffect(() => {\n            setTimeout(() => {\n              console.log(id);\n              fetchPodcasts(id).then(setPodcasts);\n              fetchPodcasts2(id).then(setPodcasts);\n            });\n          }, [id]);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function Podcasts({ fetchPodcasts, id }) {\n          let [podcasts, setPodcasts] = useState(null);\n          useEffect(() => {\n            console.log(fetchPodcasts);\n            fetchPodcasts(id).then(setPodcasts);\n          }, [id]);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function Podcasts({ fetchPodcasts, id }) {\n          let [podcasts, setPodcasts] = useState(null);\n          useEffect(() => {\n            console.log(fetchPodcasts);\n            fetchPodcasts?.(id).then(setPodcasts);\n          }, [id]);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function Hello() {\n          const [state, setState] = useState(0);\n          useEffect(() => {\n            setState({});\n          });\n        }",
		[]string{"exhaustiveDepsSetStateNoDependencies"},
	},
	{
		"function Hello() {\n          const [data, setData] = useState(0);\n          useEffect(() => {\n            fetchData.then(setData);\n          });\n        }",
		[]string{"exhaustiveDepsSetStateNoDependencies"},
	},
	{
		"function Hello({ country }) {\n          const [data, setData] = useState(0);\n          useEffect(() => {\n            fetchData(country).then(setData);\n          });\n        }",
		[]string{"exhaustiveDepsSetStateNoDependencies"},
	},
	{
		"function Hello({ prop1, prop2 }) {\n          const [state, setState] = useState(0);\n          useEffect(() => {\n            if (prop1) {\n              setState(prop2);\n            }\n          });\n        }",
		[]string{"exhaustiveDepsSetStateNoDependencies"},
	},
	{
		"function Thing() {\n          useEffect(async () => {}, []);\n        }",
		[]string{"exhaustiveDepsAsyncEffect"},
	},
	{"function Thing() {\n          useEffect(async () => {});\n        }", []string{"exhaustiveDepsAsyncEffect"}},
	{
		"function Example({ prop }) {\n          const foo = useCallback(() => {\n            prop.hello(foo);\n          }, [foo]);\n          const bar = useCallback(() => {\n            foo();\n          }, [foo]);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent() {\n          const local = {};\n          function myEffect() {\n            console.log(local);\n          }\n          useEffect(myEffect, []);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent() {\n          const local = {};\n          const myEffect = () => {\n            console.log(local);\n          };\n          useEffect(myEffect, []);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent() {\n          const local = {};\n          const myEffect = function() {\n            console.log(local);\n          };\n          useEffect(myEffect, []);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent() {\n          const local = {};\n          const myEffect = () => {\n            otherThing();\n          };\n          const otherThing = () => {\n            console.log(local);\n          };\n          useEffect(myEffect, []);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent() {\n          const local = {};\n          const myEffect = debounce(() => {\n            console.log(local);\n          }, delay);\n\n          useEffect(myEffect, []);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent() {\n          const local = {};\n          const myEffect = debounce(() => {\n            console.log(local);\n          }, delay);\n          useEffect(myEffect, [local]);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent({myEffect}) {\n          useEffect(myEffect, []);\n        }",
		[]string{"exhaustiveDepsUnknownDependencies"},
	},
	{
		"function MyComponent() {\n          const local = {};\n          useEffect(debounce(() => {\n            console.log(local);\n          }, delay), []);\n        }",
		[]string{"exhaustiveDepsUnknownDependencies"},
	},
	{
		"function MyComponent() {\n          const local = {};\n          useEffect(() => {\n            console.log(local);\n          }, []);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent(props) {\n          let foo = {}\n          useEffect(() => {\n            foo.bar.baz = 43;\n            props.foo.bar.baz = 1;\n          }, []);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function Component() {\n          const foo = {};\n          useMemo(() => foo, [foo]);\n        }",
		[]string{"exhaustiveDepsConstruction"},
	},
	{
		"function Component() {\n          const foo = [];\n          useMemo(() => foo, [foo]);\n        }",
		[]string{"exhaustiveDepsConstruction"},
	},
	{
		"function Component() {\n          const foo = () => {};\n          useMemo(() => foo, [foo]);\n        }",
		[]string{"exhaustiveDepsConstruction"},
	},
	{
		"function Component() {\n          const foo = function bar(){};\n          useMemo(() => foo, [foo]);\n        }",
		[]string{"exhaustiveDepsConstruction"},
	},
	{
		"function Component() {\n          const foo = class {};\n          useMemo(() => foo, [foo]);\n        }",
		[]string{"exhaustiveDepsConstruction"},
	},
	{
		"function Component() {\n          const foo = true ? {} : 'fine';\n          useMemo(() => foo, [foo]);\n        }",
		[]string{"exhaustiveDepsConstruction"},
	},
	{
		"function Component() {\n          const foo = bar || {};\n          useMemo(() => foo, [foo]);\n        }",
		[]string{"exhaustiveDepsConstruction"},
	},
	{
		"function Component() {\n          const foo = bar ?? {};\n          useMemo(() => foo, [foo]);\n        }",
		[]string{"exhaustiveDepsConstruction"},
	},
	{
		"function Component() {\n          const foo = bar && {};\n          useMemo(() => foo, [foo]);\n        }",
		[]string{"exhaustiveDepsConstruction"},
	},
	{
		"function Component() {\n          const foo = bar ? baz ? {} : null : null;\n          useMemo(() => foo, [foo]);\n        }",
		[]string{"exhaustiveDepsConstruction"},
	},
	{
		"function Component() {\n          let foo = {};\n          useMemo(() => foo, [foo]);\n        }",
		[]string{"exhaustiveDepsConstruction"},
	},
	{
		"function Component() {\n          var foo = {};\n          useMemo(() => foo, [foo]);\n        }",
		[]string{"exhaustiveDepsConstruction"},
	},
	{
		"function Component() {\n          const foo = {};\n          useCallback(() => {\n            console.log(foo);\n          }, [foo]);\n        }",
		[]string{"exhaustiveDepsConstruction"},
	},
	{
		"function Component() {\n          const foo = {};\n          useEffect(() => {\n            console.log(foo);\n          }, [foo]);\n        }",
		[]string{"exhaustiveDepsConstruction"},
	},
	{
		"function Component() {\n          const foo = {};\n          useLayoutEffect(() => {\n            console.log(foo);\n          }, [foo]);\n        }",
		[]string{"exhaustiveDepsConstruction"},
	},
	{
		"function Component() {\n          const foo = {};\n          useImperativeHandle(\n            ref,\n            () => {\n               console.log(foo);\n            },\n            [foo]\n          );\n        }",
		[]string{"exhaustiveDepsConstruction"},
	},
	{
		"function Foo(section) {\n          const foo = section.section_components?.edges ?? [];\n          useEffect(() => {\n            console.log(foo);\n          }, [foo]);\n        }",
		[]string{"exhaustiveDepsConstruction"},
	},
	{
		"function Foo(section) {\n          const foo = {};\n          console.log(foo);\n          useMemo(() => {\n            console.log(foo);\n          }, [foo]);\n        }",
		[]string{"exhaustiveDepsConstruction"},
	},
	{
		"function Foo() {\n          const foo = <>Hi!</>;\n          useMemo(() => {\n            console.log(foo);\n          }, [foo]);\n        }",
		[]string{"exhaustiveDepsConstruction"},
	},
	{
		"function Foo() {\n          const foo = <div>Hi!</div>;\n          useMemo(() => {\n            console.log(foo);\n          }, [foo]);\n        }",
		[]string{"exhaustiveDepsConstruction"},
	},
	{
		"function Foo() {\n          const foo = bar = {};\n          useMemo(() => {\n            console.log(foo);\n          }, [foo]);\n        }",
		[]string{"exhaustiveDepsConstruction"},
	},
	{
		"function Foo() {\n          const foo = new String('foo'); // Note 'foo' will be boxed, and thus an object and thus compared by reference.\n          useMemo(() => {\n            console.log(foo);\n          }, [foo]);\n        }",
		[]string{"exhaustiveDepsConstruction"},
	},
	{
		"function Foo() {\n          const foo = new Map([]);\n          useMemo(() => {\n            console.log(foo);\n          }, [foo]);\n        }",
		[]string{"exhaustiveDepsConstruction"},
	},
	{
		"function Foo() {\n          const foo = /reg/;\n          useMemo(() => {\n            console.log(foo);\n          }, [foo]);\n        }",
		[]string{"exhaustiveDepsConstruction"},
	},
	{
		"function Foo() {\n          class Bar {};\n          useMemo(() => {\n            console.log(new Bar());\n          }, [Bar]);\n        }",
		[]string{"exhaustiveDepsConstruction"},
	},
	{
		"function Foo() {\n          const foo = {};\n          useLayoutEffect(() => {\n            console.log(foo);\n          }, [foo]);\n          useEffect(() => {\n            console.log(foo);\n          }, [foo]);\n        }",
		[]string{"exhaustiveDepsConstruction", "exhaustiveDepsConstruction"},
	},
	{
		"import { useEffect } from 'react'\n\n        export const Test = () => {\n          const handleFrame = () => {\n            setTimeout(handleFrame)\n          }\n\n          useEffect(() => {\n            setTimeout(handleFrame)\n          }, [])\n\n          return (\n            <></>\n          )\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"import { useCallback, useEffect } from \"react\";\n\n        function Component({ foo }) {\n          const log = useCallback(() => {\n          console.log(foo);\n        }, [foo]);\n        useEffect(() => {\n          log();\n        }, []);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent({ theme }) {\n          const onStuff = useEffectEvent(() => {\n            showNotification(theme);\n          });\n          useEffect(() => {\n            onStuff();\n          }, [onStuff]);\n          React.useEffect(() => {\n            onStuff();\n          }, [onStuff]);\n        }",
		[]string{"exhaustiveDepsEffectEvent", "exhaustiveDepsEffectEvent"},
	},
	{
		"function MyComponent(props) {\n          if (props.ok) {\n            const callback = () => props.value;\n            useMemo(callback, []);\n          }\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent({ myRef }) {\n    useCallback(() => { console.log(myRef.current); }, [myRef.current]);\n    // React Hook useCallback has a missing dependency: 'myRef'. Either include it or remove the dependency array. Mutable values like 'myRef.current' aren't valid dependencies because mutating them doesn't re-render the component.\n}",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent2({ myRef }) {\n    useCallback(() => { console.log(myRef.current); }, []);\n    // React Hook useCallback has a missing dependency: 'myRef'. Either include it or remove the dependency array.\n}",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent({ obj, flag }) {\n          return useMemo(() => {\n            return (() => {\n              return flag ? obj.a : obj.b;\n            })();\n          }, []);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"import React from 'react';\n        export function useThing(context: { paramsLoader: () => void }) {\n          return React.useCallback(() => {\n            const { paramsLoader } = context;\n            paramsLoader();\n          }, [context.paramsLoader]);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent(props) {\n          useEffect(() => {\n            const { foo, bar } = props;\n            console.log(foo);\n            console.log(bar);\n          }, [props.foo, props.bar]);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent(props) {\n          useEffect(() => {\n            const { bar } = props.foo;\n            console.log(bar);\n          }, [props.foo.bar]);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent(props) {\n          useEffect(() => {\n            const { foo: { bar } } = props;\n            console.log(bar);\n          }, [props.foo]);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent() {\n          const [, setState] = useState(0);\n          useCallback(() => setState(1), [setState.foo]);\n        }",
		[]string{"exhaustiveDepsUnnecessary"},
	},
}
