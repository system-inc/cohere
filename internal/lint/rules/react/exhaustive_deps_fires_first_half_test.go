package react

// exhaustiveDepsFiresFirstHalf is rows 0 through 97 of TestExhaustiveDepsFires.
var exhaustiveDepsFiresFirstHalf = []exhaustiveDepsFiringCase{
	{
		"function Foo2() { useEffect(() => { foo() }, []); const foo = () => { bar() }; function bar () { foo() } }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent(props) {\n          const value = props.flag ? {} : {};\n          useCallback(() => {\n            return value;\n          }, [value]);\n        }",
		[]string{"exhaustiveDepsConstruction"},
	},
	{
		"function MyComponent(props) {\n          const value = props.cached || {};\n          useCallback(() => {\n            return value;\n          }, [value]);\n        }",
		[]string{"exhaustiveDepsConstruction"},
	},
	{
		"function MyComponent(props) {\n          useCallback(() => {\n            console.log(props.foo?.toString());\n          }, []);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent(props) {\n          useCallback(() => {\n            console.log(props.foo?.bar.baz);\n          }, []);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent(props) {\n          useCallback(() => {\n            console.log(props.foo?.bar?.baz);\n          }, []);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent(props) {\n          useCallback(() => {\n            console.log(props.foo?.bar.toString());\n          }, []);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent() {\n          const local = someFunc();\n          useEffect(() => {\n            console.log(local);\n          }, []);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function Counter(unstableProp) {\n          let [count, setCount] = useState(0);\n          setCount = unstableProp\n          useEffect(() => {\n            let id = setInterval(() => {\n              setCount(c => c + 1);\n            }, 1000);\n            return () => clearInterval(id);\n          }, []);\n\n          return <h1>{count}</h1>;\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent() {\n          let local = 42;\n          useEffect(() => {\n            console.log(local);\n          }, []);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent() {\n          const local = /foo/;\n          useEffect(() => {\n            console.log(local);\n          }, []);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent(props) {\n          const value = useMemo(() => { return 2*2; });\n          const fn = useCallback(() => { alert('foo'); });\n        }",
		[]string{"exhaustiveDepsUselessWithoutDependencies", "exhaustiveDepsUselessWithoutDependencies"},
	},
	{
		"function MyComponent({ fn1, fn2 }) {\n          const value = useMemo(fn1);\n          const fn = useCallback(fn2);\n        }",
		[]string{"exhaustiveDepsUselessWithoutDependencies", "exhaustiveDepsUselessWithoutDependencies"},
	},
	{
		"function MyComponent() {\n          useEffect()\n          useLayoutEffect()\n          useCallback()\n          useMemo()\n        }",
		[]string{
			"exhaustiveDepsMissingCallback",
			"exhaustiveDepsMissingCallback",
			"exhaustiveDepsMissingCallback",
			"exhaustiveDepsMissingCallback",
		},
	},
	{
		"function MyComponent() {\n          const local = someFunc();\n          useEffect(() => {\n            if (true) {\n              console.log(local);\n            }\n          }, []);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent() {\n          const local = {};\n          useEffect(() => {\n            try {\n              console.log(local);\n            } finally {}\n          }, []);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent() {\n          const local = {};\n          useEffect(() => {\n            function inner() {\n              console.log(local);\n            }\n            inner();\n          }, []);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent() {\n          const local1 = someFunc();\n          {\n            const local2 = someFunc();\n            useEffect(() => {\n              console.log(local1);\n              console.log(local2);\n            }, []);\n          }\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent() {\n          const local1 = {};\n          const local2 = {};\n          useEffect(() => {\n            console.log(local1);\n            console.log(local2);\n          }, [local1]);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent() {\n          const local1 = {};\n          const local2 = {};\n          useMemo(() => {\n            console.log(local1);\n          }, [local1, local2]);\n        }",
		[]string{"exhaustiveDepsUnnecessary"},
	},
	{
		"function MyComponent() {\n          const local1 = someFunc();\n          function MyNestedComponent() {\n            const local2 = {};\n            useCallback(() => {\n              console.log(local1);\n              console.log(local2);\n            }, [local1]);\n          }\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent() {\n          const local = {};\n          useEffect(() => {\n            console.log(local);\n            console.log(local);\n          }, []);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent() {\n          const local = {};\n          useEffect(() => {\n            console.log(local);\n            console.log(local);\n          }, [local, local]);\n        }",
		[]string{"exhaustiveDepsDuplicate"},
	},
	{
		"function MyComponent() {\n          useCallback(() => {}, [window]);\n        }",
		[]string{"exhaustiveDepsUnnecessary"},
	},
	{
		"function MyComponent(props) {\n          let local = props.foo;\n          useCallback(() => {}, [local]);\n        }",
		[]string{"exhaustiveDepsUnnecessary"},
	},
	{
		"function MyComponent({ history }) {\n          useEffect(() => {\n            return history.listen();\n          }, []);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent({ history }) {\n          useEffect(() => {\n            return [\n              history.foo.bar[2].dobedo.listen(),\n              history.foo.bar().dobedo.listen[2]\n            ];\n          }, []);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent({ history }) {\n          useEffect(() => {\n            return [\n              history?.foo\n            ];\n          }, []);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent() {\n          useEffect(() => {}, ['foo']);\n        }",
		[]string{"exhaustiveDepsLiteral"},
	},
	{
		"function MyComponent({ foo, bar, baz }) {\n          useEffect(() => {\n            console.log(foo, bar, baz);\n          }, ['foo', 'bar']);\n        }",
		[]string{"exhaustiveDepsMissing", "exhaustiveDepsLiteral", "exhaustiveDepsLiteral"},
	},
	{
		"function MyComponent({ foo, bar, baz }) {\n          useEffect(() => {\n            console.log(foo, bar, baz);\n          }, [42, false, null]);\n        }",
		[]string{
			"exhaustiveDepsMissing",
			"exhaustiveDepsLiteral",
			"exhaustiveDepsLiteral",
			"exhaustiveDepsLiteral",
		},
	},
	{
		"function MyComponent() {\n          const dependencies = [];\n          useEffect(() => {}, dependencies);\n        }",
		[]string{"exhaustiveDepsNotArrayLiteral"},
	},
	{
		"function MyComponent() {\n          const local = {};\n          const dependencies = [local];\n          useEffect(() => {\n            console.log(local);\n          }, dependencies);\n        }",
		[]string{"exhaustiveDepsMissing", "exhaustiveDepsNotArrayLiteral"},
	},
	{
		"function MyComponent() {\n          const local = {};\n          const dependencies = [local];\n          useEffect(() => {\n            console.log(local);\n          }, [...dependencies]);\n        }",
		[]string{"exhaustiveDepsMissing", "exhaustiveDepsSpread"},
	},
	{
		"function MyComponent() {\n          const local = someFunc();\n          useEffect(() => {\n            console.log(local);\n          }, [local, ...dependencies]);\n        }",
		[]string{"exhaustiveDepsSpread"},
	},
	{
		"function MyComponent() {\n          const local = {};\n          useEffect(() => {\n            console.log(local);\n          }, [computeCacheKey(local)]);\n        }",
		[]string{"exhaustiveDepsMissing", "exhaustiveDepsComplexExpression"},
	},
	{
		"function MyComponent(props) {\n          useEffect(() => {\n            console.log(props.items[0]);\n          }, [props.items[0]]);\n        }",
		[]string{"exhaustiveDepsMissing", "exhaustiveDepsComplexExpression"},
	},
	{
		"function MyComponent(props) {\n          useEffect(() => {\n            console.log(props.items[0]);\n          }, [props.items, props.items[0]]);\n        }",
		[]string{"exhaustiveDepsComplexExpression"},
	},
	{
		"function MyComponent({ items }) {\n          useEffect(() => {\n            console.log(items[0]);\n          }, [items[0]]);\n        }",
		[]string{"exhaustiveDepsMissing", "exhaustiveDepsComplexExpression"},
	},
	{
		"function MyComponent({ items }) {\n          useEffect(() => {\n            console.log(items[0]);\n          }, [items, items[0]]);\n        }",
		[]string{"exhaustiveDepsComplexExpression"},
	},
	{
		"function MyComponent(props) {\n          const local = {};\n          useCallback(() => {\n            console.log(props.foo);\n            console.log(props.bar);\n          }, [props, props.foo]);\n        }",
		[]string{"exhaustiveDepsUnnecessary"},
	},
	{
		"function MyComponent(props) {\n          const local = {};\n          useCallback(() => {\n            console.log(props.foo);\n            console.log(props.bar);\n          }, [props.foo, props]);\n        }",
		[]string{"exhaustiveDepsUnnecessary"},
	},
	{
		"function MyComponent(props) {\n          const local = {};\n          useCallback(() => {\n            console.log(props.foo);\n            console.log(props.bar);\n          }, []);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent(props) {\n          useCallback(() => {\n            const { foo } = props;\n            console.log(foo);\n          }, [props.bar]);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent(props) {\n          useCallback(() => {\n            const { foo: { bar } } = props;\n            console.log(bar);\n          }, [props.foo.bar]);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent(props) {\n          const foo = props.foo;\n          useEffect(() => {\n            const { bar } = foo();\n            console.log(bar);\n          }, [props.foo.bar]);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent() {\n          const local = {id: 42};\n          useEffect(() => {\n            console.log(local);\n          }, [local.id]);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent() {\n          const local = {id: 42};\n          const fn = useCallback(() => {\n            console.log(local);\n          }, [local.id]);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent() {\n          const local = {id: 42};\n          const fn = useCallback(() => {\n            console.log(local);\n          }, [local.id, local]);\n        }",
		[]string{"exhaustiveDepsUnnecessary"},
	},
	{
		"function MyComponent(props) {\n          const fn = useCallback(() => {\n            console.log(props.foo.bar.baz);\n          }, []);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent(props) {\n          let color = {}\n          const fn = useCallback(() => {\n            console.log(props.foo.bar.baz);\n            console.log(color);\n          }, [props.foo, props.foo.bar.baz]);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent(props) {\n          const fn = useCallback(() => {\n            console.log(props.foo.bar.baz);\n          }, [props.foo.bar.baz, props.foo]);\n        }",
		[]string{"exhaustiveDepsUnnecessary"},
	},
	{
		"function MyComponent(props) {\n          const fn = useCallback(() => {\n            console.log(props.foo.bar.baz);\n            console.log(props.foo.fizz.bizz);\n          }, []);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent(props) {\n          const fn = useCallback(() => {\n            console.log(props.foo.bar);\n          }, [props.foo.bar.baz]);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent(props) {\n          const fn = useCallback(() => {\n            console.log(props);\n            console.log(props.hello);\n          }, [props.foo.bar.baz]);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent() {\n          const local = {};\n          useEffect(() => {\n            console.log(local);\n          }, [local, local]);\n        }",
		[]string{"exhaustiveDepsDuplicate"},
	},
	{
		"function MyComponent() {\n          const local1 = {};\n          useCallback(() => {\n            const local1 = {};\n            console.log(local1);\n          }, [local1]);\n        }",
		[]string{"exhaustiveDepsUnnecessary"},
	},
	{
		"function MyComponent() {\n          const local1 = {};\n          useCallback(() => {}, [local1]);\n        }",
		[]string{"exhaustiveDepsUnnecessary"},
	},
	{
		"function MyComponent(props) {\n          useEffect(() => {\n            console.log(props.foo);\n          }, []);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent(props) {\n          useEffect(() => {\n            console.log(props.foo);\n            console.log(props.bar);\n          }, []);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent(props) {\n          let a, b, c, d, e, f, g;\n          useEffect(() => {\n            console.log(b, e, d, c, a, g, f);\n          }, [c, a, g]);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent(props) {\n          let a, b, c, d, e, f, g;\n          useEffect(() => {\n            console.log(b, e, d, c, a, g, f);\n          }, [a, c, g]);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent(props) {\n          let a, b, c, d, e, f, g;\n          useEffect(() => {\n            console.log(b, e, d, c, a, g, f);\n          }, []);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent(props) {\n          const local = {};\n          useEffect(() => {\n            console.log(props.foo);\n            console.log(props.bar);\n            console.log(local);\n          }, []);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent(props) {\n          const local = {};\n          useEffect(() => {\n            console.log(props.foo);\n            console.log(props.bar);\n            console.log(local);\n          }, [props]);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent(props) {\n          useEffect(() => {\n            console.log(props.foo);\n          }, []);\n          useCallback(() => {\n            console.log(props.foo);\n          }, []);\n          useMemo(() => {\n            console.log(props.foo);\n          }, []);\n          React.useEffect(() => {\n            console.log(props.foo);\n          }, []);\n          React.useCallback(() => {\n            console.log(props.foo);\n          }, []);\n          React.useMemo(() => {\n            console.log(props.foo);\n          }, []);\n          React.notReactiveHook(() => {\n            console.log(props.foo);\n          }, []);\n        }",
		[]string{
			"exhaustiveDepsMissing",
			"exhaustiveDepsMissing",
			"exhaustiveDepsMissing",
			"exhaustiveDepsMissing",
			"exhaustiveDepsMissing",
			"exhaustiveDepsMissing",
		},
	},
	{
		"function MyComponent(props) {\n          useCustomEffect(() => {\n            console.log(props.foo);\n          }, []);\n          useEffect(() => {\n            console.log(props.foo);\n          }, []);\n          React.useEffect(() => {\n            console.log(props.foo);\n          }, []);\n          React.useCustomEffect(() => {\n            console.log(props.foo);\n          }, []);\n        }",
		[]string{"exhaustiveDepsMissing", "exhaustiveDepsMissing"},
	},
	{
		"function MyComponent() {\n          const local = {};\n          useEffect(() => {\n            console.log(local);\n          }, [a ? local : b]);\n        }",
		[]string{"exhaustiveDepsMissing", "exhaustiveDepsComplexExpression"},
	},
	{
		"function MyComponent() {\n          const local = {};\n          useEffect(() => {\n            console.log(local);\n          }, [a && local]);\n        }",
		[]string{"exhaustiveDepsMissing", "exhaustiveDepsComplexExpression"},
	},
	{
		"function MyComponent(props) {\n          useEffect(() => {}, [props?.attribute.method()]);\n        }",
		[]string{"exhaustiveDepsComplexExpression"},
	},
	{
		"function MyComponent(props) {\n          useEffect(() => {}, [props.method()]);\n        }",
		[]string{"exhaustiveDepsComplexExpression"},
	},
	{
		"function MyComponent() {\n          const ref = useRef();\n          const [state, setState] = useState();\n          useEffect(() => {\n            ref.current = {};\n            setState(state + 1);\n          }, []);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent() {\n          const ref = useRef();\n          const [state, setState] = useState();\n          useEffect(() => {\n            ref.current = {};\n            setState(state + 1);\n          }, [ref]);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent(props) {\n          const ref1 = useRef();\n          const ref2 = useRef();\n          useEffect(() => {\n            ref1.current.focus();\n            console.log(ref2.current.textContent);\n            alert(props.someOtherRefs.current.innerHTML);\n            fetch(props.color);\n          }, []);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent(props) {\n          const ref1 = useRef();\n          const ref2 = useRef();\n          useEffect(() => {\n            ref1.current.focus();\n            console.log(ref2.current.textContent);\n            alert(props.someOtherRefs.current.innerHTML);\n            fetch(props.color);\n          }, [ref1.current, ref2.current, props.someOtherRefs, props.color]);\n        }",
		[]string{"exhaustiveDepsUnnecessary"},
	},
	{
		"function MyComponent(props) {\n          const ref1 = useRef();\n          const ref2 = useRef();\n          useEffect(() => {\n            ref1?.current?.focus();\n            console.log(ref2?.current?.textContent);\n            alert(props.someOtherRefs.current.innerHTML);\n            fetch(props.color);\n          }, [ref1?.current, ref2?.current, props.someOtherRefs, props.color]);\n        }",
		[]string{"exhaustiveDepsUnnecessary"},
	},
	{
		"function MyComponent() {\n          const ref = useRef();\n          useEffect(() => {\n            console.log(ref.current);\n          }, [ref.current]);\n        }",
		[]string{"exhaustiveDepsUnnecessary"},
	},
	{
		"function MyComponent({ activeTab }) {\n          const ref1 = useRef();\n          const ref2 = useRef();\n          useEffect(() => {\n            ref1.current.scrollTop = 0;\n            ref2.current.scrollTop = 0;\n          }, [ref1.current, ref2.current, activeTab]);\n        }",
		[]string{"exhaustiveDepsUnnecessary"},
	},
	{
		"function MyComponent({ activeTab, initY }) {\n          const ref1 = useRef();\n          const ref2 = useRef();\n          const fn = useCallback(() => {\n            ref1.current.scrollTop = initY;\n            ref2.current.scrollTop = initY;\n          }, [ref1.current, ref2.current, activeTab, initY]);\n        }",
		[]string{"exhaustiveDepsUnnecessary"},
	},
	{
		"function MyComponent() {\n          const ref = useRef();\n          useEffect(() => {\n            console.log(ref.current);\n          }, [ref.current, ref]);\n        }",
		[]string{"exhaustiveDepsUnnecessary"},
	},
	{
		"const MyComponent = forwardRef((props, ref) => {\n          useImperativeHandle(ref, () => ({\n            focus() {\n              alert(props.hello);\n            }\n          }), [])\n        });",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent(props) {\n          useEffect(() => {\n            if (props.onChange) {\n              props.onChange();\n            }\n          }, []);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent(props) {\n          useEffect(() => {\n            if (props?.onChange) {\n              props?.onChange();\n            }\n          }, []);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent(props) {\n          useEffect(() => {\n            function play() {\n              props.onPlay();\n            }\n            function pause() {\n              props.onPause();\n            }\n          }, []);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent(props) {\n          useEffect(() => {\n            if (props.foo.onChange) {\n              props.foo.onChange();\n            }\n          }, []);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent(props) {\n          useEffect(() => {\n            props.onChange();\n            if (props.foo.onChange) {\n              props.foo.onChange();\n            }\n          }, []);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent(props) {\n          const [skillsCount] = useState();\n          useEffect(() => {\n            if (skillsCount === 0 && !props.isEditMode) {\n              props.toggleEditMode();\n            }\n          }, [skillsCount, props.isEditMode, props.toggleEditMode]);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent(props) {\n          const [skillsCount] = useState();\n          useEffect(() => {\n            if (skillsCount === 0 && !props.isEditMode) {\n              props.toggleEditMode();\n            }\n          }, []);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent(props) {\n          useEffect(() => {\n            externalCall(props);\n            props.onChange();\n          }, []);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent(props) {\n          useEffect(() => {\n            props.onChange();\n            externalCall(props);\n          }, []);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent() {\n          const local1 = 42;\n          const local2 = '42';\n          const local3 = null;\n          const local4 = {};\n          useEffect(() => {\n            console.log(local1);\n            console.log(local2);\n            console.log(local3);\n            console.log(local4);\n          }, [local1, local3]);\n        }",
		[]string{"exhaustiveDepsMissing"},
	},
	{
		"function MyComponent() {\n          useEffect(() => {\n            window.scrollTo(0, 0);\n          }, [window]);\n        }",
		[]string{"exhaustiveDepsUnnecessary"},
	},
	{
		"import MutableStore from 'store';\n        function MyComponent() {\n          useEffect(() => {\n            console.log(MutableStore.hello);\n          }, [MutableStore.hello]);\n        }",
		[]string{"exhaustiveDepsUnnecessary"},
	},
	{
		"import MutableStore from 'store';\n        let z = {};\n\n        function MyComponent(props) {\n          let x = props.foo;\n          {\n            let y = props.bar;\n            useEffect(() => {\n              console.log(MutableStore.hello.world, props.foo, x, y, z, global.stuff);\n            }, [MutableStore.hello.world, props.foo, x, y, z, global.stuff]);\n          }\n        }",
		[]string{"exhaustiveDepsUnnecessary"},
	},
	{
		"import MutableStore from 'store';\n        let z = {};\n\n        function MyComponent(props) {\n          let x = props.foo;\n          {\n            let y = props.bar;\n            useEffect(() => {\n              // nothing\n            }, [MutableStore.hello.world, props.foo, x, y, z, global.stuff]);\n          }\n        }",
		[]string{"exhaustiveDepsUnnecessary"},
	},
	{
		"import MutableStore from 'store';\n        let z = {};\n\n        function MyComponent(props) {\n          let x = props.foo;\n          {\n            let y = props.bar;\n            const fn = useCallback(() => {\n              // nothing\n            }, [MutableStore.hello.world, props.foo, x, y, z, global.stuff]);\n          }\n        }",
		[]string{"exhaustiveDepsUnnecessary"},
	},
	{
		"import MutableStore from 'store';\n        let z = {};\n\n        function MyComponent(props) {\n          let x = props.foo;\n          {\n            let y = props.bar;\n            const fn = useCallback(() => {\n              // nothing\n            }, [MutableStore?.hello?.world, props.foo, x, y, z, global?.stuff]);\n          }\n        }",
		[]string{"exhaustiveDepsUnnecessary"},
	},
	{
		"function MyComponent(props) {\n          let [, setState] = useState();\n          let [, dispatch] = React.useReducer();\n          let taint = props.foo;\n\n          function handleNext1(value) {\n            let value2 = value * taint;\n            setState(value2);\n            console.log('hello');\n          }\n          const handleNext2 = (value) => {\n            setState(taint(value));\n            console.log('hello');\n          };\n          let handleNext3 = function(value) {\n            setTimeout(() => console.log(taint));\n            dispatch({ type: 'x', value });\n          };\n          useEffect(() => {\n            return Store.subscribe(handleNext1);\n          }, []);\n          useLayoutEffect(() => {\n            return Store.subscribe(handleNext2);\n          }, []);\n          useMemo(() => {\n            return Store.subscribe(handleNext3);\n          }, []);\n        }",
		[]string{"exhaustiveDepsMissing", "exhaustiveDepsMissing", "exhaustiveDepsMissing"},
	},
}
