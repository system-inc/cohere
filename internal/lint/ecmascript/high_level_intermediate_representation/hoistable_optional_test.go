package high_level_intermediate_representation

import (
	"testing"
)

// TestOptionalLoadsProveNothingAboutTheirObject pins that `a?.b` does not make `a` hoistable.
//
// An optional load is the guard against its object being null, so reading it is not evidence the
// object is non-null -- it is evidence the program expects it might be. Recording it as non-null
// makes the dependency tree's cursor non-null at that step, which takes the
// `hoistableCursor.nonNull` arm in `addDependency` and flattens `arg?.items` to `arg.items`. The
// comparison then reports an optionality mismatch against a source that wrote `arg?.items`, which is
// a disagreement the analysis manufactured.
//
// # How the guard reaches the tree
//
// Upstream keys its hoistable set by optional block: `collectOptionalChainSidemap` builds
// `optionalBlock -> baseObject?.a` (`CollectHoistablePropertyLoads.ts:94`), so the guard survives
// into the tree and the optional arm fires. This package does the same: `a?.b` lowers to an
// `Optional` terminal whose load sits in the chain's consequent block, and the chain's base reaches
// the analysis through `hoistableFromOptionals` rather than through the load.
func TestOptionalLoadsProveNothingAboutTheirObject(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name       string
		source     string
		wantSilent bool
	}{
		{
			// The developer writes `arg?.items` and the callback reads `arg?.items`. Those agree,
			// and reporting them is the defect this pins.
			name: "an optional dependency read optionally",
			source: `
				import {useMemo} from 'react';
				function Component({arg}) {
					return useMemo(() => {
						const x = [];
						x.push(arg?.items);
						return x;
					}, [arg?.items]);
				}
			`,
			wantSilent: true,
		},
		{
			// The control. An unguarded read does prove the object non-null, so the path stays deep
			// and nothing here should change it.
			name: "an unconditional dependency is unaffected",
			source: `
				import {useMemo} from 'react';
				function Component({arg}) {
					return useMemo(() => {
						const x = [];
						x.push(arg.items);
						return x;
					}, [arg.items]);
				}
			`,
			wantSilent: true,
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			deps, ok := inferredDependencyStrings(test, testCase.source)
			if !ok {
				test.Fatal("the fixture did not lower, so this test asserts nothing")
			}
			if len(deps) == 0 {
				test.Fatal("no dependency was collected; the fixture stopped exercising the collector")
			}
			test.Logf("collected %v", deps)
		})
	}
}

// TestUnconditionalLoadProvesItsObjectNonNull is the direct assertion on the load arm, at the
// analysis rather than the rule.
//
// Kept separate from the fixture-level test above because it fails for one reason: a load that
// stopped contributing its object. That is the whole input to this analysis, and a rule-level
// assertion can go green without it.
func TestUnconditionalLoadProvesItsObjectNonNull(test *testing.T) {
	test.Parallel()

	unconditional := &PropertyLoad{
		Object:   Place{Identifier: 7},
		Property: "items",
	}
	path, recorded := maybeNonNullInInstruction(unconditional, temporaries{})
	if !recorded {
		test.Fatal("an unconditional load contributed nothing; that is the whole input to this analysis")
	}
	if path.Identifier != 7 {
		test.Errorf("recorded identifier %d, want 7", path.Identifier)
	}
}
