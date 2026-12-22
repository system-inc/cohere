package cgo_translation

import (
	"go/token"
	"os"
	"sync"
)

// Placing places what a run finds in the cgo tool's translations in the files as written. It reads each translation and
// the file it translates once, the first time something is found there, through readFile. Its methods may be called
// from several goroutines at once.
type Placing struct {
	readFile func(filename string) ([]byte, error)

	lock         sync.Mutex
	translations map[*token.File]*translation
}

// NewPlacing is a Placing that reads files through readFile, which gives each file's bytes as its syntax was parsed
// from them, or from disk when it is nil.
func NewPlacing(readFile func(filename string) ([]byte, error)) *Placing {
	reader := readFile
	if reader == nil {
		reader = os.ReadFile
	}
	return &Placing{readFile: reader, translations: map[*token.File]*translation{}}
}

// Place is where start and end, a finding's range in fileSet, are in the files as written, and whether they are
// anywhere in them: not when start is in the tool's own text. end may be no position, and its place is then none. In
// a file that is no translation each is where it is, with no `//line` directive read.
//
// Text of the file's author is told from the tool's by reading both files: start is the author's when the token there
// is the token the directives say was written there (sameText), or when the rest of the line is (fromLineEnd). A name
// the tool gave C's, a parenthesis it put around one, and each word of a function literal it wrote stand where the
// author wrote `C.name`, so none of them passes.
//
// An error is a file that could not be read, or one whose bytes are not the ones its positions are of.
func (placing *Placing) Place(
	fileSet *token.FileSet,
	start token.Pos,
	end token.Pos,
) (startsAt token.Position, endsAt token.Position, placed bool, placeError error) {
	tokenFile := fileSet.File(start)
	original, isTranslation := OriginalOf(tokenFile)
	if !isTranslation {
		return fileSet.PositionFor(start, false), fileSet.PositionFor(end, false), true, nil
	}
	read := placing.translationOf(tokenFile, original)
	if read.readError != nil {
		return token.Position{}, token.Position{}, false, read.readError
	}
	// A finding about the whole file sits at its first byte, which is the header's in the translation.
	if tokenFile.Offset(start) == 0 {
		return token.Position{Filename: original, Line: 1, Column: 1}, token.Position{}, true, nil
	}
	claimed := tokenFile.PositionFor(start, true)
	startsAt, isWritten := read.offsetOf(claimed)
	if !isWritten || !sameText(read.contents, tokenFile.Offset(start), read.written, startsAt.Offset) {
		if startsAt, isWritten = read.fromLineEnd(tokenFile.Offset(start), claimed.Line); !isWritten {
			return token.Position{}, token.Position{}, false, nil
		}
	}
	if !end.IsValid() || fileSet.File(end) != tokenFile {
		return startsAt, token.Position{}, true, nil
	}
	// An end is where the rest of its line says, or, before more of the tool's text, where its directives do. One that
	// is neither, or is before the start, is in the tool's text, and the finding has only its start.
	claimed = tokenFile.PositionFor(end, true)
	if endsAt, isWritten = read.fromLineEnd(tokenFile.Offset(end), claimed.Line); !isWritten {
		endsAt, isWritten = read.offsetOf(claimed)
	}
	if !isWritten || endsAt.Offset < startsAt.Offset {
		return startsAt, token.Position{}, true, nil
	}
	return startsAt, endsAt, true, nil
}

// translationOf is tokenFile's translation, read the first time it is asked for.
func (placing *Placing) translationOf(tokenFile *token.File, original string) *translation {
	placing.lock.Lock()
	defer placing.lock.Unlock()
	if read, isRead := placing.translations[tokenFile]; isRead {
		return read
	}
	read := readTranslation(tokenFile, original, placing.readFile)
	placing.translations[tokenFile] = read
	return read
}
