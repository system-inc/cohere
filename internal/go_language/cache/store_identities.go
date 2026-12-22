package cache

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// usedFileName is the file in an executable identity's directory whose time is when a run of the identity last opened
// the project's store (MarkIdentityUsed), which the sweep keeps the most recently used identities by.
const usedFileName = "used"

// leastSweepBound is the fewest files one sweep may remove before it stops, whatever the size of the run's own identity
// (sweepBound): most of a set at cohere's root, about a second's removing, so a small project's store left with many
// sets by an older cohere still comes down in a few runs.
const leastSweepBound = 10_000

// sweepTimeLimit is how long a sweep goes on removing once it has removed as many files as the run's own identity holds
// (outOfTime). The run's footer waits for it, and one set alone took 2.7 to 3.5 s of a first run after a rebuild on a
// heavily loaded Mac, so there the second set it may remove waits for a later run, and on a quiet one goes with the
// first.
const sweepTimeLimit = 2 * time.Second

// MarkIdentityUsed marks the store's executable identity used as of now: its `used` file, its sum alone, is written
// when missing, and otherwise its time set to now when it is more than markInterval old (markUsed), so a settled run
// stats it and writes nothing. The run calls it as it opens the store for a build, before the build reads or writes
// anything there, so a sweep by another executable's run that lists the identities after it reads this one as just
// used and keeps it (RemoveOtherIdentities). It is in no shard's directory, so it moves no shard's stamp. A store that
// is no identity's, the system cache's or the store of listings alone, marks nothing.
func (store *Store) MarkIdentityUsed() error {
	if store.projectStoreDirectory == "" {
		return nil
	}
	path := filepath.Join(store.directory, usedFileName)
	if information, statError := os.Lstat(path); statError == nil {
		// A link or a directory there is no store's, and is marked no more than read (lastUsed).
		if information.Mode().IsRegular() {
			markUsed(path, time.Now())
		}
		return nil
	}
	return store.writeWhole(path, nil)
}

// Swept is what one sweep of the project's store did (RemoveOtherIdentities).
type Swept struct {
	// RemovedFiles is how many files it removed, never more than its bound.
	RemovedFiles int
	// Duration is how long it took, its reading of the store included.
	Duration time.Duration
	// IdentitiesLeft is how many identities it would remove whose directories are still there: those past its bound,
	// and any holding what it does not recognize or could not remove.
	IdentitiesLeft int
	// FlatLayoutLeft is whether a store laid out directly in `go` that no run uses still has a directory there.
	FlatLayoutLeft bool
	// Unrecognized is each path it met and left since no store writes it, sorted. What lies past the bound it never
	// met, so a later run's sweep names it.
	Unrecognized []string
}

// RemoveOtherIdentities removes the directories of the project's store that runs of other executable identities than
// the store's read, all but those of the keptOtherIdentities used most recently, the oldest first, and returns what it
// did. Each new executable, a release or a rebuild, writes a whole set of entries keyed by its identity, 13,000 to
// 17,000 files at cohere's root, which no run of another executable reads, so without the sweep a tree keeps every set
// it ever wrote (#h3dxwph), while two executables taking turns over one tree each read their own set again at their
// next run (#frh9sp4). An identity was last used at the newer of its `used` file's time, which each run marks as it
// opens the store (MarkIdentityUsed), and its newest pack's (MarkPackUsed), so a project whose runs write no pack keeps
// its most recently used identities too; one whose directory holds neither reads as the oldest, one whose times cannot
// be read reads as used now, so a sweep in doubt keeps it, and identities as new are chosen by their directories'
// names, so every sweep keeps the same ones. Its own identity's directory is never removed, nor `go/content` and
// `go/listings`, which every identity shares. The project's store calls it, which nothing else trims; the system
// cache's trim ages its entries out, and its store sweeps nothing, nor does the store of listings alone.
//
// It removes too the files of a store laid out directly in `go`, in shards, `packs` and `ran`, as it removes a removed
// identity's, once none of its packs has been used for flatLayoutIdle (flatLayoutInUse): an older cohere, whose store
// is laid out so and which marks its packs used as this one does, may still be taking turns over the tree with this
// one, and would otherwise write its whole store again at each of its runs.
//
// One sweep removes a bounded number of files (sweepBound) and stops, and a later run's goes on, so no run waits long
// for a store that holds many sets. Within a store it removes the packs and ran markers before any entry (removeStore),
// so an identity left half removed holds nothing that says it is whole.
//
// It removes nothing recursively and follows no link below the project's cache directory: each file it removes is one a
// store writes, by its name, a key's hex, a key's temporary file or an identity's `used`, where the store writes it, or
// the Finder's in a directory being removed (isFinderFile), and each directory once emptied. The cache directory itself
// may be a link to a directory, as a tree's to a cache kept beside it: whoever linked it made that directory the
// store's. `go` or `go/identities` that is a link or no directory is never walked, and nothing through it is removed. A
// link, a file named otherwise or a directory it does not know stays, with every directory above it, and is what it
// reports, so the caller can say so once.
func (store *Store) RemoveOtherIdentities() Swept {
	return store.removeOtherIdentities(leastSweepBound, sweepTimeLimit)
}

