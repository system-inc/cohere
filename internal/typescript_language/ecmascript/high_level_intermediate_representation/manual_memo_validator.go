package high_level_intermediate_representation

import (
	"slices"

	"github.com/system-inc/cohere/modules/static_single_assignment"
)

type manualMemoValidator struct {
	function *Function
	scopes   *ReactiveScopes
	// liveScopes are scopes the walk has passed that survived, plus everything they absorbed.
	liveScopes map[ScopeId]bool
	// prunedScopes are scopes the walk has passed that were pruned.
	prunedScopes map[ScopeId]bool
	// prunedByChain are scopes the prune chain replaced, which leaves no block for the walk to see.
	prunedByChain map[ScopeId]bool
	// walkedScopes are scopes the walk entered at all, whether they survived or were pruned.
	//
	// Distinct from the other two rather than derivable from them: a scope absent from both is
	// either one the walk has not reached yet or one that is not in the tree at all, and only this
	// separates those.
	walkedScopes map[ScopeId]bool
	// openMemoBlocks are the `ManualMemoId`s of memo blocks opened and not yet closed.
	//
	// A set keyed by id rather than a boolean, because `ManualMemoId` exists precisely to make
	// pairing possible: memo calls nest -- a `useMemo` whose callback body holds another -- and once
	// the callbacks are inlined the markers do not form a simple stack in instruction order. A
	// boolean would let an inner `FinishMemoize` close an outer block, and the outer block's own
	// finish would then be dropped as unopened.
	openMemoBlocks map[int]bool
	// dependencies is the collected scope-dependency table, or nil when the caller did not supply
	// one. Nil disables the inferred-versus-written comparison and leaves the two scope conditions
	// unchanged, which is the state every caller was in before that comparison was wired.
	dependencies *ScopeDependencies
	// sourceDeps are the dependencies the developer wrote in the currently open memo block, keyed
	// by `ManualMemoId`. Upstream keeps one `manualMemoState` because it asserts memo blocks do not
	// nest; this keys by id for the same reason `openMemoBlocks` does.
	sourceDeps map[int][]ManualMemoDependency
	// declsInMemoBlock are declarations made inside an open memo block, by `DeclarationId`.
	//
	// Upstream's `manualMemoState.decls`. A scope dependency rooted at a value the memo block
	// itself declared is not a dependency the developer could have written, so it is skipped rather
	// than reported. Without this the comparison reports every intermediate value in the callback.
	declsInMemoBlock map[static_single_assignment.DeclarationId]bool
	findings         []PreserveManualMemoizationFinding
}

func (validator *manualMemoValidator) walk(block ReactiveBlock) {
	for _, statement := range block {
		switch shape := statement.(type) {
		case *ReactiveInstructionStatement:
			validator.visitInstruction(shape.Instruction)

		case *ReactiveScopeBlock:
			validator.walkedScopes[shape.Scope] = true
			validator.walk(shape.Instructions)
			// A pruned scope is recorded and not compared, which is upstream's split into two
			// methods: `visitScope` runs `validateInferredDep` over the scope's dependencies,
			// `visitPrunedScope` only adds the id to `prunedScopes`
			// (`ValidatePreservedManualMemoization.ts:413` and `:441`).
			//
			// One arm for both was a real defect rather than a shape difference. A pruned scope
			// still carries the dependency table entry it was assigned, so comparing it re-reports
			// whatever its surviving twin already agreed about. Measured on
			// `useCallback-alias-property-load-dep.ts`: two scopes both carry `propA.x` and `x`,
			// scope 2 is pruned, and upstream emits one guard naming exactly that pair.
			//
			// Recorded after the body, matching upstream: a scope is known to have survived only
			// once the walk has left it, so a memo block inside it is checked against the scopes
			// that closed before it rather than against its own enclosing scope.
			if shape.Pruned {
				validator.prunedScopes[shape.Scope] = true
				continue
			}
			// The inferred-versus-written comparison, after the body and before the scope is
			// recorded live.
			validator.compareInferredDependencies(shape)
			validator.liveScopes[shape.Scope] = true
			for _, absorbed := range shape.Merged {
				// A scope absorbed by a merge survived under its survivor's identity, so the ids it
				// carried are live too. This is the only consumer of `Merged`, and the reason the
				// merge pass was owed.
				validator.liveScopes[absorbed] = true
			}

		case *ReactiveTerminalStatement:
			validator.walkTerminal(shape)
		}
	}
}

