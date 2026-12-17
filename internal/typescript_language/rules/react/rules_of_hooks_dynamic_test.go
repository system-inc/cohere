package react

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// rulesOfHooksModuleFile is the module the compiler-half rows import from, so a namespace import
// resolves to a real module declared outside the component.
const rulesOfHooksModuleFile = "hooks.ts"

const rulesOfHooksModuleSource = "export function useThing() { return 1; }\n" +
	"export function useOther() { return 2; }\n" +
	"export function useX() { return 3; }\n"

// TestRulesOfHooksDynamicHooks covers the compiler's half: value kinds inside a compiled function.
//
// Every row's verdict was read off babel-plugin-react-compiler 1.0.0 in infer mode, the options Next
// hands it, run over the row's own source. Where this rule's answer differs from upstream's, the row
// says so and says why; those are the gaps `hook_value_kind.go` states.
func TestRulesOfHooksDynamicHooks(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name   string
		source string
		ids    []string
		reason string
	}{
		{
			name: "methodOnALocal",
			source: `function Component() {
  const form = makeForm();
  const valid = form.useIsValid();
  return <div>{valid}</div>;
}`,
			ids:    []string{"rulesOfHooksDynamic"},
			reason: "A Hook-named method on a local object is PotentialHook upstream, which reports it.",
		},
		{
			name: "methodOnAHooksReturn",
			source: `function Component() {
  const form = useForm();
  const valid = form.useIsValid();
  return <div>{valid}</div>;
}`,
			ids:    []string{"rulesOfHooksDynamic"},
			reason: "The shape the design measured in www: a call's result is Local whatever the call was.",
		},
		{
			name: "methodOnAProp",
			source: `function Component(props) {
  const value = props.useValue();
  return <div>{value}</div>;
}`,
			ids:    []string{"rulesOfHooksDynamic"},
			reason: "A parameter is Local, so a Hook-named property on it is PotentialHook.",
		},
		{
			name: "methodDeepInAProp",
			source: `function Component(props) {
  const value = props.form.useValue();
  return <div>{value}</div>;
}`,
			ids:    []string{"rulesOfHooksDynamic"},
			reason: "A plain property of a Local stays Local, so the chain carries it to the Hook name.",
		},
		{
			name: "destructuredHookProp",
			source: `function Component({ useValue }) {
  const value = useValue();
  return <div>{value}</div>;
}`,
			ids:    []string{"rulesOfHooksDynamic"},
			reason: "Upstream's `error.invalid-hook-as-prop`. A Hook-named local is PotentialHook.",
		},
		{
			name: "nestedDestructuredHookProp",
			source: `function Component({ api: { useValue } }) {
  const value = useValue();
  return <div>{value}</div>;
}`,
			ids:    []string{"rulesOfHooksDynamic"},
			reason: "A nested pattern takes apart an unnamed temporary, which is still Local.",
		},
		{
			name: "hookReturnedByAHook",
			source: `function useThing() {
  const useMedia = useVideoPlayer();
  return useMedia();
}`,
			ids:    []string{"rulesOfHooksDynamic"},
			reason: "Upstream's `error.invalid-hook-from-hook-return`.",
		},
		{
			name: "hookParameter",
			source: `function useWrapper(useInner) {
  return useInner();
}`,
			ids:    []string{"rulesOfHooksDynamic"},
			reason: "A Hook-named parameter is PotentialHook like any Hook-named local.",
		},
		{
			name: "hookDeclaredInsideTheComponent",
			source: `function Component() {
  function useInner() {
    return 1;
  }
  const value = useInner();
  return <div>{value}</div>;
}`,
			ids: []string{"rulesOfHooksDynamic"},
			reason: "A function declared in the component is a fresh value each render, and upstream " +
				"reports calling it as a Hook.",
		},
		{
			name: "capitalizedLocal",
			source: `function Component() {
  const Form = useForm();
  const valid = Form.useIsValid();
  return <div>{valid}</div>;
}`,
			ids: []string{"rulesOfHooksDynamic"},
			reason: "ESLint's spelling test calls `Form.useIsValid()` a namespace Hook; resolution says " +
				"`Form` is a local, and upstream reports it.",
		},
		{
			name: "destructuredFromALocal",
			source: `function Component() {
  const api = useApi();
  const { useValue } = api;
  const value = useValue();
  return <div>{value}</div>;
}`,
			ids:    []string{"rulesOfHooksDynamic"},
			reason: "A Hook-named binding out of a Local is PotentialHook.",
		},
		{
			name: "aliasOfAMethodOnALocal",
			source: `function Component() {
  const local = makeThing();
  const read = local.useRead;
  const value = read();
  return <div>{value}</div>;
}`,
			ids: []string{"rulesOfHooksDynamic"},
			reason: "The callee is not named like a Hook at all. Its value is, and upstream follows the " +
				"value through the store.",
		},
		{
			name: "methodOnAHookNamedLocal",
			source: `function Component({ useStore }) {
  const state = useStore.getState();
  return <div>{state}</div>;
}`,
			ids:    []string{"rulesOfHooksDynamic"},
			reason: "Anything read off a PotentialHook is PotentialHook, whatever the property's name.",
		},
		{
			name: "stringKeyIsAPropertyLoad",
			source: `function Component(props) {
  const a = props["useValue"]();
  return <div>{a}</div>;
}`,
			ids:    []string{"rulesOfHooksDynamic"},
			reason: "A string key lowers to the same property load a dot does.",
		},
		{
			name: "castMakesALocalButNonNullDoesNot",
			source: `import * as Hooks from "./hooks";
function Component() {
  const a = (Hooks as any).useThing();
  const b = Hooks!.useOther();
  return <div>{a}{b}</div>;
}`,
			ids: []string{"rulesOfHooksDynamic"},
			reason: "Upstream lowers `as` to a type cast whose result is Local, and lowers `!` to the " +
				"inner expression. One finding, on the cast.",
		},
		{
			name: "reassignedInANestedFunctionOnly",
			source: `import * as Hooks from "./hooks";
function Component(props) {
  let source = props;
  const swap = () => {
    source = Hooks;
  };
  const value = source.useX();
  return <div onClick={swap}>{value}</div>;
}`,
			ids: []string{"rulesOfHooksDynamic"},
			reason: "Upstream's validation never visits a nested function's stores, so the namespace " +
				"assigned in `swap` does not reach the render-time read.",
		},
		{
			name: "compoundAssignmentLeavesALocal",
			source: `import * as Hooks from "./hooks";
function Component(props) {
  let source = props;
  source += Hooks;
  const value = source.useX();
  return <div>{value}</div>;
}`,
			ids:    []string{"rulesOfHooksDynamic"},
			reason: "`+=` stores a number or a string, never the namespace.",
		},
		{
			name: "bindingsThatReachEachOther",
			source: `function Component(props) {
  let a = props;
  let b = a;
  a = b;
  const value = a.useX();
  return <div>{value}</div>;
}`,
			ids:    []string{"rulesOfHooksDynamic"},
			reason: "A cycle through two locals ends at Local instead of looping.",
		},
		{
			name: "numericKeyInsideAProp",
			source: `import * as Hooks from "./hooks";
function Component(props) {
  const a = Hooks[props.key]();
  const b = props.list[0].useItem();
  return <div>{a}{b}</div>;
}`,
			ids: []string{"rulesOfHooksDynamic"},
			reason: "A computed key keeps the namespace Global and is no Hook call; the numeric key " +
				"inside the prop keeps it Local, and its Hook-named property reports.",
		},
		{
			name: "conditionalMethodOnALocal",
			source: `function Component(props) {
  const form = useForm();
  if (props.ready) {
    form.useIsValid();
  }
  return <div />;
}`,
			ids:    []string{"rulesOfHooksConditional"},
			reason: "A dynamic Hook off the render path is the conditional finding upstream, not both.",
		},
		{
			name: "methodOnALoopVariable",
			source: `function Component(props) {
  for (const item of props.items) {
    item.useValue();
  }
  return <div />;
}`,
			ids: []string{"rulesOfHooksLoop"},
			reason: "Upstream reports the conditional sentence for a loop, which the conformance join " +
				"maps this id to.",
		},
		{
			name: "methodInsideATry",
			source: `function Component() {
  const api = useApi();
  try {
    api.useData();
  } catch (error) {}
  return <div />;
}`,
			ids:    []string{"rulesOfHooksConditional"},
			reason: "The `try` arm answers ahead of the graph, as it does for a Hook by name.",
		},
		{
			name: "optionalChains",
			source: `import * as Hooks from "./hooks";
function Component(props) {
  const a = props.store?.useValue();
  const b = props.store.useOther?.();
  const c = useThing?.();
  const d = Hooks.useOther?.();
  return <div>{a}{b}{c}{d}</div>;
}`,
			ids: []string{
				"rulesOfHooksConditional", "rulesOfHooksConditional",
				"rulesOfHooksConditional", "rulesOfHooksConditional",
			},
			reason: "Upstream reads each optional call as conditional, a known Hook's and a dynamic " +
				"one's alike; the graph lays the call out ahead of its own fork.",
		},
		{
			name: "bindingOutOfAKnownHookOffTheRenderPath",
			source: `import { useThing } from "./hooks";
function Component(props) {
  if (props.cond) {
    const { read } = useThing;
    read();
  }
  return <div />;
}`,
			ids: []string{"rulesOfHooksConditional"},
			reason: "Every binding a pattern takes out of a KnownHook is KnownHook, so `read()` is a Hook " +
				"call, and here a conditional one. Upstream reports it so, beside a Hook referenced as " +
				"a value.",
		},
		{
			name: "asyncComponent",
			source: `async function Component(props) {
  const value = props.store.useValue();
  return <div>{value}</div>;
}`,
			ids: []string{"rulesOfHooksAsync"},
			reason: "Upstream reports the dynamic sentence; the async arm answers first here, as it " +
				"does for every Hook in an async component. Both say the call is wrong.",
		},
		{
			name: "namespaceImportsAndReact",
			source: `import * as Hooks from "./hooks";
import * as hooks from "./hooks";
import React from "react";
function Component() {
  const [a] = React.useState(0);
  const b = Hooks.useThing();
  const c = hooks.useThing();
  return <div>{a}{b}{c}</div>;
}`,
			reason: "A namespace import is Global, so its Hook-named property is KnownHook, in either " +
				"casing. Upstream compiles this.",
		},
		{
			name: "methodsNotNamedLikeHooks",
			source: `function Component(props) {
  const name = props.user();
  const other = props.usefulThing();
  const form = useForm();
  form.use();
  return <div>{name}{other}</div>;
}`,
			reason: "`user`, `usefulThing` and bare `use` are not `/^use[A-Z0-9]/`.",
		},
		{
			name: "moduleScopeObject",
			source: `const store = createStore();
function Component() {
  const value = store.useValue();
  return <div>{value}</div>;
}`,
			reason: "A module binding is loaded as a global, so its Hook-named property is KnownHook.",
		},
		{
			name: "runtimeGlobals",
			source: `function Component() {
  const v = window.useValue();
  const w = globalThis.SomeLibrary.useOther();
  return <div>{v}{w}</div>;
}`,
			reason: "A plain property of a Global stays Global.",
		},
		{
			name: "destructuredFromANamespace",
			source: `import * as Hooks from "./hooks";
function Component() {
  const { useThing } = Hooks;
  const value = useThing();
  return <div>{value}</div>;
}`,
			reason: "A Hook-named binding out of a Global is KnownHook. Upstream reports the call as a " +
				"Hook referenced as a value, a family this rule does not port.",
		},
		{
			name: "aliasOfANamespaceHook",
			source: `import * as Hooks from "./hooks";
function Component() {
  const useThing = Hooks.useThing;
  const value = useThing();
  return <div>{value}</div>;
}`,
			reason: "KnownHook joined with the name's PotentialHook is KnownHook. Upstream reports a Hook " +
				"referenced as a value here, never the dynamic sentence.",
		},
		{
			name: "aliasOfAnImportedHook",
			source: `import { useThing } from "./hooks";
function Component() {
  const useLocal = useThing;
  const value = useLocal();
  return <div>{value}</div>;
}`,
			reason: "An imported Hook is KnownHook, and the alias keeps it. Upstream reports only the " +
				"store, as a Hook referenced as a value.",
		},
		{
			name: "nonHookBindingInANestedPattern",
			source: `function Component(props) {
  const { api: { read } } = props;
  const value = read();
  return <div>{value}</div>;
}`,
			reason: "The step into a nested pattern carries no Hook name, so `read` stays Local.",
		},
		{
			name: "eitherBranchMayBeTheNamespace",
			source: `import * as Hooks from "./hooks";
function Component(props) {
  const a = (props.flag ? Hooks : props).useThing();
  const b = (props.other || Hooks).useOther();
  const c = (props.x, Hooks).useX();
  return <div>{a}{b}{c}</div>;
}`,
			reason: "A conditional and a logical join their branches, and Global outranks Local; a " +
				"comma is its last operand. Upstream compiles this.",
		},
		{
			name: "reassignedToTheNamespace",
			source: `import * as Hooks from "./hooks";
function Component(props) {
  let source = props;
  source = Hooks;
  const value = source.useX();
  return <div>{value}</div>;
}`,
			reason: "The assignment in the component's own body makes `source` Global. Upstream compiles this.",
		},
		{
			name: "computedKeyOnTheNamespace",
			source: `import * as Hooks from "./hooks";
function Component(props) {
  const value = Hooks[props.key].useX();
  return <div>{value}</div>;
}`,
			reason: "A computed load keeps the object's kind, Global here, so `.useX` is KnownHook.",
		},
		{
			name: "numericKeyOnAHook",
			source: `function Component(props) {
  const value = useThing();
  if (props.cond) {
    useThing[0]();
  }
  return <div>{value}</div>;
}`,
			reason: "A number key is a property load, and a non-Hook property of a KnownHook is Local, " +
				"so this is no Hook call. Upstream reports only a Hook referenced as a value.",
		},
		{
			name: "componentNestedInACompiledComponent",
			source: `function Outer() {
  const value = useOuter();
  function Inner(props) {
    const v = props.store.useValue();
    return <div>{v}</div>;
  }
  return <Inner store={value} />;
}`,
			reason: "The compiler lowers `Inner` as a nested function of `Outer` and reports the " +
				"nested-function sentence, never the dynamic one. The dynamic half judges the outermost " +
				"compiled function only.",
		},
		{
			name: "notACompiledFunction",
			source: `function helper(form) {
  return form.useIsValid();
}
function Component(props) {
  props.form.useIsValid();
  return null;
}`,
			reason: "Neither function compiles: `helper` is not named as a component, and `Component` " +
				"has neither JSX nor a Hook call by ESLint's spelling. Upstream considers neither.",
		},
		{
			name: "memoCallbackIsAStatedGap",
			source: `const Component = memo((props) => {
  const v = props.store.useValue();
  return <div>{v}</div>;
});`,
			reason: "Upstream compiles a memo callback and reports. The shared gate does not take one " +
				"as a root, so this is quiet: a stated gap, in the safe direction.",
		},
		{
			name: "readAfterReassignmentIsAStatedGap",
			source: `import * as Hooks from "./hooks";
function Component(props) {
  let h = Hooks;
  h = props;
  const v = h.useX();
  return <div>{v}</div>;
}`,
			reason: "Upstream follows the read to `props` and reports. Here `h` holds both values and the " +
				"namespace makes it Global: a stated gap, in the safe direction.",
		},
		{
			name: "unreachable",
			source: `function Component(props) {
  const api = useApi();
  return <div />;
  api.useData();
}`,
			reason: "Upstream drops unreachable code before validating it.",
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(test, RulesOfHooks, map[string]string{
				"Subject.tsx":          testCase.source,
				rulesOfHooksModuleFile: rulesOfHooksModuleSource,
			}, "Subject.tsx")
			if len(testCase.ids) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, testCase.ids...)
		})
	}
}

