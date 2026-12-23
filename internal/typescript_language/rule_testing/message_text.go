package rule_testing

import (
	"fmt"
	"testing"
	"unicode/utf8"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// expectMessagesInWholeCharacters fails the test for a message holding a byte that isn't UTF-8.
//
// Two things put one there. typescript-go starts the names it gives symbols that have none, such as a mapped type's
// `\xfetype`, with a byte no source can hold, so a rule that prints a symbol's name as it finds it can print one. And
// text cut at a byte count can end inside a character. A terminal shows either as a broken character, and `--json`
// replaces it. Asked here, the question covers every fixture of every rule.
func expectMessagesInWholeCharacters(test *testing.T, diagnostics []rule.Diagnostic) {
	test.Helper()
	for _, complaint := range messagesInBrokenCharacters(diagnostics) {
		test.Error(complaint)
	}
}

// messagesInBrokenCharacters is a sentence for each message among diagnostics, a finding's or a suggestion's, that
// holds a byte that isn't UTF-8, in order.
func messagesInBrokenCharacters(diagnostics []rule.Diagnostic) []string {
	var complaints []string
	complain := func(ruleName string, description string) {
		if !utf8.ValidString(description) {
			complaints = append(complaints, fmt.Sprintf("%s says %q, which holds a byte that isn't UTF-8; print a "+
				"nameless symbol in words, and cut text at a whole character", ruleName, description))
		}
	}
	for _, diagnostic := range diagnostics {
		complain(diagnostic.RuleName, diagnostic.Message.Description)
		for _, suggestion := range diagnostic.Suggestions {
			complain(diagnostic.RuleName, suggestion.Message.Description)
		}
	}
	return complaints
}
