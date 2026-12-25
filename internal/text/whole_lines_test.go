package text

import (
	"strings"
	"testing"
)

// What stands alone on its lines goes with them, their line endings, and one of two blank lines around them.
func TestWholeLinesLeavesNoBlankLineBehind(test *testing.T) {
	test.Parallel()
	const kept = "what shares a line stays"
	for _, fixture := range []struct{ name, source, removed, rest string }{
		{"between two lines", "a\n  X\nb\n", "X", "a\nb\n"},
		{"over several lines", "a\n  X\n  Y\nb\n", "X\n  Y", "a\nb\n"},
		{"with CRLF line endings", "a\r\n\tX\r\nb\r\n", "X", "a\r\nb\r\n"},
		{"blanks after it", "a\nX \t\nb\n", "X", "a\nb\n"},
		{"the first line", "X\nb\n", "X", "b\n"},
		{"the first line, a blank one after it", "X\n\nb\n", "X", "b\n"},
		{"the first line after a byte order mark", "\ufeffX\nb\n", "X", "\ufeffb\n"},
		{"the first line after a byte order mark, a blank one after it", "\ufeffX\n\nb\n", "X", "\ufeffb\n"},
		{"the last line", "a\nX\n", "X", "a\n"},
		{"the last line with no line ending", "a\nX", "X", "a\n"},
		{"the last line after a blank one", "a\n\nX\n", "X", "a\n"},
		{"the last line after a blank CRLF one", "a\r\n\r\nX", "X", "a\r\n"},
		{"the whole file", "X", "X", ""},
		{"between two blank lines", "a\n\nX\n\nb\n", "X", "a\n\nb\n"},
		{"between two blank CRLF lines", "a\r\n\r\nX\r\n\r\nb\r\n", "X", "a\r\n\r\nb\r\n"},
		{"after a blank line", "a\n\nX\nb\n", "X", "a\n\nb\n"},
		{"before a blank line", "a\nX\n\nb\n", "X", "a\n\nb\n"},
		{"code before it", "a X\nb\n", "X", kept},
		{"code after it", "X b\n", "X", kept},
	} {
		test.Run(fixture.name, func(test *testing.T) {
			test.Parallel()
			start := strings.Index(fixture.source, fixture.removed)
			wholeStart, wholeEnd, isAlone := WholeLines(fixture.source, start, start+len(fixture.removed))
			rest := kept
			if isAlone {
				rest = fixture.source[:wholeStart] + fixture.source[wholeEnd:]
			}
			if rest != fixture.rest {
				test.Errorf("%q without %q is %q, want %q", fixture.source, fixture.removed, rest, fixture.rest)
			}
		})
	}
}
