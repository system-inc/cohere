package program

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// writtenParts writes section and reads it back, failing when a part lost its bytes or a pack is left that the table
// doesn't name.
func writtenParts(test *testing.T, directory string, section *KeptPartsSection) *KeptPartsSection {
	test.Helper()
	sections := CacheTableSections{Parts: true}
	table := NewCacheTable()
	table.Parts = section
	writeError := WriteCacheTable(directory, table, internalTestIdentity, sections, PathAnchor{})
	if writeError != nil {
		test.Fatal(writeError)
	}
	read, readError := ReadCacheTable(directory, internalTestIdentity, sections, PathAnchor{})
	if readError != nil {
		test.Fatal(readError)
	}
	for name, part := range section.Rules[0].Files {
		if got := read.Parts.Rules[0].Files[name]; string(got.bytes) != string(part.bytes) || got.Key != part.Key {
			test.Fatalf("%s was written as %q and read back as %q", name, part.bytes, got.bytes)
		}
	}
	packs, globError := filepath.Glob(filepath.Join(directory, keptPacksPattern))
	if globError != nil || len(packs) != len(read.Parts.Packs) {
		test.Fatalf("%d packs are left and the table names %d: %v", len(packs), len(read.Parts.Packs), globError)
	}
	return read.Parts
}

// Edit after edit adds a pack of what changed, and the packs are folded into one before they are many or mostly dead,
// with every part read back as it was written each time.
func TestPacksAreFoldedBeforeTheyAreMany(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	files := map[string]KeptPart{"Empty.ts": {}}
	for index := range 40 {
		files[fmt.Sprintf("File%d.ts", index)] = KeptPart{bytes: fmt.Appendf(nil, "the part of file %d", index)}
	}
	section := writtenParts(test, directory, &KeptPartsSection{
		Rules: []KeptRuleParts{{Rule: "test/kept", Files: files}},
	})
	most, folds := 0, 0
	for edit := range 60 {
		before := len(section.Packs)
		name := fmt.Sprintf("File%d.ts", edit%3)
		section.Rules[0].Files[name] = section.Rules[0].Files[name].under(
			[32]byte{byte(edit)}, fmt.Appendf(nil, "edit %d of it", edit))
		section = writtenParts(test, directory, section)
		most = max(most, len(section.Packs))
		if len(section.Packs) <= before {
			folds++
		}
	}
	if most > maximumKeptPacks || most < 2 || folds == 0 {
		test.Errorf("as many as %d packs over 60 edits, folded %d times, want no more than %d", most, folds,
			maximumKeptPacks)
	}
}

// A part rewritten to many times what is live is folded for its dead bytes, however few packs there are.
func TestPacksMostlyDeadAreFolded(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	large := make([]byte, 1000)
	section := writtenParts(test, directory, &KeptPartsSection{Rules: []KeptRuleParts{{
		Rule:  "test/kept",
		Files: map[string]KeptPart{"Large.ts": {bytes: large}, "Small.ts": {bytes: []byte("small")}},
	}}})
	section.Rules[0].Files["Large.ts"] = section.Rules[0].Files["Large.ts"].under([32]byte{1}, []byte("no longer"))
	section = writtenParts(test, directory, section)
	if len(section.Packs) != 1 || section.Packs[0].Size != len("no longer")+len("small") {
		test.Errorf("packs %+v, want one of the live bytes alone", section.Packs)
	}
}

// A pack that is gone, or isn't the length or the bytes that were written, drops every part and says so, and none is
// read as something else.
func TestAMissingPackDropsTheParts(test *testing.T) {
	test.Parallel()
	for name, harm := range map[string]func(path string) error{
		"gone":      os.Remove,
		"cut short": func(path string) error { return os.Truncate(path, 3) },
		"grown":     func(path string) error { return os.Truncate(path, 300) },
		"changed":   func(path string) error { return os.WriteFile(path, []byte("the part of Colon.ts"), 0o644) },
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			directory := test.TempDir()
			written := writtenParts(test, directory, &KeptPartsSection{Rules: []KeptRuleParts{{
				Rule:  "test/kept",
				Files: map[string]KeptPart{"Color.ts": {bytes: []byte("the part of Color.ts")}},
			}}})
			if harmError := harm(filepath.Join(directory, written.Packs[0].Name)); harmError != nil {
				test.Fatal(harmError)
			}
			sections := CacheTableSections{Parts: true}
			read, readError := ReadCacheTable(directory, internalTestIdentity, sections, PathAnchor{})
			if !errors.Is(readError, ErrorCacheTableUnreadable) || read.Parts != nil {
				test.Errorf("read %+v, error %v, want no parts and the reason", read.Parts, readError)
			}
		})
	}
}

// A part keeps its place only with the bytes it had.
func TestAPartKeepsItsPlaceWithItsBytes(test *testing.T) {
	test.Parallel()
	part := KeptPart{Key: [32]byte{1}, Pack: 1, Start: 4, End: 9, bytes: []byte("color")}
	same := KeptPart{Key: [32]byte{2}, Pack: 1, Start: 4, End: 9, bytes: []byte("color")}
	if got := part.under([32]byte{2}, []byte("color")); !reflect.DeepEqual(got, same) {
		test.Errorf("the same bytes are %+v, want %+v", got, same)
	}
	moved := KeptPart{Key: [32]byte{2}, bytes: []byte("shade")}
	if got := part.under([32]byte{2}, []byte("shade")); !reflect.DeepEqual(got, moved) {
		test.Errorf("other bytes are %+v, want %+v", got, moved)
	}
}
