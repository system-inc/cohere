package rule_testing

import (
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/comment_ranges"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/suppression"
)

// This sweep puts a disable comment over each line a repair changes, for a rule that would report one word of the line,
// asks the repairing rule again, and compares what program.HoldFixesThatMoveSilencedCode says of the repair with where
// the word and the comment stand once it is made. The word is one its source holds once, so it's known again.
//
// People's code says most words more than once, and the judgement can't tell those apart as easily. So each try is also
// judged with the word spelled as another of the lines the repair changes, in the source and in what the repair writes
// (asRepeated). The place where it then stands is still known, by the word that stood once.

// silencedRule is the rule the sweep's comments name.
const silencedRule = "nexus/swept-word"

// repeatedOutcome opens the outcome of a try judged with a repeated word.
const repeatedOutcome = "repeated, "

// silencedRow is one try, as the list holds it.
type silencedRow struct {
	Rule      string `json:"rule"`
	MessageId string `json:"messageId"`
	IsAbove   bool   `json:"isAbove"`
	Word      string `json:"word"`
	// Outcome is whether the repair was made or held, and where its word then stands, or why there was no try. Of a try
	// judged with a repeated word it opens with `repeated, `.
	Outcome   string `json:"outcome"`
	Source    string `json:"source,omitempty"`
	Rewritten string `json:"rewritten,omitempty"`
}

// isALoss is whether the repair was made and took the word, or a part of its line, out from under the comment. Of a try
// with a repeated word the list says so and no test fails: an import of `chalk` from `chalk`, made into two, does it.
// Two lists are compared for those.
func (row silencedRow) isALoss() bool {
	return row.Outcome == "made: moved" || row.Outcome == "made: split"
}

// sweepSilencedCode runs the sweep over result's repairs, as sweepComments runs its own, and fails the test of a rule
// whose repair loses silenced code. It does nothing unless COHERE_SILENCED_SWEEP_LIST names a file.
func sweepSilencedCode(test *testing.T, result Result, again func(source string) Result) {
	test.Helper()
	path := os.Getenv("COHERE_SILENCED_SWEEP_LIST")
	source := result.SourceFile.Text()
	if path == "" || isSwept(source) || strings.Contains(source, silencedRule) {
		return
	}
	var lines []byte
	write := func(row silencedRow) {
		line, encodeError := json.Marshal(row)
		if encodeError != nil {
			test.Fatalf("writing a row: %v", encodeError)
		}
		lines = append(append(lines, line...), '\n')
	}
	tried := map[string]bool{}
	for _, diagnostic := range result.Diagnostics {
		if len(diagnostic.Fixes) == 0 {
			continue
		}
		row := silencedRow{Rule: diagnostic.RuleName, MessageId: diagnostic.Message.Id}
		if len(result.SourceFile.Diagnostics()) > 0 {
			row.Outcome = "no try: the source doesn't parse"
			write(row)
			continue
		}
		if diagnostic.SourceFile != nil && diagnostic.SourceFile != result.SourceFile {
			row.Outcome = "no try: the fix is in another file"
			write(row)
			continue
		}
		places := sweptWordsIn(result.SourceFile, diagnostic.Fixes)
		if len(places) == 0 {
			row.Outcome = "no try: no word stands once on the lines it changes"
			write(row)
		}
		for _, place := range places {
			for _, isAbove := range []bool{true, false} {
				swept := withSilencingComment(source, place, isAbove)
				if key := diagnostic.Message.Id + swept; tried[key] {
					continue
				} else {
					tried[key] = true
				}
				if parses, _ := edit.Parses(result.SourceFile.FileName().AsString(), swept); !parses {
					row.Outcome = "no try: no comment can stand there"
					write(row)
					continue
				}
				word := wordAt(source, place)
				if hasLoneLineEnding(source) {
					row.Outcome = "no try: a line of the source ends as no editor ends one"
					write(row)
					continue
				}
				// A count over comments nobody could have written says nothing of the rule, and looks like one that
				// does.
				if !isWhereAPersonWritesIt(swept, word, isAbove) {
					test.Fatalf("the sweep put its comment where no person could:\n%q", swept)
				}
				asked, crash := crashOf(func() Result { return again(swept) })
				if crash != "" {
					row.Outcome = "no try: the rule crashed"
					write(row)
					continue
				}
				outcomes := append(silencedOutcomes(asked, diagnostic.Message.Id, word, false),
					silencedOutcomes(asked, diagnostic.Message.Id, word, true)...)
				if len(outcomes) == 0 {
					row.Outcome = "no try: with the comment there it covers nothing or the rule has no such fix"
					write(row)
				}
				for _, outcome := range outcomes {
					if outcome.isALoss() {
						test.Errorf("%s: %q left its comment and the fix is made:\n%s\nmade into\n%s", outcome.Rule,
							outcome.Word, outcome.Source, outcome.Rewritten)
					}
					outcome.IsAbove = isAbove
					write(outcome)
				}
			}
		}
	}
	appendSweptLines(test, path, lines)
}

