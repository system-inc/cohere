package cache

import (
	"bytes"
	"io/fs"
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
			if left := Open(directory, "w", nil).RemoveOtherIdentities().Unrecognized; len(left) != 0 {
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

	swept := Open(directory, "w", nil).RemoveOtherIdentities()
	// Sorted: go/cd before go/identities, and there the shard before the packs.
	if want := []string{legacyLink, link, stray}; !slices.Equal(swept.Unrecognized, want) {
		test.Errorf("the sweep reports it left %v, want %v", swept.Unrecognized, want)
	}
	if swept.IdentitiesLeft != 1 || !swept.FlatLayoutLeft {
		test.Errorf("want the identity and the flat layout that hold what the sweep left said as still there, got %+v",
			swept)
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
// ran markers, and each directory it emptied, once none of its packs has been used for two days (flatLayoutIdle), and
// leaves it whole while one has, as an older cohere taking turns over the tree marks its packs used: a layout used an
// hour ago stays, one used three days ago goes. Either way the export data in `go/content` and the listings in
// `go/listings`, which every identity shares, and its own identity's entries are untouched.
func TestASweepRemovesTheStoreLaidOutDirectlyInGoOnceItsPacksAreIdle(test *testing.T) {
	test.Parallel()

	for name, flat := range map[string]struct {
		used    time.Duration
		removed bool
	}{
		"used an hour ago":      {used: time.Hour, removed: false},
		"used three days ago":   {used: 3 * 24 * time.Hour, removed: true},
		"used just inside idle": {used: flatLayoutIdle - time.Hour, removed: false},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			directory := test.TempDir()
			projectStoreDirectory := filepath.Join(directory, "go")
			layout := OpenAt(projectStoreDirectory, nil)
			place := PackPlace{Identity: PackIdentity("an older executable"), Name: PackName([]string{"flat"})}
			if putError := layout.Put(sampleKey, []byte("a flat entry")); putError != nil {
				test.Fatal(putError)
			}
			temporary := layout.path(sampleKey) + ".123456.temporary"
			if writeError := os.WriteFile(temporary, nil, 0o644); writeError != nil {
				test.Fatal(writeError)
			}
			if writeError := layout.WritePack(place, samplePackEntries, nil); writeError != nil {
				test.Fatal(writeError)
			}
			if markError := layout.MarkRan(place); markError != nil {
				test.Fatal(markError)
			}
			used := time.Now().Add(-flat.used)
			if timesError := os.Chtimes(layout.packPath(place), used, used); timesError != nil {
				test.Fatal(timesError)
			}
			own := Open(directory, "w", nil)
			shared := map[string]func(Key, []byte) error{"content": own.PutContent, "listing": own.PutListing,
				"entry": own.Put}
			for kind, put := range shared {
				if putError := put(sampleKey, []byte(kind)); putError != nil {
					test.Fatal(putError)
				}
			}

			if left := own.RemoveOtherIdentities().Unrecognized; len(left) != 0 {
				test.Errorf("the sweep left %v, which it recognizes", left)
			}
			for _, flatFile := range []string{layout.path(sampleKey), temporary, layout.packPath(place),
				layout.ranPath(place)} {
				if _, statError := os.Lstat(flatFile); flat.removed != os.IsNotExist(statError) {
					test.Errorf("want %s removed %v, got %v", flatFile, flat.removed, statError)
				}
			}
			if flat.removed {
				for _, gone := range []string{"ab", "packs", "ran"} {
					if _, statError := os.Lstat(filepath.Join(projectStoreDirectory, gone)); !os.IsNotExist(statError) {
						test.Errorf("the sweep left go/%s: %v", gone, statError)
					}
				}
			}
			for kind, get := range map[string]func(Key) ([]byte, bool){"content": own.GetContent,
				"listing": own.GetListing, "entry": own.Get} {
				if got, found := get(sampleKey); !found || string(got) != kind {
					test.Errorf("the sweep touched the %s: it reads %q (found %v)", kind, got, found)
				}
			}
		})
	}
}

// A project whose runs write no pack, as one with no extra build, keeps its most recently used identities by their
// `used` files alone, which each run marks as it opens the store (MarkIdentityUsed): four executables run over it in
// turn, each an hour after the one before, and the fourth's sweep keeps its own directory and the two run before it,
// and removes the first's; the first, run again, keeps its own and the two newest, and removes the second's. The
// executables run in the reverse of their directories' order by name, so recency, not the names a tie falls to,
// decides.
func TestAProjectWithNoPacksKeepsItsMostRecentlyUsedIdentities(test *testing.T) {
	test.Parallel()

	directory := test.TempDir()
	start := time.Now().Add(-24 * time.Hour)
	run := func(turn int, executable string) []string {
		test.Helper()
		store := Open(directory, executable, nil)
		if markError := store.MarkIdentityUsed(); markError != nil {
			test.Fatal(markError)
		}
		if putError := store.Put(sampleKey, []byte(executable)); putError != nil {
			test.Fatal(putError)
		}
		// The time a run this many hours after the first would leave on the file.
		at := start.Add(time.Duration(turn) * time.Hour)
		if timesError := os.Chtimes(filepath.Join(store.directory, usedFileName), at, at); timesError != nil {
			test.Fatalf("the run of %s left no used file: %v", executable, timesError)
		}
		return store.RemoveOtherIdentities().Unrecognized
	}
	present := func(executable string) bool {
		_, statError := os.Stat(identityDirectoryOf(directory, executable))
		return statError == nil
	}
	// By their directories' names, PackIdentity's hex, d's is the first, then c's, b's and a's.
	executables := []string{"d", "c", "b", "a"}
	for turn, executable := range executables {
		if left := run(turn, executable); len(left) != 0 {
			test.Errorf("%s's sweep left %v, which it recognizes", executable, left)
		}
	}
	for index, executable := range executables {
		if want := index != 0; present(executable) != want {
			test.Errorf("after the fourth run, want %s's directory there %v", executable, want)
		}
	}
	run(len(executables), executables[0])
	for index, executable := range executables {
		if want := index != 1; present(executable) != want {
			test.Errorf("after the first executable's second run, want %s's directory there %v", executable, want)
		}
	}
}

// A root the sweep would walk from below the project's cache directory that is a link, `go` or `go/identities`, is
// never walked: what it points at, store-shaped, an identity's directory with shards and entries among three others
// past the kept few, is untouched, and the link is what the sweep reports.
func TestASweepWalksNoLinkAtARoot(test *testing.T) {
	test.Parallel()

	for _, linked := range []string{"go", "go/identities"} {
		test.Run(linked, func(test *testing.T) {
			test.Parallel()

			// The target is a whole project cache directory, laid out as one, three other identities in it.
			target := test.TempDir()
			for index, executable := range []string{"x", "y", "z"} {
				packOf(test, target, executable, time.Now().Add(-time.Duration(index+1)*time.Hour))
				if putError := Open(target, executable, nil).Put(sampleKey, []byte(executable)); putError != nil {
					test.Fatal(putError)
				}
			}
			if putError := OpenAt(filepath.Join(target, "go"), nil).Put(sampleKey, []byte("flat")); putError != nil {
				test.Fatal(putError)
			}
			before := filesUnder(test, target)

			projectCacheDirectory := filepath.Join(test.TempDir(), "cohere")
			var link string
			var linkTarget string
			if linked == "go" {
				link, linkTarget = filepath.Join(projectCacheDirectory, "go"), filepath.Join(target, "go")
			} else {
				link = filepath.Join(projectCacheDirectory, "go", identitiesDirectoryName)
				linkTarget = filepath.Join(target, "go", identitiesDirectoryName)
			}
			if makeError := os.MkdirAll(filepath.Dir(link), 0o755); makeError != nil {
				test.Fatal(makeError)
			}
			if linkError := os.Symlink(linkTarget, link); linkError != nil {
				test.Fatal(linkError)
			}

			left := Open(projectCacheDirectory, "w", nil).RemoveOtherIdentities().Unrecognized
			if !slices.Equal(left, []string{link}) {
				test.Errorf("the sweep reports it left %v, want the link %s", left, link)
			}
			if after := filesUnder(test, target); !slices.Equal(after, before) {
				test.Errorf("the sweep removed what the link points at: before %v, after %v", before, after)
			}
		})
	}
}

// filesUnder is every file below directory, by its path, sorted.
func filesUnder(test *testing.T, directory string) []string {
	test.Helper()
	var files []string
	walkError := filepath.WalkDir(directory, func(path string, entry fs.DirEntry, pathError error) error {
		if pathError == nil && !entry.IsDir() {
			files = append(files, path)
		}
		return pathError
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
	return files
}

// An identity whose packs cannot be listed reads as used now, never as the oldest, so a sweep in doubt keeps it and
// removes the oldest identity it can read instead. Run as root, which reads a directory whatever its mode, it has
// nothing to show, and skips.
func TestAnIdentityWhosePacksCannotBeReadIsKept(test *testing.T) {
	test.Parallel()

	if os.Geteuid() == 0 {
		test.Skip("root reads a directory whatever its mode")
	}
	directory := test.TempDir()
	// The unreadable identity's pack is the oldest of all, so only reading it as used now keeps it.
	packOf(test, directory, "u", time.Now().Add(-30*24*time.Hour))
	packOf(test, directory, "x", time.Now())
	packOf(test, directory, "y", time.Now().Add(-time.Hour))
	if putError := Open(directory, "u", nil).Put(sampleKey, []byte("u's entry")); putError != nil {
		test.Fatal(putError)
	}
	packs := filepath.Join(identityDirectoryOf(directory, "u"), packDirectoryName)
	if modeError := os.Chmod(packs, 0); modeError != nil {
		test.Fatal(modeError)
	}
	test.Cleanup(func() {
		// Ignored: the temporary directory's removal says so if the mode was not restored.
		_ = os.Chmod(packs, 0o755)
	})
	Open(directory, "w", nil).RemoveOtherIdentities()
	if _, found := Open(directory, "u", nil).Get(sampleKey); !found {
		test.Error("the sweep removed the entry of an identity whose packs it could not read")
	}
	if _, statError := os.Stat(identityDirectoryOf(directory, "y")); !os.IsNotExist(statError) {
		test.Errorf("want y, the oldest identity the sweep could read, removed, got %v", statError)
	}
}

// A run marks its identity used again however long ago the mark was first written, once it is more than an hour old
// (markUsed), so an executable in daily use, a release first run days ago, reads as recently used and is kept: a's
// mark, two days old, is refreshed by a's run, and d's sweep keeps a, the most recently used other, beside c, and
// removes b, the oldest, though b and c were each used after a's first mark.
func TestARunRefreshesItsIdentitysMark(test *testing.T) {
	test.Parallel()

	directory := test.TempDir()
	usedAt := func(executable string, at time.Time) {
		test.Helper()
		store := Open(directory, executable, nil)
		if markError := store.MarkIdentityUsed(); markError != nil {
			test.Fatal(markError)
		}
		if timesError := os.Chtimes(filepath.Join(store.directory, usedFileName), at, at); timesError != nil {
			test.Fatal(timesError)
		}
	}
	now := time.Now()
	usedAt("a", now.Add(-48*time.Hour))
	if markError := Open(directory, "a", nil).MarkIdentityUsed(); markError != nil {
		test.Fatal(markError)
	}
	usedAt("b", now.Add(-24*time.Hour))
	usedAt("c", now.Add(-time.Hour))
	usedAt("d", now.Add(-30*time.Minute))
	if left := Open(directory, "d", nil).RemoveOtherIdentities().Unrecognized; len(left) != 0 {
		test.Errorf("the sweep left %v, which it recognizes", left)
	}
	for executable, kept := range map[string]bool{"a": true, "b": false, "c": true, "d": true} {
		if _, statError := os.Stat(identityDirectoryOf(directory, executable)); kept != (statError == nil) {
			test.Errorf("want %s's directory kept %v, got %v", executable, kept, statError)
		}
	}
}
