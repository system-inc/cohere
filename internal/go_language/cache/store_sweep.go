package cache

import (
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/system-inc/cohere/internal/go_language/bounded"
)

// usedFileName is the file in an executable identity's directory whose time is when a run of the identity last opened
// the project's store (MarkIdentityUsed), which the sweep keeps the most recently used identities by.
const usedFileName = "used"

// leastSweepBound is the fewest files one sweep may remove before it stops, whatever the size of the run's own identity
// (sweepBound): most of a set at cohere's root, about a second's removing, so a small project's store left with many
// sets by an older cohere still comes down in a few runs.
const leastSweepBound = 10_000

// sweepWorkers is how many directories of files a sweep empties at once. The work is the file system's, a removal at a
// time in the kernel, so it is bounded apart from the run's cores: four emptied a set of 13,400 files in 1 to 2 s on a
// loaded Mac, where one took 8 s.
const sweepWorkers = 4

// finderFileName is the file macOS's Finder leaves in a directory a person opens there, which holds how the window
// looked and nothing of the store's.
const finderFileName = ".DS_Store"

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
	return store.removeOtherIdentities(leastSweepBound)
}

// removeOtherIdentities is RemoveOtherIdentities with leastBound in place of leastSweepBound, so a test reaches the
// bound with few files.
func (store *Store) removeOtherIdentities(leastBound int) Swept {
	if store.projectStoreDirectory == "" {
		return Swept{}
	}
	started := time.Now()
	sweep := &storeSweep{}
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
		sweep.remaining.Store(int64(store.sweepBound(leastBound)))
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

// sweepBound is how many files one sweep may remove: twice the files of the run's own identity, and never fewer than
// leastBound. A run adds at most one set to the store, its own, so a sweep that may remove two always leaves a store
// holding sets no run reads smaller than it found it. Counting the own set lists its directories, so a sweep with
// nothing to remove never asks.
func (store *Store) sweepBound(leastBound int) int {
	files := 0
	// Ignored: the walk's function returns no error, and what cannot be listed is not counted, which only makes the
	// bound smaller.
	_ = filepath.WalkDir(store.directory, func(_ string, entry fs.DirEntry, walkError error) error {
		if walkError == nil && !entry.IsDir() {
			files++
		}
		return nil
	})
	return max(2*files, leastBound)
}

// storeSweep is one sweep under way: how many more files it may remove, how many it has, and what it met that it does
// not recognize. Its workers share it.
type storeSweep struct {
	// remaining is the sweep's bound less every file removed and every one being removed (remove).
	remaining atomic.Int64
	removed   atomic.Int64

	lock         sync.Mutex
	unrecognized []string
}

// spent reports whether the sweep has reached its bound. Asked while workers remove, it may read a file being removed
// as removed, and asked once they are joined it is exact.
func (sweep *storeSweep) spent() bool {
	return sweep.remaining.Load() <= 0
}

// leave notes path as something the sweep does not recognize, which stays.
func (sweep *storeSweep) leave(path string) {
	sweep.lock.Lock()
	defer sweep.lock.Unlock()
	sweep.unrecognized = append(sweep.unrecognized, path)
}

// remove removes the file at path, unless the sweep has reached its bound, and reports whether the rest of its
// directory is worth going on with: not at the bound, nor once a file there cannot be removed, since what refuses one
// file, the directory's permission, refuses them all. A later run's sweep tries it again. The file is counted against
// the bound before it is removed and given back when it was not, so workers side by side never remove more than the
// bound between them. A file already gone, another run's sweep having removed it, is no refusal.
func (sweep *storeSweep) remove(path string) bool {
	if !sweep.take() {
		return false
	}
	removeError := os.Remove(path)
	if removeError == nil {
		sweep.removed.Add(1)
		return true
	}
	sweep.remaining.Add(1)
	return errors.Is(removeError, fs.ErrNotExist)
}

// take counts one more file against the bound, and reports whether the sweep may remove it. Every file a sweep removes
// is taken here first, so what stops a sweep stops every worker at its next file.
func (sweep *storeSweep) take() bool {
	if sweep.remaining.Add(-1) >= 0 {
		return true
	}
	sweep.remaining.Add(1)
	return false
}

// mayWalk reports whether the sweep may walk from root, a directory as stat reads it: os.Lstat for one that may not be
// a link, and os.Stat for one that may. Anything else there, a link or a file, it does not recognize, and leaves. A
// root that is not there, or cannot be read, is neither: there is nothing of it to sweep, or a later run's sweep reads
// it.
func (sweep *storeSweep) mayWalk(root string, stat func(string) (fs.FileInfo, error)) bool {
	information, statError := stat(root)
	if statError != nil {
		return false
	}
	if !information.IsDir() {
		sweep.leave(root)
	}
	return information.IsDir()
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

// keyDirectory is a directory of files a store names by a key beginning with prefix: a shard, whose prefix is its own
// name, or an identity's packs or ran markers, whose prefix is empty.
type keyDirectory struct {
	path   string
	prefix string
}

// removeStore removes the files of directory, laid out as a store's, each by its name: a pack's in `packs/<identity>`
// and a ran marker's in `ran/<identity>`, then an entry's in a shard directory, and the temporary file of any of them,
// and each of those directories once emptied, though never directory itself. isIdentity is whether directory is an
// identity's, which its caller removes, so its `used` file goes too, the last of its files, and the Finder's; the
// project's `go` stays, and in it the directories every identity shares are untouched. It leaves what it does not
// recognize: anything but a directory a store makes, and in those, anything but a file a store writes there.
//
// The packs and ran markers are all removed before the first entry is, and a sweep that reaches its bound among them
// removes no entry: a pack or a marker says its build's entries are there, so what a sweep stopped at its bound leaves
// holds none beside entries it has begun to remove. The `used` file is last, since it is what says when the identity
// was used.
func (sweep *storeSweep) removeStore(directory string, isIdentity bool) {
	// Ignored: a directory that cannot be listed, or is gone, is left for a later run's sweep.
	entries, _ := os.ReadDir(directory)
	var placesDirectories []string
	var shards []keyDirectory
	var last []string
	for _, entry := range entries {
		path := filepath.Join(directory, entry.Name())
		switch {
		case !isIdentity && isSharedName(entry.Name()):
			// Read by every identity, and never swept.
		case isFinderFile(entry):
			if isIdentity {
				last = append(last, path)
			}
		case entry.IsDir() && isPlacesName(entry.Name()):
			placesDirectories = append(placesDirectories, path)
		case entry.IsDir() && isShardName(entry.Name()):
			shards = append(shards, keyDirectory{path: path, prefix: entry.Name()})
		case isIdentity && entry.Type().IsRegular() && isUsedFileName(entry.Name()):
			last = append(last, path)
		default:
			sweep.leave(path)
		}
	}
	sweep.removePlaces(placesDirectories)
	sweep.removeKeyDirectories(shards)
	if sweep.spent() {
		return
	}
	for _, path := range last {
		// Ignored: a file that stays keeps its directory, which a later run's sweep tries again.
		_ = sweep.remove(path)
	}
}

// removePlaces removes directories, a store's `packs` and `ran`, each holding a directory of files named by a key for
// each identity (PackPlace), file by file and then each directory once emptied, and leaves what it does not recognize.
func (sweep *storeSweep) removePlaces(directories []string) {
	var places []keyDirectory
	for _, directory := range directories {
		// Ignored: as removeStore.
		identities, _ := os.ReadDir(directory)
		for _, identity := range identities {
			path := filepath.Join(directory, identity.Name())
			switch {
			case isFinderFile(identity):
				// Ignored: as removeStore's last files.
				_ = sweep.remove(path)
			case identity.IsDir() && isKeyName(identity.Name()):
				places = append(places, keyDirectory{path: path})
			default:
				sweep.leave(path)
			}
		}
	}
	sweep.removeKeyDirectories(places)
	for _, directory := range directories {
		// Ignored: a directory left holding what was not removed stays, and a later run's sweep tries it again.
		_ = os.Remove(directory)
	}
}

// removeKeyDirectories removes the files of directories, and each directory once emptied, sweepWorkers of them at once,
// and returns once every worker has ended.
func (sweep *storeSweep) removeKeyDirectories(directories []keyDirectory) {
	bounded.NewPool(sweepWorkers).ForEach(len(directories), 0, func(index int) {
		// A directory past the bound is not even listed.
		if !sweep.spent() {
			sweep.removeKeyFiles(directories[index])
		}
	})
}

// removeKeyFiles removes each regular file of directory named by a key beginning with its prefix, or a temporary file
// of one (writeWhole), and the Finder's, and then directory once emptied, and leaves what it does not recognize.
func (sweep *storeSweep) removeKeyFiles(directory keyDirectory) {
	// Ignored: as removeStore.
	files, _ := os.ReadDir(directory.path)
	for _, file := range files {
		path := filepath.Join(directory.path, file.Name())
		if !isFinderFile(file) && (!file.Type().IsRegular() || !isKeyFileName(file.Name(), directory.prefix)) {
			sweep.leave(path)
			continue
		}
		if !sweep.remove(path) {
			return
		}
	}
	// Ignored: as removePlaces.
	_ = os.Remove(directory.path)
}

// isFinderFile is whether entry is the regular file macOS's Finder leaves in a directory a person opens. It is no
// store's and nobody's either, so the sweep never reports one: in a directory that stays it is left, and in one being
// removed it goes, so the directory can.
func isFinderFile(entry fs.DirEntry) bool {
	return entry.Name() == finderFileName && entry.Type().IsRegular()
}

// isSharedName is whether name is that of a directory of the project's `go` a flat layout does not hold: the
// identities', and the two every identity shares.
func isSharedName(name string) bool {
	return name == identitiesDirectoryName || name == contentDirectoryName || name == listingsDirectoryName
}

// isPlacesName is whether name is that of a store's directory of packs or of ran markers.
func isPlacesName(name string) bool {
	return name == packDirectoryName || name == ranDirectoryName
}

// isUsedFileName is whether name is an identity's `used` file's, or its temporary file's.
func isUsedFileName(name string) bool {
	base, written := writtenName(name)
	return written && base == usedFileName
}

// isKeyFileName is whether name is one a store writes a file by: a key's hex beginning with prefix, or the temporary
// file writeWhole makes beside it, `<key>.<random>.temporary`.
func isKeyFileName(name string, prefix string) bool {
	key, written := writtenName(name)
	return written && isKeyName(key) && strings.HasPrefix(key, prefix)
}

// writtenName is the name of the file writeWhole writes whose name is name: name itself, or the name a temporary file
// writeWhole makes beside it begins with, `<name>.<random>.temporary`, and whether name is either.
func writtenName(name string) (string, bool) {
	base, rest, temporary := strings.Cut(name, ".")
	if !temporary {
		return base, true
	}
	random, suffix, _ := strings.Cut(rest, ".")
	return base, random != "" && suffix == "temporary"
}

// isShardName is whether name is a shard directory's, the two hex characters of a key's first byte (path).
func isShardName(name string) bool {
	decoded, decodeError := hex.DecodeString(name)
	return decodeError == nil && len(decoded) == 1 && name == strings.ToLower(name)
}
