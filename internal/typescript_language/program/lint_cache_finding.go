package program

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// LintCacheFinding is one finding, flattened.
//
// rule.Diagnostic carries a *ast.SourceFile belonging to a program that no longer exists by
// the time this is read back, so the file is implied by the entry rather than stored per
// finding.
//
// MessageDescription holds the rendered text. An earlier version of this comment said text was
// "derived from the id when a finding is rendered" and therefore safe to omit. That was untrue,
// and the field was absent because of it. Nothing in this tree derives text from an id: there is
// no id-to-text table, and `printRuleDiagnostic` prints the description itself (`Diagnostic.Words`). Measured
// 2026-08-25 over `internal/rules`: 340 message ids, of which 11 build their description with
// `fmt.Sprintf` from runtime values, so for those one id maps to many strings and no table could
// exist. A cached finding replaying only the id would print an empty or wrong sentence beside a
// correct file, range and rule: the right metadata carrying the wrong message, which is the one
// failure here that looks exactly like success.
//
// The text is stored rather than the 11 being refused because refusing them buys bytes with a
// standing per-rule obligation, and this format already depends on `ProgramReads` carrying one.
// The size scales the right way: the artifact grows with a dirty tree, which is the run where
// this cache saves least, because changed files are recomputed anyway.
//
// Message ids are not unique on their own, which is a second reason the id could never have been
// the key. `unexpected` carries five distinct descriptions across six core rules, colliding across
// rules and never within one, so the honest identity of a message is the pair (RuleName,
// MessageId). Lookups key on the pair even though the text is now stored, so nobody later assumes
// ids are unique.
//
// Its fix and suggestions are stored whole, so a file holding a fixable finding replays like any other
// rather than being judged again on every run. A fix is a replacement over a range of the file's text, and
// one replayed over another text would corrupt the file it claims to repair. An entry replays only over the
// text it was recorded from (LintCacheEntry.ContentHash), which a byte order mark is no part of, and the fix
// phase measures the file it writes for itself (edit.Proposal.MeasuredOn).
type LintCacheFinding struct {
	RuleName string
	Start    int32
	End      int32

	// MessageId identifies the message within its rule. Not unique across rules; see above.
	MessageId string

	// MessageDescription is the rendered sentence, stored because nothing can rebuild it.
	MessageDescription string

	// Fixes is the edits the fix phase may apply, and Suggestions the ones only a person may.
	Fixes       []LintCacheEdit
	Suggestions []LintCacheSuggestion

	// WouldDelete is the text of each comment the finding's fix would have deleted, which is why Fixes is empty.
	WouldDelete []string
}

// LintCacheEdit is one replacement a finding proposes, over the file's text as it was judged.
//
// One that puts a byte order mark in, or takes it out, edits no text. It is the replacement that would do it if the
// mark stood just before the text's first byte: Start is beforeText, End too for a mark put in and 0 for one taken
// out, and Text is the mark or nothing. No edit of the text starts before it, so no other reads as one of these.
type LintCacheEdit struct {
	Start int32
	End   int32
	Text  string
}

// LintCacheSuggestion is one change a finding offers, with the words it is offered in.
type LintCacheSuggestion struct {
	MessageId          string
	MessageDescription string
	Edits              []LintCacheEdit

	// Deletes is the text of each comment the change would delete.
	Deletes []string
}

// cachedFinding is diagnostic as an entry keeps it.
func cachedFinding(diagnostic rule.Diagnostic) LintCacheFinding {
	finding := LintCacheFinding{
		RuleName:           diagnostic.RuleName,
		Start:              int32(diagnostic.Range.Pos()),
		End:                int32(diagnostic.Range.End()),
		MessageId:          diagnostic.Message.Id,
		MessageDescription: diagnostic.Message.Description,
		Fixes:              cachedEdits(diagnostic.Fixes),
		WouldDelete:        diagnostic.WouldDelete,
	}
	for _, suggestion := range diagnostic.Suggestions {
		finding.Suggestions = append(finding.Suggestions, LintCacheSuggestion{
			MessageId:          suggestion.Message.Id,
			MessageDescription: suggestion.Message.Description,
			Edits:              cachedEdits(suggestion.Fixes),
			Deletes:            suggestion.Deletes,
		})
	}
	return finding
}

