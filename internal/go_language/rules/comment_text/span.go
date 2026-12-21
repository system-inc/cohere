package comment_text

import (
	"go/ast"
	"go/token"
)

// Span is where one comment's body sits in its group's joined text, and where it starts in the comment's own text.
type Span struct {
	Comment *ast.Comment
	// Start and End are the body's offsets in the joined text.
	Start int
	End   int
	// BodyStart is what BodyOf cut from the front of the comment's text, so a word's offset in the body plus this is
	// its offset in the comment.
	BodyStart int
}

// Position is the file position of an offset into the span's body. Masking keeps every byte's place, so a word's
// offset in the span's part of a masked text is its offset in the body, and the text's bytes are the file's: go/scanner
// changes a comment's text only by dropping a carriage return, which gofmt never writes.
func (span Span) Position(offset int) token.Pos {
	return span.Comment.Pos() + token.Pos(span.BodyStart+offset)
}
