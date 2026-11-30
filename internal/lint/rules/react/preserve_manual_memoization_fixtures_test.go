package react

// The fixtures below are upstream's own, copied byte for byte out of the vendored React Compiler
// corpus at `internal/react_conformance/testdata/fixtures`. Each records the path it came from, and
// `TestFixturesMatchTheVendoredCorpus` diffs the copy against the original rather than leaving the
// transcription to be trusted.
//
// Which of them report, and where, was established by driving React's own
// `react-hooks/preserve-manual-memoization` through the ESLint Linter interface over every file in
// that corpus: 395 files scanned, 11 reporting, 13 findings total. The clean cases are drawn from
// the 66 programs that use manual memoization and that upstream compiles without reporting this
// rule, which is the population a false positive would land in.
//
// Two of the reporting fixtures hold a template literal, so they are interpreted string literals
// rather than raw ones. Go has no raw literal that can contain a backtick, and rewriting the
// fixture to avoid one would make it no longer upstream's.

// reassignedContextCapture is `new-mutability/error.invalid-useCallback-captures-reassigned-context.js`.
//
// Both conditions in one program. Upstream reports 11:26 on the callback and 11:38 on the
// dependency identifier, which is the fixture proving the two anchors differ.
const reassignedContextCapture = `// @validatePreserveExistingMemoizationGuarantees @enableNewMutationAliasingModel @enablePreserveExistingMemoizationGuarantees:false
import {useCallback} from 'react';
import {makeArray} from 'shared-runtime';

// This case is already unsound in source, so we can safely bailout
function Foo(props) {
  let x = [];
  x.push(props);

  // makeArray() is captured, but depsList contains [props]
  const cb = useCallback(() => [x], [x]);

  x = makeArray();

  return cb;
}
export const FIXTURE_ENTRYPOINT = {
  fn: Foo,
  params: [{}],
};
`

// hoistOptionalMemberWithConditionalOptional is `error.hoist-optional-member-expression-with-conditional-optional.js`.
//
// The inferred-against-written dependency comparison. Upstream anchors on the callback at
// 4:24; this rule anchors on the dependency it could not match, the span divergence recorded
// in the rule's doc comment.
const hoistOptionalMemberWithConditionalOptional = `// @validatePreserveExistingMemoizationGuarantees @enableOptionalDependencies
import {ValidateMemoization} from 'shared-runtime';
function Component(props) {
  const data = useMemo(() => {
    const x = [];
    x.push(props?.items);
    if (props.cond) {
      x.push(props?.items);
    }
    return x;
  }, [props?.items, props.cond]);
  return (
    <ValidateMemoization inputs={[props?.items, props.cond]} output={data} />
  );
}
`

// optionalMemberDependencyNonOptionalInBody is
// `error.invalid-optional-member-expression-as-memo-dep-non-optional-in-body.js`.
//
// An optional member expression written as a dependency and read non-optionally in the body.
const optionalMemberDependencyNonOptionalInBody = `// @validatePreserveExistingMemoizationGuarantees
function Component(props) {
  const data = useMemo(() => {
    // actual code is non-optional
    return props.items.edges.nodes ?? [];
    // deps are optional
  }, [props.items?.edges?.nodes]);
  return <Foo data={data} />;
}
`

// useMemoOverlappingScopes is
// `preserve-memo-validation/error.false-positive-useMemo-overlap-scopes.ts`.
//
// Overlapping reactive scopes; upstream anchors at 23:10 on the dependency identifier.
const useMemoOverlappingScopes = "// @validatePreserveExistingMemoizationGuarantees:true\nimport {useMemo} from 'react';\nimport {arrayPush} from 'shared-runtime';\n\n/**\n * Repro showing differences between mutable ranges and scope ranges.\n *\n * For useMemo dependency `x`:\n * - mutable range ends after the `arrayPush(x, b)` instruction\n * - scope range is extended due to MergeOverlappingScopes\n *\n * Since manual memo deps are guaranteed to be named (guaranteeing valid\n * codegen), it's correct to take a dependency on a dep *before* the end\n * of its scope (but after its mutable range ends).\n */\n\nfunction useFoo(a, b) {\n  const x = [];\n  const y = [];\n  arrayPush(x, b);\n  const result = useMemo(() => {\n    return [Math.max(x[1], a)];\n  }, [a, x]);\n  arrayPush(y, 3);\n  return {result, y};\n}\n\nexport const FIXTURE_ENTRYPOINT = {\n  fn: useFoo,\n  params: [1, 2],\n};\n"

