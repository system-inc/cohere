// Whether a value written bare would unwrap Identical if it were wrapped in a memo (#7c2y6ad).
//
// Two react rules tell an author to wrap a value built fresh on every render in useMemo or useCallback:
// exhaustive-deps for a dependency of another hook, and jsx-no-constructed-context-values for a context
// provider's value. Inside a function React Compiler compiles, that wrap can be redundant, and the redundant-memo
// rule unwraps a memo exactly when UnwrapPreservesMemoization reads Identical. If the two rules kept asking for the
// memo back, the fixers would loop. So they ask this first: wrapped as they ask, would the memo be one the
// redundant-memo rule unwraps?
//
// # How it is decided
//
// The same comparison as UnwrapPreservesMemoization, from the other side. There the function is lowered with the
// memo and run once with its markers and once without; here it is lowered bare, as written, and the markers
// DropManualMemoization would have made for the wrap are put in: `StartMemoize`, with the dependencies the caller
// names, where the value's evaluation begins, and `FinishMemoize` holding the value just before the binding stores
// it. Both copies get the markers, so the identifiers they make line up, and the bare copy has them taken away
// again, which is what the unwrap does. Then every gate and comparison of the unwrap runs unchanged.
//
// That is the faithful question rather than whether the compiler memoizes the bare value at all. A memo's markers
// freeze its dependencies and its value, force the value into a scope, and keep that scope apart from the one
// reading it next, so a bare value sitting in a surviving scope can still compile differently once wrapped. Only
// the comparison tells, and only Identical is what the redundant-memo rule removes. A wrap the comparison calls
// Identical is the one memo whose fixer output is this bare value, so the two answers meet on both sides of the
// fix: the rule unwraps `const value = useMemo(() => built, deps)` to `const value = built`, and this reads the
// same verdict on the result.
//
// # What it can't follow, answered Undecided
//
//   - A function hir.Compilation doesn't call Compiled, and a declaration outside the compiled function's own body.
//   - A declaration that isn't a `const` binding one name to an initializer, or one the lowering stores another way.
//   - A dependency rooted at a binding the value never reads, which the markers can't name.
//   - A useMemo wrap of a value reading a reassigned `let` no closure holds yet. The factory would be a closure over
//     it, so upstream would lower the binding as context once wrapped; the bare lowering has it as a plain local.
//   - The unwrap's own unmodelled paths, read off the value the same way.
package high_level_intermediate_representation

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/modules/static_single_assignment"
)

// WrapDependency is one entry of a hypothetical memo's dependency array: a binding the value reads, by name, and
// the properties read off it.
type WrapDependency struct {
	Root string
	Path []DependencyPathEntry
}

