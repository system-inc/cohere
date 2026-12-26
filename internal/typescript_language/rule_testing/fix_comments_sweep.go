package rule_testing

import (
	"encoding/json"
	"fmt"
	"os"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/comment_ranges"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// The sweep puts a comment of its own into each gap of what a repair rewrites, asks the rule again, and says whether
// the repair it then offers keeps the comment. It answers for the shapes no fixture's author wrote a comment into.

// sweptBlock and sweptLine are the comments the sweep puts in.
const (
	sweptBlock = "/* put in by the sweep */"
	sweptLine  = "// put in by the sweep"
)

// sweepWrites is held while a test writes its rows, since the tests of a binary share one list.
var sweepWrites sync.Mutex

// sweptRow is one try, as the list holds it, or one repair of a source the sweep can't try, its outcome "not tried".
type sweptRow struct {
	Rule         string `json:"rule"`
	MessageId    string `json:"messageId"`
	IsSuggestion bool   `json:"isSuggestion"`
	IsLine       bool   `json:"isLine"`
	Outcome      string `json:"outcome"`
	Source       string `json:"source,omitempty"`
	Rewritten    string `json:"rewritten,omitempty"`
}

// isSwept is whether source is one the sweep made.
func isSwept(source string) bool {
	return strings.Contains(source, "put in by the sweep")
}

// sweepComments runs the sweep over result's repairs. again runs the same rule over another source in the subject's
// place. It does nothing unless COHERE_COMMENTS_SWEEP_LIST names a file, and fails no test.
func sweepComments(test *testing.T, result Result, again func(source string) Result) {
	test.Helper()
	path := os.Getenv("COHERE_COMMENTS_SWEEP_LIST")
	source := result.SourceFile.Text()
	if path == "" || isSwept(source) {
		return
	}
	var lines []byte
	write := func(row sweptRow) {
		line, encodeError := json.Marshal(row)
		if encodeError != nil {
			test.Fatalf("writing a row: %v", encodeError)
		}
		lines = append(append(lines, line...), '\n')
	}
	sweep := func(diagnostic rule.Diagnostic, messageId string, fixes []rule.Fix, isSuggestion bool) {
		if len(fixes) == 0 {
			return
		}
		row := sweptRow{Rule: diagnostic.RuleName, MessageId: messageId, IsSuggestion: isSuggestion}
		// A tree of broken code can take code for text, and cohere makes no fix there. A repair of another file has no
		// place in this source.
		if len(result.SourceFile.Diagnostics()) > 0 ||
			diagnostic.SourceFile != nil && diagnostic.SourceFile != result.SourceFile {
			row.Outcome = "not tried"
			write(row)
			return
		}
		places := placesIn(result.SourceFile, fixes)
		if len(places) == 0 {
			// Such as a fix that changes one name, or text inside a string. Its rule is still on the list.
			row.Outcome = "no gap"
			write(row)
		}
		for _, place := range places {
			for _, isLine := range []bool{false, true} {
				words, written := sweptBlock, " "+sweptBlock+" "
				if isLine {
					words, written = sweptLine, " "+sweptLine+"\n"
				}
				row.IsLine, row.Source, row.Rewritten = isLine, "", ""
				swept := source[:place] + written + source[place:]
				if parses, _ := edit.Parses(result.SourceFile.FileName().AsString(), swept); !parses {
					row.Outcome = "no gap"
				} else if tried, crash := crashOf(func() Result { return again(swept) }); crash != "" {
					row.Outcome, row.Source, row.Rewritten = "crash", swept, crash
				} else {
					row.Outcome, row.Source, row.Rewritten = sweptOutcome(tried, words, messageId, isSuggestion)
				}
				write(row)
			}
		}
	}
	// As the rules reported them, since one the guard holds has no edits left.
	for _, diagnostic := range result.reported {
		sweep(diagnostic, diagnostic.Message.Id, diagnostic.Fixes, false)
		for _, suggestion := range diagnostic.Suggestions {
			sweep(diagnostic, suggestion.Message.Id, suggestion.Fixes, true)
		}
	}
	appendSweptLines(test, path, lines)
}

// appendSweptLines adds lines to the list at path.
func appendSweptLines(test *testing.T, path string, lines []byte) {
	test.Helper()
	sweepWrites.Lock()
	defer sweepWrites.Unlock()
	file, openError := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if openError != nil {
		test.Fatalf("opening the list: %v", openError)
	}
	_, writeError := file.Write(lines)
	if closeError := file.Close(); writeError != nil || closeError != nil {
		test.Fatalf("writing the list: %v, %v", writeError, closeError)
	}
}

// crashOf is what run returns, or its panic and the first lines of the stack that name a rule.
func crashOf(run func() Result) (result Result, crash string) {
	defer func() {
		if recovered := recover(); recovered != nil {
			crash = fmt.Sprint(recovered)
			for line := range strings.Lines(string(debug.Stack())) {
				if strings.Contains(line, "/typescript_language/rules/") && len(crash) < 1000 {
					crash += "\n" + strings.Trim(line, "\t\n ")
				}
			}
		}
	}()
	return run(), ""
}

// sweptOutcome is what became of the swept comment in the repairs of tried under messageId, and the source where
// it was held, said or left out, with what the repair writes for the last.
func sweptOutcome(tried Result, words string, messageId string, isSuggestion bool) (string, string, string) {
	source := tried.SourceFile.Text()
	isComment := slices.ContainsFunc(comment_ranges.Of(tried.SourceFile), func(comment comment_ranges.Range) bool {
		return source[comment.Start:comment.End] == words
	})
	if len(tried.SourceFile.Diagnostics()) > 0 || !isComment {
		return "no gap", "", ""
	}
	outcome, before := "no repair", ""
	for index, diagnostic := range tried.Diagnostics {
		if disagreement := guardDisagreement(tried.SourceFile, tried.reported[index], diagnostic); disagreement != "" {
			return "misjudged", source, disagreement
		}
		if isSuggestion {
			for place, suggestion := range offeredOf(tried.reported[index], diagnostic) {
				if suggestion == nil && tried.reported[index].Suggestions[place].Message.Id == messageId {
					outcome, before = "withheld", source
				}
			}
		}
		offered := [][]rule.Fix{}
		var says []string
		if !isSuggestion && diagnostic.Message.Id == messageId {
			offered = append(offered, diagnostic.Fixes)
		}
		for _, suggestion := range diagnostic.Suggestions {
			if isSuggestion && suggestion.Message.Id == messageId {
				offered = append(offered, suggestion.Fixes)
				says = append(says, suggestion.Deletes...)
			}
		}
		for _, fixes := range offered {
			if len(fixes) == 0 {
				if slices.Contains(diagnostic.WouldDelete, words) {
					outcome, before = "held", source
				} else if len(diagnostic.WouldDelete) > 0 && outcome != "held" {
					outcome = "held for another"
				}
				continue
			}
			leftOut, rewritten, isJudged := commentsLeftOut(tried.SourceFile, fixes)
			if slices.Contains(says, words) {
				return "said", source, ""
			}
			if !isJudged {
				return "not judged", source, rewritten
			}
			if outcome == "no repair" {
				outcome = "kept"
			}
			for _, comment := range leftOut {
				if comment.Text == words {
					return "left out", source, rewritten
				}
			}
		}
	}
	return outcome, before, ""
}

// placesIn is every offset where a comment may stand between two tokens of what fixes change in sourceFile, in order.
// An offset in the middle of a sign, such as `=>`, is among them, and is no gap once tried.
func placesIn(sourceFile *ast.SourceFile, fixes []rule.Fix) []int {
	source := sourceFile.Text()
	isName := func(character byte) bool {
		return character == '_' || character == '$' || character >= 0x80 ||
			character >= '0' && character <= '9' || character >= 'a' && character <= 'z' ||
			character >= 'A' && character <= 'Z'
	}
	texts := textsOf(sourceFile)
	isInText := func(place int) bool {
		_, isInside := slices.BinarySearchFunc(texts, place, func(text core.TextRange, place int) int {
			switch {
			case text.End() <= place:
				return -1
			case text.Pos() >= place:
				return 1
			}
			return 0
		})
		return isInside
	}
	var places []int
	for _, fix := range fixes {
		start, end, text := fix.Range.Pos(), fix.Range.End(), fix.Text
		if start < 0 || start > end || end > len(source) {
			continue
		}
		for start < end && text != "" && source[start] == text[0] {
			start, text = start+1, text[1:]
		}
		for start < end && text != "" && source[end-1] == text[len(text)-1] {
			end, text = end-1, text[:len(text)-1]
		}
		for place := start; place <= end; place++ {
			isInName := place > 0 && place < len(source) && isName(source[place-1]) && isName(source[place])
			isAfterSpace := place > 0 && strings.ContainsRune(" \t\r\n", rune(source[place-1]))
			if !isInName && !isAfterSpace && !isInText(place) {
				places = append(places, place)
			}
		}
	}
	slices.Sort(places)
	return slices.Compact(places)
}

// textsOf is each string, template part, pattern and JSX text of sourceFile, in source order. No comment stands inside
// one, and a long one has more offsets than all the gaps of its file.
func textsOf(sourceFile *ast.SourceFile) []core.TextRange {
	var texts []core.TextRange
	var visit ast.Visitor
	visit = func(node *ast.Node) bool {
		switch node.Kind {
		case ast.KindStringLiteral, ast.KindNoSubstitutionTemplateLiteral, ast.KindTemplateHead,
			ast.KindTemplateMiddle, ast.KindTemplateTail, ast.KindRegularExpressionLiteral, ast.KindJsxText:
			start := node.Pos()
			if node.Kind != ast.KindJsxText {
				start = scanner.SkipTrivia(sourceFile.Text(), node.Pos())
			}
			texts = append(texts, core.NewTextRange(start, node.End()))
		}
		return node.ForEachChild(visit)
	}
	sourceFile.AsNode().ForEachChild(visit)
	slices.SortFunc(texts, func(first core.TextRange, second core.TextRange) int { return first.Pos() - second.Pos() })
	return texts
}
