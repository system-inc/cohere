package comment_guard

import (
	"cmp"
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/text"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/comments"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// rewrite is the text one stretch of the source is replaced with. No two of a fix's rewrites share a line, so whatever
// follows one on its last line is the source as it stands.
type rewrite struct {
	start, end int
	text       string
}

// rewritesOf is fixes in source order, those that share a line joined with the source between them, and false for
// edits that overlap or reach past source.
func rewritesOf(source string, fixes []rule.Fix) ([]rewrite, bool) {
	ordered := fixes
	if len(fixes) > 1 {
		ordered = slices.Clone(fixes)
		slices.SortStableFunc(ordered, func(first rule.Fix, second rule.Fix) int {
			return cmp.Or(
				cmp.Compare(first.Range.Pos(), second.Range.Pos()),
				cmp.Compare(first.Range.End(), second.Range.End()),
			)
		})
	}
	rewrites := make([]rewrite, 0, len(ordered))
	var joined strings.Builder
	for index, fix := range ordered {
		start, end, previousEnd := fix.Range.Pos(), fix.Range.End(), 0
		if index > 0 {
			previousEnd = ordered[index-1].Range.End()
		}
		if start < previousEnd || end < start || end > len(source) {
			return nil, false
		}
		if index > 0 && lineLength(source[previousEnd:start]) == start-previousEnd {
			joined.WriteString(source[previousEnd:start])
			joined.WriteString(fix.Text)
			rewrites[len(rewrites)-1].end = end
			rewrites[len(rewrites)-1].text = joined.String()
			continue
		}
		joined.Reset()
		joined.WriteString(fix.Text)
		rewrites = append(rewrites, rewrite{start: start, end: end, text: fix.Text})
	}
	return rewrites, true
}

// blockLength is how much text narrowed compares at once. Byte by byte, a large function that every fix writes back
// whole takes as long to compare as its rule takes to judge it.
const blockLength = 256

// narrowed is changed without what its old and new text share at their start and their end, since a fix may write a
// whole function back to change one word. A `/` at the end of the shared start stays in, as it may open a comment.
func (changed rewrite) narrowed(source string) rewrite {
	old, written := source[changed.start:changed.end], changed.text
	shortest := min(len(old), len(written))
	before := 0
	for before+blockLength <= shortest && old[before:before+blockLength] == written[before:before+blockLength] {
		before += blockLength
	}
	for before < shortest && old[before] == written[before] {
		before++
	}
	if before > 0 && old[before-1] == '/' {
		before--
	}
	after := 0
	for after+blockLength <= shortest-before &&
		old[len(old)-after-blockLength:len(old)-after] == written[len(written)-after-blockLength:len(written)-after] {
		after += blockLength
	}
	for after < shortest-before && old[len(old)-1-after] == written[len(written)-1-after] {
		after++
	}
	return rewrite{
		start: changed.start + before,
		end:   changed.end - after,
		text:  written[before : len(written)-after],
	}
}

// widened is changed grown to hold each of touched whole, the comments it touches in source order.
func (changed rewrite) widened(source string, touched []comments.Comment) rewrite {
	start := min(changed.start, touched[0].Range.Pos())
	end := max(changed.end, touched[len(touched)-1].Range.End())
	return rewrite{
		start: start,
		end:   end,
		text:  source[start:changed.start] + changed.text + source[changed.end:end],
	}
}

// countComments adds to written how often changed writes each comment needed names. A comment is read on past the
// rewrite's own text to the end of its last line, so code left or put behind a `//` comment makes it another comment.
// Where that happens to one needed names, lengthened has its words.
//
// Mutates: written the comments found are counted in it
// Mutates: lengthened the words of each needed `//` comment that another one opens with are set in it
func (changed rewrite) countComments(
	source string,
	needed map[string]int,
	written map[string]int,
	lengthened map[string]bool,
) {
	if !strings.Contains(changed.text, "/") {
		return
	}
	behind := source[changed.end:]
	whole := changed.text + behind[:lineLength(behind)]
	for position := 0; position < len(changed.text); position++ {
		if whole[position] != '/' || position+1 == len(whole) {
			continue
		}
		length := 0
		switch whole[position+1] {
		case '*':
			closing := strings.Index(whole[position+2:], "*/")
			if closing < 0 {
				continue
			}
			length = closing + len("/**/")
		case '/':
			if position > 1 && whole[position-1] == '/' && whole[position-2] == '/' {
				// Only the first two of a row of slashes can open a comment, the second where the first closes one.
				continue
			}
			length = lineLength(whole[position:])
		default:
			continue
		}
		key := withoutSpacing(whole[position : position+length])
		if needed[key] > 0 {
			written[key]++
			position += length - 1
			continue
		}
		for words := range needed {
			if strings.HasPrefix(words, "//") && strings.HasPrefix(key, words) {
				lengthened[words] = true
			}
		}
	}
}

// lineLength is how far value runs before its first line terminator, or its whole length.
func lineLength(value string) int {
	length := len(value)
	for _, terminator := range []string{"\n", "\r", "\u2028", "\u2029"} {
		if position := strings.Index(value[:length], terminator); position >= 0 {
			length = position
		}
	}
	return length
}

// withoutSpacing is words with its whitespace removed, so a comment written back with another indent is the same one.
func withoutSpacing(words string) string {
	return strings.Join(text.WhitespaceFields(words), "")
}
