// Package moved_code finds a place of a file again in the text the formatter made of it.
//
// Formatting moves code between lines and changes blanks, brackets, commas, semicolons and quotes. It keeps every word,
// the names, keywords, literals and text of a file, and their order. So a place is found by the words before it.
// Comments keep an order of their own, since one can move past a word, as from in front of an `else` to behind it.
package moved_code

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/system-inc/cohere/internal/text"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/comment_ranges"
)

// Layout is where a file's words and comments stand.
type Layout struct {
	sourceFile *ast.SourceFile

	text     string
	words    []span
	comments []comment_ranges.Range
}

// span is a range of a text, its end not included.
type span struct{ start, end int }

// LayoutOf reads a file that parses.
func LayoutOf(sourceFile *ast.SourceFile) *Layout {
	layout := &Layout{sourceFile: sourceFile, text: sourceFile.Text(), comments: comment_ranges.Of(sourceFile)}
	position := 0
	for _, comment := range layout.comments {
		layout.readWords(position, comment.Start)
		position = comment.End
	}
	layout.readWords(position, len(layout.text))
	return layout
}

// readWords adds the words between two positions with no comment between them. A number is one word with its point, so
// `1.50` and `1.5` are one word each.
func (layout *Layout) readWords(from int, end int) {
	position := from
	start, isNumber := -1, false
	for position < end {
		character, size := utf8.DecodeRuneInString(layout.text[position:end])
		isInWord := isWordCharacter(character) || character == '.' && start >= 0 && isNumber
		if isInWord && start < 0 {
			start, isNumber = position, unicode.IsDigit(character)
		}
		if !isInWord && start >= 0 {
			layout.words = append(layout.words, span{start, position})
			start = -1
		}
		position += size
	}
	if start >= 0 {
		layout.words = append(layout.words, span{start, end})
	}
}

func isWordCharacter(character rune) bool {
	return unicode.IsLetter(character) || unicode.IsDigit(character)
}

// IsSameCode is whether formatted has as many words and comments as layout. They stand in the same order then. Their
// spelling can differ, since formatting writes `0XA` as `0xa` and `/a/ig` as `/a/gi`.
func (layout *Layout) IsSameCode(formatted *Layout) bool {
	return len(layout.words) == len(formatted.words) && len(layout.comments) == len(formatted.comments)
}

// Keeps is whether the code at position stands as many lines from the comment that starts at comment in formatted as it
// does in layout.
func (layout *Layout) Keeps(formatted *Layout, comment int, position int) bool {
	if !layout.IsSameCode(formatted) {
		return false
	}
	index := layout.commentAt(comment)
	end := formatted.comments[layout.counterpart(formatted, index)].End
	return formatted.Line(layout.Find(formatted, position))-formatted.Line(end) ==
		layout.Line(position)-layout.Line(layout.comments[index].End)
}

// HasComment is whether formatted has the comment that starts at comment too.
func (layout *Layout) HasComment(formatted *Layout, comment int) bool {
	return layout.sameComment(formatted, layout.commentAt(comment)) >= 0
}

// Carried is where a comment starts in a text some repairs made, and each place there that may be the code it covers.
type Carried struct {
	Comment   int
	Positions []int
}

// Carry is where the comment that starts at comment, and the code at position, stand in fixed, a text some repairs made
// of layout's. A repair can take names out of the comment, and other comments out of the file, so several of fixed's
// can be the one asked for (candidates). Those whose line of code no repair changed are taken, then the one in the
// comment's place where no comment was taken out, and then every one. It is empty where fixed doesn't have the comment,
// or ends before the line of the code.
func (layout *Layout) Carry(fixed *Layout, comment int, position int) []Carried {
	index := layout.commentAt(comment)
	distance := layout.Line(position) - layout.Line(layout.comments[index].End)
	before := layout.lineAround(layout.Line(position))
	old := layout.text[before.start:before.end]
	var unchanged []Carried
	var inPlace []Carried
	var every []Carried
	for _, candidate := range layout.candidates(fixed, index) {
		line := fixed.Line(fixed.comments[candidate].End) + distance
		if line >= len(scanner.GetECMALineStarts(fixed.sourceFile)) {
			continue
		}
		after := fixed.lineAround(line)
		carried := Carried{
			Comment:   fixed.comments[candidate].Start,
			Positions: fixed.placesOf(old, position-before.start, after),
		}
		every = append(every, carried)
		if fixed.text[after.start:after.end] == old {
			unchanged = append(unchanged, carried)
		}
		if candidate == index && len(layout.comments) == len(fixed.comments) {
			inPlace = append(inPlace, carried)
		}
	}
	for _, found := range [][]Carried{unchanged, inPlace} {
		if len(found) > 0 {
			return found
		}
	}
	return every
}

