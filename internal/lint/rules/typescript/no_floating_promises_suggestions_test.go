package typescript

import (
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/lint/rule"
)

// noFloatingPromisesSuggestion is one expected repair: the id it carries and the source it writes.
type noFloatingPromisesSuggestion struct {
	messageId string
	output    string
}

// applyNoFloatingPromisesSuggestion rewrites source with one suggestion's fixes, latest range
// first.
//
// Back to front matters here rather than being defensive: the parenthesizing repairs carry two
// fixes, an insert before the statement and an insert after the expression, and applying them in
// source order would shift the second one's offset by the length of the first.
func applyNoFloatingPromisesSuggestion(test *testing.T, source string, suggestion rule.Suggestion) string {
	test.Helper()
	fixes := append([]rule.Fix(nil), suggestion.Fixes...)
	sort.SliceStable(fixes, func(left, right int) bool { return fixes[left].Range.Pos() > fixes[right].Range.Pos() })
	edited := source
	for _, fix := range fixes {
		start, end := fix.Range.Pos(), fix.Range.End()
		if start < 0 || end > len(edited) || start > end {
			test.Fatalf("the suggestion proposes an out-of-range edit [%d,%d) over %d bytes", start, end, len(edited))
		}
		edited = edited[:start] + fix.Text + edited[end:]
	}
	return edited
}

// noFloatingPromisesSuggestionsCase is one upstream invalid case and the repairs each of its
// findings offers, in the order the rule offers them.
type noFloatingPromisesSuggestionsCase struct {
	name        string
	sourceText  string
	options     rule.Given[NoFloatingPromisesOptions]
	suggestions [][]noFloatingPromisesSuggestion
}

func TestNoFloatingPromisesSuggestionsRewriteTheSource(test *testing.T) {
	test.Parallel()

	cases := slices.Concat(
		noFloatingPromisesSuggestionsUpstreamCases0Through19(),
		noFloatingPromisesSuggestionsUpstreamCases20Through42(),
		noFloatingPromisesSuggestionsUpstreamCases43Through96(),
	)
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runNoFloatingPromises(test, testCase.sourceText, testCase.options)
			if len(result.Diagnostics) != len(testCase.suggestions) {
				test.Fatalf("want %d findings, got %d", len(testCase.suggestions), len(result.Diagnostics))
			}
			// The harness trims the fixture before building the program, so every offset the rule
			// computed is against the trimmed text rather than against the literal above. The expected
			// output is trimmed exactly the same way rather than with a two-sided trim, because a
			// leading space this repair leaves behind is meaningful and a symmetric trim eats it.
			source := strings.TrimSpace(testCase.sourceText)
			for diagnosticIndex, wantSuggestions := range testCase.suggestions {
				gotSuggestions := result.Diagnostics[diagnosticIndex].Suggestions
				if len(gotSuggestions) != len(wantSuggestions) {
					test.Fatalf(
						"finding %d offers %d suggestions, want %d",
						diagnosticIndex,
						len(gotSuggestions),
						len(wantSuggestions),
					)
				}
				for suggestionIndex, want := range wantSuggestions {
					got := gotSuggestions[suggestionIndex]
					if got.Message.Id != want.messageId {
						test.Errorf(
							"finding %d suggestion %d has id %q, want %q",
							diagnosticIndex,
							suggestionIndex,
							got.Message.Id,
							want.messageId,
						)
					}
					applied := applyNoFloatingPromisesSuggestion(test, source, got)
					if applied != strings.TrimSpace(want.output) {
						test.Errorf(
							"finding %d suggestion %d rewrote the source to\n%q\nwant\n%q",
							diagnosticIndex,
							suggestionIndex,
							applied,
							strings.TrimSpace(want.output),
						)
					}
				}
			}
		})
	}
}
