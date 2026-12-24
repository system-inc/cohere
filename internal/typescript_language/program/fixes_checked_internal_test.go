package program

import (
	"crypto/sha256"
	"slices"
	"testing"
)

// The section holds the newest keys, each once, over those a run knew, and a run that recorded no diagnostics leaves
// the last run's beside them. A section of other compiler options gives none of its keys.
func TestTheSectionHoldsTheNewestFixesChecked(test *testing.T) {
	test.Parallel()
	key := func(number int) [sha256.Size]byte { return sha256.Sum256([]byte{byte(number)}) }
	options, others := key(100), key(101)
	stored := &TypesSection{Version: typesSectionVersion, Key: options, GlobalsClean: true,
		Entries: map[string]TypesEntry{"/a.ts": {}}}
	for number := range fixesCheckedKept {
		stored.FixesChecked = append(stored.FixesChecked, key(number))
	}
	reuse := NewTypeDiagnosticsReuse(stored, options)
	if !reuse.FixesChecked(key(3)) || reuse.FixesChecked(key(50)) {
		test.Error("a run knows other fixes than the section holds")
	}
	if !reuse.Unchanged() || reuse.Recorded() != nil {
		test.Error("a run that checked no fixes and no types has something to write")
	}
	reuse.KeepFixesChecked(key(3))
	if !reuse.Unchanged() || reuse.Recorded() != nil {
		test.Error("a run that checked again what the section holds has something to write")
	}
	reuse.KeepFixesChecked(key(50))
	recorded := reuse.Recorded()
	want := [][sha256.Size]byte{key(50), key(0), key(1), key(2), key(3), key(4), key(5), key(6)}
	if recorded == nil || !slices.Equal(recorded.FixesChecked, want) || len(recorded.Entries) != 1 ||
		!recorded.GlobalsClean || reuse.Unchanged() {
		test.Errorf("a run that checked fixes and no types leaves %+v", recorded)
	}
	if len(stored.FixesChecked) != fixesCheckedKept || stored.FixesChecked[0] != key(0) {
		test.Error("what the last run left was written over in place")
	}

	older := *stored
	older.Version--
	if NewTypeDiagnosticsReuse(&older, options).FixesChecked(key(3)) {
		test.Error("a run takes fixes checked from a section of another version")
	}

	other := NewTypeDiagnosticsReuse(stored, others)
	if other.FixesChecked(key(3)) {
		test.Error("a run under other compiler options takes fixes checked under these")
	}
	other.KeepFixesChecked(key(3))
	if other.Recorded() != nil {
		test.Error("a run under other compiler options writes this section's diagnostics as its own")
	}
	other.recorded = &TypesSection{Version: typesSectionVersion, Key: others}
	if kept := other.Recorded().FixesChecked; !slices.Equal(kept, [][sha256.Size]byte{key(3)}) {
		test.Errorf("a run under other compiler options leaves %d keys, want its own alone", len(kept))
	}
}