// beforeText is where an edit of the byte order mark starts (LintCacheEdit).
const beforeText = -1

// cachedEdits is fixes as an entry keeps them, nil when there are none.
func cachedEdits(fixes []rule.Fix) []LintCacheEdit {
	var edits []LintCacheEdit
	for _, fix := range fixes {
		switch fix.ByteOrderMark {
		case rule.ByteOrderMarkInserted:
			edits = append(edits, LintCacheEdit{Start: beforeText, End: beforeText, Text: rule.ByteOrderMarkText})
			continue
		case rule.ByteOrderMarkRemoved:
			edits = append(edits, LintCacheEdit{Start: beforeText})
			continue
		}
		edits = append(edits, LintCacheEdit{
			Start: int32(fix.Range.Pos()),
			End:   int32(fix.Range.End()),
			Text:  fix.Text,
		})
	}
	return edits
}

// diagnostic is the finding as its rule reported it, on sourceFile, whose bytes are the ones it was recorded under.
func (finding LintCacheFinding) diagnostic(sourceFile *ast.SourceFile) rule.Diagnostic {
	replayed := rule.Diagnostic{
		RuleName:   finding.RuleName,
		Range:      core.NewTextRange(int(finding.Start), int(finding.End)),
		Message:    rule.Message{Id: finding.MessageId, Description: finding.MessageDescription},
		SourceFile: sourceFile,
		Fixes:      proposedFixes(finding.Fixes),

		WouldDelete: finding.WouldDelete,
	}
	for _, suggestion := range finding.Suggestions {
		replayed.Suggestions = append(replayed.Suggestions, rule.Suggestion{
			Message: rule.Message{Id: suggestion.MessageId, Description: suggestion.MessageDescription},
			Fixes:   proposedFixes(suggestion.Edits),
			Deletes: suggestion.Deletes,
		})
	}
	return replayed
}

// proposedFixes is edits as a rule proposes them, nil when there are none.
func proposedFixes(edits []LintCacheEdit) []rule.Fix {
	var fixes []rule.Fix
	for _, edit := range edits {
		if edit.Start == beforeText {
			if edit.Text == "" {
				fixes = append(fixes, rule.RemoveByteOrderMark())
			} else {
				fixes = append(fixes, rule.InsertByteOrderMark())
			}
			continue
		}
		fixes = append(fixes, rule.Fix{Range: core.NewTextRange(int(edit.Start), int(edit.End)), Text: edit.Text})
	}
	return fixes
}

// editSize is about how many bytes the finding's edits take in the cache: their texts, and two offsets each.
func (finding LintCacheFinding) editSize() int {
	const offsets = 8
	size := 0
	for _, edit := range finding.Fixes {
		size += len(edit.Text) + offsets
	}
	for _, suggestion := range finding.Suggestions {
		for _, edit := range suggestion.Edits {
			size += len(edit.Text) + offsets
		}
	}
	return size
}

// words is every text the finding holds: what it says, what its edits write, and the comments it names.
func (finding LintCacheFinding) words() []string {
	words := append([]string{finding.MessageDescription}, finding.WouldDelete...)
	for _, edit := range finding.Fixes {
		words = append(words, edit.Text)
	}
	for _, suggestion := range finding.Suggestions {
		words = append(append(words, suggestion.MessageDescription), suggestion.Deletes...)
		for _, edit := range suggestion.Edits {
			words = append(words, edit.Text)
		}
	}
	return words
}

// MessageKey is the honest identity of a message: the pair, never the id alone.
func (finding LintCacheFinding) MessageKey() (string, string) {
	return finding.RuleName, finding.MessageId
}
