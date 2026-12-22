package cgo_translation

import (
	"bytes"
	"fmt"
	"go/scanner"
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

// translation is one translation and the file it translates, each with its bytes, or why they could not be read.
type translation struct {
	original  string
	contents  []byte
	written   []byte
	lines     []int
	readError error
}

// NewPlacing is a Placing that reads files through readFile, which gives each file's bytes as its syntax was parsed
// from them, or from disk when it is nil.
func NewPlacing(readFile func(filename string) ([]byte, error)) *Placing {
	if readFile == nil {
		readFile = os.ReadFile
	}
	return &Placing{readFile: readFile, translations: map[*token.File]*translation{}}
}

// Place is where start and end, a finding's range in fileSet, are in the files as written, and whether they are
// anywhere in them: not when start is in the tool's own text. end may be no position, and its place is then none. In
// a file that is no translation each is where it is, with no `//line` directive read.
//
// Text of the file's author is told from the tool's by reading both files: start is the author's when the token there
// is the token the directives say was written there (sameText). A name the tool gave C's, a parenthesis it put around
// one, and each word of a function literal it wrote stand where the author wrote `C.name`, so none of them passes.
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
	startsAt, isWritten := read.offsetOf(tokenFile.PositionFor(start, true))
	if !isWritten || !sameText(read.contents, tokenFile.Offset(start), read.written, startsAt.Offset) {
		return token.Position{}, token.Position{}, false, nil
	}
	if !end.IsValid() || fileSet.File(end) != tokenFile {
		return startsAt, token.Position{}, true, nil
	}
	// The tool writes where each piece it moved ended, so an end is where its directives say. One past the line it
	// names, or before the start, is in the tool's text, and the finding has only its start.
	endsAt, isWritten = read.offsetOf(tokenFile.PositionFor(end, true))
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
	read := &translation{original: original}
	placing.translations[tokenFile] = read
	if read.contents, read.readError = placing.readFile(tokenFile.Name()); read.readError != nil {
		return read
	}
	if len(read.contents) != tokenFile.Size() {
		read.readError = fmt.Errorf("reading %s, cgo's translation of %s: it holds %d bytes and was parsed from %d",
			tokenFile.Name(), original, len(read.contents), tokenFile.Size())
		return read
	}
	if read.written, read.readError = placing.readFile(original); read.readError != nil {
		return read
	}
	lines := token.NewFileSet().AddFile(original, -1, len(read.written))
	lines.SetLinesForContent(read.written)
	read.lines = lines.Lines()
	return read
}

// offsetOf is claimed, a line and column a directive gives, with its offset in the file as written, and whether the
// file has such a place: a column from the line's first byte to the one past its last.
func (read *translation) offsetOf(claimed token.Position) (token.Position, bool) {
	if claimed.Filename != read.original || claimed.Line < 1 || claimed.Line > len(read.lines) || claimed.Column < 1 {
		return token.Position{}, false
	}
	lineEnd := len(read.written)
	if claimed.Line < len(read.lines) {
		lineEnd = read.lines[claimed.Line] - 1
	}
	claimed.Offset = read.lines[claimed.Line-1] + claimed.Column - 1
	return claimed, claimed.Offset <= lineEnd
}

// sameText is whether the token at translatedAt of a translation is the one at writtenAt of the file as written. Two
// kinds of token are held to one more beside them. An `import` is the same only with the same path after it, since the
// tool made the import of "C" an import of unsafe. And an operator or a bracket, which any line may hold where a word
// of the tool's happens to fall, is the same only after the same byte, blanks aside.
func sameText(translated []byte, translatedAt int, written []byte, writtenAt int) bool {
	translatedTokens, writtenTokens := openingTokens(translated[translatedAt:]), openingTokens(written[writtenAt:])
	if translatedTokens[0] != writtenTokens[0] {
		return false
	}
	switch kind := translatedTokens[0].kind; {
	case kind == token.IMPORT:
		return translatedTokens[1] == writtenTokens[1]
	case kind.IsOperator():
		return byteBefore(translated, translatedAt) == byteBefore(written, writtenAt)
	}
	return true
}

// byteBefore is the last byte of text before offset that is no blank, or 0 where there is none.
func byteBefore(text []byte, offset int) byte {
	before := bytes.TrimRight(text[:offset], " \t\r\n")
	if len(before) == 0 {
		return 0
	}
	return before[len(before)-1]
}

// scannedToken is one token as go/scanner reads it: its kind, and its text where the kind alone does not say it.
type scannedToken struct {
	kind token.Token
	text string
}

// openingTokens are text's first two tokens, a comment counted as one. text may open inside a comment or a string, as
// a finding on a word of one does, and is read as though a token began there, the same for both texts compared.
func openingTokens(text []byte) [2]scannedToken {
	file := token.NewFileSet().AddFile("", -1, len(text))
	var reading scanner.Scanner
	// An error is text that is no Go, as the middle of a comment is, which the scan reads past.
	reading.Init(file, text, func(token.Position, string) {}, scanner.ScanComments)
	var opening [2]scannedToken
	for index := range opening {
		_, kind, literal := reading.Scan()
		opening[index] = scannedToken{kind: kind, text: literal}
	}
	return opening
}