// placesOf is where the code offset bytes into old, a line before some repairs, stands on the line after of layout.
// Where a repair changed the code itself it is the start of every word on the line, since any may be the code.
func (layout *Layout) placesOf(old string, offset int, after span) []int {
	now := layout.text[after.start:after.end]
	same := 0
	for same < min(len(old), len(now)) && old[same] == now[same] {
		same++
	}
	if offset < same {
		return []int{after.start + offset}
	}
	same = 0
	for same < min(len(old), len(now)) && old[len(old)-1-same] == now[len(now)-1-same] {
		same++
	}
	if offset >= len(old)-same {
		return []int{after.end - (len(old) - offset)}
	}
	var places []int
	for _, word := range layout.words {
		if after.start <= word.start && word.start < after.end {
			places = append(places, word.start)
		}
	}
	return places
}

// candidates is which of fixed's comments may be the one at index: each that says the same, or says it with something
// taken out. Where there is none, a repair wrote the comment anew, and it is the one in its place if fixed has as many.
func (layout *Layout) candidates(fixed *Layout, index int) []int {
	words := layout.commentWords(index)
	var found []int
	for candidate := range fixed.comments {
		if isCutFrom(words, fixed.commentWords(candidate)) {
			found = append(found, candidate)
		}
	}
	if len(found) == 0 && len(layout.comments) == len(fixed.comments) {
		return []int{index}
	}
	return found
}

// commentWords is what the comment at index says, without its signs in front, as in `cohere-disable-line`, `eqeqeq`.
func (layout *Layout) commentWords(index int) []string {
	comment := layout.comments[index]
	return strings.FieldsFunc(layout.text[comment.Start:comment.End], func(character rune) bool {
		return character == ',' || character == '/' || character == '*' || text.IsWhitespace(character)
	})
}

// isCutFrom is whether part is whole with none or some of its words taken out, the first left.
func isCutFrom(whole []string, part []string) bool {
	if len(whole) == 0 || len(part) == 0 {
		return len(whole) == len(part)
	}
	if whole[0] != part[0] {
		return false
	}
	found := 0
	for _, word := range whole {
		if found < len(part) && word == part[found] {
			found++
		}
	}
	return found == len(part)
}

// Line is the line a position is on, counted from 0.
func (layout *Layout) Line(position int) int {
	line, _ := scanner.GetECMALineAndByteOffsetOfPosition(layout.sourceFile, position)
	return line
}

// lineAround is a line with its line break.
func (layout *Layout) lineAround(line int) span {
	starts := scanner.GetECMALineStarts(layout.sourceFile)
	if line+1 < len(starts) {
		return span{int(starts[line]), int(starts[line+1])}
	}
	return span{int(starts[line]), len(layout.text)}
}

// commentAt is the comment around a position, or -1.
func (layout *Layout) commentAt(position int) int {
	return slices.IndexFunc(layout.comments, func(comment comment_ranges.Range) bool {
		return comment.Start <= position && position < comment.End
	})
}

// Find is where the code at a position of layout stands in formatted, which has the same code (IsSameCode).
func (layout *Layout) Find(formatted *Layout, position int) int {
	if comment := layout.commentAt(position); comment >= 0 {
		return formatted.comments[layout.counterpart(formatted, comment)].Start
	}
	next := 0
	for next < len(layout.words) && layout.words[next].end <= position {
		next++
	}
	// The place is a sign in front of the next word, or that word. Formatting can take a sign away, as the quotes
	// around the word or a pair of parentheses, and then what stands behind it is looked for.
	from, to := layout.signsBefore(next), formatted.signsBefore(next)
	if opening := len(to) - 1; layout.isBareParameter(next) && opening >= 0 && to[opening].character == '(' {
		to = to[:opening]
	}
	for index, sign := range from {
		if sign.position < position {
			continue
		}
		// Parentheses are added around an expression, so in front of its own.
		skipped := countOf(from[:index], sign.character)
		if sign.character == '(' {
			skipped += max(0, countOf(to, '(')-countOf(from, '('))
		}
		if found := nthOf(to, sign.character, skipped); found >= 0 {
			return found
		}
	}
	return formatted.wordStart(next)
}

