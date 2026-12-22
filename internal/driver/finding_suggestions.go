package driver

import (
	"github.com/system-inc/cohere/internal/go_language/contract"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// A rule may offer a suggestion beside its finding: a repair no run applies, since it changes what the code means and
// only a person can agree to that (rule.Suggestion). The text views say each one on a line of its own under the
// finding, and no line says one without saying it was not applied, so none reads as a fix that ran.

// findingSuggestion is one repair a rule offered beside a finding and cohere did not apply.
type findingSuggestion struct {
	Message string
}

// ruleSuggestions is what a TypeScript rule offered beside diagnostic, in the rule's order.
func ruleSuggestions(diagnostic rule.Diagnostic) []findingSuggestion {
	suggestions := make([]findingSuggestion, 0, len(diagnostic.Suggestions))
	for _, offered := range diagnostic.Suggestions {
		message := singleLineDescription(offered.Message.Description)
		suggestions = append(suggestions, findingSuggestion{Message: message})
	}
	return suggestions
}

// contractSuggestions is what a child's finding record offered, in the record's order.
func contractSuggestions(offered []contract.Suggestion) []findingSuggestion {
	suggestions := make([]findingSuggestion, 0, len(offered))
	for _, suggestion := range offered {
		suggestions = append(suggestions, findingSuggestion{Message: singleLineDescription(suggestion.Message)})
	}
	return suggestions
}

// saidSuggestion is a suggestion as a reader of the text views knows it: the rule that offered it and its words.
type saidSuggestion struct {
	rule    string
	message string
}

// suggestionLines is the lines a text view prints under finding for what its rule offered. A suggestion in the
// finding's own words is left out, since the line above it just said them, and `--json` still holds its edit. So are
// words the run already printed for the rule, so one that says a thing of a hundred findings says it under the first.
// The lines are indented, which is how a reader of the findings tells a line about one from a finding
// (internal/differential).
//
// Mutates: invocation the run remembers the words it returns, so a later finding of the rule does not repeat them
func suggestionLines(invocation *cohereInvocation, finding runFinding, suggestions []findingSuggestion) []string {
	var lines []string
	for _, suggestion := range suggestions {
		said := saidSuggestion{rule: finding.Rule, message: suggestion.Message}
		if suggestion.Message == finding.Message || invocation.suggestionsSaid[said] {
			continue
		}
		if invocation.suggestionsSaid == nil {
			invocation.suggestionsSaid = map[saidSuggestion]bool{}
		}
		invocation.suggestionsSaid[said] = true
		lines = append(lines, "  "+invocation.output.Style.dim("· suggestion, not applied: "+suggestion.Message))
	}
	return lines
}
