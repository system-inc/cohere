package cache

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"
)

// untimed is a sweep's time limit in a test whose sweeps stop at their bound alone.
const untimed = time.Hour

// setOf is the whole set of the executable named executable in the project's store at projectCacheDirectory, as its
// last run, at at, left it: entries entries, each in a shard of its own, a pack, a ran marker and its `used` file, so
// entries+3 files.
func setOf(test *testing.T, projectCacheDirectory string, executable string, entries int, at time.Time) *Store {
	test.Helper()
	store := Open(projectCacheDirectory, executable, nil)
	if markError := store.MarkRan(packOf(test, projectCacheDirectory, executable, at)); markError != nil {
		test.Fatal(markError)
	}
	putInShards(test, store, entries)
	if markError := store.MarkIdentityUsed(); markError != nil {
		test.Fatal(markError)
	}
	if timesError := os.Chtimes(filepath.Join(store.directory, usedFileName), at, at); timesError != nil {
		test.Fatal(timesError)
	}
	return store
}

// putInShards writes entries entries to store, each under a key whose first byte, which names its shard, is its own.
func putInShards(test *testing.T, store *Store, entries int) {
	test.Helper()
	for index := range entries {
		if putError := store.Put(Key{byte(index)}, []byte("an entry")); putError != nil {
			test.Fatal(putError)
		}
	}
}

// entriesIn is how many of the entries putInShards wrote store still holds, of entries.
func entriesIn(store *Store, entries int) int {
	held := 0
	for index := range entries {
		if store.Holds(Key{byte(index)}) {
			held++
		}
	}
	return held
}

// missing reports whether nothing is at path.
func missing(path string) bool {
	_, statError := os.Lstat(path)
	return os.IsNotExist(statError)
}

// A project's cache directory that is a link to a directory, as a landing's tree links a cache kept beside it, is swept
// as one that is not (#6vbh4x0): the identity past the kept few goes from behind the link, and so does the flat layout,
// the kept ones stay, and so does the link.
func TestAStoreBehindALinkedCacheDirectoryIsSwept(test *testing.T) {
	test.Parallel()

	target := test.TempDir()
	now := time.Now()
	for index, executable := range []string{"x", "y", "z"} {
		setOf(test, target, executable, 2, now.Add(-time.Duration(index+1)*time.Hour))
	}
	putInShards(test, OpenAt(filepath.Join(target, "go"), nil), 2)
	linked := filepath.Join(test.TempDir(), "cohere")
	if linkError := os.Symlink(target, linked); linkError != nil {
		test.Fatal(linkError)
	}

	swept := Open(linked, "w", nil).RemoveOtherIdentities()
	// z's two entries, pack, marker and `used` file, and the flat layout's two entries.
	if swept.RemovedFiles != 7 || swept.IdentitiesLeft != 0 || swept.FlatLayoutLeft || len(swept.Unrecognized) != 0 {
		test.Errorf("want the 7 files of z and the flat layout removed and nothing left, got %+v", swept)
	}
	for executable, removed := range map[string]bool{"x": false, "y": false, "z": true} {
		if missing(identityDirectoryOf(target, executable)) != removed {
			test.Errorf("want %s's directory behind the link removed %v", executable, removed)
		}
	}
	if information, statError := os.Lstat(linked); statError != nil || information.Mode()&os.ModeSymlink == 0 {
		test.Errorf("want the link itself kept, got %v (%v)", information, statError)
	}
}