// WrapPreservesMemoization is UnwrapPreservesMemoization asked of a value not yet wrapped: whether
// `const name = value`, declared in the compiled function's own body, would compile to the same function written
// `const name = useCallback(value, deps)` when value is an inline function, or `useMemo(() => value, deps)`
// otherwise, with dependencies as deps. Identical means the redundant-memo rule would unwrap that memo back to
// what is written.
//
// compilation is hir.Compilation's verdict on declaration; any state but Compiled is Undecided. It reads what
// UnwrapPreservesMemoization reads, so a caller declares nothing more for it than for hir.Compilation.
func WrapPreservesMemoization(ruleContext rule.Context, compilation CompilationVerdict, declaration *ast.Node,
	dependencies []WrapDependency) UnwrapVerdict {
	if compilation.State != CompilationCompiled || compilation.Root == nil {
		return undecidedUnwrap("hir.Compilation reads the function holding it as " + string(compilation.State) +
			", and only a compiled function's memoization can be compared")
	}
	if declaration == nil || declaration.Kind != ast.KindVariableDeclaration {
		return undecidedUnwrap("not a variable declaration")
	}
	variable := declaration.AsVariableDeclaration()
	if variable.Initializer == nil || variable.Name() == nil || variable.Name().Kind != ast.KindIdentifier {
		return undecidedUnwrap("the declaration binds no one name to a value, so there is no memo to write")
	}
	list := declaration.Parent
	if list == nil || list.Kind != ast.KindVariableDeclarationList ||
		list.AsVariableDeclarationList().Flags&ast.NodeFlagsConst == 0 {
		return undecidedUnwrap("the declaration isn't a `const`, which is the binding a memo's unwrap writes")
	}
	if enclosingFunctionOf(declaration) != compilation.Root {
		return undecidedUnwrap("the declaration sits in a function nested in the compiled one, which no memo " +
			"of the compiled function's own models")
	}
	lowered := ForFunction(ruleContext, compilation.Root)
	if lowered == nil {
		return undecidedUnwrap("the port's lowering returned nothing for the function")
	}

	initializer := ast.SkipParentheses(variable.Initializer)
	isCallback := initializer.Kind == ast.KindArrowFunction || initializer.Kind == ast.KindFunctionExpression
	site, gap := wrapSiteOf(lowered, declaration, variable.Initializer, dependencies, isCallback)
	if gap != "" {
		return undecidedUnwrap(gap)
	}

	before := CloneFunction(lowered)
	var memoId int
	beforePipeline := runReactiveScopePipeline(before, ruleContext.TypeChecker, func(function *Function) {
		memoId = insertWrapMarkers(function, site)
	})
	after := CloneFunction(lowered)
	afterPipeline := runReactiveScopePipeline(after, ruleContext.TypeChecker, func(function *Function) {
		removeManualMemoMarkers(function, insertWrapMarkers(function, site))
	})
	if beforePipeline.tree == nil || afterPipeline.tree == nil {
		return undecidedUnwrap("the port built no reactive tree for the function")
	}

	beforeMemoization := memoizationOf(before, beforePipeline, memoId)
	if gap := unmodelledUnwrapPath(lowered, before, memoId, unwrapShape{}); gap != "" {
		return undecidedUnwrap(gap)
	}
	// As written, the function's own memos pass the preservation check, or hir.Compilation would read it Bailed;
	// wrapped, the new memo, or another one beside it, may not, and then upstream bails on the whole function.
	//
	// No row reaches this check, and it is kept because upstream bails when it fails, so dropping it could only cost a
	// missed quiet. Tried on a value an effect reads, wrapped beside a sibling memo or callback whose dependencies
	// read the newly wrapped value: as written, through a path of it, wrapping it in an object, and with the value or
	// its array mutated after the sibling. Each reads Identical, a scope change, or Undecided by the closure path above
	// first, and none changes with this check dropped. What does reach it is a wrap naming fewer dependencies than
	// its value reads: with the wrap's array emptied, seven rows fail it. The dependencies come from what
	// exhaustive-deps would ask for, so a real shape would need that rule to ask for less than the compiler infers.
	if findings := ValidatePreservedManualMemoizationWithPruned(beforePipeline.tree, before, beforePipeline.scopes,
		beforePipeline.dependencies, beforePipeline.prunedByChain); len(findings) > 0 {
		return UnwrapVerdict{State: UnwrapDifferent, Reason: "wrapped, a memo in the function fails the " +
			"compiler's preservation check, so it bails on the whole function"}
	}
	return compareMemoization(ruleContext, before, beforePipeline, beforeMemoization, after, afterPipeline, memoId)
}

// wrapSite is where the markers of a hypothetical wrap go in a lowering, and what they hold. Each is named by the
// instruction it goes before rather than an index, since DropManualMemoization puts other memos' markers into the
// blocks before these go in.
type wrapSite struct {
	// startBefore is the instruction `StartMemoize` goes before, the first one evaluating the value.
	startBefore InstructionId
	// store is the instruction binding the value, before which `FinishMemoize` goes.
	store InstructionId
	// value is the place the binding stores, which `FinishMemoize` holds.
	value        Place
	dependencies []ManualMemoDependency
}

