package program

import (
	"cmp"
	"slices"
	"strings"
	"unicode"

	"github.com/system-inc/cohere/internal/text"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/suppression"
)

// silencedPair is a comment for one line and a place in the code it covers, in source.
type silencedPair struct {
	source                string
	position              int
	commentStart          int
	commentEnd            int
	firstLine, endOfLines int
}

func newSilencedPair(source string, directive *suppression.Directive, position int) silencedPair {
	pair := silencedPair{
		source: source, position: position, commentStart: directive.Position, commentEnd: directive.End,
	}
	pair.firstLine = startOfLine(source, min(position, pair.commentStart))
	pair.endOfLines = endOfLine(source, max(position, pair.commentEnd))
	return pair
}

// isTouchedBy is whether fix changes the lines of the pair, or the breaks between them.
func (pair silencedPair) isTouchedBy(fix rule.Fix) bool {
	start, end := fix.Range.Pos(), fix.Range.End()
	if fix.ByteOrderMark != rule.ByteOrderMarkKept || start < 0 || end < start || end > len(pair.source) {
		return false
	}
	return end > pair.firstLine && start < pair.endOfLines
}

// isDeletedHereAndWrittenElsewhere is whether one of fixes takes words of the code out, from where the finding starts
// to the end of its line, putting nothing in their place, and an edit of any of the file's findings away from the
// pair's lines writes the same. The lines the fix changes don't show where those went, unless it writes them there.
func (pair silencedPair) isDeletedHereAndWrittenElsewhere(fixes []rule.Fix, proposed [][]rule.Fix) bool {
	for _, fix := range fixes {
		start, end := max(fix.Range.Pos(), pair.position), min(fix.Range.End(), endOfLine(pair.source, pair.position))
		if start >= end || text.TrimWhitespace(fix.Text) != "" || len(wordsOutside(pair.source[start:end], 0, 0)) == 0 {
			continue
		}
		deleted := withoutAnyBlank(pair.source[start:end])
		// An edit that writes only what it takes, as one of a whole declaration does, brings none of it there.
		isWritten := func(other rule.Fix) bool {
			from, to := max(other.Range.Pos(), 0), min(other.Range.End(), len(pair.source))
			taken := withoutAnyBlank(pair.source[min(from, to):to])
			return strings.Count(withoutAnyBlank(other.Text), deleted) > strings.Count(taken, deleted)
		}
		if !slices.ContainsFunc(fixes, func(own rule.Fix) bool { return pair.isTouchedBy(own) && isWritten(own) }) &&
			slices.ContainsFunc(slices.Concat(proposed...), func(other rule.Fix) bool {
				return !pair.isTouchedBy(other) && isWritten(other)
			}) {
			return true
		}
	}
	return false
}

// moveBy is what fixes, one finding's, do to the pair, told from the lines they change as those will be. The comment is
// found again by its text, and the code by its place where no fix replaces it, and otherwise by its words.
func (pair silencedPair) moveBy(fixes []rule.Fix) codeMove {
	start, end := pair.firstLine, pair.endOfLines
	isTouched, isCodeRewritten := false, false
	for _, fix := range fixes {
		if pair.isTouchedBy(fix) {
			isTouched = true
			isCodeRewritten = isCodeRewritten || fix.Range.Pos() <= pair.position && pair.position < fix.Range.End()
			start = min(start, startOfLine(pair.source, fix.Range.Pos()))
			end = max(end, endOfLine(pair.source, fix.Range.End()))
		}
	}
	written, isWritable := rewrittenBetween(pair.source, fixes, start, end)
	if !isTouched || !isWritable {
		// One whose edits overlap is refused where it is made.
		return codeStays
	}
	before := pair.source[start:end]
	commentEnd, isCommentFound := pair.commentIn(before, written, pair.commentStart-start)
	if !isCommentFound {
		return codeMayMove
	}
	distance := linesFrom(pair.source, pair.commentEnd, pair.position)
	line := coveredLine{
		text:     before,
		position: pair.position - start,
		end:      endOfLine(before, pair.position-start),
		before:   wordsOutside(before, pair.commentStart-start, pair.commentEnd-start),
		after:    wordsOutside(written, commentEnd-(pair.commentEnd-pair.commentStart), commentEnd),
		isCovered: func(place int) bool {
			return linesFrom(written, commentEnd, place) == distance
		},
	}
	lines, writtenLines := trimmedLines(before), trimmedLines(written)
	if pair.isLeftWhole(lines, writtenLines) && !line.isAnyWrittenAgain() {
		return codeStays
	}
	if !slices.ContainsFunc(fixes, func(fix rule.Fix) bool { return !pair.isTouchedBy(fix) }) &&
		isEveryOtherLineLeft(lines, writtenLines, strings.Count(before[:line.position], "\n")) {
		return codeStays
	}
	if isCodeRewritten {
		return line.move()
	}
	place := line.position
	for _, fix := range fixes {
		if fix.Range.Pos() >= start && fix.Range.End() <= pair.position {
			place += len(fix.Text) - fix.Range.End() + fix.Range.Pos()
		}
	}
	if !line.isCovered(place) {
		return codeMoves
	}
	return line.moveOfTheRest(codeStays)
}