// isBareParameter is whether the word at index is an arrow function's parameter with no parentheses, which formatting
// adds.
func (layout *Layout) isBareParameter(index int) bool {
	if index >= len(layout.words) {
		return false
	}
	after := layout.signsBefore(index + 1)
	return len(after) > 1 && after[0].character == '=' && after[1].character == '>'
}

// counterpart is which of formatted's comments, as many as layout has, is the one at index: the one that says the same,
// or the one in its place.
func (layout *Layout) counterpart(formatted *Layout, index int) int {
	if same := layout.sameComment(formatted, index); same >= 0 {
		return same
	}
	return index
}

// sameComment is which of formatted's comments is the one at index, or -1. Two comments can change places, so it's
// looked for by its text, without the blanks that formatting changes.
func (layout *Layout) sameComment(formatted *Layout, index int) int {
	words := layout.commentText(index)
	skipped := 0
	for before := range index {
		if layout.commentText(before) == words {
			skipped++
		}
	}
	for candidate := range formatted.comments {
		if formatted.commentText(candidate) != words {
			continue
		}
		if skipped == 0 {
			return candidate
		}
		skipped--
	}
	return -1
}

func (layout *Layout) commentText(index int) string {
	comment := layout.comments[index]
	return strings.Join(text.WhitespaceFields(layout.text[comment.Start:comment.End]), "")
}

// wordStart is where the word at index starts, or the end of the text past the last.
func (layout *Layout) wordStart(index int) int {
	if index < len(layout.words) {
		return layout.words[index].start
	}
	return len(layout.text)
}

// sign is a character between two words that is no blank and in no comment.
type sign struct {
	position  int
	character byte
}

// signsBefore is the signs between the word at index and the one before it.
func (layout *Layout) signsBefore(index int) []sign {
	position := 0
	if index > 0 {
		position = layout.words[index-1].end
	}
	end := layout.wordStart(index)
	comments := layout.comments
	var found []sign
	for position < end {
		for len(comments) > 0 && comments[0].End <= position {
			comments = comments[1:]
		}
		if len(comments) > 0 && comments[0].Start <= position {
			position = comments[0].End
			continue
		}
		switch character := layout.text[position]; character {
		case ' ', '\t', '\r', '\n':
		case '{':
			// Formatting writes a blank that ends a line of a page's text as `{' '}`.
			isInTemplate := position > 0 && layout.text[position-1] == '$'
			if length := blankExpressionLength(layout.text[position:end]); length > 0 && !isInTemplate {
				position += length
				continue
			}
			found = append(found, sign{position, character})
		case '\'':
			// Formatting changes one kind of quote into the other.
			found = append(found, sign{position, '"'})
		default:
			found = append(found, sign{position, character})
		}
		position++
	}
	return found
}

// blankExpressionLength is how long the `{' '}` that text starts with is, or 0.
func blankExpressionLength(text string) int {
	for _, quote := range []string{`'`, `"`} {
		if inside, isQuoted := strings.CutPrefix(text, "{"+quote); isQuoted {
			rest := strings.TrimLeft(inside, " ")
			if len(rest) < len(inside) && strings.HasPrefix(rest, quote+"}") {
				return len(text) - len(rest) + 2
			}
		}
	}
	return 0
}

// nthOf is the position of the sign with skipped others of its character before it, or -1 if there are fewer.
func nthOf(signs []sign, character byte, skipped int) int {
	left := skipped
	for _, sign := range signs {
		if sign.character != character {
			continue
		}
		if left == 0 {
			return sign.position
		}
		left--
	}
	return -1
}

// countOf is how many of the signs are the character.
func countOf(signs []sign, character byte) int {
	count := 0
	for _, sign := range signs {
		if sign.character == character {
			count++
		}
	}
	return count
}