// wrapSiteOf finds where the markers of declaration's wrap go in lowered, or why they can't: the store binding the
// value, the first instruction evaluating initializer, and a place for each dependency's root among what the
// value reads.
func wrapSiteOf(lowered *Function, declaration *ast.Node, initializer *ast.Node, dependencies []WrapDependency,
	isCallback bool) (wrapSite, string) {
	site := wrapSite{}
	var storeBlock *BasicBlock
	storeIndex := -1
	for _, block := range lowered.Blocks {
		for index, instructionId := range block.Instructions {
			instruction := lowered.Instructions[instructionId]
			if store, isStore := instruction.Value.(*StoreLocal); isStore && instruction.Node == declaration {
				site.store, site.value = instructionId, store.Value
				storeBlock, storeIndex = block, index
			}
		}
	}
	if storeBlock == nil {
		return site, "the port's lowering stores the declaration some other way than a plain local, so there is " +
			"no place to put a memo's markers"
	}

	// The value's evaluation begins at the first instruction lowered from it, in the blocks' reverse postorder. When
	// that opens a ternary's test or a logical operand, upstream's start sits before the terminal entering that block
	// instead; no instruction lies between the two, so both take the same place in evaluation order, and the rows
	// with a ternary and a fallback read the same verdict either way.
	startBlock, startIndex := (*BasicBlock)(nil), -1
	reads := map[string]Place{}
	reassigned := map[static_single_assignment.DeclarationId]bool{}
	for _, block := range lowered.Blocks {
		for index, instructionId := range block.Instructions {
			instruction := lowered.Instructions[instructionId]
			if store, isStore := instruction.Value.(*StoreLocal); isStore && store.Kind == InstructionKindReassign {
				reassigned[declarationOf(lowered, store.LValue.Identifier)] = true
			}
			if instruction.Node == nil || !nodeWithin(instruction.Node, initializer) {
				continue
			}
			if startBlock == nil {
				startBlock, startIndex = block, index
			}
			for _, place := range wrapReadsOf(instruction.Value) {
				if name := lowered.Identifiers[place.Identifier].Name; name != "" {
					if _, seen := reads[name]; !seen {
						reads[name] = place
					}
				}
			}
		}
	}
	if startBlock == nil || (startBlock == storeBlock && startIndex > storeIndex) {
		return site, "the port's lowering holds no instruction of the value before its store"
	}
	site.startBefore = startBlock.Instructions[startIndex]

	if !isCallback {
		for name, place := range reads {
			declarationId := declarationOf(lowered, place.Identifier)
			if reassigned[declarationId] && !lowered.ContextDeclarations[declarationId] {
				return site, "the value reads `" + name + "`, a reassigned binding no closure holds, and wrapped in " +
					"a factory it would be one, which upstream lowers as context; the port's wrap, keeping the " +
					"plain local, can't see what that changes"
			}
		}
	}

	site.dependencies = []ManualMemoDependency{}
	for _, dependency := range dependencies {
		root, found := reads[dependency.Root]
		if !found {
			return site, "the dependency `" + dependency.Root + "` names a binding the value doesn't read, so the " +
				"port has no place for it"
		}
		site.dependencies = append(site.dependencies, ManualMemoDependency{
			Root: ManualMemoRoot{Place: root},
			Path: dependency.Path,
		})
	}
	return site, ""
}

// wrapReadsOf is the bindings an instruction of the value reads: what it loads, and what a closure captures.
func wrapReadsOf(value InstructionValue) []Place {
	switch read := value.(type) {
	case *LoadLocal:
		return []Place{read.Place}
	case *LoadContext:
		return []Place{read.Place}
	case *FunctionExpression:
		return read.Captures
	default:
		// Every other instruction reads temporaries, which the loads above made.
		return nil
	}
}

// nodeWithin reports whether node lies inside outer's span.
func nodeWithin(node *ast.Node, outer *ast.Node) bool {
	return node.Pos() >= outer.Pos() && node.End() <= outer.End()
}

// insertWrapMarkers puts the markers of site's wrap into function, which DropManualMemoization has just run over,
// numbered after every memo it marked, and returns their memo id.
//
// Mutates: function gains the two markers in its instruction table and blocks, and evaluation order is renumbered
func insertWrapMarkers(function *Function, site wrapSite) int {
	memoId := 0
	for _, instruction := range function.Instructions {
		if instruction == nil {
			continue
		}
		if start, isStart := instruction.Value.(*StartMemoize); isStart && start.ManualMemoId >= memoId {
			memoId = start.ManualMemoId + 1
		}
	}
	store := function.Instructions[site.store]
	start := newMarkerInstruction(function, store, &StartMemoize{ManualMemoId: memoId, Deps: site.dependencies})
	finish := newMarkerInstruction(function, store, &FinishMemoize{ManualMemoId: memoId, Value: site.value})
	for _, marker := range []*Instruction{start, finish} {
		marker.Id = InstructionId(len(function.Instructions))
		function.Instructions = append(function.Instructions, marker)
	}
	insertBefore := func(anchor InstructionId, marker InstructionId) {
		for _, block := range function.Blocks {
			for index, instructionId := range block.Instructions {
				if instructionId == anchor {
					block.Instructions = insertInstructionAt(block.Instructions, index, marker)
					return
				}
			}
		}
	}
	insertBefore(site.startBefore, start.Id)
	insertBefore(site.store, finish.Id)
	MarkEvaluationOrder(function)
	return memoId
}

// insertInstructionAt is instructions with instruction put before index, in a new slice so a clone's blocks never
// share a backing array with the lowering they were copied from.
func insertInstructionAt(instructions []InstructionId, index int, instruction InstructionId) []InstructionId {
	inserted := make([]InstructionId, 0, len(instructions)+1)
	inserted = append(inserted, instructions[:index]...)
	inserted = append(inserted, instruction)
	return append(inserted, instructions[index:]...)
}