// mixedOptionalNonOptionalPropertyChain is
// `error.todo-preserve-memo-deps-mixed-optional-nonoptional-property-chain.js`.
//
// A dependency chain written with mixed optional and non-optional links. Upstream
// reports it at 7:26, on the memo callback.
const mixedOptionalNonOptionalPropertyChain = "// @enablePreserveExistingMemoizationGuarantees @validatePreserveExistingMemoizationGuarantees @enableOptionalDependencies\n\nimport {useMemo} from 'react';\nimport {identity, ValidateMemoization} from 'shared-runtime';\n\nfunction Component({x}) {\n  const object = useMemo(() => {\n    return identity({\n      callback: () => {\n        // This is a bug in our dependency inference: we stop capturing dependencies\n        // after x.a.b?.c. But what this dependency is telling us is that if `x.a.b`\n        // was non-nullish, then we can access `.c.d?.e`. Thus we should take the\n        // full property chain, exactly as-is with optionals/non-optionals, as a\n        // dependency\n        return identity(x.a.b?.c.d?.e);\n      },\n    });\n  }, [x.a.b?.c.d?.e]);\n  const result = useMemo(() => {\n    return [object.callback()];\n  }, [object]);\n  return <Inner x={x} result={result} />;\n}\n\nfunction Inner({x, result}) {\n  'use no memo';\n  return <ValidateMemoization inputs={[x.y.z]} output={result} />;\n}\n\nexport const FIXTURE_ENTRYPOINT = {\n  fn: Component,\n  params: [{x: {y: {z: 42}}}],\n  sequentialRenders: [\n    {x: {y: {z: 42}}},\n    {x: {y: {z: 42}}},\n    {x: {y: {z: 3.14}}},\n    {x: {y: {z: 42}}},\n    {x: {y: {z: 3.14}}},\n    {x: {y: {z: 42}}},\n  ],\n};\n"

// preserveManualMemoizationClean1 is `preserve-memo-validation/preserve-use-callback-stable-built-ins.ts`, which
// upstream compiles without reporting this rule.
const preserveManualMemoizationClean1 = `// @validatePreserveExistingMemoizationGuarantees
import {
  useCallback,
  useTransition,
  useState,
  useOptimistic,
  useActionState,
  useRef,
  useReducer,
} from 'react';

function useFoo() {
  const [s, setState] = useState();
  const ref = useRef(null);
  const [t, startTransition] = useTransition();
  const [u, addOptimistic] = useOptimistic();
  const [v, dispatch] = useReducer(() => {}, null);
  const [isPending, dispatchAction] = useActionState(() => {}, null);

  return useCallback(() => {
    dispatch();
    startTransition(() => {});
    addOptimistic();
    setState(null);
    dispatchAction();
    ref.current = true;
  }, []);
}

export const FIXTURE_ENTRYPOINT = {
  fn: useFoo,
  params: [],
};
`

// preserveManualMemoizationClean2 is `preserve-memo-validation/preserve-use-memo-ref-missing-ok.ts`, which upstream
// compiles without reporting this rule.
const preserveManualMemoizationClean2 = `// @validatePreserveExistingMemoizationGuarantees
import {useCallback, useRef} from 'react';

function useFoo() {
  const ref = useRef<undefined | (() => undefined)>();

  return useCallback(() => {
    if (ref != null) {
      ref.current();
    }
  }, []);
}

export const FIXTURE_ENTRYPOINT = {
  fn: useFoo,
  params: [],
};
`

