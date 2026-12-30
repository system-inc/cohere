package printing

import (
	"errors"
	"testing"
)

// A parser that knows its place as a byte offset is reported at the column an editor shows: an accented letter before
// the place is one, and an emoji two.
func TestSyntaxAtOffsetCountsUtf16Units(test *testing.T) {
	test.Parallel()
	for before, want := range map[string]int{"eeeee": 6, "ééééé": 6, "😀😀😀😀😀": 11} {
		text := "first\n" + before + "}"
		failure, isSyntax := SyntaxFailureOf(SyntaxAtOffset(errors.New("stopped"), "stopped", text, len(text)-1))
		if !isSyntax || failure.Line != 2 || failure.Column != want {
			test.Errorf("behind %q, the failure is at %d:%d, want 2:%d", before, failure.Line, failure.Column, want)
		}
	}
}
