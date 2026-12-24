package react

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// TestImmutabilityFires covers every input measured to report under React's own rule.
//
// Every expectation in this file and in TestImmutabilityStaysSilent was produced by running
// `eslint-plugin-react-hooks` 7.1.1 through the ESLint Linter API on the exact source below, not by
// reading either implementation. That matters more than usual for this rule: three separate
// hypotheses formed from reading were wrong, and each would have shipped as a confident fixture.
// They are recorded at their cases.
func TestImmutabilityFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name     string
		source   string
		messages []string
	}{
		{
			name: "f_context",
			source: `import {useContext} from 'react';
function Component(props) {
  const c = useContext(MyContext);
  c.a = 1;
  return <div />;
}
`,
			messages: []string{"immutableValue"},
		},
		{
			name: "f_global",
			source: `const g = {a:0};
function Component(props) {
  g.a = 1;
  return <div />;
}
`,
			messages: []string{"immutableValue"},
		},
		{
			name: "f_hook_arg",
			source: `function Component(props) {
  const o = {a:0};
  useThing(o);
  o.a = 1;
  return <div />;
}
`,
			messages: []string{"immutableValue"},
		},
		{
			// The control for `s_ref_by_name_is_exempt`: the identical shape with a binding name the
			// ref regex rejects. Without this the exemption fixture would pass even if the rule went
			// silent on everything, which is the failure mode a lone clean case cannot see.
			name: "f_non_ref_name_current_write",
			source: `function Component(props) {
  const thing = props.thing;
  useThing(thing);
  thing.current = 1;
  return <div />;
}
`,
			messages: []string{"immutableValue"},
		},
		{
			name: "f_hook_arg_alias",
			source: `function Component(props) {
  const o = {a:0};
  const alias = o;
  useThing(alias);
  o.a = 1;
  return <div />;
}
`,
			messages: []string{"immutableValue"},
		},
		{
			name: "f_hook_return",
			source: `function Component(props) {
  const h = useThing();
  h.a = 1;
  return <div />;
}
`,
			messages: []string{"immutableValue"},
		},
		{
			name: "f_hook_two_params",
			source: `function useThing(a, b) {
  useOther();
  a.test = 1;
  return a;
}
`,
			messages: []string{"immutableValue"},
		},
		{
			name: "f_jsx_captured",
			source: `function Component(props) {
  const o = {a:0};
  const el = <Foo x={o} />;
  o.a = 1;
  return el;
}
`,
			messages: []string{"immutableValue"},
		},
		{
			name: "f_mutate_in_callback",
			source: `function Component(props) {
  const cb = () => { props.a = 1; };
  return <div onClick={cb} />;
}
`,
			messages: []string{"immutableValue"},
		},
		{
			name: "f_namespaced_hook_arg",
			source: `function Component(props) {
  const o = {a:0};
  React.useThing(o);
  o.a = 1;
  return <div />;
}
`,
			messages: []string{"immutableValue"},
		},
		{
			name: "f_phi_maybe_frozen",
			source: `function Component(props) {
  const h = useThing();
  let x;
  if (props.c) { x = h; } else { x = {}; }
  x.q = 1;
  return <div />;
}
`,
			messages: []string{"immutableValue"},
		},
		{
			name: "f_props_bag",
			source: `function Component(props) {
  props.a = 1;
  return <div />;
}
`,
			messages: []string{"immutableValue"},
		},
		{
			name: "f_props_compound",
			source: `function Component(props) {
  props.count += 1;
  return <div />;
}
`,
			messages: []string{"immutableValue"},
		},
		{
			name: "f_props_computed",
			source: `function Component(props) {
  props['a'] = 1;
  return <div />;
}
`,
			messages: []string{"immutableValue"},
		},
		{
			name: "f_props_delete",
			source: `function Component(props) {
  delete props.a;
  return <div />;
}
`,
			messages: []string{"immutableValue"},
		},
		{
			name: "f_props_destructured",
			source: `function Component({model}) {
  model.value = 1;
  return <div>{model.value}</div>;
}
`,
			messages: []string{"immutableValue"},
		},
		{
			name: "f_props_increment",
			source: `function Component(props) {
  props.count++;
  return <div />;
}
`,
			messages: []string{"immutableValue"},
		},
		{
			name: "f_props_load_then",
			source: `function Component(props) {
  const x = props.a;
  x.q = 1;
  return <div />;
}
`,
			messages: []string{"immutableValue"},
		},
		{
			name: "f_props_member",
			source: `function Component(props) {
  props.a.q = 1;
  return <div />;
}
`,
			messages: []string{"immutableValue"},
		},
		{
			name: "f_reassign_async",
			source: `function Component(props) {
  let local = 0;
  const cb = async () => { local = 1; };
  return <div onClick={cb} />;
}
`,
			messages: []string{"reassignedInAsyncFunction", "knownMutableFunction"},
		},
		{
			name: "f_reassign_render",
			source: `function Component(props) {
  let local = 0;
  const cb = () => { local = 1; };
  return <div onClick={cb} />;
}
`,
			messages: []string{"reassignedAfterRender", "knownMutableFunction"},
		},
		{
			name: "f_reducer",
			source: `import {useReducer} from 'react';
function Component(props) {
  const [s, d] = useReducer(r, {a:0});
  s.a = 1;
  return <div />;
}
`,
			messages: []string{"immutableValue"},
		},
		{
			name: "f_state",
			source: `import {useState} from 'react';
function Component(props) {
  const [s, setS] = useState({a:0});
  s.a = 1;
  return <div />;
}
`,
			messages: []string{"immutableValue"},
		},
		{
			name: "f_useEffect_callback_captures",
			source: `function Component(props) {
  const o = {a:0};
  useEffect(() => { read(o); }, []);
  o.a = 1;
  return <div />;
}
`,
			messages: []string{"immutableValue"},
		},
		// A frozen value reached through an alias inside a callback (#n6p74sr). The direct write,
		// `props.x = 1` in a callback, always reported; a local bound to the prop, a cast of it, a
		// local bound to one of its members, and a local bound to state each lost the value until
		// the closure walk followed `StoreLocal` and `TypeCastExpression` as upstream's `Assign`
		// effects do. All five measured reporting on React 7.1.1, against
		// `s_local_object_aliased_inside_a_callback`, the same alias on a value the closure owns.
		{
			name:     "f_prop_aliased_inside_a_callback",
			source:   "function Component(props: any) {\n  const f = () => {\n    const p = props;\n    p.x = 1;\n  };\n  return <div onClick={f} />;\n}\n",
			messages: []string{"immutableValue"},
		},
		{
			name:     "f_prop_cast_inside_a_callback",
			source:   "function Component(props: any) {\n  const f = () => {\n    (props as any).x = 1;\n  };\n  return <div onClick={f} />;\n}\n",
			messages: []string{"immutableValue"},
		},
		{
			name:     "f_prop_cast_into_an_alias_inside_a_callback",
			source:   "function Component(props: any) {\n  const f = () => {\n    const p = props as any;\n    p.x = 1;\n  };\n  return <div onClick={f} />;\n}\n",
			messages: []string{"immutableValue"},
		},
		{
			name:     "f_prop_member_aliased_inside_a_callback",
			source:   "function Component(props: any) {\n  const f = () => {\n    const inner = props.a;\n    inner.x = 1;\n  };\n  return <div onClick={f} />;\n}\n",
			messages: []string{"immutableValue"},
		},
		{
			name:     "f_state_aliased_inside_a_callback",
			source:   "import {useState} from 'react';\nfunction Component() {\n  const [state] = useState({x: 0});\n  const f = () => {\n    const t = state;\n    t.x = 1;\n  };\n  return <div onClick={f} />;\n}\n",
			messages: []string{"immutableValue"},
		},
		{
			name: "f_useMemo_dependency_array",
			source: `function Component(props) {
  const o = {a:0};
  useMemo(() => 1, [o]);
  o.a = 1;
  return <div />;
}
`,
			messages: []string{"immutableValue"},
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(test, Immutability, "component.tsx", testCase.source)
			rule_testing.ExpectFindings(test, result, testCase.messages...)
		})
	}
}

