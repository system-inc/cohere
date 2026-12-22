package build

import (
	"errors"
	"io"
)

// LeadingComments is all matchFile reads of a file other than Go (BuildLineExtensions) to decide whether a build holds
// it: the spaces and comments before the file's first other byte, a leading byte order mark left out, its `//go:build`
// line among them. It is read as matchFile reads it, by readComments, so nothing below the comments is in it, and a key
// of it moves whenever what go/build makes of the file does.
//
// A file whose comments end in a NUL byte or are malformed is answered as far as they were read, with no error:
// go/build then holds the file whatever its build line says, and the bytes read are what it says so from. An error is
// of reader alone, and leaves nothing known of the file.
func LeadingComments(reader io.Reader) ([]byte, error) {
	comments, readError := readComments(reader)
	if readError != nil && !errors.Is(readError, errSyntax) && !errors.Is(readError, errNUL) {
		return nil, readError
	}
	return comments, nil
}