func (validator *manualMemoValidator) visitInstruction(instruction *ReactiveInstruction) {
	if instruction == nil || instruction.Value == nil {
		return
	}
	// A sequence carries instructions inside a value; a memo marker can sit in one.
	if sequence, isSequence := instruction.Value.(*ReactiveSequenceValue); isSequence {
		for _, nested := range sequence.Instructions {
			validator.visitInstruction(nested)
		}
	}
	plain, isPlain := instruction.Value.(*ReactiveInstructionValue)
	if !isPlain || plain.Value == nil {
		return
	}

	switch marker := plain.Value.(type) {
	case *StartMemoize:
		// Upstream carries two early returns here that this port deliberately does not.
		//
		// `value.deps == null` needs no code: upstream's null check exists because iterating null
		// throws in JavaScript, and ranging a nil slice below iterates zero times. Same behaviour,
		// no branch, and a branch added to mirror the source would be dead.
		//
		// `value.hasInvalidDeps` is unreachable rather than unported, which is a different verdict
		// and expires differently. Measured at the source: the flag is written in exactly one place,
		// `ValidateExhaustiveDependencies.ts:146`, inside `onFinishMemoize`, and only when
		// `env.configuration.validateExhaustiveMemoizationDependencies` is on and `validateDependencies`
		// already produced a diagnostic. It is a duplicate-error suppressor for a rule that has
		// already reported, not a false-positive guard.
		//
		// This tree does not run that pass at all -- `internal/rules/react/exhaustive_deps.go` is
		// the ESLint rule of the same subject, not the compiler validation -- so nothing here could
		// set the flag and a port of the guard would read as protection it does not provide.
		//
		// The verdict expires if that validation is ever ported: at that point this guard becomes
		// live and must land with it, or every program failing exhaustive-deps reports twice.
		validator.openMemoBlocks[marker.ManualMemoId] = true
		if marker.Deps != nil && validator.sourceDeps != nil {
			validator.sourceDeps[marker.ManualMemoId] = marker.Deps
		}
		// A dependency belonging to a scope that neither survived nor was pruned may be mutated
		// after this point, so the memoization cannot be trusted.
		for _, dependency := range marker.Deps {
			if dependency.Root.IsGlobal {
				continue
			}
			validator.check(dependency.Root.Place.Identifier, instruction.Order,
				PreserveManualMemoizationDependencyMutable)
		}

	case *FinishMemoize:
		if !validator.openMemoBlocks[marker.ManualMemoId] {
			// Upstream returns early: a StartMemoize with invalid deps records no state, so its
			// FinishMemoize has nothing to close and validating it would report against a block
			// that was never opened.
			return
		}
		delete(validator.openMemoBlocks, marker.ManualMemoId)
		delete(validator.sourceDeps, marker.ManualMemoId)
		if marker.Pruned {
			// A pruned memo block was deliberately discarded, so there is nothing to preserve.
			return
		}
		validator.check(marker.Value.Identifier, instruction.Order,
			PreserveManualMemoizationValueUnmemoized)

	default:
		// Every other instruction, for the decls set only.
		//
		// Upstream records a declaration into the open memo block at two sites: any named lvalue
		// (:394-397) and every lvalue of a `StoreLocal`, `StoreContext` or `Destructure` (:361-371).
		// Both reduce here to "what this instruction defines", because a value declared inside the
		// callback is not something the developer could have named in a dependency array.
		if len(validator.openMemoBlocks) == 0 || validator.declsInMemoBlock == nil {
			return
		}
		EachPlace(plain.Value, func(place Place, role PlaceRole) {
			if role == PlaceRoleDefine {
				validator.declsInMemoBlock[declarationOf(validator.function, place.Identifier)] = true
			}
		})
		if instruction.LValue != nil {
			validator.declsInMemoBlock[declarationOf(validator.function, instruction.LValue.Identifier)] = true
		}
	}
}

