package high_level_intermediate_representation

// CompilerBailoutCategory is why the compiler gave up: upstream's error category, or its opt-out. For an
// undecided verdict it can also be Unmodelled, what the port can't read.
type CompilerBailoutCategory uint8

const (
	// CompilerBailoutCategoryTodo is a construct upstream's compiler has not implemented, upstream's
	// `Todo` category.
	CompilerBailoutCategoryTodo CompilerBailoutCategory = iota + 1
	// CompilerBailoutCategorySuppression is an ESLint or Flow suppression of a React rule, upstream's
	// `Suppression` category.
	CompilerBailoutCategorySuppression
	// CompilerBailoutCategoryOptOut is a `'use no memo'` or `'use no forget'` directive. Upstream logs
	// it as a skip rather than an error, and the function is not compiled either way.
	CompilerBailoutCategoryOptOut
	// CompilerBailoutCategoryInvariant is upstream's `Invariant`, an internal error of the compiler's
	// own. It bails, but its text is no reason a rule could promise, so hir.Compilation reads it as
	// undecided.
	CompilerBailoutCategoryInvariant
	// CompilerBailoutCategoryUnmodelled is something the port can't read that decides the verdict: a
	// configuration it can't settle, a compilation mode it doesn't model, a function its gate doesn't
	// reach, or a construct its lowering doesn't model.
	CompilerBailoutCategoryUnmodelled

	// The categories of upstream's validators the options Next passes leave on, each a react-hooks rule
	// of the port's (see CompilationValidator).

	// CompilerBailoutCategoryUseMemo is upstream's `UseMemo`, react-hooks/use-memo.
	CompilerBailoutCategoryUseMemo
	// CompilerBailoutCategoryHooks is upstream's `Hooks`, react-hooks/rules-of-hooks.
	CompilerBailoutCategoryHooks
	// CompilerBailoutCategoryImmutability is upstream's `Immutability`, react-hooks/immutability.
	CompilerBailoutCategoryImmutability
	// CompilerBailoutCategoryGlobals is upstream's `Globals`, react-hooks/globals.
	CompilerBailoutCategoryGlobals
	// CompilerBailoutCategoryRefs is upstream's `Refs`, react-hooks/refs.
	CompilerBailoutCategoryRefs
	// CompilerBailoutCategoryRenderSetState is upstream's `RenderSetState`, react-hooks/set-state-in-render.
	CompilerBailoutCategoryRenderSetState
	// CompilerBailoutCategoryPreserveManualMemo is upstream's `PreserveManualMemo`,
	// react-hooks/preserve-manual-memoization.
	CompilerBailoutCategoryPreserveManualMemo
	// CompilerBailoutCategoryUnsupportedSyntax is upstream's `UnsupportedSyntax`, react-hooks/unsupported-syntax.
	CompilerBailoutCategoryUnsupportedSyntax
	// CompilerBailoutCategoryIncompatibleLibrary is upstream's `IncompatibleLibrary`,
	// react-hooks/incompatible-library.
	CompilerBailoutCategoryIncompatibleLibrary
	// CompilerBailoutCategoryConfiguration is upstream's `Config`, react-hooks/config.
	CompilerBailoutCategoryConfiguration
)

func (category CompilerBailoutCategory) String() string {
	switch category {
	case CompilerBailoutCategoryTodo:
		return "Todo"
	case CompilerBailoutCategorySuppression:
		return "Suppression"
	case CompilerBailoutCategoryOptOut:
		return "OptOut"
	case CompilerBailoutCategoryInvariant:
		return "Invariant"
	case CompilerBailoutCategoryUnmodelled:
		return "Unmodelled"
	case CompilerBailoutCategoryUseMemo:
		return "UseMemo"
	case CompilerBailoutCategoryHooks:
		return "Hooks"
	case CompilerBailoutCategoryImmutability:
		return "Immutability"
	case CompilerBailoutCategoryGlobals:
		return "Globals"
	case CompilerBailoutCategoryRefs:
		return "Refs"
	case CompilerBailoutCategoryRenderSetState:
		return "RenderSetState"
	case CompilerBailoutCategoryPreserveManualMemo:
		return "PreserveManualMemo"
	case CompilerBailoutCategoryUnsupportedSyntax:
		return "UnsupportedSyntax"
	case CompilerBailoutCategoryIncompatibleLibrary:
		return "IncompatibleLibrary"
	case CompilerBailoutCategoryConfiguration:
		return "Config"
	default:
		return "Unknown"
	}
}

// CompilerStage is where in upstream's pipeline a reason is raised (`runWithEnvironment` in
// babel-plugin-react-compiler 1.0.0). Each stage ends by throwing what it found, so the earliest stage
// holding a reason is the one upstream reports, alone.
type CompilerStage uint8

const (
	// CompilerStageProgram is read before the function is compiled: a suppression, which ends it there,
	// and an opt-out directive, which lets it compile and then declines the result.
	CompilerStageProgram CompilerStage = iota + 1
	// CompilerStageLowering is BuildHIR, `lower(func, env).unwrap()`, with `FindContextIdentifiers`, and
	// the type configuration it reads resolving an import.
	CompilerStageLowering
	// CompilerStageUseMemo is `validateUseMemo`, the first validator after lowering.
	CompilerStageUseMemo
	// CompilerStageHooks is `validateHooksUsage`, after the function is in single-assignment form.
	CompilerStageHooks
	// CompilerStageEffects is `inferMutationAliasingEffects` and `inferMutationAliasingRanges`, where
	// the Immutability and Globals errors are raised.
	CompilerStageEffects
	// CompilerStageRefs is `validateNoRefAccessInRender`.
	CompilerStageRefs
	// CompilerStageRenderSetState is `validateNoSetStateInRender`.
	CompilerStageRenderSetState
	// CompilerStageReactiveFunction is `buildReactiveFunction` and the passes over its result.
	CompilerStageReactiveFunction
	// CompilerStagePreservedMemoization is `validatePreservedManualMemoization`, which upstream runs
	// after the reactive function is built and before codegen.
	CompilerStagePreservedMemoization
	// CompilerStageCodegen is `codegenFunction`.
	CompilerStageCodegen
)