// TestRulesOfHooksDynamicCoversTheCallee pins where the dynamic finding points: the callee, where
// upstream points it, not the whole call.
func TestRulesOfHooksDynamicCoversTheCallee(test *testing.T) {
	test.Parallel()
	source := "function Component() {\n  const form = useForm();\n  const valid = form.useIsValid(1);\n" +
		"  return <div>{valid}</div>;\n}\n"
	result := rule_testing.RunTyped(test, RulesOfHooks, "Subject.tsx", source)
	if len(result.Diagnostics) != 1 {
		test.Fatalf("expected exactly one finding, got %d: %v", len(result.Diagnostics), result.MessageIds())
	}
	diagnostic := result.Diagnostics[0]
	if diagnostic.Message.Id != "rulesOfHooksDynamic" {
		test.Errorf("expected id %q, got %q", "rulesOfHooksDynamic", diagnostic.Message.Id)
	}
	text := rule_testing.FixtureText(source)
	if reported := text[diagnostic.Range.Pos():diagnostic.Range.End()]; reported != "form.useIsValid" {
		test.Errorf("expected the finding to cover %q, got %q", "form.useIsValid", reported)
	}
}

// TestRulesOfHooksCompilerHalfNeedsACompiledFunction holds the two conformance divergences on the
// compilation gate in place.
//
// Upstream's goldens `error.invalid-conditionally-methodcall-hooklike-property-of-local` and
// `error.invalid-condtionally-call-hooklike-property-of-local` were recorded in the harness's `all`
// mode. Their component has no JSX and no Hook call ESLint would spell as one, so infer mode, the mode
// Next runs, never compiles it: measured, 1.0.0 in infer mode considers no function in either. Adding a
// `return <div />` makes the component compile, and then upstream and this rule both report the
// conditional call. The rows are those two goldens, each without and with the JSX.
func TestRulesOfHooksCompilerHalfNeedsACompiledFunction(test *testing.T) {
	test.Parallel()

	const methodCall = `function Component(props) {
  const local = makeObject();
  if (props.cond) {
    local.useFoo();
  }
`
	const aliasCall = `function Component(props) {
  const local = makeObject();
  if (props.cond) {
    const foo = local.useFoo;
    foo();
  }
`
	cases := []struct {
		name   string
		source string
		ids    []string
	}{
		{name: "methodCallNotCompiled", source: methodCall + "}\n"},
		{
			name:   "methodCallCompiled",
			source: methodCall + "  return <div />;\n}\n",
			ids:    []string{"rulesOfHooksConditional"},
		},
		{name: "aliasCallNotCompiled", source: aliasCall + "}\n"},
		{
			name:   "aliasCallCompiled",
			source: aliasCall + "  return <div />;\n}\n",
			ids:    []string{"rulesOfHooksConditional"},
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(test, RulesOfHooks, "Subject.tsx", testCase.source)
			if len(testCase.ids) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, testCase.ids...)
		})
	}
}
