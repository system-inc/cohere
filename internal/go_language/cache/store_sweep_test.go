package cache

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// packOf is a pack of the executable named executable in the project's store at projectCacheDirectory, its time set to
// at, as the last run of it to write or read it left it.
func packOf(test *testing.T, projectCacheDirectory string, executable string, at time.Time) PackPlace {
	test.Helper()
	store := Open(projectCacheDirectory, executable, nil)
	place := PackPlace{Identity: PackIdentity(executable), Name: PackName([]string{executable})}
	if writeError := store.WritePack(place, samplePackEntries, nil); writeError != nil {
		test.Fatal(writeError)
	}
	if timesError := os.Chtimes(store.packPath(place), at, at); timesError != nil {
		test.Fatal(timesError)
	}
	return place
}

// identityDirectoryOf is the directory of the executable named executable in the project's store at
// projectCacheDirectory, which holds its entries, packs and ran markers.
func identityDirectoryOf(projectCacheDirectory string, executable string) string {
	return Open(projectCacheDirectory, executable, nil).directory
}

// A sweep keeps its own identity's directory, however old its packs, and those of the keptOtherIdentities other
// executables whose newest pack is the newest, so two executables taking turns over one tree both stay settled, and
// removes the rest's, entries, packs and ran markers, file by file and then each directory (#frh9sp4, #h3dxwph). An
// identity whose directory holds no pack reads as the oldest.
func TestASweepKeepsTheMostRecentlyUsedOtherIdentities(test *testing.T) {
	test.Parallel()

	if keptOtherIdentities != 2 {
		test.Fatalf("the test keeps two other identities, the sweep %d", keptOtherIdentities)
	}
	for name, swept := range map[string]struct {
		// newestFirst are the other executables holding a pack, each an hour older than the one before it.
		newestFirst []string
		// empty are the other executables whose directory holds an entry and no pack.
		empty   []string
		removed []string
	}{
		"the oldest of three":   {newestFirst: []string{"x", "y", "z"}, removed: []string{"z"}},
		"one holding no pack":   {newestFirst: []string{"x", "y"}, empty: []string{"e"}, removed: []string{"e"}},
		"no more than it keeps": {newestFirst: []string{"x", "y"}},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			directory := test.TempDir()
			now := time.Now()
			// The sweep's own pack is the oldest of all, a month old, so only its identity keeps it.
			executables := append([]string{"w"}, append(slices.Clone(swept.newestFirst), swept.empty...)...)
			places := map[string]PackPlace{"w": packOf(test, directory, "w", now.Add(-30*24*time.Hour))}
			for index, executable := range swept.newestFirst {
				places[executable] = packOf(test, directory, executable, now.Add(-time.Duration(index)*time.Hour))
			}
			for _, executable := range executables {
				store := Open(directory, executable, nil)
				if putError := store.Put(sampleKey, []byte(executable)); putError != nil {
					test.Fatal(putError)
				}
				if place, packed := places[executable]; packed {
					if markError := store.MarkRan(place); markError != nil {
						test.Fatal(markError)
					}
				}
			}
			if left := Open(directory, "w", nil).RemoveOtherIdentities(); len(left) != 0 {
				test.Errorf("the sweep left %v, which it recognizes", left)
			}
			for _, executable := range executables {
				store := Open(directory, executable, nil)
				_, statError := os.Stat(store.directory)
				if removed := slices.Contains(swept.removed, executable); removed != os.IsNotExist(statError) {
					test.Errorf("want %s's directory removed %v, got %v", executable, removed, statError)
					continue
				}
				if slices.Contains(swept.removed, executable) {
					continue
				}
				entry, found := store.Get(sampleKey)
				if !found || string(entry) != executable {
					test.Errorf("the entry of %s, kept, reads %q (found %v)", executable, entry, found)
				}
				if place, packed := places[executable]; packed {
					if _, refused := store.ReadPack(place); refused != "" || !store.HasRun(place) {
						test.Errorf("the pack of %s, kept, was %q, its ran marker there %v", executable, refused,
							store.HasRun(place))
					}
				}
			}
		})
	}
}

