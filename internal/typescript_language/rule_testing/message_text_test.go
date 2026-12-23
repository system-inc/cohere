package rule_testing

import (
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// A message holding a byte that isn't UTF-8 is complained of by its rule and words, a finding's or a suggestion's, and
// one holding a wide character whole is not.
func TestAMessageInBrokenCharactersIsComplainedOf(test *testing.T) {
	test.Parallel()
	diagnostics := []rule.Diagnostic{
		{RuleName: "whole", Message: rule.Message{Description: "Says 語 whole."}},
		{RuleName: "internal-name", Message: rule.Message{Description: "Says \xfetype."}},
		{RuleName: "suggests", Message: rule.Message{Description: "Whole."}, Suggestions: []rule.Suggestion{
			{Message: rule.Message{Description: "Cut \xe8\xaa..."}},
		}},
	}
	const advice = `, which holds a byte that isn't UTF-8; print a nameless symbol in words, and cut text at a ` +
		`whole character`
	want := []string{
		`internal-name says "Says \xfetype."` + advice,
		`suggests says "Cut \xe8\xaa..."` + advice,
	}
	if got := messagesInBrokenCharacters(diagnostics); !slices.Equal(got, want) {
		test.Errorf("got %q, want %q", got, want)
	}
}
