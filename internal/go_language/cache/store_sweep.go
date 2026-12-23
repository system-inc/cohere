package cache

import (
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/system-inc/cohere/internal/go_language/bounded"
)

// sweepWorkers is how many directories of files a sweep empties at once. The work is the file system's, a removal at a
// time in the kernel, so it is bounded apart from the run's cores: four emptied a set of 13,400 files in 1 to 2 s on a
// loaded Mac, where one took 8 s.
const sweepWorkers = 4

// finderFileName is the file macOS's Finder leaves in a directory a person opens there, which holds how the window
// looked and nothing of the store's.
const finderFileName = ".DS_Store"

// storeSweep is one sweep under way: how many more files it may remove, how many it has, and what it met that it does
// not recognize. Its workers share it.
type storeSweep struct {
	// remaining is the sweep's bound less every file removed and every one being removed (remove).
	remaining atomic.Int64
	removed   atomic.Int64

	// leastFiles is how many files it removes however long that takes, those of the run's own identity, and deadline
	// when it stops once it has (outOfTime).
	leastFiles int64
	deadline   time.Time

	lock         sync.Mutex
	unrecognized []string
}

// allow lets the sweep remove up to most files, and least of them however long that takes. Until it is asked the sweep
// is spent, and it is asked once, before any worker starts.
func (sweep *storeSweep) allow(least int, most int) {
	sweep.leastFiles = int64(least)
	sweep.remaining.Store(int64(most))
}

// spent reports whether the sweep has reached its bound or run out of time. Asked while workers remove, it may read a
// file being removed as removed, and asked once they are joined it is exact.
func (sweep *storeSweep) spent() bool {
	return sweep.remaining.Load() <= 0 || sweep.outOfTime()
}

// outOfTime reports whether the sweep has passed its deadline with leastFiles removed: a run adds at most as many, so
// however slow the disk, no sweep leaves the store larger than the run found it. Workers side by side may each be
// removing one more file as it is reached.
func (sweep *storeSweep) outOfTime() bool {
	return sweep.removed.Load() >= sweep.leastFiles && time.Now().After(sweep.deadline)
}

// leave notes path as something the sweep does not recognize, which stays.
func (sweep *storeSweep) leave(path string) {
	sweep.lock.Lock()
	defer sweep.lock.Unlock()
	sweep.unrecognized = append(sweep.unrecognized, path)
}

// remove removes the file at path, unless the sweep is spent, and reports whether the rest of its directory is worth
// going on with: not once it is spent, nor once a file there cannot be removed, since what refuses one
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

// take counts one more file against the bound, and reports whether the sweep may remove it: not past the bound, nor out
// of time. Every file a sweep removes is taken here first, so what stops a sweep stops every worker at its next file.
func (sweep *storeSweep) take() bool {
	if sweep.outOfTime() {
		return false
	}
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