// Other executables whose newest packs are as new are chosen by their directories' names, the first kept, so every
// sweep keeps the same ones (#frh9sp4).
func TestASweepChoosesBetweenIdentitiesAsNewByName(test *testing.T) {
	test.Parallel()

	directory := test.TempDir()
	at := time.Now().Add(-time.Hour)
	executables := []string{"x", "y", "z"}
	for _, executable := range executables {
		packOf(test, directory, executable, at)
	}
	byName := slices.SortedFunc(slices.Values(executables), func(left string, right string) int {
		return strings.Compare(PackIdentity(left).String(), PackIdentity(right).String())
	})
	Open(directory, "w", nil).RemoveOtherIdentities()
	for index, executable := range byName {
		_, statError := os.Stat(identityDirectoryOf(directory, executable))
		if want := index >= keptOtherIdentities; want != os.IsNotExist(statError) {
			test.Errorf("want %s's directory, by its name %d of %d, removed %v, got %v", executable, index+1,
				len(byName), want, statError)
		}
	}
}

// Two executables taking turns over one store, as a dev build beside a release or a timing pair's main and head do,
// never remove each other's directory: x writes its pack and sweeps, y writes its own and sweeps, and x sweeps again,
// and each pack is there throughout, so neither's run finds its own gone and reads every record one by one (#frh9sp4).
func TestTwoExecutablesTakingTurnsKeepEachOthersPacks(test *testing.T) {
	test.Parallel()

	directory := test.TempDir()
	// Stores holding no stamps sweep at each ask, as each run's first write does.
	stores := map[string]*Store{"x": Open(directory, "x", nil), "y": Open(directory, "y", nil)}
	places := map[string]PackPlace{
		"x": {Identity: PackIdentity("x"), Name: PackName([]string{"x"})},
		"y": {Identity: PackIdentity("y"), Name: PackName([]string{"y"})},
	}
	for turn, sweep := range []struct {
		executable string
		write      bool
	}{{executable: "x", write: true}, {executable: "y", write: true}, {executable: "x"}} {
		if sweep.write {
			writeError := stores[sweep.executable].WritePack(places[sweep.executable], samplePackEntries, nil)
			if writeError != nil {
				test.Fatal(writeError)
			}
		}
		stores[sweep.executable].RemoveOtherIdentities()
		for _, held := range []string{"x", "y"}[:min(turn+1, 2)] {
			if _, refused := stores[held].ReadPack(places[held]); refused != "" {
				test.Errorf("after turn %d, the pack of %s was %s", turn+1, held, refused)
			}
		}
	}
}