// TestImmutabilityStaysSilent covers every input measured clean under React's own rule.
//
// The ordering pairs here are the rule's whole reason for existing: `s_before_hook` and
// `s_before_jsx` mutate exactly the value that `f_hook_arg` and `f_jsx_captured` mutate, and differ
// only in whether the mutation comes before or after the freeze. A rule keyed on where a value came
// from rather than on what has happened to it passes the fires table and fails both of these.
func TestImmutabilityStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name   string
		source string
	}{
		{
			// The effect-cleanup idiom, which is the most common shape in any React codebase and which
			// the ownership check exists for. `cancelled` is declared inside the effect callback, so the
			// closure that writes it writes a binding the effect owns rather than one the render owns,
			// and no render outlives it. Measured clean under React against a control that reports twice.
			//
			// Added for a surviving mutant: forcing the ownership test always-true left every fixture
			// green, because nothing in the imported set declares a variable inside a callback and writes
			// it from a deeper one. It was dozens of findings on one of our repositories.
			// A ref reached by name rather than by type, which is the half of the ref exemption a
			// fixture can actually see. `rule_testing`'s tsconfig sets `types: []` and resolves no
			// `node_modules`, so `@types/react` never resolves here and the checker half of that
			// exemption is unreachable through this harness at all; it is pinned by the dry run instead,
			// where it removed hundreds of findings. Measured clean under React against
			// `f_non_ref_name_current_write`, which is the same shape with a name the ref regex rejects.
			name: "s_ref_by_name_is_exempt",
			source: `function Component(props) {
  const ref = props.ref;
  useThing(ref);
  ref.current = 1;
  return <div />;
}
`,
		},
		{
			name: "s_effect_cleanup_declares_its_own_local",
			source: `function Component(props) {
  useEffect(() => {
    let cancelled = false;
    void go();
    return function() { cancelled = true; };
  }, []);
  return <div />;
}
`,
		},
		{
			// The other half of that pair: a variable declared inside a callback and written from a
			// branch of the same callback. Also clean under React.
			name: "s_callback_declares_and_writes_its_own_local",
			source: `function Component(props) {
  const cb = () => { let v; if (props.c) { v = 1; } else { v = 2; } return v; };
  return <div onClick={cb} />;
}
`,
		},
		{
			name: "s_array_push_local",
			source: `function Component(props) {
  const items = [];
  items.push(1);
  return <div>{items.length}</div>;
}
`,
		},
		{
			name: "s_before_hook",
			source: `function Component(props) {
  const o = {a:0};
  o.a = 1;
  useThing(o);
  return <div />;
}
`,
		},
		{
			name: "s_before_jsx",
			source: `function Component(props) {
  const o = {a:0};
  o.a = 1;
  return <Foo x={o} />;
}
`,
		},
		{
			name: "s_computed_var_key",
			source: `function Component(props, k) {
  props[k] = 1;
  return <div />;
}
`,
		},
		{
			name: "s_local_mutate",
			source: `function Component(props) {
  const o = {a:0};
  o.a = 1;
  return <div>{o.a}</div>;
}
`,
		},
		{
			name: "s_lowercase",
			source: `function helper(props) {
  useThing();
  props.a = 1;
  return props;
}
`,
		},
		{
			name: "s_method_push",
			source: `function Component(props) {
  props.list.push(1);
  return <div />;
}
`,
		},
		{
			name: "s_no_gate",
			source: `function Component(props) {
  props.a = 1;
  return null;
}
`,
		},
		{
			name: "s_object_assign",
			source: `function Component(props) {
  Object.assign(props, {a:1});
  return <div />;
}
`,
		},
		{
			name: "s_phi_both_mutable",
			source: `function Component(props) {
  let x;
  if (props.c) { x = {a:1}; } else { x = {}; }
  x.q = 1;
  return <div />;
}
`,
		},
		{
			name: "s_phi_global_mutable",
			source: `const g = {};
function Component(props) {
  let x;
  if (props.c) { x = g; } else { x = {}; }
  x.q = 1;
  return <div />;
}
`,
		},
		{
			name: "s_plain_call",
			source: `function Component(props) {
  const o = {a:0};
  doThing(o);
  o.a = 1;
  return <div />;
}
`,
		},
		{
			name: "s_primitive",
			source: `function Component(props) {
  let x = 3;
  x.q = 1;
  return <div />;
}
`,
		},
		{
			name: "s_three_params",
			source: `function Component(a, b, c) {
  a.q = 1;
  return <div />;
}
`,
		},
		{
			name: "s_two_params",
			source: `function Component(props, cond) {
  props.a = 1;
  return <div />;
}
`,
		},
		{
			name: "s_useEffect_dependency_array",
			source: `function Component(props) {
  const o = {a:0};
  useEffect(() => {}, [o]);
  o.a = 1;
  return <div />;
}
`,
		},
		{
			// The twin of the aliased-prop fires cases: the same alias inside a callback, on an object
			// the callback created, so nothing frozen is reached (#n6p74sr).
			name:   "s_local_object_aliased_inside_a_callback",
			source: "function Component() {\n  const f = () => {\n    const o = {x: 0};\n    const p = o;\n    p.x = 1;\n  };\n  return <div onClick={f} />;\n}\n",
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(test, Immutability, "component.tsx", testCase.source)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// TestImmutabilitySpans asserts where each finding points, which no message-id fixture can see.
//
// The expectations are React's own spans, read off the executable's rendered underline for the same
// source, and the first draft of this test guessed all six of them wrong in the same direction. The
// guess was that a write underlines the assignment; React underlines the object being mutated, so
// `props.a = 1` underlines `props` and `props.a.q = 1` underlines `props.a`. Every one of those six
// was green under `ExpectFindings`, which is exactly the failure this step exists to catch.
func TestImmutabilitySpans(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name     string
		source   string
		expected []string
	}{
		{
			name:     "a bag write underlines the assignment",
			source:   "function Component(props) {\n  props.a = 1;\n  return <div />;\n}\n",
			expected: []string{"props"},
		},
		{
			name:     "a member write underlines the whole assignment",
			source:   "function Component(props) {\n  props.a.q = 1;\n  return <div />;\n}\n",
			expected: []string{"props.a"},
		},
		{
			name:     "a delete underlines the delete expression",
			source:   "function Component(props) {\n  delete props.a;\n  return <div />;\n}\n",
			expected: []string{"props"},
		},
		{
			name:     "a state write underlines the assignment",
			source:   "import {useState} from 'react';\nfunction Component() {\n  const [s] = useState({a: 0});\n  s.a = 1;\n  return <div />;\n}\n",
			expected: []string{"s"},
		},
		{
			name:     "a write after a hook freeze underlines the write, not the hook call",
			source:   "function Component() {\n  const o = {a: 0};\n  useThing(o);\n  o.a = 1;\n  return <div />;\n}\n",
			expected: []string{"o"},
		},
		{
			name:   "a reassigning callback reports at the write and at the handover",
			source: "function Component() {\n  let local = 0;\n  const cb = () => { local = 1; };\n  return <div onClick={cb} />;\n}\n",
			// The first finding is the reassignment itself; the second is the JSX element that hands
			// the callback to React. React underlines `cb` for the second one and this rule
			// underlines the element, which is a narrower-to-wider divergence recorded here rather
			// than silently matched. See the rule's report.
			expected: []string{"local", "<div onClick={cb} />"},
		},
		{
			// React underlines the alias written, not the prop it holds (#n6p74sr).
			name:     "a write through an alias inside a callback underlines the alias",
			source:   "function Component(props: any) {\n  const f = () => {\n    const p = props;\n    p.x = 1;\n  };\n  return <div onClick={f} />;\n}\n",
			expected: []string{"p"},
		},
		{
			// Through a cast React underlines the cast, parentheses excluded, during render as well.
			name:     "a write through a cast during render underlines the cast",
			source:   "function Component(props: any) {\n  (props as any).x = 1;\n  return <div />;\n}\n",
			expected: []string{"props as any"},
		},
		{
			name:     "a write through a cast inside a callback underlines the cast",
			source:   "function Component(props: any) {\n  const f = () => {\n    (props as any).x = 1;\n  };\n  return <div onClick={f} />;\n}\n",
			expected: []string{"props as any"},
		},
		{
			name:     "a write inside a callback reports inside the callback",
			source:   "function Component(props) {\n  const cb = () => { props.a = 1; };\n  return <div onClick={cb} />;\n}\n",
			expected: []string{"props"},
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(test, Immutability, "component.tsx", testCase.source)
			if len(result.Diagnostics) != len(testCase.expected) {
				test.Fatalf("expected %d findings, got %d", len(testCase.expected), len(result.Diagnostics))
			}
			// The harness writes `strings.TrimSpace(contents)+"\n"`, so the file on disk is offset
			// from the Go literal above whenever the literal has leading whitespace. These literals
			// have none, so slicing the literal is safe; the transformation is applied anyway so a
			// later edit that adds a leading newline cannot silently shift every span by one.
			written := strings.TrimSpace(testCase.source) + "\n"
			for index, diagnostic := range result.Diagnostics {
				got := written[diagnostic.Range.Pos():diagnostic.Range.End()]
				if got != testCase.expected[index] {
					test.Errorf("finding %d: expected span %q, got %q", index, testCase.expected[index], got)
				}
			}
		})
	}
}