// preserveManualMemoizationClean3 is `preserve-memo-validation/preserve-use-memo-transition.ts`, which upstream
// compiles without reporting this rule.
const preserveManualMemoizationClean3 = `// @validatePreserveExistingMemoizationGuarantees
import {useCallback, useTransition} from 'react';

function useFoo() {
  const [t, start] = useTransition();

  return useCallback(() => {
    start();
  }, []);
}

export const FIXTURE_ENTRYPOINT = {
  fn: useFoo,
  params: [],
};
`

// preserveManualMemoizationClean4 is `preserve-memo-validation/prune-nonescaping-useMemo.ts`, which upstream compiles
// without reporting this rule.
const preserveManualMemoizationClean4 = `// @validatePreserveExistingMemoizationGuarantees

import {useMemo} from 'react';
import {identity} from 'shared-runtime';

/**
 * This is technically a false positive, although it makes sense
 * to bailout as source code might be doing something sketchy.
 */
function useFoo(x) {
  useMemo(() => identity(x), [x]);
}

export const FIXTURE_ENTRYPOINT = {
  fn: useFoo,
  params: [2],
};
`

// preserveManualMemoizationClean5 is `preserve-memo-validation/maybe-invalid-useMemo-no-memoblock-sideeffect.ts`, which
// upstream compiles without reporting this rule.
const preserveManualMemoizationClean5 = `// @validatePreserveExistingMemoizationGuarantees

import {useMemo} from 'react';

// This is currently considered valid because we don't ensure that every
// instruction within manual memoization gets assigned to a reactive scope
// (i.e. inferred non-mutable or non-escaping values don't get memoized)
function useFoo({minWidth, styles, setStyles}) {
  useMemo(() => {
    if (styles.width > minWidth) {
      setStyles(styles);
    }
  }, [styles, minWidth, setStyles]);
}

export const FIXTURE_ENTRYPOINT = {
  fn: useFoo,
  params: [{minWidth: 2, styles: {width: 1}, setStyles: () => {}}],
};
`

// preserveManualMemoizationClean6 is `optional-member-expression-as-memo-dep.js`, which upstream compiles
// without reporting this rule.
const preserveManualMemoizationClean6 = `// @validatePreserveExistingMemoizationGuarantees @enableOptionalDependencies
import {identity, ValidateMemoization} from 'shared-runtime';
import {useMemo} from 'react';

function Component({arg}) {
  const data = useMemo(() => {
    return arg?.items.edges?.nodes.map(identity);
  }, [arg?.items.edges?.nodes]);
  return (
    <ValidateMemoization inputs={[arg?.items.edges?.nodes]} output={data} />
  );
}
export const FIXTURE_ENTRYPOINT = {
  fn: Component,
  params: [{arg: null}],
  sequentialRenders: [
    {arg: null},
    {arg: null},
    {arg: {items: {edges: null}}},
    {arg: {items: {edges: null}}},
    {arg: {items: {edges: {nodes: [1, 2, 'hello']}}}},
    {arg: {items: {edges: {nodes: [1, 2, 'hello']}}}},
  ],
};
`

// preserveManualMemoizationClean7 is `preserve-memo-deps-conditional-property-chain.js`, which upstream compiles
// without reporting this rule.
const preserveManualMemoizationClean7 = `// @enablePreserveExistingMemoizationGuarantees @validatePreserveExistingMemoizationGuarantees @enableOptionalDependencies

import {useMemo} from 'react';
import {identity, ValidateMemoization} from 'shared-runtime';

function Component({x}) {
  const object = useMemo(() => {
    return identity({
      callback: () => {
        return identity(x.y.z);
      },
    });
  }, [x.y.z]);
  const result = useMemo(() => {
    return [object.callback()];
  }, [object]);
  return <ValidateMemoization inputs={[x.y.z]} output={result} />;
}

export const FIXTURE_ENTRYPOINT = {
  fn: Component,
  params: [{x: {y: {z: 42}}}],
  sequentialRenders: [
    {x: {y: {z: 42}}},
    {x: {y: {z: 42}}},
    {x: {y: {z: 3.14}}},
    {x: {y: {z: 42}}},
    {x: {y: {z: 3.14}}},
    {x: {y: {z: 42}}},
  ],
};
`

