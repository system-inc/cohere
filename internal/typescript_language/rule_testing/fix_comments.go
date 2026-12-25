package rule_testing

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/comment_ranges"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/comments"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// leftOutListVariable names the file listCommentsLeftOut appends to.
const leftOutListVariable = "COHERE_COMMENTS_LEFT_OUT_LIST"

// commentLeftOut is one comment a repair leaves out of the source it writes.
type commentLeftOut struct {
	Text  string `json:"text"`
	Start int    `json:"start"`
	End   int    `json:"end"`

	// StillInText is whether the comment's words are in the rewritten source all the same, where they are no comment:
	// in a string, a template or the text of an element, or behind the start of another comment.
	StillInText bool `json:"stillInText"`

	// MissedByNodeScan is whether comments.All, the list the rules share, does not hold the comment.
	MissedByNodeScan bool `json:"missedByNodeScan"`
}

// commentsLeftOut is each comment of sourceFile that is no comment of the source fixes write, and that source. The two
// sources are parsed and their comments compared, spacing aside, so a comment written into a string counts as left out.
// Of equal comments, the last ones are named when the rewritten source holds fewer. False where either source doesn't
// parse, or an edit is out of range or overlaps another, which are other checks' to say.
func commentsLeftOut(sourceFile *ast.SourceFile, fixes []rule.Fix) ([]commentLeftOut, string, bool) {
	source := sourceFile.Text()
	rewritten, isApplied := withFixes(source, fixes)
	if !isApplied || len(sourceFile.Diagnostics()) > 0 {
		return nil, "", false
	}
	if parses, _ := edit.Parses(sourceFile.FileName().AsString(), rewritten); !parses {
		return nil, rewritten, false
	}
	after := parser.ParseSourceFile(ast.SourceFileParseOptions{
		FileName: sourceFile.FileName(),
		PathKey:  sourceFile.PathKey(),
	}, rewritten, sourceFile.ScriptKind)
	if after == nil || len(after.Diagnostics()) > 0 {
		return nil, rewritten, false
	}

	kept := map[string]int{}
	for _, comment := range comment_ranges.Of(after) {
		kept[withoutSpacing(rewritten[comment.Start:comment.End])]++
	}
	shared := map[int]bool{}
	for _, comment := range comments.All(sourceFile) {
		shared[comment.Range.Pos()] = true
	}
	var leftOut []commentLeftOut
	for _, comment := range comment_ranges.Of(sourceFile) {
		words := withoutSpacing(source[comment.Start:comment.End])
		if kept[words] > 0 {
			kept[words]--
			continue
		}
		leftOut = append(leftOut, commentLeftOut{
			Text:             source[comment.Start:comment.End],
			Start:            comment.Start,
			End:              comment.End,
			StillInText:      strings.Contains(withoutSpacing(rewritten), words),
			MissedByNodeScan: !shared[comment.Start],
		})
	}
	return leftOut, rewritten, true
}

// withFixes is source with every one of fixes applied, and false where one is out of range or two overlap.
func withFixes(source string, fixes []rule.Fix) (string, bool) {
	ordered := slices.Clone(fixes)
	slices.SortStableFunc(ordered, func(left rule.Fix, right rule.Fix) int {
		if left.Range.Pos() != right.Range.Pos() {
			return left.Range.Pos() - right.Range.Pos()
		}
		return left.Range.End() - right.Range.End()
	})
	rewritten, limit := source, len(source)
	for _, fix := range slices.Backward(ordered) {
		if fix.Range.Pos() < 0 || fix.Range.Pos() > fix.Range.End() || fix.Range.End() > limit {
			return "", false
		}
		rewritten = rewritten[:fix.Range.Pos()] + fix.Text + rewritten[fix.Range.End():]
		limit = fix.Range.Pos()
	}
	return rewritten, true
}

// withoutSpacing is text with every whitespace character taken out.
func withoutSpacing(text string) string {
	return strings.Map(func(character rune) rune {
		if unicode.IsSpace(character) {
			return -1
		}
		return character
	}, text)
}

// leftOutRow is one repair that leaves a comment out, as the list holds it.
type leftOutRow struct {
	Test         string           `json:"test"`
	Rule         string           `json:"rule"`
	MessageId    string           `json:"messageId"`
	IsSuggestion bool             `json:"isSuggestion"`
	FindingStart int              `json:"findingStart"`
	FindingEnd   int              `json:"findingEnd"`
	LeftOut      []commentLeftOut `json:"leftOut"`
	FileName     string           `json:"fileName"`
	Source       string           `json:"source"`
	Rewritten    string           `json:"rewritten"`
}

// listCommentsLeftOut appends each repair among diagnostics that leaves a comment out to the file leftOutListVariable
// names, a row of JSON each, and one row with no rule for a fixture that had a comment and a repair, whatever became of
// it. It does nothing without the variable, and fails no test.
func listCommentsLeftOut(test *testing.T, subject *ast.SourceFile, diagnostics []rule.Diagnostic) {
	test.Helper()
	path := os.Getenv(leftOutListVariable)
	if path == "" {
		return
	}
	var lines []byte
	add := func(row leftOutRow) {
		line, encodeError := json.Marshal(row)
		if encodeError != nil {
			test.Fatalf("writing a row: %v", encodeError)
		}
		lines = append(append(lines, line...), '\n')
	}
	for _, diagnostic := range diagnostics {
		sourceFile := subject
		if diagnostic.SourceFile != nil {
			sourceFile = diagnostic.SourceFile
		}
		list := func(messageId string, fixes []rule.Fix, isSuggestion bool) {
			source := sourceFile.Text()
			if len(fixes) == 0 || !strings.Contains(source, "//") && !strings.Contains(source, "/*") {
				return
			}
			leftOut, rewritten, isJudged := commentsLeftOut(sourceFile, fixes)
			row := leftOutRow{
				Test:         test.Name(),
				Rule:         diagnostic.RuleName,
				MessageId:    messageId,
				IsSuggestion: isSuggestion,
			}
			if !isJudged {
				row.FileName = "not judged"
			}
			if len(leftOut) > 0 {
				row.FindingStart, row.FindingEnd = diagnostic.Range.Pos(), diagnostic.Range.End()
				row.LeftOut, row.FileName = leftOut, sourceFile.FileName().AsString()
				row.Source, row.Rewritten = source, rewritten
			}
			add(row)
		}
		list(diagnostic.Message.Id, diagnostic.Fixes, false)
		for _, suggestion := range diagnostic.Suggestions {
			list(suggestion.Message.Id, suggestion.Fixes, true)
		}
	}
	if len(lines) == 0 {
		return
	}
	file, openError := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if openError != nil {
		test.Fatalf("opening the list: %v", openError)
	}
	_, writeError := file.Write(lines)
	if closeError := file.Close(); writeError != nil || closeError != nil {
		test.Fatalf("writing the list: %v, %v", writeError, closeError)
	}
}