// Ten executables' sets no run reads come down over several sweeps, none removing more than its bound, the oldest set
// first, until only the run's own and the kept two are left (#6vbh4x0). The bound is the least one while the run's own
// set is small, and twice the own set's files once that is more, so a sweep always removes more than a run adds. Each
// sweep reaches its bound exactly while enough is left, and says how many sets it left.
func TestASweepStopsAtItsBoundAndLaterOnesGoOn(test *testing.T) {
	test.Parallel()

	const deadSets = 10
	const entries = 3
	const filesOfASet = 6
	for name, bounded := range map[string]struct {
		// ownFiles is how many files the run's own set holds.
		ownFiles   int
		leastBound int
		bound      int
	}{
		"by the least bound":        {ownFiles: 1, leastBound: 13, bound: 13},
		"by twice the own set":      {ownFiles: 13, leastBound: 13, bound: 26},
		"past every file there is":  {ownFiles: 1, leastBound: 1000, bound: 1000},
		"by a bound within one set": {ownFiles: 1, leastBound: 4, bound: 4},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			directory := test.TempDir()
			now := time.Now()
			own := Open(directory, "own", nil)
			putInShards(test, own, bounded.ownFiles)
			kept := []string{"kept 0", "kept 1"}
			for _, executable := range kept {
				setOf(test, directory, executable, entries, now.Add(-time.Hour))
			}
			dead := make([]string, deadSets)
			for index := range dead {
				// The first the oldest.
				dead[index] = fmt.Sprint("dead ", index)
				setOf(test, directory, dead[index], entries, now.Add(-time.Duration(100-index)*time.Hour))
			}
			for left := deadSets * filesOfASet; left > 0; {
				before := len(filesUnder(test, directory))
				swept := own.removeOtherIdentities(bounded.leastBound, untimed)
				removed := before - len(filesUnder(test, directory))
				if want := min(bounded.bound, left); removed != want || swept.RemovedFiles != want {
					test.Fatalf("a sweep with %d files to remove removed %d and says %d, want %d", left, removed,
						swept.RemovedFiles, want)
				}
				left -= removed
				standing := 0
				for index, executable := range dead {
					if missing(identityDirectoryOf(directory, executable)) {
						continue
					}
					standing++
					// Every set newer than the first standing one is whole.
					if files := len(filesUnder(test, identityDirectoryOf(directory, executable))); standing > 1 &&
						files != filesOfASet {
						test.Errorf("set %d holds %d of its %d files while an older one stands", index, files,
							filesOfASet)
					}
				}
				if swept.IdentitiesLeft != standing {
					test.Errorf("the sweep says %d sets left, and %d are there", swept.IdentitiesLeft, standing)
				}
			}
			for _, executable := range kept {
				if missing(identityDirectoryOf(directory, executable)) {
					test.Errorf("the sweeps removed %s's set", executable)
				}
			}
			if held := entriesIn(own, bounded.ownFiles); held != bounded.ownFiles {
				test.Errorf("the sweeps left the run's own set %d of its %d files", held, bounded.ownFiles)
			}
			if after := own.removeOtherIdentities(bounded.leastBound, untimed); after.RemovedFiles != 0 ||
				after.IdentitiesLeft != 0 {
				test.Errorf("want a sweep with nothing left to do nothing, got %+v", after)
			}
		})
	}
}

// A sweep out of time stops once it has removed as many files as the run's own set holds, and no sooner (#6vbh4x0): a
// run adds at most one set, so a store never grows however slow its disk, and later sweeps bring it down. Each worker
// may be removing a file as that many is reached, so it may remove one fewer than there are workers past it.
func TestASweepOutOfTimeStillRemovesAsManyFilesAsARunAdds(test *testing.T) {
	test.Parallel()

	const deadSets = 10
	const entries = 3
	const filesOfASet = 6
	const ownFiles = 13
	directory := test.TempDir()
	now := time.Now()
	own := Open(directory, "own", nil)
	putInShards(test, own, ownFiles)
	for _, executable := range []string{"kept 0", "kept 1"} {
		setOf(test, directory, executable, entries, now.Add(-time.Hour))
	}
	for index := range deadSets {
		setOf(test, directory, fmt.Sprint("dead ", index), entries, now.Add(-time.Duration(100-index)*time.Hour))
	}
	for left := deadSets * filesOfASet; left > 0; {
		// Its deadline has passed before it begins, and its bound, twice the own set, is past what it should remove.
		swept := own.removeOtherIdentities(1, -time.Second)
		least, most := min(ownFiles, left), min(ownFiles+sweepWorkers-1, left)
		if swept.RemovedFiles < least || swept.RemovedFiles > most {
			test.Fatalf("a sweep out of time with %d files to remove removed %d, want %d to %d", left,
				swept.RemovedFiles, least, most)
		}
		left -= swept.RemovedFiles
	}
	if held := entriesIn(own, ownFiles); held != ownFiles {
		test.Errorf("the sweeps left the run's own set %d of its %d files", held, ownFiles)
	}
}