// TestImmutabilityMessagesAreDistinct pins the four message ids and their descriptions.
//
// Asserted against literal strings typed here rather than against the rule's own constants: the
// brief records a porter whose message-id mutant and message-text mutant both survived a test
// written the other way, because equality against the constant moves with the constant.
func TestImmutabilityMessagesAreDistinct(test *testing.T) {
	test.Parallel()

	source := "function Component(props) {\n  props.a = 1;\n  return <div />;\n}\n"
	result := rule_testing.RunTyped(test, Immutability, "component.tsx", source)
	if len(result.Diagnostics) != 1 {
		test.Fatalf("expected 1 finding, got %d", len(result.Diagnostics))
	}
	if got := result.Diagnostics[0].Message.Id; got != "immutableValue" {
		test.Errorf("expected id %q, got %q", "immutableValue", got)
	}
	wantPrefix := "This value is a prop or a hook argument, so it belongs to the caller."
	if got := result.Diagnostics[0].Message.Description; !strings.HasPrefix(got, wantPrefix) {
		test.Errorf("expected description to begin %q, got %q", wantPrefix, got)
	}
}

// TestImmutabilityReasonSelectsTheMessage is the split this rule is most likely to get wrong.
//
// The lattice kind decides whether to report; the reason set decides what the finding says. One
// verdict has ten different explanations and a reader who conflates the two ships a rule that is
// right about every verdict and wrong about every sentence. Each expectation is React's own wording
// for the same input, matched on the distinguishing clause rather than on the whole sentence.
func TestImmutabilityReasonSelectsTheMessage(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name   string
		source string
		clause string
	}{
		{"props", "function Component(props) {\n  props.a = 1;\n  return <div />;\n}\n", "prop or a hook argument"},
		{
			"state",
			"import {useState} from 'react';\nfunction Component() {\n  const [s] = useState({});\n  s.a = 1;\n  return <div />;\n}\n",
			"came from `useState`",
		},
		{
			"reducer",
			"import {useReducer} from 'react';\nfunction Component() {\n  const [s, d] = useReducer(r, {});\n  s.a = 1;\n  return <div />;\n}\n",
			"came from `useReducer`",
		},
		{
			"context",
			"import {useContext} from 'react';\nfunction Component() {\n  const c = useContext(C);\n  c.a = 1;\n  return <div />;\n}\n",
			"came from `useContext`",
		},
		{
			"hook return",
			"function Component() {\n  const h = useThing();\n  h.a = 1;\n  return <div />;\n}\n",
			"came from a hook",
		},
		{
			"hook argument",
			"function Component() {\n  const o = {};\n  useThing(o);\n  o.a = 1;\n  return <div />;\n}\n",
			"already passed to a hook",
		},
		{
			"global",
			"const g = {};\nfunction Component() {\n  g.a = 1;\n  return <div />;\n}\n",
			"declared outside the component",
		},
		{
			"jsx captured",
			"function Component() {\n  const o = {};\n  const el = <Foo x={o} />;\n  o.a = 1;\n  return el;\n}\n",
			"already used in JSX",
		},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(test, Immutability, "component.tsx", testCase.source)
			if len(result.Diagnostics) != 1 {
				test.Fatalf("expected 1 finding, got %d", len(result.Diagnostics))
			}
			if got := result.Diagnostics[0].Message.Description; !strings.Contains(got, testCase.clause) {
				test.Errorf("expected description to contain %q, got %q", testCase.clause, got)
			}
		})
	}
}

