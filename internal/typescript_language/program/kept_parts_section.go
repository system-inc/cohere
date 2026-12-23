package program

import (
	"bytes"
	"compress/flate"
	"crypto/sha256"
	"encoding/gob"
	"fmt"
)

// KeptPartsSection is what the rules that keep parts (rule.Rule.AnswerKept) kept of each project file, in a file of the
// cache table of its own. Only a run where such a rule needs a part or a question reads it: on a run where no key moved
// the findings cache alone says every answer holds (LintCache.PartsKeys).
//
// It and the findings are two files, so a run stopped between them leaves one a run newer than the other. Each part
// carries its own key, and a file's questions replay it only when the digest of their answers is the one its findings
// entry holds, which covers the questions too, so neither order makes a stale entry match.
type KeptPartsSection struct {
	Rules []KeptRuleParts
}

// KeptRuleParts is one rule's parts and questions.
type KeptRuleParts struct {
	Rule string

	// Key is everything a part rests on beside its file: the findings key, which holds the running cohere and the
	// compiler's options, and the rule's own options. Parts under another key are dropped whole.
	Key [sha256.Size]byte

	// Outside is the part for the files that aren't the project's, its Key zero when none was kept.
	Outside KeptPart

	// Files is each project file's part, by path.
	Files map[string]KeptPart

	// Asked is what each file asked when it was last judged, by path, a file that asked nothing left out: its entry
	// says so (askedNothing).
	Asked map[string][]byte
}

// KeptPart is one file's part and the fingerprint of the types it was read under.
type KeptPart struct {
	Key  [sha256.Size]byte
	Part []byte
}

// packed is the section as its file holds it, compressed whole. The same names are spelled in one part after another,
// which no compression of a part alone would see.
func (section *KeptPartsSection) packed() ([]byte, error) {
	var buffer bytes.Buffer
	// The fastest level: the section is written after the verdict, and read on a run that has an edit to answer for.
	writer, newWriterError := flate.NewWriter(&buffer, flate.BestSpeed)
	if newWriterError != nil {
		return nil, fmt.Errorf("compressing the kept parts: %w", newWriterError)
	}
	if encodeError := gob.NewEncoder(writer).Encode(section); encodeError != nil {
		return nil, fmt.Errorf("encoding the kept parts: %w", encodeError)
	}
	if closeError := writer.Close(); closeError != nil {
		return nil, fmt.Errorf("compressing the kept parts: %w", closeError)
	}
	return buffer.Bytes(), nil
}

// unpackKeptParts is the section packed gave.
func unpackKeptParts(packed []byte) (*KeptPartsSection, error) {
	var section *KeptPartsSection
	if decodeError := gob.NewDecoder(flate.NewReader(bytes.NewReader(packed))).Decode(&section); decodeError != nil {
		return nil, fmt.Errorf("unreadable kept parts: %w", decodeError)
	}
	return section, nil
}

// mapPaths is a copy of the section with path applied to every file it names, nil for none.
func (section *KeptPartsSection) mapPaths(path func(string) string) *KeptPartsSection {
	if section == nil {
		return nil
	}
	mapped := &KeptPartsSection{Rules: make([]KeptRuleParts, len(section.Rules))}
	for index, kept := range section.Rules {
		files := make(map[string]KeptPart, len(kept.Files))
		for name, part := range kept.Files {
			files[path(name)] = part
		}
		asked := make(map[string][]byte, len(kept.Asked))
		for name, questions := range kept.Asked {
			asked[path(name)] = questions
		}
		kept.Files, kept.Asked = files, asked
		mapped.Rules[index] = kept
	}
	return mapped
}