// removeOtherIdentities is RemoveOtherIdentities with leastBound in place of leastSweepBound and timeLimit of
// sweepTimeLimit, so a test reaches the bound with few files, and runs out of time or never does.
func (store *Store) removeOtherIdentities(leastBound int, timeLimit time.Duration) Swept {
	if store.projectStoreDirectory == "" {
		return Swept{}
	}
	started := time.Now()
	sweep := &storeSweep{deadline: started.Add(timeLimit)}
	var swept Swept
	if sweep.mayWalk(store.projectCacheDirectory, os.Stat) && sweep.mayWalk(store.projectStoreDirectory, os.Lstat) {
		swept = store.sweepProjectStore(sweep, leastBound, started)
	}
	swept.RemovedFiles = int(sweep.removed.Load())
	// Workers meet what they do not recognize in no set order.
	slices.Sort(sweep.unrecognized)
	swept.Unrecognized = sweep.unrecognized
	swept.Duration = time.Since(started)
	return swept
}

// sweepProjectStore removes from the project's `go`, which the sweep may walk, the identities and the flat layout no
// run uses as of now, up to the sweep's bound, and returns what of them it left.
func (store *Store) sweepProjectStore(sweep *storeSweep, leastBound int, now time.Time) Swept {
	var dead []string
	identitiesDirectory := filepath.Join(store.projectStoreDirectory, identitiesDirectoryName)
	if sweep.mayWalk(identitiesDirectory, os.Lstat) {
		dead = store.deadIdentities(sweep, identitiesDirectory, now)
	}
	flatLayoutDead := !flatLayoutInUse(store.projectStoreDirectory, now)
	if len(dead) > 0 || flatLayoutDead && holdsFlatLayout(store.projectStoreDirectory) {
		own := store.identityFiles()
		sweep.leastFiles = int64(own)
		sweep.remaining.Store(int64(sweepBound(own, leastBound)))
	}
	for _, identityDirectory := range dead {
		if sweep.spent() {
			break
		}
		sweep.removeStore(identityDirectory, true)
		// Ignored: a directory left holding what was not removed stays, and a later run's sweep tries it again.
		_ = os.Remove(identityDirectory)
	}
	var swept Swept
	for _, identityDirectory := range dead {
		if _, statError := os.Lstat(identityDirectory); statError == nil {
			swept.IdentitiesLeft++
		}
	}
	if flatLayoutDead {
		// With the bound reached it removes nothing, and still reports what it does not recognize in `go` itself.
		sweep.removeStore(store.projectStoreDirectory, false)
		swept.FlatLayoutLeft = holdsFlatLayout(store.projectStoreDirectory)
	}
	return swept
}

// sweepBound is how many files one sweep may remove: twice own, the files of the run's own identity, and never fewer
// than leastBound. A run adds at most one set to the store, its own, so a sweep that removes two leaves a store holding
// sets no run reads smaller than it found it, and one that runs out of time after the first (outOfTime) no larger.
func sweepBound(own int, leastBound int) int {
	return max(2*own, leastBound)
}

// identityFiles is how many files the store's own identity holds. Counting them lists its directories, so a sweep with
// nothing to remove never asks.
func (store *Store) identityFiles() int {
	files := 0
	// Ignored: the walk's function returns no error, and what cannot be listed is not counted, which only makes the
	// sweep smaller.
	_ = filepath.WalkDir(store.directory, func(_ string, entry fs.DirEntry, walkError error) error {
		if walkError == nil && !entry.IsDir() {
			files++
		}
		return nil
	})
	return files
}

// deadIdentities are the directories of every identity in identitiesDirectory but the store's own and the
// keptOtherIdentities used most recently as of now, the oldest first.
func (store *Store) deadIdentities(sweep *storeSweep, identitiesDirectory string, now time.Time) []string {
	// Ignored: a directory of identities that cannot be listed is swept by a later run's.
	identities, _ := os.ReadDir(identitiesDirectory)
	var others []otherIdentity
	for _, other := range identities {
		otherDirectory := filepath.Join(identitiesDirectory, other.Name())
		if otherDirectory == store.directory || isFinderFile(other) {
			continue
		}
		if !other.IsDir() || !isKeyName(other.Name()) {
			sweep.leave(otherDirectory)
			continue
		}
		others = append(others, otherIdentity{directory: otherDirectory, used: lastUsed(otherDirectory, now)})
	}
	slices.SortFunc(others, func(left otherIdentity, right otherIdentity) int {
		// The newest first, so the kept are the most recently used; the directory then decides between two as new.
		if order := right.used.Compare(left.used); order != 0 {
			return order
		}
		return strings.Compare(left.directory, right.directory)
	})
	var dead []string
	for _, other := range slices.Backward(others[min(keptOtherIdentities, len(others)):]) {
		dead = append(dead, other.directory)
	}
	return dead
}