// check reports the identifier if it belongs to a scope that did not survive.
//
// Upstream's `isUnmemoized`: an identifier with no scope is fine -- that is its proxy for a
// primitive or global, which needs no memoization -- and one whose scope survived is fine. Only a
// scoped identifier whose scope is absent from the live set is a lost memoization.
//
// The `StartMemoize` condition additionally accepts a pruned scope, because a pruned scope was a
// deliberate decision rather than a lost one. The `FinishMemoize` condition does not.
func (validator *manualMemoValidator) check(
	identifier static_single_assignment.IdentifierId,
	order static_single_assignment.EvaluationOrder,
	kind PreserveManualMemoizationKind,
) {
	if validator.scopes == nil {
		return
	}
	scope := validator.scopes.ScopeOf(identifier)
	if scope == 0 {
		return
	}
	if validator.liveScopes[scope] {
		return
	}
	if kind == PreserveManualMemoizationDependencyMutable && validator.prunedScopes[scope] {
		return
	}
	// # A scope the walk never entered is one this condition cannot judge
	//
	// Upstream asks the same three-part question -- scoped, not survived, not pruned -- but every
	// scope it asks about lives in the reactive tree it is walking, so "scoped but absent from the
	// tree" is not a state it can encounter and its behaviour there is unspecified rather than
	// matched.
	//
	// It is the dominant state here. Measured across the clean corpus, of 55 checks that get past
	// the scopeless return: 35 are on a scope the walk never entered, 20 on a live one, and zero on
	// a pruned one. Without this the rule reads every one of those 35 as "neither survived nor
	// pruned, so it may be modified later" and reports.
	//
	// `prune-nonescaping-useMemo.ts` is the shape. After `be5b49c` sweeps its body it keeps exactly
	// what upstream keeps -- the two markers, the callback, the call -- and upstream compiles it to
	// `function useFoo(x) {}` with no cache slots at all. Its own header calls reporting here
	// "technically a false positive". `x` still carries a scope in our table, from the call inside
	// the callback, and that scope has no block in the tree.
	//
	// Measured: false positives 31 to 25, golden unchanged at 25, and all three oracles byte
	// identical -- `matched` 77, `ours` 120, `under` 5 fixtures / 7 scopes.
	if kind == PreserveManualMemoizationDependencyMutable && !validator.walkedScopes[scope] &&
		!validator.prunedByChain[scope] {
		return
	}
	// # A component or hook parameter's scope is one it inherited, not one it earned
	//
	// `useMemo(() => [x.y.z], [x])` inside `useHook(x)` puts `x` and the callback in one class: the
	// invocation widens the callback's range across the memo call, and the capture widens `x` with
	// it. Measured, `x` takes range {2,7} and a scope spanning the whole memo block. Upstream's
	// compiled guard for that fixture is `$[0] !== x.y.z`, so its scope depends on the path and `x`
	// itself carries no scope at all.
	//
	// The condition above then reports, because a scope the memo marker sits inside is not yet
	// classified when this runs -- a scope is recorded only after the walk leaves it, which is
	// upstream's order too (`ValidatePreservedManualMemoization.ts:412`). Upstream reaches the same
	// intermediate state and stays silent, since its dependency has no scope to ask about.
	//
	// This is the escape upstream's own comment describes: "due to current limitations of mutable
	// range inference, there are edge cases in which we infer known-immutable values (e.g. props or
	// hook params) to have a mutable range and scope" (`CollectHoistablePropertyLoads.ts:105`). It
	// builds `knownImmutableIdentifiers` for exactly this, and consumes it only inside that file --
	// as did this tree, so the fact was known and never reached the place the rule reads.
	//
	// # Why here rather than in the partition or in scope assignment
	//
	// Both were built and measured, and both score identically to this. Filtering at scope
	// construction breaks the rule that every disjoint class maps to a scope with the same
	// members. Filtering at the partition satisfies that and then
	// breaks two more: the hoistable corpus distribution rises 574 deep to 692, which that test
	// calls the over-approximating direction, and the reactive tree loses instructions in five
	// functions and emits twenty-two blocks twice. The parameter's membership is load-bearing for
	// the tree even though it is wrong for this rule, so the exemption belongs where the rule reads
	// rather than where the scopes are made.
	//
	// Measured: false positives 25 to 15, ten fixtures, none newly firing, every oracle unchanged --
	// `matched` 77, `ours` 120, `under` 5 fixtures / 7 scopes -- and every structural invariant
	// intact.
	//
	// A mutation dropping the `kind` gate survives: the value condition checks a memoized value
	// rather than a written dependency, and no corpus fixture memoizes a bare parameter, so it never
	// asks about one. Kept narrow because the two conditions ask different questions and an
	// exemption argued from the dependency side should not silently answer the other.
	if kind == PreserveManualMemoizationDependencyMutable &&
		isKnownImmutableParameter(validator.function, identifier) {
		return
	}
	validator.findings = append(validator.findings, PreserveManualMemoizationFinding{
		Identifier: identifier,
		Scope:      scope,
		Order:      order,
		Kind:       kind,
	})
}

// walkTerminal descends into every block a terminal contains.
func (validator *manualMemoValidator) walkTerminal(statement *ReactiveTerminalStatement) {
	switch shape := statement.Terminal.(type) {
	case *ReactiveIf:
		validator.walk(shape.Consequent)
		if shape.Alternate != nil {
			validator.walk(*shape.Alternate)
		}
	case *ReactiveSwitch:
		for index := range shape.Cases {
			if shape.Cases[index].Block != nil {
				validator.walk(*shape.Cases[index].Block)
			}
		}
	case *ReactiveFor:
		validator.walk(shape.Loop)
	case *ReactiveForOf:
		validator.walk(shape.Loop)
	case *ReactiveForIn:
		validator.walk(shape.Loop)
	case *ReactiveWhile:
		validator.walk(shape.Loop)
	case *ReactiveDoWhile:
		validator.walk(shape.Loop)
	case *ReactiveLabelTerminal:
		validator.walk(shape.Block)
	case *ReactiveTry:
		validator.walk(shape.Block)
		validator.walk(shape.Handler)
	case *ReactiveBreak, *ReactiveContinue, *ReactiveReturn, *ReactiveThrow:
		// Break, continue, return and throw hold no block to descend into.
	}
}

