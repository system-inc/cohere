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

// placesPerRepair is how many gaps of one repair the sweep tries, and triesPerMessage how many it tries in all for one
// message of a rule, its fixes and its suggestions apart.
const (
	placesPerRepair = 16
	triesPerMessage = 500
)

// sweepState counts the tries of a test binary, and holds the sources already swept.
var sweepState = struct {
	sync.Mutex
	tries  map[string]int
	swept  map[string]bool
	writes sync.Mutex
}{tries: map[string]int{}, swept: map[string]bool{}}

// sweptRow is one try, as the list holds it.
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
	if path == "" || isSwept(source) || len(result.SourceFile.Diagnostics()) > 0 {
		return
	}
	var lines []byte
	sweep := func(diagnostic rule.Diagnostic, messageId string, fixes []rule.Fix, isSuggestion bool) {
		if len(fixes) == 0 || diagnostic.SourceFile != nil && diagnostic.SourceFile != result.SourceFile {
			return
		}
		kind := diagnostic.RuleName + "\x00" + diagnostic.Message.Id + "\x00" + messageId
		sweepState.Lock()
		isDone := sweepState.swept[kind+"\x00"+source]
		sweepState.swept[kind+"\x00"+source] = true
		sweepState.Unlock()
		if isDone {
			return
		}
		for _, place := range placesIn(source, fixes) {
			for _, isLine := range []bool{false, true} {
				sweepState.Lock()
				sweepState.tries[kind]++
				isSpent := sweepState.tries[kind] > triesPerMessage
				sweepState.Unlock()
				if isSpent {
					return
				}
				words, written := sweptBlock, " "+sweptBlock+" "
				if isLine {
					words, written = sweptLine, " "+sweptLine+"\n"
				}
				row := sweptRow{
					Rule:         diagnostic.RuleName,
					MessageId:    messageId,
					IsSuggestion: isSuggestion,
					IsLine:       isLine,
				}
				swept := source[:place] + written + source[place:]
				if parses, _ := edit.Parses(result.SourceFile.FileName().AsString(), swept); !parses {
					row.Outcome = "no gap"
				} else if tried, crash := crashOf(func() Result { return again(swept) }); crash != "" {
					row.Outcome, row.Source, row.Rewritten = "crash", swept, crash
				} else {
					row.Outcome, row.Source, row.Rewritten = sweptOutcome(tried, words, messageId, isSuggestion)
				}
				line, encodeError := json.Marshal(row)
				if encodeError != nil {
					test.Fatalf("writing a row: %v", encodeError)
				}
				lines = append(append(lines, line...), '\n')
			}
		}
	}
	for _, diagnostic := range result.Diagnostics {
		sweep(diagnostic, diagnostic.Message.Id, diagnostic.Fixes, false)
		for _, suggestion := range diagnostic.Suggestions {
			sweep(diagnostic, suggestion.Message.Id, suggestion.Fixes, true)
		}
	}
	sweepState.writes.Lock()
	defer sweepState.writes.Unlock()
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
					crash += "\n" + strings.TrimSpace(line)
				}
			}
		}
	}()
	return run(), ""
}

// sweptOutcome is what became of the swept comment in the repairs of tried under messageId, and the source before and
// after the first one that leaves it out.
func sweptOutcome(tried Result, words string, messageId string, isSuggestion bool) (string, string, string) {
	source := tried.SourceFile.Text()
	isComment := slices.ContainsFunc(comment_ranges.Of(tried.SourceFile), func(comment comment_ranges.Range) bool {
		return source[comment.Start:comment.End] == words
	})
	if len(tried.SourceFile.Diagnostics()) > 0 || !isComment {
		return "no gap", "", ""
	}
	outcome := "no repair"
	for index, diagnostic := range tried.Diagnostics {
		if disagreement := guardDisagreement(tried.SourceFile, tried.reported[index], diagnostic); disagreement != "" {
			return "misjudged", source, disagreement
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
				if len(diagnostic.WouldDelete) > 0 {
					outcome = "held"
				}
				continue
			}
			leftOut, rewritten, isJudged := commentsLeftOut(tried.SourceFile, fixes)
			if slices.Contains(says, words) {
				return "said", "", ""
			}
			if !isJudged {
				return "not judged", source, rewritten
			}
			outcome = "kept"
			for _, comment := range leftOut {
				if comment.Text == words {
					return "left out", source, rewritten
				}
			}
		}
	}
	return outcome, "", ""
}

// placesIn is up to placesPerRepair offsets where a comment may stand between two tokens of what fixes change, spread
// over it evenly. An offset in the middle of a string is among them, and is no gap once tried.
func placesIn(source string, fixes []rule.Fix) []int {
	isName := func(character byte) bool {
		return character == '_' || character == '$' || character >= 0x80 ||
			character >= '0' && character <= '9' || character >= 'a' && character <= 'z' ||
			character >= 'A' && character <= 'Z'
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
			if !isInName && !isAfterSpace {
				places = append(places, place)
			}
		}
	}
	if len(places) <= placesPerRepair {
		return places
	}
	spread := make([]int, 0, placesPerRepair)
	for index := range placesPerRepair {
		spread = append(spread, places[index*len(places)/placesPerRepair])
	}
	return spread
}