// TestImmutabilityConvergenceEqualityIgnoresReasons pins the fixpoint's termination test.
//
// The reason set only ever grows, so a convergence test comparing whole abstract values would see a
// reason bit arriving at a value whose kind is already final and call it movement, on every round,
// until the bound ran out. `immutabilityMergeValues` merges both halves; only the kind is allowed to
// vote on termination, and this asserts that directly rather than through a fixture, because a
// fixture can only observe the symptom as slowness.
func TestImmutabilityConvergenceEqualityIgnoresReasons(test *testing.T) {
	test.Parallel()

	first := immutabilityAbstractValue{Kind: immutabilityFrozen, Reasons: immutabilityReasonState}
	second := immutabilityAbstractValue{Kind: immutabilityFrozen, Reasons: immutabilityReasonJsxCaptured}
	merged := immutabilityMergeValues(first, second)
	if merged.Kind != first.Kind {
		test.Fatalf("merging two frozen values moved the kind to %v", merged.Kind)
	}
	if merged == first {
		test.Fatal("the merged value is identical to the first, so this test cannot see the hazard")
	}
	if merged.Reasons != (immutabilityReasonState | immutabilityReasonJsxCaptured) {
		test.Errorf("expected both reasons to survive the merge, got %b", merged.Reasons)
	}
}

