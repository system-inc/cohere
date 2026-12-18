package high_level_intermediate_representation

import (
	"slices"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
)

// TestAnAliasedCallbackKeepsUpstreamsSingleGuard pins the one scope upstream memoizes a useCallback in when its
// dependency array names a value aliased from a property path, `useCallback-alias-property-load-dep.ts`.
//
// Upstream's form, from its compiled output:
//
//	const x = propB.x.y;
//	let t1;
//	if ($[0] !== propA.x || $[1] !== x) {
//	  t1 = () => sum(propA.x, x);
//	  ...
//
// One guard, naming `propA.x` and `x`. The port used to build two scopes here, a live one and a pruned twin
// carrying the same dependencies, because MergeReactiveScopesThatInvalidateTogether read every scope's range
// as empty and never merged across the store between them. That twin is what this test once kept, to give
// `visitPrunedScope`'s arm (`ValidatePreservedManualMemoization.ts:441`, which records a pruned scope and
// compares none of its dependencies) a shape to run on. With the merge at upstream's parity the twin folds into
// the survivor, as upstream's does, so the shape left is the single guard, and this pins it.
//
// The fixture runs through the rule's own pipeline, runReactiveScopePipeline, with a type checker
// (pipelineRowHarness): without one `DropManualMemoization` never recognises the call and there is no memo to
// compare against.
func TestAnAliasedCallbackKeepsUpstreamsSingleGuard(test *testing.T) {
	test.Parallel()

	const source = `
		import {useCallback} from 'react';
		function sum(a, b) { return a + b; }
		function Component({propA, propB}) {
			const x = propB.x.y;
			return useCallback(() => { return sum(propA.x, x); }, [propA.x, x]);
		}
	`

	var guards [][]string
	pruned := 0
	ran := false
	pipelineRowHarness(test, source, "Component", func(function *Function, pipeline reactiveScopePipeline) {
		ran = true
		guards, pruned = scopeGuardsOf(function, pipeline)
	})

	if !ran {
		test.Fatal("the pipeline never ran on Component, so this proved nothing")
	}
	want := [][]string{{"propA.x", "x"}}
	if !slices.EqualFunc(guards, want, slices.Equal[[]string]) || pruned != 0 {
		test.Errorf("guards %v with %d pruned scopes, want upstream's single guard %v and no pruned twin",
			guards, pruned, want)
	}
}

// scopeGuardsOf is each surviving scope's dependencies, as named paths sorted within the scope, in tree order,
// and how many scopes were pruned.
func scopeGuardsOf(function *Function, pipeline reactiveScopePipeline) ([][]string, int) {
	var guards [][]string
	pruned := 0
	VisitReactiveFunction(pipeline.tree, ReactiveVisitor{
		Scope: func(block *ReactiveScopeBlock, traverse func()) {
			if block.Pruned {
				pruned++
				traverse()
				return
			}
			var guard []string
			for _, dependency := range pipeline.dependencies.DependenciesOf(block.Scope) {
				path := function.Identifiers[dependency.Identifier].Name
				for _, entry := range dependency.Path {
					path += "." + entry.Property
				}
				guard = append(guard, path)
			}
			slices.Sort(guard)
			guards = append(guards, guard)
			traverse()
		},
	})
	return guards, pruned
}

// compilationFunctionNameOf is a function declaration's own name.
func compilationFunctionNameOf(function *ast.Node) string {
	if name := function.Name(); name != nil && name.Kind == ast.KindIdentifier {
		return name.Text()
	}
	return ""
}
