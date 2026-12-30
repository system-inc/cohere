// Package moved_code finds a place of a file again in the text the formatter made of it.
//
// Formatting moves code between lines and changes blanks, brackets, commas, semicolons and quotes. It keeps every word,
// the names, keywords, literals and text of a file, and their order. So a place is found by the words before it, and in
// the rare file where a word goes, as in an empty `extends {}`, by those behind it as well.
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

// readWords adds the words between two positions with no comment between them. A number is one word with its point and
// its exponent, so `1.50`, `1.5` and `1e+10` are one word each. An `&quot;` is a sign, which formatting writes as one.
func (layout *Layout) readWords(from int, end int) {
	position := from
	start, isNumber := -1, false
	for position < end {
		character, size := utf8.DecodeRuneInString(layout.text[position:end])
		isInWord := isWordCharacter(character) || start >= 0 && isNumber &&
			(character == '.' || isExponentSign(layout.text[start:position], layout.text[position:end]))
		if start < 0 {
			if length := quoteReferenceLength(layout.text[position:end]); length > 0 {
				position += length
				continue
			}
		}
		if isInWord && start < 0 {
			start, isNumber = position, unicode.IsDigit(character)
		}
		if !isInWord && start >= 0 {
			layout.words = append(layout.words, span{start, position})
			start = -1
			// It may open an `&quot;`, so it is read again outside a word.
			continue
		}
		position += size
	}
	if start >= 0 {
		layout.words = append(layout.words, span{start, end})
	}
}

// isExponentSign is whether rest starts with the sign of the exponent of number, as in `1e+10`. In `0x1e+10` it adds.
func isExponentSign(number string, rest string) bool {
	last := number[len(number)-1]
	isHexadecimal := len(number) > 1 && (number[1] == 'x' || number[1] == 'X')
	return (last == 'e' || last == 'E') && !isHexadecimal &&
		len(rest) > 1 && (rest[0] == '+' || rest[0] == '-') && '0' <= rest[1] && rest[1] <= '9'
}

// quoteReferenceLength is how long the `&quot;` or `&apos;` that text starts with is, or 0. In an attribute formatting
// writes the quote itself where it can.
func quoteReferenceLength(text string) int {
	for _, reference := range []string{"&quot;", "&apos;"} {
		if strings.HasPrefix(text, reference) {
			return len(reference)
		}
	}
	return 0
}

func isWordCharacter(character rune) bool {
	return unicode.IsLetter(character) || unicode.IsDigit(character)
}

// Keeps is whether the code at position stands as many lines from the comment that starts at comment in formatted as it
// does in layout, and whether both are found there. Where one isn't, nobody knows.
func (layout *Layout) Keeps(formatted *Layout, comment int, position int) (keeps bool, isFound bool) {
	index := layout.commentAt(comment)
	counterpart, isCommentFound := layout.counterpart(formatted, index)
	place, isCodeFound := layout.Find(formatted, position)
	if !isCommentFound || !isCodeFound {
		return false, false
	}
	return formatted.Line(place)-formatted.Line(formatted.comments[counterpart].End) ==
		layout.Line(position)-layout.Line(layout.comments[index].End), true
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
// Where a repair changed the code itself it is the start of every word on the line, since any may be the code. How far
// the line is indented says nothing of its code.
func (layout *Layout) placesOf(old string, offset int, after span) []int {
	if indentation := indentationOf(old); offset >= indentation {
		after.start += indentationOf(layout.text[after.start:after.end])
		return layout.placesOfCode(old[indentation:], offset-indentation, after)
	}
	return layout.placesOfCode(old, offset, after)
}

// placesOfCode is placesOf by the bytes the two lines share.
func (layout *Layout) placesOfCode(old string, offset int, after span) []int {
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

// indentationOf is how many blanks line starts with.
func indentationOf(line string) int {
	return len(line) - len(strings.TrimLeft(line, " \t"))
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

// Find is where the code at a position of layout stands in formatted, and whether it can be told.
func (layout *Layout) Find(formatted *Layout, position int) (place int, isFound bool) {
	if comment := layout.commentAt(position); comment >= 0 {
		counterpart, isCommentFound := layout.counterpart(formatted, comment)
		if !isCommentFound {
			return 0, false
		}
		return formatted.comments[counterpart].Start, true
	}
	next := 0
	for next < len(layout.words) && layout.words[next].end <= position {
		next++
	}
	nextInFormatted, isWordFound := layout.findWord(formatted, next)
	if !isWordFound {
		return 0, false
	}
	// The place is a sign in front of the next word, or that word. Formatting can take a sign away, as the quotes
	// around the word or a pair of parentheses, and then what stands behind it is looked for.
	from, to := layout.signsBefore(next), formatted.signsBefore(nextInFormatted)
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
			return found, true
		}
	}
	return formatted.wordStart(nextInFormatted), true
}

// findWord is which of formatted's words is the one at index, or the end of the file past the last, and whether it can
// be told. With as many words on both sides they stand in the same order. Their spelling can differ then, since
// formatting writes `0XA` as `0xa` and `/a/ig` as `/a/gi`.
//
// Where a word is gone or new, the one asked for is found by what is the same up to it: every word from the start of
// the file through it, or every one from the end of the file through the word before it. Where neither is, or each says
// another place, as beside a word that stands there twice, it can't be told.
func (layout *Layout) findWord(formatted *Layout, index int) (found int, isFound bool) {
	more := len(formatted.words) - len(layout.words)
	if more == 0 {
		return index, true
	}
	isSame := func(one int, other int) bool {
		word, candidate := layout.words[one], formatted.words[other]
		return strings.EqualFold(layout.text[word.start:word.end], formatted.text[candidate.start:candidate.end])
	}
	shared := min(len(layout.words), len(formatted.words))
	fromStart := 0
	for fromStart < shared && isSame(fromStart, fromStart) {
		fromStart++
	}
	fromEnd := 0
	for fromEnd < shared && isSame(len(layout.words)-fromEnd-1, len(formatted.words)-fromEnd-1) {
		fromEnd++
	}
	isSameBefore, isSameBehind := index < fromStart, index > len(layout.words)-fromEnd
	switch {
	case isSameBefore == isSameBehind:
		return 0, false
	case isSameBefore:
		return index, true
	default:
		return index + more, true
	}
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

// counterpart is which of formatted's comments is the one at index, and whether it can be told: the one that says the
// same, or where there are as many as in layout, the one in its place. Of several that say the same, one that is gone
// could be any.
func (layout *Layout) counterpart(formatted *Layout, index int) (found int, isFound bool) {
	same := layout.sameComment(formatted, index)
	if len(layout.comments) == len(formatted.comments) {
		if same >= 0 {
			return same, true
		}
		return index, true
	}
	words := layout.commentText(index)
	return same, same >= 0 && layout.countOfComments(words) == formatted.countOfComments(words)
}

// countOfComments is how many comments say words, as commentText gives them.
func (layout *Layout) countOfComments(words string) int {
	count := 0
	for index := range layout.comments {
		if layout.commentText(index) == words {
			count++
		}
	}
	return count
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
		if length := quoteReferenceLength(layout.text[position:end]); length > 0 {
			found = append(found, sign{position, '"'})
			position += length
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