// compareInferredDependencies is the third firing condition: what the compiler inferred as this
// scope's dependencies against what the developer wrote in the memo block enclosing it.
//
// Upstream's `validateInferredDep` (`ValidatePreservedManualMemoization.ts:228-300`), driven from
// `visitScope` (:417-433). It reports at most one finding per inferred dependency, and only when
// that dependency matches no source dependency, keeping the strongest disagreement seen.
//
// # Why this runs on scope exit rather than at the marker
//
// The dependencies being compared are the scope's, and a scope's dependency set is not complete
// until its body has been walked. The memo block's own markers sit inside that body, so the source
// side is available and the inferred side is not until this point. That is also why upstream places
// the loop before `this.scopes.add`: the comparison belongs to the scope being left, not to the
// scopes already closed.
//
// # The two early returns, both load-bearing
//
// A dependency whose root is a value the memo block itself declared is skipped. Those are the
// callback's own intermediates, which no developer could have written in a dependency array, and
// reporting them would flag every temporary in the body.
//
// A dependency that cannot be normalized is skipped rather than reported. Upstream raises an
// invariant there; see `NormalizeInferredDependency` for why declining is the honest answer in this
// tree.
func (validator *manualMemoValidator) compareInferredDependencies(scope *ReactiveScopeBlock) {
	if scope == nil || validator.dependencies == nil || len(validator.sourceDeps) == 0 {
		return
	}
	// Upstream reads `state.manualMemoState`, a single open block, because it asserts memo blocks do
	// not nest. This walks whichever blocks are open; with the non-nesting invariant holding there
	// is exactly one, and if it ever does not hold this compares against each rather than silently
	// picking one, in the order their memo calls were met (openMemoIdsInOrder).
	for _, id := range validator.openMemoIdsInOrder() {
		sourceDependencies := validator.sourceDeps[id]
		// An empty source array is not "nothing to compare against", it is the strictest thing a
		// developer can write. `useCallback(fn, [])` promises the value never changes, so every
		// inferred dependency contradicts it and upstream reports each one with "Inferred
		// dependency not present in source". Skipping the comparison here silenced exactly the
		// case the rule should report hardest.
		//
		// Measured: for a `[]` source array the `StartMemoize` carries a non-nil, zero-length
		// `Deps`, so the block does get an entry in `sourceDeps` and the loop below reaches it.
		// The matching check falls through with `matched` false for every inferred dependency,
		// which is the intended answer.
		for _, inferred := range validator.dependencies.DependenciesOf(scope.Scope) {
			normalized, ok := validator.dependencies.NormalizeInferredDependency(validator.function, inferred)
			if !ok {
				continue
			}
			if !normalized.Root.IsGlobal &&
				validator.declsInMemoBlock[declarationOf(validator.function, normalized.Root.Place.Identifier)] {
				continue
			}
			matched := false
			for _, source := range sourceDependencies {
				if CompareManualMemoDependencies(normalized, source) == CompareDependencyOk {
					matched = true
					break
				}
			}
			if matched {
				continue
			}
			validator.findings = append(validator.findings, PreserveManualMemoizationFinding{
				Identifier: inferred.Identifier,
				Scope:      scope.Scope,
				Kind:       PreserveManualMemoizationValueUnmemoized,
			})
		}
	}
}

// openMemoIdsInOrder is the ids of the open memo blocks that recorded source dependencies, ascending. An id is the
// order DropManualMemoization met its memo call in, so this is the order the blocks appear in the function.
//
// Ranging over sourceDeps, a map, gave findings in Go's map order whenever two blocks were open at once, so the same
// program could report its findings in a different order run to run (#mryytx0, found by #6d8y0pf's audit of every
// map range in this package). Upstream never has two open, since it rejects nested memo markers; this tree accepts
// them, because once memo callbacks are inlined the markers do nest (see openMemoBlocks), so it states an order rather
// than refuse them. Measured on React's vendored corpus, no comparison yet meets two open blocks, so this is a guard.
func (validator *manualMemoValidator) openMemoIdsInOrder() []int {
	ids := make([]int, 0, len(validator.sourceDeps))
	for id := range validator.sourceDeps {
		if validator.openMemoBlocks[id] {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}