// An identity a sweep stopped at its bound leaves half removed holds no pack and no ran marker, whatever of its entries
// is left, so nothing there says its builds' entries are whole, and keeps its `used` file, which says when it was used
// (#6vbh4x0). The next sweep goes on with it.
func TestAHalfRemovedIdentityHoldsNoPackAndNoRanMarker(test *testing.T) {
	test.Parallel()

	const entries = 6
	directory := test.TempDir()
	now := time.Now()
	setOf(test, directory, "x", 1, now)
	setOf(test, directory, "y", 1, now)
	dead := setOf(test, directory, "z", entries, now.Add(-time.Hour))
	own := Open(directory, "w", nil)
	// The pack, the marker and two of the six entries.
	if swept := own.removeOtherIdentities(4, untimed); swept.RemovedFiles != 4 || swept.IdentitiesLeft != 1 {
		test.Fatalf("want 4 files removed and the identity left, got %+v", swept)
	}
	for _, name := range []string{packDirectoryName, ranDirectoryName} {
		if !missing(filepath.Join(dead.directory, name)) {
			test.Errorf("the half-removed identity still holds its %s", name)
		}
	}
	if held := entriesIn(dead, entries); held != entries-2 {
		test.Errorf("the half-removed identity holds %d entries, want %d", held, entries-2)
	}
	if missing(filepath.Join(dead.directory, usedFileName)) {
		test.Error("the half-removed identity lost its used file before its entries")
	}
	if swept := own.removeOtherIdentities(100, untimed); swept.RemovedFiles != entries-2+1 ||
		swept.IdentitiesLeft != 0 || !missing(dead.directory) {
		test.Errorf("want the next sweep to remove the rest of the identity, got %+v", swept)
	}
}

// A flat layout no run uses comes down over several sweeps under the bound, its packs and ran markers first, and goes
// on coming down once they are gone, never read as one in use for holding no pack (#6vbh4x0). An identity to remove
// goes before it, and the directories every identity shares stay.
func TestAFlatLayoutIsRemovedOverSeveralSweeps(test *testing.T) {
	test.Parallel()

	const entries = 7
	directory := test.TempDir()
	projectStoreDirectory := filepath.Join(directory, "go")
	now := time.Now()
	setOf(test, directory, "x", 1, now)
	setOf(test, directory, "y", 1, now)
	dead := setOf(test, directory, "z", 1, now.Add(-time.Hour))
	flat := OpenAt(projectStoreDirectory, nil)
	putInShards(test, flat, entries)
	place := PackPlace{Identity: PackIdentity("an older executable"), Name: PackName([]string{"flat"})}
	if writeError := flat.WritePack(place, samplePackEntries, nil); writeError != nil {
		test.Fatal(writeError)
	}
	if markError := flat.MarkRan(place); markError != nil {
		test.Fatal(markError)
	}
	idle := now.Add(-2 * flatLayoutIdle)
	if timesError := os.Chtimes(flat.packPath(place), idle, idle); timesError != nil {
		test.Fatal(timesError)
	}
	own := Open(directory, "w", nil)
	if putError := own.PutContent(sampleKey, []byte("content")); putError != nil {
		test.Fatal(putError)
	}

	// Each sweep removes 4: z's set, then the pack, the marker and two entries, then four, then the last one.
	for sweep, want := range []struct {
		removed  int
		entries  int
		packs    bool
		flatLeft bool
	}{
		{removed: 4, entries: 7, packs: true, flatLeft: true},
		{removed: 4, entries: 5, flatLeft: true},
		{removed: 4, entries: 1, flatLeft: true},
		{removed: 1, entries: 0},
		{removed: 0, entries: 0},
	} {
		swept := own.removeOtherIdentities(4, untimed)
		if swept.RemovedFiles != want.removed || swept.FlatLayoutLeft != want.flatLeft || swept.IdentitiesLeft != 0 {
			test.Errorf("sweep %d did %+v, want %d files removed and the flat layout left %v", sweep+1, swept,
				want.removed, want.flatLeft)
		}
		if held := entriesIn(flat, entries); held != want.entries {
			test.Errorf("after sweep %d the flat layout holds %d entries, want %d", sweep+1, held, want.entries)
		}
		if flat.HasPack(place) != want.packs || flat.HasRun(place) != want.packs {
			test.Errorf("after sweep %d the flat layout holds its pack %v and marker %v, want both %v", sweep+1,
				flat.HasPack(place), flat.HasRun(place), want.packs)
		}
	}
	if !missing(dead.directory) {
		test.Error("the first sweep left the identity it had the bound to remove")
	}
	if _, found := own.GetContent(sampleKey); !found {
		test.Error("the sweeps removed the export data every identity shares")
	}
}