// A sweep removes only what a store writes, by its name, and follows no link: a link named as an entry and a file
// named as no store names one, planted in a removed identity's directory, stay, with every directory above them, and so
// does a link in a shard of `go` itself, and each is what the sweep reports. Every file of the identity it recognizes
// goes, and the link's target is untouched (#h3dxwph).
func TestASweepLeavesWhatItDoesNotRecognize(test *testing.T) {
	test.Parallel()

	directory := test.TempDir()
	now := time.Now()
	packOf(test, directory, "x", now)
	packOf(test, directory, "y", now.Add(-time.Hour))
	removedPlace := packOf(test, directory, "z", now.Add(-2*time.Hour))
	removed := Open(directory, "z", nil)
	if putError := removed.Put(sampleKey, []byte("z's entry")); putError != nil {
		test.Fatal(putError)
	}
	target := filepath.Join(test.TempDir(), "target")
	targetContents := []byte("what the links point at")
	if writeError := os.WriteFile(target, targetContents, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	linkedKey := Key{0xAB, 0x99}
	link := removed.path(linkedKey)
	stray := filepath.Join(filepath.Dir(removed.packPath(removedPlace)), "notes.txt")
	legacyLink := filepath.Join(directory, "go", "cd", Key{0xCD}.String())
	if makeError := os.MkdirAll(filepath.Dir(legacyLink), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	for _, planted := range []string{link, legacyLink} {
		if linkError := os.Symlink(target, planted); linkError != nil {
			test.Fatal(linkError)
		}
	}
	if writeError := os.WriteFile(stray, []byte("a person's notes"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}

	left := Open(directory, "w", nil).RemoveOtherIdentities()
	if want := []string{link, stray, legacyLink}; !slices.Equal(left, want) {
		test.Errorf("the sweep reports it left %v, want %v", left, want)
	}
	for _, planted := range []string{link, stray, legacyLink} {
		if _, statError := os.Lstat(planted); statError != nil {
			test.Errorf("the sweep removed %s, which no store writes: %v", planted, statError)
		}
	}
	for _, above := range []string{filepath.Dir(link), filepath.Dir(stray), filepath.Dir(filepath.Dir(stray)),
		removed.directory, filepath.Dir(legacyLink)} {
		if _, statError := os.Lstat(above); statError != nil {
			test.Errorf("the sweep removed %s, above what it left: %v", above, statError)
		}
	}
	if contents, readError := os.ReadFile(target); readError != nil || !bytes.Equal(contents, targetContents) {
		test.Errorf("the links' target reads %q (%v), want it untouched", contents, readError)
	}
	for _, recognized := range []string{removed.path(sampleKey), removed.packPath(removedPlace)} {
		if _, statError := os.Lstat(recognized); !os.IsNotExist(statError) {
			test.Errorf("the sweep left %s, a file a store writes: %v", recognized, statError)
		}
	}
}

// A sweep removes what a store laid out directly in `go` holds, entries and their temporary files in shards, packs and
// ran markers, and each directory it emptied, which no store reads, and leaves untouched the export data in
// `go/content` and the listings in `go/listings`, which every identity shares, and its own identity's entries.
func TestASweepRemovesTheStoreLaidOutDirectlyInGo(test *testing.T) {
	test.Parallel()

	directory := test.TempDir()
	projectStoreDirectory := filepath.Join(directory, "go")
	flat := OpenAt(projectStoreDirectory, nil)
	place := PackPlace{Identity: PackIdentity("an older executable"), Name: PackName([]string{"flat"})}
	if putError := flat.Put(sampleKey, []byte("a flat entry")); putError != nil {
		test.Fatal(putError)
	}
	temporary := flat.path(sampleKey) + ".123456.temporary"
	if writeError := os.WriteFile(temporary, nil, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	if writeError := flat.WritePack(place, samplePackEntries, nil); writeError != nil {
		test.Fatal(writeError)
	}
	if markError := flat.MarkRan(place); markError != nil {
		test.Fatal(markError)
	}
	own := Open(directory, "w", nil)
	shared := map[string]func(Key, []byte) error{"content": own.PutContent, "listing": own.PutListing,
		"entry": own.Put}
	for kind, put := range shared {
		if putError := put(sampleKey, []byte(kind)); putError != nil {
			test.Fatal(putError)
		}
	}

	if left := own.RemoveOtherIdentities(); len(left) != 0 {
		test.Errorf("the sweep left %v, which it recognizes", left)
	}
	for _, gone := range []string{"ab", "packs", "ran"} {
		if _, statError := os.Lstat(filepath.Join(projectStoreDirectory, gone)); !os.IsNotExist(statError) {
			test.Errorf("the sweep left go/%s: %v", gone, statError)
		}
	}
	for kind, get := range map[string]func(Key) ([]byte, bool){"content": own.GetContent, "listing": own.GetListing,
		"entry": own.Get} {
		if got, found := get(sampleKey); !found || string(got) != kind {
			test.Errorf("the sweep touched the %s: it reads %q (found %v)", kind, got, found)
		}
	}
}