// otherIdentity is the directory of another executable identity as a sweep found it, and when it was last used, zero
// when nothing in it says.
type otherIdentity struct {
	directory string
	used      time.Time
}

// lastUsed is when a run of the identity whose directory is identityDirectory last used it: the newer of its `used`
// file's time and its newest pack's, zero when it holds neither, and now when either cannot be read, so a sweep that
// cannot tell keeps the identity rather than remove it. Only a regular file is either, so a temporary file left
// behind, a link or a directory never makes an identity read as used.
func lastUsed(identityDirectory string, now time.Time) time.Time {
	used, usedKnown := fileTime(filepath.Join(identityDirectory, usedFileName))
	if !usedKnown {
		return now
	}
	newestPack, packsKnown := newestPackTime(filepath.Join(identityDirectory, packDirectoryName), now)
	if !packsKnown {
		return now
	}
	if newestPack.After(used) {
		return newestPack
	}
	return used
}

// fileTime is the modification time of the regular file at path, zero when nothing is there or it is no regular file,
// and whether it could be told: a file that is there but cannot be read about cannot be.
func fileTime(path string) (time.Time, bool) {
	information, statError := os.Lstat(path)
	if errors.Is(statError, fs.ErrNotExist) {
		return time.Time{}, true
	}
	if statError != nil {
		return time.Time{}, false
	}
	if !information.Mode().IsRegular() {
		return time.Time{}, true
	}
	return information.ModTime(), true
}

// newestPackTime is the time of the newest pack in packsDirectory, a store's `packs`, zero when it holds none, and
// whether it could be told: a directory there that cannot be listed cannot be, and a pack whose time cannot be read
// reads as now. Only a regular file named by a key, in a directory named by a key, is a pack.
func newestPackTime(packsDirectory string, now time.Time) (time.Time, bool) {
	var newest time.Time
	places, listError := os.ReadDir(packsDirectory)
	if errors.Is(listError, fs.ErrNotExist) {
		return newest, true
	}
	if listError != nil {
		return newest, false
	}
	for _, place := range places {
		if !place.IsDir() || !isKeyName(place.Name()) {
			continue
		}
		packs, placeListError := os.ReadDir(filepath.Join(packsDirectory, place.Name()))
		// A directory removed since the listing holds no pack.
		if errors.Is(placeListError, fs.ErrNotExist) {
			continue
		}
		if placeListError != nil {
			return newest, false
		}
		for _, pack := range packs {
			if !pack.Type().IsRegular() || !isKeyName(pack.Name()) {
				continue
			}
			information, informationError := pack.Info()
			switch {
			// A pack removed since the listing tells nothing of when it was used.
			case errors.Is(informationError, fs.ErrNotExist):
			case informationError != nil:
				return now, true
			case information.ModTime().After(newest):
				newest = information.ModTime()
			}
		}
	}
	return newest, true
}

// flatLayoutIdle is how long none of the packs of a store laid out directly in `go` may have been used before the
// sweep removes it: two days, so an older cohere, which marks a pack it reads used at most once an hour (markInterval),
// and is taking turns over the tree with this one, keeps its store.
const flatLayoutIdle = 48 * time.Hour

// flatLayoutInUse reports whether a store laid out directly in projectStoreDirectory has a pack used within
// flatLayoutIdle of now, or one whose packs cannot be read, so a sweep in doubt keeps it. A layout with no pack at all
// is in use by no run that keeps packs, and goes at once, so one whose packs an earlier sweep removed before it reached
// its bound goes on being removed.
func flatLayoutInUse(projectStoreDirectory string, now time.Time) bool {
	newest, known := newestPackTime(filepath.Join(projectStoreDirectory, packDirectoryName), now)
	return !known || now.Sub(newest) < flatLayoutIdle
}

// holdsFlatLayout reports whether projectStoreDirectory, the project's `go`, holds a directory a store laid out
// directly there makes: `packs`, `ran` or a shard.
func holdsFlatLayout(projectStoreDirectory string) bool {
	// Ignored: a directory that cannot be listed shows nothing to remove.
	entries, _ := os.ReadDir(projectStoreDirectory)
	return slices.ContainsFunc(entries, func(entry fs.DirEntry) bool {
		return entry.IsDir() && (isPlacesName(entry.Name()) || isShardName(entry.Name()))
	})
}
