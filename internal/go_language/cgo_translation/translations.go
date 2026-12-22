package cgo_translation

import (
	"errors"
	"fmt"
	"go/ast"
	"go/token"
	"sync"
)

// Unplaced is a translation that keeps its own positions, since it could not be read as its author's file.
type Unplaced struct {
	// Translation and Written are the paths of the translation and of the file it translates.
	Translation string
	Written     string

	// Reason is why, a sentence.
	Reason string
}

// Translations are the files that import "C" a load read, by the file as written where the translation took its
// positions, and by the translation's own path where it could not. Its methods may be called from several goroutines at
// once, and on a nil Translations, which holds none.
type Translations struct {
	lock     sync.Mutex
	placed   map[*token.File]*Edits
	unplaced map[string]Unplaced
}

// NewTranslations is a Translations holding nothing yet.
func NewTranslations() *Translations {
	return &Translations{placed: map[*token.File]*Edits{}, unplaced: map[string]Unplaced{}}
}

// Place is Reposition of translated, the translation at the path translation, by written, parsed as the file
// writtenFile of fileSet, whose edits it keeps. It reports whether translated took written's positions, and keeps why
// where it did not.
//
// Mutates: translated its nodes gain written's positions and comments
func (translations *Translations) Place(
	translated *ast.File,
	translation string,
	written *ast.File,
	writtenFile *token.File,
) bool {
	edits, mismatch := Reposition(translated, written)
	if mismatch != nil {
		reason := mismatch.Error()
		if unpaired, isMismatch := errors.AsType[*Mismatch](mismatch); isMismatch {
			at := writtenFile.PositionFor(unpaired.At, false)
			reason = fmt.Sprintf("at %d:%d %s", at.Line, at.Column, reason)
		}
		translations.Refuse(translation, writtenFile.Name(), reason)
		return false
	}
	translations.lock.Lock()
	defer translations.lock.Unlock()
	translations.placed[writtenFile] = edits
	return true
}

// Refuse keeps why the translation at the path translation, of the file at written, was not read as that file.
func (translations *Translations) Refuse(translation string, written string, reason string) {
	translations.lock.Lock()
	defer translations.lock.Unlock()
	translations.unplaced[translation] = Unplaced{Translation: translation, Written: written, Reason: reason}
}

// EditsOf are the tool's edits of file, and true, where file is one as written whose translation the rules read.
func (translations *Translations) EditsOf(file *token.File) (*Edits, bool) {
	if translations == nil {
		return nil, false
	}
	translations.lock.Lock()
	defer translations.lock.Unlock()
	edits, isTranslated := translations.placed[file]
	return edits, isTranslated
}

// UnplacedAmong are those of files, by path, that are translations keeping their own positions, in order.
func (translations *Translations) UnplacedAmong(files []string) []Unplaced {
	if translations == nil {
		return nil
	}
	translations.lock.Lock()
	defer translations.lock.Unlock()
	if len(translations.unplaced) == 0 {
		return nil
	}
	var found []Unplaced
	for _, file := range files {
		if each, isUnplaced := translations.unplaced[file]; isUnplaced {
			found = append(found, each)
		}
	}
	return found
}
