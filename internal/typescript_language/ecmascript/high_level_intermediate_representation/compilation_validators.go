package high_level_intermediate_representation

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// CompilationValidator is one of upstream's validators that the options Next passes leave on, as a react-hooks
// rule of the port's judges it, so hir.Compilation composes the rule's answer rather than judging again.
//
// This package can't import the rules, which import it, so each rule hands its answer in through
// RegisterCompilationValidatorFailures. A validator whose rule never did is one the verdict has no answer from,
// and a function the verdict would otherwise call compiled is undecided instead, naming it.
type CompilationValidator struct {
	// Rule is the react-hooks rule that ports the validator.
	Rule string
	// Category is upstream's category for the validator's errors.
	Category CompilerBailoutCategory
	// Stage is where upstream runs it.
	Stage CompilerStage
	// Failures is the rule's failures inside a compilation root, each with the rule's message as its reason
	// and the range it reports, or why the rule's findings can't be pinned to the root. program is the calling
	// rule's, which the rule reads under its own declaration (rule.ViewProgramUnder). Nil until the rule
	// registers.
	Failures func(ruleContext rule.Context, program rule.Program, root *ast.Node) ([]CompilerBailout, string)
}

// compilationValidators are the validators upstream runs with Next's options, in pipeline order (see
// CompilerStage). They are the react-hooks rules the conformance bailout join counts, but for gating: a
// dynamic gating directive is read only under the `dynamicGating` option, which Next doesn't pass, so under
// Next it bails nothing.
//
// The rest of the eslint plugin's rules port validators Next's build leaves off (`validateNoSetStateInEffects`,
// `validateStaticComponents`, `validateNoImpureFunctionsInRender` and the others), so a finding of theirs is no
// bailout, and exhaustive-deps and void-use-memo port no validator at all.
var compilationValidators = []CompilationValidator{
	{Rule: "react-hooks/config", Category: CompilerBailoutCategoryConfiguration, Stage: CompilerStageLowering},
	{
		Rule:     "react-hooks/unsupported-syntax",
		Category: CompilerBailoutCategoryUnsupportedSyntax,
		Stage:    CompilerStageLowering,
	},
	{Rule: "react-hooks/use-memo", Category: CompilerBailoutCategoryUseMemo, Stage: CompilerStageUseMemo},
	{Rule: "react-hooks/rules-of-hooks", Category: CompilerBailoutCategoryHooks, Stage: CompilerStageHooks},
	{Rule: "react-hooks/immutability", Category: CompilerBailoutCategoryImmutability, Stage: CompilerStageEffects},
	{Rule: "react-hooks/globals", Category: CompilerBailoutCategoryGlobals, Stage: CompilerStageEffects},
	{
		Rule:     "react-hooks/incompatible-library",
		Category: CompilerBailoutCategoryIncompatibleLibrary,
		Stage:    CompilerStageEffects,
	},
	{Rule: "react-hooks/refs", Category: CompilerBailoutCategoryRefs, Stage: CompilerStageRefs},
	{
		Rule:     "react-hooks/set-state-in-render",
		Category: CompilerBailoutCategoryRenderSetState,
		Stage:    CompilerStageRenderSetState,
	},
	{
		Rule:     "react-hooks/preserve-manual-memoization",
		Category: CompilerBailoutCategoryPreserveManualMemo,
		Stage:    CompilerStagePreservedMemoization,
	},
}

// RegisterCompilationValidatorFailures hands in how a rule's validator answers for one root, from the rule's
// package initialization. It panics for a rule that ports no default-on validator, so a misspelled name fails
// at start rather than leaving the validator unanswered.
func RegisterCompilationValidatorFailures(
	ruleName string,
	failures func(ruleContext rule.Context, program rule.Program, root *ast.Node) ([]CompilerBailout, string),
) {
	for index := range compilationValidators {
		if compilationValidators[index].Rule == ruleName {
			compilationValidators[index].Failures = failures
			return
		}
	}
	// Invariant: only the rules compilationValidators names register, from their own package.
	panic("hir.RegisterCompilationValidatorFailures: " + ruleName + " ports no validator Next leaves on")
}

// CompilationValidators are the default-on validators in pipeline order, each with its Failures nil until its
// rule registers, so a test can name one that hasn't.
func CompilationValidators() []CompilationValidator {
	return append([]CompilationValidator(nil), compilationValidators...)
}