// isLeftWhole is whether the lines written hold the pair's as many times as those before do. An edit of a whole
// declaration writes them again as they were, and then the words around them say nothing of them.
func (pair silencedPair) isLeftWhole(before []string, written []string) bool {
	own := trimmedLines(pair.source[pair.firstLine:pair.endOfLines])
	timesIn := func(lines []string) int {
		times := 0
		for start := 0; start+len(own) <= len(lines); start++ {
			if slices.Equal(lines[start:start+len(own)], own) {
				times++
			}
		}
		return times
	}
	return timesIn(written) == timesIn(before)
}

// isEveryOtherLineLeft is whether the lines written are those before but for the one at index. What that one held is
// still on it then, or gone, since no other line took any of it.
func isEveryOtherLineLeft(before []string, written []string, index int) bool {
	return len(before) == len(written) && slices.Equal(before[:index], written[:index]) &&
		slices.Equal(before[index+1:], written[index+1:])
}

// trimmedLines is the lines of source without the blanks around each, since a fix that indents a line leaves its code.
func trimmedLines(source string) []string {
	lines := strings.Split(source, "\n")
	for index, line := range lines {
		lines[index] = text.TrimWhitespace(line)
	}
	return lines
}

// commentIn is where the comment that starts at commentStart in before ends in written, found by its number among the
// comments of the same text, or false where written has more of them or fewer.
func (pair silencedPair) commentIn(before string, written string, commentStart int) (commentEnd int, isFound bool) {
	comment := pair.source[pair.commentStart:pair.commentEnd]
	if strings.Count(before, comment) != strings.Count(written, comment) {
		return 0, false
	}
	for range strings.Count(before[:commentStart+len(comment)], comment) {
		commentEnd += strings.Index(written[commentEnd:], comment) + len(comment)
	}
	return commentEnd, true
}

// wordsOutside is the words of source but for those from start to end, the disable comment's own.
func wordsOutside(source string, start int, end int) []placedWord {
	var words []placedWord
	from := -1
	for place, character := range source + " " {
		isInside := place >= start && place < end
		isInWord := !isInside && (character == '_' || character == '$' || unicode.IsLetter(character) ||
			unicode.IsDigit(character))
		if isInWord && from < 0 {
			from = place
		}
		if !isInWord && from >= 0 {
			isPiece := from > 0 && strings.ContainsRune("/-", rune(source[from-1])) ||
				place < len(source) && strings.ContainsRune("/-", rune(source[place]))
			words = append(words, placedWord{word: source[from:place], isPiece: isPiece, start: from, end: place})
			from = -1
		}
	}
	return words
}

// linesFrom is how many lines position stands below commentEnd.
func linesFrom(source string, commentEnd int, position int) int {
	return strings.Count(source[:position], "\n") - strings.Count(source[:commentEnd], "\n")
}

// rewrittenBetween is source from start to end with those of fixes made that are inside, or false where two overlap.
func rewrittenBetween(source string, fixes []rule.Fix, start int, end int) (string, bool) {
	inside := slices.DeleteFunc(slices.Clone(fixes), func(fix rule.Fix) bool {
		return fix.ByteOrderMark != rule.ByteOrderMarkKept || fix.Range.Pos() < start || fix.Range.End() > end
	})
	slices.SortStableFunc(inside, func(one rule.Fix, other rule.Fix) int {
		return cmp.Or(cmp.Compare(one.Range.Pos(), other.Range.Pos()), cmp.Compare(one.Range.End(), other.Range.End()))
	})
	var written strings.Builder
	place := start
	for _, fix := range inside {
		if fix.Range.Pos() < place {
			return "", false
		}
		written.WriteString(source[place:fix.Range.Pos()])
		written.WriteString(fix.Text)
		place = fix.Range.End()
	}
	written.WriteString(source[place:end])
	return written.String(), true
}

func withoutAnyBlank(source string) string {
	return strings.Join(text.WhitespaceFields(source), "")
}

// startOfLine and endOfLine are where the line around position starts, and where it ends before its break. A disable
// comment's lines end at a line feed alone, as its index counts them.
func startOfLine(source string, position int) int {
	return strings.LastIndexByte(source[:position], '\n') + 1
}

func endOfLine(source string, position int) int {
	if length := strings.IndexByte(source[position:], '\n'); length >= 0 {
		return position + length
	}
	return len(source)
}
