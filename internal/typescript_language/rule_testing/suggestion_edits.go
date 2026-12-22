package rule_testing

import (
	"fmt"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// expectEachSuggestionHasAnEdit fails the test for a suggestion that carries no edit.
//
// A suggestion is an edit someone can make: `--json` hands it to a program to splice in, and the text views print it
// under its finding as something the rule offers to write. Words alone are advice, and the finding's own message is
// where a rule gives that. Asked here, the question covers every fixture of every rule, whatever its author was
// testing. The Go rules' harness asks it of theirs (analysistest.Run).
func expectEachSuggestionHasAnEdit(test *testing.T, diagnostics []rule.Diagnostic) {
	test.Helper()
	for _, complaint := range suggestionsWithNoEdit(diagnostics) {
		test.Error(complaint)
	}
}

// suggestionsWithNoEdit is a sentence for each suggestion among diagnostics that carries no edit, in order.
func suggestionsWithNoEdit(diagnostics []rule.Diagnostic) []string {
	var complaints []string
	for _, diagnostic := range diagnostics {
		for _, suggestion := range diagnostic.Suggestions {
			if len(suggestion.Fixes) == 0 {
				complaints = append(complaints, fmt.Sprintf(
					"%s offers %q with no edit; give the suggestion its edit, or say the advice in the finding",
					diagnostic.RuleName, suggestion.Message.Description))
			}
		}
	}
	return complaints
}