// preserveManualMemoizationClean8 is `preserve-memo-deps-optional-property-chain.js`, which upstream compiles
// without reporting this rule.
const preserveManualMemoizationClean8 = `// @enablePreserveExistingMemoizationGuarantees @validatePreserveExistingMemoizationGuarantees @enableOptionalDependencies

import {useMemo} from 'react';
import {identity, ValidateMemoization} from 'shared-runtime';

function Component({x, y, z}) {
  const object = useMemo(() => {
    return identity({
      callback: () => {
        return identity(x?.y?.z, y.a?.b, z.a.b?.c);
      },
    });
  }, [x?.y?.z, y.a?.b, z.a.b?.c]);
  const result = useMemo(() => {
    return [object.callback()];
  }, [object]);
  return <Inner x={x} result={result} />;
}

function Inner({x, result}) {
  'use no memo';
  return <ValidateMemoization inputs={[x.y.z]} output={result} />;
}

export const FIXTURE_ENTRYPOINT = {
  fn: Component,
  params: [{x: {y: {z: 42}}}],
  sequentialRenders: [
    {x: {y: {z: 42}}},
    {x: {y: {z: 42}}},
    {x: {y: {z: 3.14}}},
    {x: {y: {z: 42}}},
    {x: {y: {z: 3.14}}},
    {x: {y: {z: 42}}},
  ],
};
`

// preserveManualMemoizationClean9 is `memoize-primitive-function-calls.js`, which upstream compiles
// without reporting this rule.
const preserveManualMemoizationClean9 = `// @compilationMode:"infer" @enablePreserveExistingMemoizationGuarantees @validatePreserveExistingMemoizationGuarantees
import {useMemo} from 'react';
import {makeObject_Primitives, ValidateMemoization} from 'shared-runtime';

function Component(props) {
  const result = useMemo(() => {
    return makeObject(props.value).value + 1;
  }, [props.value]);
  return <ValidateMemoization inputs={[props.value]} output={result} />;
}

function makeObject(value) {
  console.log(value);
  return {value};
}

export const FIXTURE_ENTRYPOINT = {
  fn: Component,
  params: [{value: 42}],
  sequentialRenders: [
    {value: 42},
    {value: 42},
    {value: 3.14},
    {value: 3.14},
    {value: 42},
    {value: 3.14},
    {value: 42},
    {value: 3.14},
  ],
};
`

// preserveManualMemoizationFixtureSources maps each fixture to the corpus file it was copied
// from, so the copies can be diffed against the originals.
var preserveManualMemoizationFixtureSources = map[string]string{
	"new-mutability/error.invalid-useCallback-captures-reassigned-context.js": reassignedContextCapture,
	"error.hoist-optional-member-expression-" +
		"with-conditional-optional.js": hoistOptionalMemberWithConditionalOptional,
	"error.invalid-optional-member-expression-as-memo-dep-" +
		"non-optional-in-body.js": optionalMemberDependencyNonOptionalInBody,
	"preserve-memo-validation/error.false-positive-useMemo-overlap-scopes.ts": useMemoOverlappingScopes,
	"error.todo-preserve-memo-deps-" +
		"mixed-optional-nonoptional-property-chain.js": mixedOptionalNonOptionalPropertyChain,
	"preserve-memo-validation/preserve-use-callback-stable-built-ins.ts":        preserveManualMemoizationClean1,
	"preserve-memo-validation/preserve-use-memo-ref-missing-ok.ts":              preserveManualMemoizationClean2,
	"preserve-memo-validation/preserve-use-memo-transition.ts":                  preserveManualMemoizationClean3,
	"preserve-memo-validation/prune-nonescaping-useMemo.ts":                     preserveManualMemoizationClean4,
	"preserve-memo-validation/maybe-invalid-useMemo-no-memoblock-sideeffect.ts": preserveManualMemoizationClean5,
	"optional-member-expression-as-memo-dep.js":                                 preserveManualMemoizationClean6,
	"preserve-memo-deps-conditional-property-chain.js":                          preserveManualMemoizationClean7,
	"preserve-memo-deps-optional-property-chain.js":                             preserveManualMemoizationClean8,
	"memoize-primitive-function-calls.js":                                       preserveManualMemoizationClean9,
}