// TestImmutabilityJoinIsNotAnOrdering pins the third element.
//
// `internal/utilities/hir/high_level_intermediate_representation.go` carries a warning addressed to this rule: a
// dataflow pass whose join is "take the larger constant" is self-consistent, passes its own tests, and is wrong,
// because `Frozen` joined with `Mutable` is `MaybeFrozen`, an element that is neither operand. Every row
// here was measured against React's executable with the compilation gate held constant.
func TestImmutabilityJoinIsNotAnOrdering(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name        string
		left, right immutabilityValueKind
		expected    immutabilityValueKind
	}{
		{"frozen with mutable is a third element", immutabilityFrozen, immutabilityMutable, immutabilityMaybeFrozen},
		{"the join is commutative", immutabilityMutable, immutabilityFrozen, immutabilityMaybeFrozen},
		{"mutable with mutable stays mutable", immutabilityMutable, immutabilityMutable, immutabilityMutable},
		{"frozen with frozen stays frozen", immutabilityFrozen, immutabilityFrozen, immutabilityFrozen},
		{"frozen with primitive is frozen", immutabilityFrozen, immutabilityPrimitive, immutabilityFrozen},
		{
			"a global joined with a mutable is NOT absorbing",
			immutabilityGlobal,
			immutabilityMutable,
			immutabilityMutable,
		},
		{"frozen with context is maybe frozen", immutabilityFrozen, immutabilityContext, immutabilityMaybeFrozen},
		{"maybe frozen absorbs everything", immutabilityMaybeFrozen, immutabilityPrimitive, immutabilityMaybeFrozen},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			if got := immutabilityMergeKinds(testCase.left, testCase.right); got != testCase.expected {
				test.Errorf("expected %v, got %v", testCase.expected, got)
			}
		})
	}

	// A maybe-frozen value must report. The scoping measurement for this rule described the gate as
	// an equality against Frozen, and a rule built from that reading is silent on every joined
	// value while passing every straight-line fixture.
	if immutabilityMutate(immutabilityMaybeFrozen) != immutabilityMutationFrozen {
		test.Error("a maybe-frozen value must report on mutation")
	}
	if immutabilityMutate(immutabilityGlobal) != immutabilityMutationGlobal {
		test.Error("a global must report on mutation")
	}
	if immutabilityMutate(immutabilityPrimitive) != immutabilityMutationNone {
		test.Error("writing through a primitive is silent")
	}
}

