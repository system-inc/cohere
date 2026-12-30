package printing

import (
	"errors"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/core"
)

// Syntax marks err as the source failing to parse, keeping its message.
//
// The format phase treats a file that does not parse as a skip and every other failure as a broken
// formatter, so it has to tell the two apart. It used to tell by matching the goja formatter's messages,
// which belong to upstream and differ by parser: JSON's "unexpected" was read as a broken formatter.
// A parser that wraps its failures here is recognized whatever its wording.
func Syntax(sourceError error) error {
	if sourceError == nil {
		return nil
	}
	return SyntaxAt(sourceError, SyntaxFailure{Reason: sourceError.Error()})
}

// SyntaxAt is Syntax for a parser that says where it stopped, so whoever reports the file can name the line.
func SyntaxAt(sourceError error, failure SyntaxFailure) error {
	return syntaxError{error: sourceError, failure: failure}
}

// SyntaxAtOffset is SyntaxAt for a parser that knows its place as a byte offset in text.
func SyntaxAtOffset(sourceError error, reason string, text string, offset int) error {
	before := text[:min(max(offset, 0), len(text))]
	return SyntaxAt(sourceError, SyntaxFailure{
		Reason: reason,
		Line:   strings.Count(before, "\n") + 1,
		Column: int(core.UTF16Len(before[strings.LastIndexByte(before, '\n')+1:])) + 1,
	})
}

// SyntaxFailureOf is what the outermost mark on err, or on anything it wraps, says of the failure, and whether err was
// marked at all.
func SyntaxFailureOf(candidateError error) (SyntaxFailure, bool) {
	var marked syntaxError
	if !errors.As(candidateError, &marked) {
		return SyntaxFailure{}, false
	}
	return marked.failure, true
}

// IsSyntax reports whether err, or anything it wraps, was marked by Syntax.
func IsSyntax(candidateError error) bool {
	var marked syntaxError
	return errors.As(candidateError, &marked)
}