// ExpectSilencedCode expects each repair in result to be made or held, and to leave word where want says, as the sweep
// writes it: `made: covered`, or `held` for any that is held. The source has a disable comment naming nexus/swept-word
// over the line of word, which stands in it once.
func ExpectSilencedCode(test *testing.T, result Result, word string, want string) {
	test.Helper()
	rows := silencedOutcomes(result, "", word, false)
	if len(rows) == 0 {
		test.Fatalf("no repair was judged: the comment covers no single %q, or the rule has no fix:\n%s\n%+v", word,
			result.SourceFile.Text(), result.Diagnostics)
	}
	for _, row := range rows {
		if !strings.HasPrefix(row.Outcome, want) {
			test.Errorf("%s, want %s, for\n%s\nmade into\n%s", row.Outcome, want, row.Source, row.Rewritten)
		}
	}
}

// silencedOutcomes is what became of word under each repair of tried with messageId, or with any where it's empty.
// isRepeated is whether each is judged with word spelled as another, and left out where there's none to take.
func silencedOutcomes(tried Result, messageId string, word string, isRepeated bool) []silencedRow {
	source := tried.SourceFile.Text()
	index := suppression.Build(tried.SourceFile)
	places := placesOfWord(source, word)
	if len(tried.SourceFile.Diagnostics()) > 0 || len(index.Directives()) == 0 || len(places) != 1 {
		return nil
	}
	covering := slices.IndexFunc(index.Directives(), func(directive *suppression.Directive) bool {
		return directive.Covers(silencedRule, index.LineOf(places[0])) && slices.Contains(directive.Rules, silencedRule)
	})
	if covering < 0 {
		return nil
	}
	var rows []silencedRow
	for _, diagnostic := range tried.Diagnostics {
		if messageId != "" && diagnostic.Message.Id != messageId || len(diagnostic.Fixes) == 0 {
			continue
		}
		rewritten, isApplied := withFixes(source, diagnostic.Fixes)
		if parses, _ := edit.Parses(tried.SourceFile.FileName().AsString(), rewritten); !isApplied || !parses {
			continue
		}
		row := silencedRow{
			Rule: diagnostic.RuleName, MessageId: diagnostic.Message.Id, Word: word,
			Source: source, Rewritten: rewritten,
		}
		judged := repeatedTry{sourceFile: tried.SourceFile, diagnostic: diagnostic, rewritten: rewritten}
		if isRepeated {
			var hasOther bool
			if judged, hasOther = judged.asRepeated(word, places[0]); !hasOther || !isName(word) {
				row.Outcome = repeatedOutcome + "no try: its word is no name, or the source has no other"
				rows = append(rows, row)
				continue
			}
		}
		judgedIndex, findings := suppression.Build(judged.sourceFile), []rule.Diagnostic{judged.diagnostic}
		program.HoldFixesThatMoveSilencedCode(judged.sourceFile, judgedIndex, []program.SilencedFinding{{
			RuleName: silencedRule, Position: places[0], Comment: judgedIndex.Directives()[covering].Position,
		}}, findings)
		after := parsedLike(tried.SourceFile, rewritten)
		if row.Outcome = "made: "; findings[0].WouldPart != "" {
			row.Outcome = "held: "
		}
		row.Outcome += whereWordIs(source, places[0], suppression.Build(after), rewritten, word)
		if isRepeated {
			if row.isALoss() && judged.isLeftAsItWas(after) {
				row.Outcome = "made: its line as it was"
			}
			row.Outcome = repeatedOutcome + row.Outcome
		}
		rows = append(rows, row)
	}
	return rows
}

// whereWordIs is whether word, which stood at place in source, is covered in what a repair made of it, gone from it, or
// moved off its comment's line. Where it stands there several times, it's covered if the words beside it on its line
// are, so the line was kept and the word written again elsewhere, and split if one of them isn't.
func whereWordIs(source string, place int, index *suppression.Index, rewritten string, word string) string {
	isCovered := func(place int) bool {
		return slices.ContainsFunc(index.Directives(), func(directive *suppression.Directive) bool {
			return directive.Covers(silencedRule, index.LineOf(place)) && slices.Contains(directive.Rules, silencedRule)
		})
	}
	// A piece of a path the repair writes isn't the word.
	isInPath := func(source string, place int, word string) bool {
		end := place + len(word)
		return place > 0 && source[place-1] == '/' || end < len(source) && source[end] == '/'
	}
	places := slices.DeleteFunc(placesOfWord(rewritten, word), func(there int) bool {
		return isInPath(rewritten, there, word) != isInPath(source, place, word)
	})
	covered := len(slices.DeleteFunc(slices.Clone(places), func(place int) bool { return !isCovered(place) }))
	switch {
	case len(places) == 0:
		return "gone"
	case covered == len(places):
		return "covered"
	case covered == 0:
		return "moved"
	}
	for beside := strings.LastIndexByte(source[:place], '\n') + 1; beside < len(source) && source[beside] != '\n' &&
		!strings.HasPrefix(source[beside:], "//"); beside++ {
		if other := wordAt(source, beside); other != "" && beside != place {
			there := placesOfWord(rewritten, other)
			if !slices.ContainsFunc(there, isCovered) && len(there) >= len(placesOfWord(source, other)) {
				return "split"
			}
		}
	}
	return "covered and written again"
}

