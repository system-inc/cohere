package high_level_intermediate_representation

// Rows for MergeReactiveScopesThatInvalidateTogether at upstream's parity, and for where the pipeline outlines
// (#7c2y6ad). Each row is a component or hook run through the rule's own pipeline, runReactiveScopePipeline, and
// what it pins is the cache guards babel-plugin-react-compiler 1.0.0 emits for the same source, each row's
// source compiled there first: one entry per surviving scope, its dependencies as named paths, an empty entry for
// a scope on the sentinel.

import (
	"slices"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// mergeParityRow is one function and the guards upstream compiles it to.
type mergeParityRow struct {
	name     string
	source   string
	function string
	guards   [][]string
}

var mergeParityRows = []mergeParityRow{
	{
		// The scope building `steps` and the closure's merge across the `const` between them, which needs the
		// scope's range to see that `steps` is last read inside the second scope. Upstream: one guard.
		name: "a const read only by the next scope",
		source: `function measure(values) { return values.length; }
function useCounter() {
  const steps = [1, 2, 3];
  return () => measure(steps);
}
`,
		function: "useCounter",
		guards:   [][]string{{}},
	},
	{
		// Upstream rewrites a `let` nothing writes again to a `const` before it builds scopes, so the store lets
		// the merge pass. Upstream: one guard.
		name: "a let written once",
		source: `function measure(values) { return values.length; }
function useTally() {
  let steps = [4, 5, 6];
  return () => measure(steps);
}
`,
		function: "useTally",
		guards:   [][]string{{}},
	},
	{
		// A `let` initialized between two scopes and written again after them. Upstream keeps it a `let`, which
		// stops the merge; here its later write is a use after the next scope, which stops it the same way.
		// Upstream: four guards, one per array.
		name: "a let reassigned after the next scope",
		source: `function useSwap() {
  const built = [1, 2];
  let steps = built;
  const out = [steps];
  steps = [3];
  return [out, steps];
}
`,
		function: "useSwap",
		guards:   [][]string{{}, {}, {}, {}},
	},
	{
		// The same `let`, never written again: upstream rewrites it to a `const` and merges. Upstream: one guard.
		name: "a let initialized between the scopes and never written again",
		source: `function useKeep() {
  const built = [1, 2];
  let steps = built;
  const out = [steps];
  return out;
}
`,
		function: "useKeep",
		guards:   [][]string{{}},
	},
	{
		// A reassignment between the two scopes stops the merge. Upstream: two guards.
		name: "a reassignment between the scopes",
		source: `function useLater() {
  let steps;
  const built = [7, 8, 9];
  steps = built;
  return [steps];
}
`,
		function: "useLater",
		guards:   [][]string{{}, {}},
	},
	{
		// The checker types `rows` as `any`; the graph builds it as an array, which is how upstream types it, so
		// its scope may merge into the JSX that reads it. Upstream: one guard.
		name: "an untyped value the function builds as an array",
		source: `function useBuilt(props: any) {
  const rows: any = [props.first, props.second];
  return <ul>{rows}</ul>;
}
`,
		function: "useBuilt",
		guards:   [][]string{{"props.first", "props.second"}},
	},
	{
		// The inliner opens the immediately invoked arrow into a load of the closure's temporary. Upstream
		// records that load's alias, so the button's scope, whose only dependency is `flip`, finds the closure's
		// scope behind the store and merges into it. Upstream: one guard.
		name: "a load between the closure and the store",
		source: `import {useState} from 'react';
function Immediate(props) {
  const [open, setOpen] = useState(false);
  const flip = (() => () => setOpen(!open))();
  return <button onClick={flip} />;
}
`,
		function: "Immediate",
		guards:   [][]string{{"open"}},
	},
}

func TestMergeParityRows(test *testing.T) {
	test.Parallel()
	for _, row := range mergeParityRows {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			var guards [][]string
			ran := false
			pipelineRowHarness(test, row.source, row.function,
				func(function *Function, pipeline reactiveScopePipeline) {
					guards, _ = scopeGuardsOf(function, pipeline)
					ran = true
				})
			if !ran {
				test.Fatalf("the pipeline never ran on %s, so this row proved nothing", row.function)
			}
			if !slices.EqualFunc(guards, row.guards, func(left []string, right []string) bool {
				return slices.Equal(left, right) || len(left) == 0 && len(right) == 0
			}) {
				test.Errorf("guards %v, want upstream's %v", guards, row.guards)
			}
		})
	}
}

// TestACaptureFreeMemoCallbackIsMarked: a useMemo factory and a useCallback callback that capture nothing get
// their StartMemoize and FinishMemoize, as upstream's do. Upstream drops manual memoization before it outlines
// (1.0.0's `runWithEnvironment` runs `dropManualMemoization` first and `outlineFunctions` after scope
// inference), so the callback is still an inline function when the memo is read; outlined first, it is a global
// load, and the memo is left unmarked.
func TestACaptureFreeMemoCallbackIsMarked(test *testing.T) {
	test.Parallel()
	source := `import {useMemo, useCallback} from 'react';
function Palette(props) {
  const colors = useMemo(() => ['#222222', '#666666'], []);
  const read = useCallback(() => false, []);
  return <ul onClick={read}>{colors}</ul>;
}
`
	starts := 0
	ran := false
	pipelineRowHarness(test, source, "Palette", func(function *Function, pipeline reactiveScopePipeline) {
		ran = true
		VisitReactiveFunction(pipeline.tree, ReactiveVisitor{
			Instruction: func(instruction *ReactiveInstruction, traverse func()) {
				if plain, isPlain := instruction.Value.(*ReactiveInstructionValue); isPlain {
					if _, isStart := plain.Value.(*StartMemoize); isStart {
						starts++
					}
				}
				traverse()
			},
		})
	})
	if !ran {
		test.Fatal("the pipeline never ran on Palette, so this proved nothing")
	}
	if starts != 2 {
		test.Errorf("%d memos marked, want both", starts)
	}
}

// pipelineRowHarness lowers the function named name in source and hands it to check after the rule's own
// pipeline has run over it.
func pipelineRowHarness(test *testing.T, source string, name string,
	check func(function *Function, pipeline reactiveScopePipeline)) {
	test.Helper()
	probe := rule.Rule[rule.NoOptions]{
		Name:             "merge-parity-row",
		NeedsTypeChecker: true,
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			return rule.Listeners{
				ast.KindSourceFile: func(node *ast.Node) {
					if ruleContext.TypeChecker == nil {
						return
					}
					forEachFunctionLike(node, func(functionNode *ast.Node) {
						if compilationFunctionNameOf(functionNode) != name {
							return
						}
						function := Lower(functionNode, ruleContext.TypeChecker)
						if function == nil {
							return
						}
						Construct(function)
						check(function, runReactiveScopePipeline(function, ruleContext.TypeChecker, nil))
					})
				},
			}
		},
	}
	rule_testing.RunTypedFiles(test, probe, map[string]string{
		"/react.d.ts":  reactiveDeclarations,
		"/fixture.tsx": source,
	}, "/fixture.tsx")
}