// The file macOS's Finder leaves, .DS_Store, is nothing the sweep reports (#6vbh4x0): in `go` and `go/identities`,
// which stay, it is left, and in every directory being removed, an identity's own, its shards', packs' and markers',
// and a flat shard, it goes, so the directory can. A link or a directory by that name is no file of the Finder's, and
// is reported and kept as any stray is, wherever the sweep meets it.
func TestASweepTakesTheFindersFilesWithTheDirectoriesItRemoves(test *testing.T) {
	test.Parallel()

	directory := test.TempDir()
	now := time.Now()
	setOf(test, directory, "x", 1, now)
	setOf(test, directory, "y", 1, now)
	dead := setOf(test, directory, "z", 1, now.Add(-time.Hour))
	projectStoreDirectory := filepath.Join(directory, "go")
	putInShards(test, OpenAt(projectStoreDirectory, nil), 1)
	place := PackPlace{Identity: PackIdentity("z"), Name: PackName([]string{"z"})}
	plant := func(directories ...string) []string {
		test.Helper()
		var planted []string
		for _, holding := range directories {
			path := filepath.Join(holding, ".DS_Store")
			if writeError := os.WriteFile(path, []byte("how a window looked"), 0o644); writeError != nil {
				test.Fatal(writeError)
			}
			planted = append(planted, path)
		}
		return planted
	}
	staying := plant(projectStoreDirectory, filepath.Join(projectStoreDirectory, identitiesDirectoryName))
	going := plant(dead.directory, filepath.Join(dead.directory, "00"),
		filepath.Join(dead.directory, packDirectoryName), filepath.Dir(dead.packPath(place)),
		filepath.Join(dead.directory, ranDirectoryName),
		filepath.Dir(dead.ranPath(place)), filepath.Join(projectStoreDirectory, "00"))

	own := Open(directory, "w", nil)
	swept := own.RemoveOtherIdentities()
	// z's entry, pack, marker and `used` file, the flat entry, and each of the Finder's going with them.
	if want := 5 + len(going); swept.RemovedFiles != want || len(swept.Unrecognized) != 0 ||
		swept.IdentitiesLeft != 0 || swept.FlatLayoutLeft {
		test.Errorf("want %d files removed, nothing reported and nothing left, got %+v", want, swept)
	}
	for _, path := range going {
		if !missing(filepath.Dir(path)) {
			test.Errorf("%s stayed, and kept its directory", path)
		}
	}
	for _, path := range staying {
		if missing(path) {
			test.Errorf("the sweep removed %s, from a directory that stays", path)
		}
	}

	target := filepath.Join(test.TempDir(), "target")
	if writeError := os.WriteFile(target, nil, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	strays := []string{staying[0], filepath.Join(projectStoreDirectory, "01", ".DS_Store"), staying[1]}
	for kind, plantAt := range map[string]func(path string) error{
		"link":      func(path string) error { return os.Symlink(target, path) },
		"directory": func(path string) error { return os.Mkdir(path, 0o755) },
	} {
		for _, stray := range strays {
			if makeError := os.MkdirAll(filepath.Dir(stray), 0o755); makeError != nil {
				test.Fatal(makeError)
			}
			// Ignored: what is there makes way, and planting over anything left there fails.
			_ = os.Remove(stray)
			if plantError := plantAt(stray); plantError != nil {
				test.Fatal(plantError)
			}
		}
		left := own.RemoveOtherIdentities().Unrecognized
		if !slices.Equal(left, strays) || slices.ContainsFunc(strays, missing) {
			test.Errorf("want each %s by the Finder's name kept and reported, got %v, want %v", kind, left, strays)
		}
	}
}

// A file the sweep cannot remove is given back to the bound and costs its directory no more tries, so a set that cannot
// be removed, one another user's run wrote, never keeps the sets after it from going (#6vbh4x0). Run as root, which
// removes a file whatever its directory's mode, it has nothing to show, and skips.
func TestASetThatCannotBeRemovedHoldsUpNoOther(test *testing.T) {
	test.Parallel()

	if os.Geteuid() == 0 {
		test.Skip("root removes a file whatever its directory's mode")
	}
	directory := test.TempDir()
	now := time.Now()
	setOf(test, directory, "x", 1, now)
	setOf(test, directory, "y", 1, now)
	refusing := Open(directory, "refusing", nil)
	const entries = 8
	putInShards(test, refusing, entries)
	for index := range entries {
		shard := filepath.Dir(refusing.path(Key{byte(index)}))
		if modeError := os.Chmod(shard, 0o555); modeError != nil {
			test.Fatal(modeError)
		}
		test.Cleanup(func() {
			// Ignored: the temporary directory's removal says so if the mode was not restored.
			_ = os.Chmod(shard, 0o755)
		})
	}
	// Used later than the set that refuses, which has no `used` file and reads as the oldest.
	removable := setOf(test, directory, "removable", 1, now.Add(-time.Hour))
	swept := Open(directory, "w", nil).removeOtherIdentities(4, untimed)
	if swept.RemovedFiles != 4 || swept.IdentitiesLeft != 1 || !missing(removable.directory) {
		test.Errorf("want the 4 files of the set after the one that refuses removed, and that one left, got %+v", swept)
	}
	if held := entriesIn(refusing, entries); held != entries {
		test.Errorf("the set that refuses holds %d entries, want all %d", held, entries)
	}
}

// A file gone by the time a sweep comes to it, another run's sweep having removed it, is no refusal: the sweep goes on
// with its directory, counts nothing, and gives the file back to its bound (#6vbh4x0).
func TestAFileAlreadyGoneIsNoRefusal(test *testing.T) {
	test.Parallel()

	sweep := &storeSweep{deadline: time.Now().Add(untimed)}
	sweep.allow(1, 1)
	if !sweep.remove(filepath.Join(test.TempDir(), "gone")) {
		test.Error("the sweep gave up a directory for a file already gone")
	}
	if removed, remaining := sweep.removed.Load(), sweep.remaining.Load(); removed != 0 || remaining != 1 {
		test.Errorf("a file already gone left %d counted removed and a bound of %d, want 0 and 1", removed, remaining)
	}
}

// Two runs sweeping one store at once remove it between them, whichever reaches a file first (#6vbh4x0). Each file is
// counted by a sweep that removed it, and may be by both: macOS answers two removals of one file at once with success
// for each, so the two counts together are at least the files there were, and neither alone is more. Under -race it
// holds the workers' counts and what they report to their guards: every shard holds a file no store writes, which every
// worker meets.
func TestTwoSweepsAtOnceRemoveOneStoreBetweenThem(test *testing.T) {
	test.Parallel()

	const entries = 64
	directory := test.TempDir()
	now := time.Now()
	setOf(test, directory, "x", 1, now)
	setOf(test, directory, "y", 1, now)
	dead := setOf(test, directory, "z", entries, now.Add(-time.Hour))
	flat := OpenAt(filepath.Join(directory, "go"), nil)
	putInShards(test, flat, entries)
	var strays []string
	for index := range entries {
		stray := filepath.Join(filepath.Dir(flat.path(Key{byte(index)})), "notes.txt")
		if writeError := os.WriteFile(stray, nil, 0o644); writeError != nil {
			test.Fatal(writeError)
		}
		strays = append(strays, stray)
	}
	slices.Sort(strays)

	var swept [2]Swept
	var sweeping sync.WaitGroup
	for index := range swept {
		sweeping.Go(func() { swept[index] = Open(directory, "w", nil).RemoveOtherIdentities() })
	}
	sweeping.Wait()
	const files = 2*entries + 3
	if first, second := swept[0].RemovedFiles, swept[1].RemovedFiles; first+second < files ||
		max(first, second) > files {
		test.Errorf("the two sweeps say they removed %d and %d files of %d", first, second, files)
	}
	if !missing(dead.directory) || entriesIn(flat, entries) != 0 {
		test.Errorf("want z's set and every flat entry gone, got z's gone %v and %d entries", missing(dead.directory),
			entriesIn(flat, entries))
	}
	for index, each := range swept {
		if !slices.Equal(each.Unrecognized, strays) {
			test.Errorf("sweep %d reports %d of the %d files no store writes", index+1, len(each.Unrecognized),
				len(strays))
		}
	}
}