// sweptWordsIn is the first and the last word outside a comment of each line fixes change, of those the source holds
// once.
func sweptWordsIn(sourceFile *ast.SourceFile, fixes []rule.Fix) []int {
	source, comments := sourceFile.Text(), comment_ranges.Of(sourceFile)
	start, end := len(source), 0
	for _, fix := range fixes {
		start, end = min(start, max(fix.Range.Pos(), 0)), max(end, min(fix.Range.End(), len(source)))
	}
	if start > end {
		return nil
	}
	start = strings.LastIndexByte(source[:start], '\n') + 1
	var found []int
	for lines := 0; start < len(source) && start <= end && lines < 40; lines++ {
		length := strings.IndexByte(source[start:]+"\n", '\n')
		var inLine []int
		for place := start; place < start+length; place++ {
			word := wordAt(source, place)
			if word == "" {
				continue
			}
			isInComment := slices.ContainsFunc(comments, func(comment comment_ranges.Range) bool {
				return comment.Start <= place && place < comment.End
			})
			if !isInComment && len(placesOfWord(source, word)) == 1 {
				inLine = append(inLine, place)
			}
			place += len(word) - 1
		}
		if len(inLine) > 0 {
			found = append(found, inLine[0])
		}
		if len(inLine) > 1 {
			found = append(found, inLine[len(inLine)-1])
		}
		start += length + 1
	}
	return found
}

func isInWord(character byte) bool {
	return character == '_' || character == '$' || '0' <= character && character <= '9' ||
		'a' <= character && character <= 'z' || 'A' <= character && character <= 'Z'
}

// wordAt is the word that starts at place, or nothing.
func wordAt(source string, place int) string {
	if !isInWord(source[place]) || place > 0 && isInWord(source[place-1]) {
		return ""
	}
	end := place
	for end < len(source) && isInWord(source[end]) {
		end++
	}
	return source[place:end]
}

// placesOfWord is each place source holds word at.
func placesOfWord(source string, word string) []int {
	var places []int
	for place := 0; place+len(word) <= len(source); place++ {
		if strings.HasPrefix(source[place:], word) && wordAt(source, place) == word {
			places = append(places, place)
		}
	}
	return places
}

// lineEndings is each end of a line JavaScript knows, two characters taken as one.
var lineEndings = regexp.MustCompile("\r\n|[\n\r\u2028\u2029]")

// isWhereAPersonWritesIt is whether the sweep's comment stands as an editor would have it: to the end of the line above
// the one with word, or to the end of that line itself, by the line endings JavaScript knows. A disable comment is read
// by line feeds alone, so one behind a carriage return covers its line and is, to everything else, on the next.
func isWhereAPersonWritesIt(swept string, word string, isAbove bool) bool {
	lines := lineEndings.Split(swept, -1)
	commented := slices.IndexFunc(lines, isSwept)
	if commented < 0 || !strings.HasSuffix(lines[commented], "put in by the sweep") {
		return false
	}
	covered := commented
	if isAbove {
		covered++
	}
	return covered < len(lines) && len(placesOfWord(lines[covered], word)) > 0
}

// hasLoneLineEnding is whether a line of source ends in a carriage return alone, or in a separator, which a person's
// comment would share its line with to one reader and not to another.
func hasLoneLineEnding(source string) bool {
	return slices.ContainsFunc(lineEndings.FindAllString(source, -1), func(ending string) bool {
		return ending != "\n" && ending != "\r\n"
	})
}

// withSilencingComment is source with the comment above the line around place, or at its end, in the line endings
// that line has, or the one before a last line with none.
func withSilencingComment(source string, place int, isAbove bool) string {
	const reason = silencedRule + " -- put in by the sweep"
	start := strings.LastIndexByte(source[:place], '\n') + 1
	end, ending := place+strings.IndexByte(source[place:]+"\n", '\n'), "\n"
	if source[end-1] == '\r' || end == len(source) && strings.HasSuffix(source[:start], "\r\n") {
		ending = "\r\n"
	}
	if isAbove {
		indent := source[start : start+len(source[start:])-len(strings.TrimLeft(source[start:], " \t"))]
		return source[:start] + indent + "// cohere-disable-next-line " + reason + ending + source[start:]
	}
	if source[end-1] == '\r' {
		end--
	}
	return source[:end] + " // cohere-disable-line " + reason + source[end:]
}
