package driver

import (
	"slices"

	"github.com/system-inc/cohere/internal/go_language/contract"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// A rule may offer a suggestion beside its finding: a repair no run applies, since it changes what the code means and
// only a person can agree to that (rule.Suggestion). The text views say each one on a line of its own under the
// finding, and no line says one without saying it was not applied, so none reads as a fix that ran. `--json` holds each
// one with its edits in the finding's line.

// findingSuggestion is one repair a rule offered beside a finding and cohere did not apply.
type findingSuggestion struct {
	// MessageId names which of the rule's messages this is. Absent where the rule's language gives its suggestions
	// none, as Go's and Swift's do.
	MessageId string `json:"messageId,omitempty"`
	Message   string `json:"message"`
	// Edits are what the repair writes, all in the finding's own file, counted from its first byte
	// (editsFromFirstByte).
	Edits []contract.Edit `json:"edits"`
	// Deletes is the text of each comment the repair deletes (rule.Suggestion). Absent for none, and for Go's and
	// Swift's.
	Deletes []string `json:"deletes,omitempty"`
}

// byteOrderMarkLength is a byte order mark's length in UTF-8.
const byteOrderMarkLength = len(rule.ByteOrderMarkText)

// ruleSuggestions is what a TypeScript rule offered beside diagnostic, in the rule's order.
func ruleSuggestions(diagnostic rule.Diagnostic) []findingSuggestion {
	suggestions := make([]findingSuggestion, 0, len(diagnostic.Suggestions))
	path, _, _ := diagnostic.Location()
	for _, offered := range diagnostic.Suggestions {
		var markEdits []contract.Edit
		var edits []contract.Edit
		for _, fix := range offered.Fixes {
			switch fix.ByteOrderMark {
			case rule.ByteOrderMarkInserted:
				markEdits = append(markEdits, contract.Edit{Text: rule.ByteOrderMarkText})
			case rule.ByteOrderMarkRemoved:
				markEdits = append(markEdits, contract.Edit{End: byteOrderMarkLength})
			default:
				edits = append(edits, contract.Edit{Start: fix.Range.Pos(), End: fix.Range.End(), Text: fix.Text})
			}
		}
		suggestions = append(suggestions, findingSuggestion{
			MessageId: offered.Message.Id,
			Message:   singleLineDescription(offered.Message.Description),
			// The compiler's reader drops a mark (program.StartsWithByteOrderMark).
			// An edit of the mark itself is already counted from the file's first byte.
			Edits:   slices.Insert(editsFromFirstByte(path, true, edits), 0, markEdits...),
			Deletes: offered.Deletes,
		})
	}
	return suggestions
}

// contractSuggestions is what a child's finding record offered, in the record's order. dropsByteOrderMark is the
// child's language's (contractLanguage.DropsByteOrderMark).
func contractSuggestions(record *contractFindingRecord, dropsByteOrderMark bool) []findingSuggestion {
	suggestions := make([]findingSuggestion, 0, len(record.Suggestions))
	for _, offered := range record.Suggestions {
		suggestions = append(suggestions, findingSuggestion{
			Message: singleLineDescription(offered.Message),
			Edits:   editsFromFirstByte(record.File, dropsByteOrderMark, offered.Fixes),
		})
	}
	return suggestions
}

// editsFromFirstByte is edits, measured by a reader of the file at path, as every reader of `--json` applies them: into
// the file's own bytes, counted from the first. A reader that drops a leading byte order mark (dropsByteOrderMark)
// measures from after it, so each offset is three short in a file that has one, and an edit spliced there would cut
// into the code before its place. No other step adds the mark back: the fix phase reads the file's bytes itself and
// asks the rules again. A UTF-16 file has no UTF-8 offsets of its own, so its edits count into its text written as
// UTF-8, the mark included.
func editsFromFirstByte(path string, dropsByteOrderMark bool, edits []contract.Edit) []contract.Edit {
	placed := append([]contract.Edit{}, edits...)
	if len(placed) == 0 || !dropsByteOrderMark || !program.StartsWithByteOrderMark(path) {
		return placed
	}
	for index := range placed {
		placed[index].Start += byteOrderMarkLength
		placed[index].End += byteOrderMarkLength
	}
	return placed
}

// saidSuggestion is a suggestion as a reader of the text views knows it: the rule that offered it and its words.
type saidSuggestion struct {
	rule    string
	message string
}

// suggestionLines is the lines a text view prints under finding for what its rule offered. A suggestion in the
// finding's own words is left out, since the line above it just said them, and `--json` still holds its edit. So are
// words the run already printed for the rule, so one that says a thing of a hundred findings says it under the first.
// One that deletes a comment says so, whatever its own words are (sayingItDeletes).
// The lines are indented, which is how a reader of the findings tells a line about one from a finding
// (internal/differential).
//
// Mutates: invocation the run remembers the words it returns, so a later finding of the rule does not repeat them
func suggestionLines(invocation *cohereInvocation, finding runFinding, suggestions []findingSuggestion) []string {
	var lines []string
	for _, suggestion := range suggestions {
		said := saidSuggestion{rule: finding.Rule, message: sayingItDeletes(suggestion.Message, suggestion.Deletes)}
		if said.message == finding.Message || invocation.suggestionsSaid[said] {
			continue
		}
		if invocation.suggestionsSaid == nil {
			invocation.suggestionsSaid = map[saidSuggestion]bool{}
		}
		invocation.suggestionsSaid[said] = true
		lines = append(lines, "  "+invocation.output.Style.dim("· suggestion, not applied: "+said.message))
	}
	return lines
}