// TestImmutabilityRequiresTheTypedHarness fails loudly if the rule stops declaring the checker.
//
// The plain harness hands a rule a nil checker. This rule guards, so it goes completely silent
// rather than panicking, which is the more dangerous of the two failure modes: every silent fixture
// would pass vacuously.
func TestImmutabilityRequiresTheTypedHarness(test *testing.T) {
	test.Parallel()

	source := "function Component(props) {\n  props.a = 1;\n  return <div />;\n}\n"
	if result := rule_testing.RunTyped(test, Immutability, "component.tsx", source); len(result.Diagnostics) == 0 {
		test.Fatal("the typed harness reported nothing, so this test cannot see a regression")
	}
	if result := rule_testing.Run(test, Immutability, "component.tsx", source); len(result.Diagnostics) != 0 {
		test.Errorf("expected silence without a checker, got %d findings", len(result.Diagnostics))
	}
}

// TestImmutabilityAnalyzesANestedComponentAsItsOwnUnit is TanStack Query's test shape: a component
// declared inside a test callback (#zx5xvtg item 8). React Compiler compiles such a component as a
// unit of its own and resolves the test's variables as it resolves module-level ones, so writing
// them from a handler, from an effect, or from a memoized callback raises no immutability error.
// Measured on the compiler bundled in eslint-plugin-react-hooks 7.1.1, run without the plugin's file
// gate: it compiles the nested `Page` and reports nothing on the first source (the `++` is its Todo,
// not an error this rule names). cohere used to analyze `Page` as a function nested in the test
// callback and report all three writes, twice each.
//
// The control is the component writing its own local after render, which the compiler reports at
// the same line nested or not, so the nested component is still analyzed, as itself.
func TestImmutabilityAnalyzesANestedComponentAsItsOwnUnit(test *testing.T) {
	test.Parallel()

	testVariables := `import {useEffect, useCallback} from 'react';
declare function it(name: string, body: () => void): void;
it('counts', () => {
  let isRefetch = false;
  let result: unknown = null;
  let selectCalled = 0;
  function Page() {
    useEffect(() => {
      result = 1;
    });
    const select = useCallback((x: number) => {
      selectCalled++;
      return x;
    }, []);
    return <button onClick={() => { isRefetch = true; }}>{select(1)}</button>;
  }
  return [Page, isRefetch, result, selectCalled];
});
`
	rule_testing.ExpectClean(test, rule_testing.RunTyped(test, Immutability, "component.tsx", testVariables))

	nested := rule_testing.RunTyped(
		test,
		Immutability,
		"component.tsx",
		`declare function it(name: string, body: () => void): void;
it('own local', () => {
  function Page() {
    let local = 0;
    return <button onClick={() => { local = 1; }}>{local}</button>;
  }
  return Page;
});
`,
	)
	topLevel := rule_testing.RunTyped(test, Immutability, "component.tsx", `export function Page() {
  let local = 0;
  return <button onClick={() => { local = 1; }}>{local}</button>;
}
`)
	if len(topLevel.Diagnostics) == 0 {
		test.Fatal("the top-level control reports nothing, so the comparison proves nothing")
	}
	rule_testing.ExpectFindings(test, nested, topLevel.MessageIds()...)
}

