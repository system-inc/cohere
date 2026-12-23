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

// ExpectNoRewrite asserts that findings offer no rewrite at all, neither a fix nor a suggestion. A rule can write code
// either way, so a test of what a rule leaves alone that looks at the fixes only still passes where the rule suggests
// the rewrite it must not write.
func ExpectNoRewrite(test *testing.T, findings []rule.Diagnostic) {
	test.Helper()
	for _, complaint := range rewritesOffered(findings) {
		test.Error(complaint)
	}
}

// rewritesOffered is a sentence for each finding that offers a fix or a suggestion, in order.
func rewritesOffered(findings []rule.Diagnostic) []string {
	var complaints []string
	for index, finding := range findings {
		if len(finding.Fixes) != 0 || len(finding.Suggestions) != 0 {
			complaints = append(complaints, fmt.Sprintf("finding %d, %s, offers a rewrite: fixes %+v, suggestions %+v",
				index, finding.Message.Id, finding.Fixes, finding.Suggestions))
		}
	}
	return complaints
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
