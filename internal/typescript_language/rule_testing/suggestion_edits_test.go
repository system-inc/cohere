package rule_testing

import (
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// A suggestion with no edit is complained of by its rule and words, wherever among a finding's suggestions it is, and
// one with an edit is not, even an edit that only removes text.
func TestASuggestionWithNoEditIsComplainedOf(test *testing.T) {
	test.Parallel()

	remove := []rule.Fix{rule.RemoveRange(core.NewTextRange(0, 3))}
	diagnostics := []rule.Diagnostic{
		{RuleName: "offers-nothing"},
		{RuleName: "offers-an-edit", Suggestions: []rule.Suggestion{
			{Message: rule.Message{Description: "Remove it."}, Fixes: remove},
		}},
		{RuleName: "offers-words", Suggestions: []rule.Suggestion{
			{Message: rule.Message{Description: "Remove it."}, Fixes: remove},
			{Message: rule.Message{Description: "Think again."}},
		}},
	}

	want := []string{
		`offers-words offers "Think again." with no edit; give the suggestion its edit, or say the advice in the finding`,
	}
	if got := suggestionsWithNoEdit(diagnostics); !slices.Equal(got, want) {
		test.Errorf("got %q, want %q", got, want)
	}
}

// TestAFindingThatOffersARewriteIsNamed: a finding with a fix is named and so is one with a suggestion, by its place
// and message, and one that offers nothing is not.
func TestAFindingThatOffersARewriteIsNamed(test *testing.T) {
	test.Parallel()
	written := []rule.Fix{{Range: core.NewTextRange(0, 3), Text: "written"}}
	complaints := rewritesOffered([]rule.Diagnostic{
		{Message: rule.Message{Id: "bare"}},
		{Message: rule.Message{Id: "fixed"}, Fixes: written},
		{Message: rule.Message{Id: "suggested"}, Suggestions: []rule.Suggestion{{Fixes: written}}},
	})
	if len(complaints) != 2 || !strings.HasPrefix(complaints[0], "finding 1, fixed, offers a rewrite") ||
		!strings.HasPrefix(complaints[1], "finding 2, suggested, offers a rewrite") {
		test.Fatalf("want the fixed and the suggested finding named, got %q", complaints)
	}
}