// TestImmutabilityExemptsARefReachedThroughAnAliasInACallback pins the ref exemption on the paths the
// closure walk follows since it learned aliases and casts (#n6p74sr).
//
// Upstream types a ref, and anything read off one, as mutable, and the type crosses an alias and a
// cast. Every source below is silent on React 7.1.1, measured on the exact string with `'react'` for
// `"./react"`, while the same shapes on a prop report in TestImmutabilityFires. These run against the
// React stub, because the ref is recognized by its type and the plain harness has none: there even
// `ref.current = 1` in a callback reports, which is the harness rather than the rule.
func TestImmutabilityExemptsARefReachedThroughAnAliasInACallback(test *testing.T) {
	test.Parallel()

	writes := []struct {
		name  string
		write string
	}{
		{name: "the ref written directly", write: "    ref.current = 1;\n"},
		{name: "the ref aliased", write: "    const r = ref;\n    r.current = 1;\n"},
		{name: "the ref cast into an alias", write: "    const r = ref as any;\n    r.current = 1;\n"},
		{name: "the ref cast at the write", write: "    (ref as any).current = 1;\n"},
		{name: "a member of current, aliased", write: "    const r = ref.current;\n    r.x = 1;\n"},
		{name: "a member of current, cast at the write", write: "    (ref.current as any).x = 1;\n"},
		{name: "a member of current, cast into an alias", write: "    const r = ref.current as any;\n    r.x = 1;\n"},
		{
			name:  "a member of current read off an alias",
			write: "    const r = ref;\n    const c = r.current;\n    c.x = 1;\n",
		},
	}
	for _, testCase := range writes {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			source := "import {useRef} from \"./react\";\n" +
				"function Component() {\n  const ref = useRef<any>({x: 0});\n  const f = () => {\n" +
				testCase.write + "  };\n  return <div onClick={f} />;\n}\n"
			result := rule_testing.RunTypedFiles(test, Immutability, map[string]string{
				"react.d.ts":    reactStub,
				"component.tsx": source,
			}, "component.tsx")
			rule_testing.ExpectClean(test, result)
		})
	}
}
