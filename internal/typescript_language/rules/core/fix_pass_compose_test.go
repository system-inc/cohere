package core

import (
	"testing"

	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// The fixtures beside each rule apply one rule's fixes together and see nothing of the fix pass: not its
// overlap policy, which judges each edit of a repair on its own, and not the other rules whose fixes land
// in the same pass. The hazards a merged or retained fix answers live in exactly those two places, so the
// helpers here drive rules' fixes through the fix pass itself (#sxkq7wk).

// fixedThroughTheFixPass runs rules over source and drives their fixes through the fix pass to its
// fixpoint, asking every rule again after each pass, as a run does. ESLint's verifyAndFix is the
// expectation it is held to.
func fixedThroughTheFixPass(test *testing.T, source string, rules ...rule.Bound) string {
	test.Helper()
	result, fixTextError := edit.FixText("/Case.ts", source, func(_ string, text string) ([]edit.Proposal, error) {
		return proposalsOf(test, text, rules), nil
	}, edit.DefaultMaximumPasses)
	if fixTextError != nil {
		test.Fatalf("the fix pass failed: %v", fixTextError)
	}
	if !result.Converged {
		test.Fatalf("the fix pass did not converge in %d passes", result.Passes)
	}
	return result.Text
}

// fixedInOnePass is source after one pass of the rules' fixes through the fix pass, which is what an ESLint
// test row's `output` records: one pass of its SourceCodeFixer. Two passes are budgeted because the second,
// proposing nothing, is how FixText learns the file settled.
func fixedInOnePass(test *testing.T, source string, rules ...rule.Bound) string {
	test.Helper()
	proposed := false
	result, fixTextError := edit.FixText("/Case.ts", source, func(_ string, text string) ([]edit.Proposal, error) {
		if proposed {
			return nil, nil
		}
		proposed = true
		return proposalsOf(test, text, rules), nil
	}, 2)
	if fixTextError != nil {
		test.Fatalf("the fix pass failed: %v", fixTextError)
	}
	return result.Text
}

// proposalsOf is every rule's fixes against text, in the order the rules are given.
func proposalsOf(test *testing.T, text string, rules []rule.Bound) []edit.Proposal {
	test.Helper()
	proposals := []edit.Proposal{}
	for _, bound := range rules {
		ran := rule_testing.RunTypedVerbatimBound(test, bound, "Case.ts", text)
		proposals = append(proposals, edit.ProposalsFrom(ran.Diagnostics)...)
	}
	return proposals
}
