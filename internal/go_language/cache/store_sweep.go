package cache

import (
	"encoding/hex"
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

// RemoveOtherIdentities removes the directories of the project's store that runs of other executable identities than
// the store's read, all but those of the keptOtherIdentities used most recently, once a run for the store
// (ShardStamps), and reports what it left that it does not recognize. Each new executable, a release or a rebuild,
// writes a whole set of entries keyed by its identity, 13,000 to 17,000 files at cohere's root, which no run of another
// executable reads, so without the sweep a tree keeps every set it ever wrote (#h3dxwph), while two executables taking
// turns over one tree each read their own set again at their next run (#frh9sp4). An identity was last used at the
// newer of its `used` file's time, which each run marks as it opens the store (MarkIdentityUsed), and its newest pack's
// (MarkPackUsed), so a project whose runs write no pack keeps its most recently used identities too; one whose
// directory holds neither reads as the oldest, one whose times cannot be read reads as used now, so a sweep in doubt
// keeps it, and identities as new are chosen by their directories' names, so every sweep keeps the same ones. Its own
// identity's directory is never removed, nor `go/content` and `go/listings`, which every identity shares. The project's
// store calls it, which nothing else trims; the system cache's trim ages its entries out, and its store sweeps nothing,
// nor does the store of listings alone.
//
// It removes too the files of a store laid out directly in `go`, in shards, `packs` and `ran`, as it removes a removed
// identity's, once none of its packs has been used for flatLayoutIdle (flatLayoutInUse): an older cohere, whose store
// is laid out so and which marks its packs used as this one does, may still be taking turns over the tree with this
// one, and would otherwise write its whole store again at each of its runs.
//
// It removes nothing recursively and follows no link: each file it removes is one a store writes, by its name, a key's
// hex, a key's temporary file or an identity's `used`, where the store writes it, and each directory once emptied. A
// root it would walk from, the project's cache directory, `go` or `go/identities`, that is a link or no directory is
// never walked, and nothing through it is removed. A link, a file named otherwise or a directory it does not know
// stays, with every directory above it, and is what it reports, so the caller can say so once.
func (store *Store) RemoveOtherIdentities() []string {
	if store.projectStoreDirectory == "" || !store.stamps.firstSweep(store.projectStoreDirectory) {
		return nil
	}
	now := time.Now()
	for _, root := range []string{store.projectCacheDirectory, store.projectStoreDirectory} {
		if walkable, unrecognized := sweepRoot(root); !walkable {
			if unrecognized {
				return []string{root}
			}
			return nil
		}
	}
	var left []string
	identitiesDirectory := filepath.Join(store.projectStoreDirectory, identitiesDirectoryName)
	walkable, unrecognized := sweepRoot(identitiesDirectory)
	if unrecognized {
		left = append(left, identitiesDirectory)
	}
	if walkable {
		left = append(left, store.removeOtherIdentityDirectories(identitiesDirectory, now)...)
	}
	if !flatLayoutInUse(store.projectStoreDirectory, now) {
		shared := map[string]bool{identitiesDirectoryName: true, contentDirectoryName: true,
			listingsDirectoryName: true}
		left = append(left, removeStoreFiles(store.projectStoreDirectory, shared, nil)...)
	}
	return left
}

// sweepRoot reports whether the sweep may walk from root, a directory that is no link, and whether root is something
// it does not recognize there, a link or a file, which it reports and leaves. A root that is not there, or cannot be
// read, is neither: there is nothing of it to sweep, or a later run's sweep reads it.
func sweepRoot(root string) (walkable bool, unrecognized bool) {
	information, statError := os.Lstat(root)
	if statError != nil {
		return false, false
	}
	return information.IsDir(), !information.IsDir()
}

// removeOtherIdentityDirectories removes the directory of every identity in identitiesDirectory but the store's own and
// the keptOtherIdentities used most recently as of now, and reports what it left that it does not recognize.
func (store *Store) removeOtherIdentityDirectories(identitiesDirectory string, now time.Time) []string {
	// Ignored: a directory of identities that cannot be listed is swept by a later run's.
	identities, _ := os.ReadDir(identitiesDirectory)
	var left []string
	var others []otherIdentity
	for _, other := range identities {
		otherDirectory := filepath.Join(identitiesDirectory, other.Name())
		if otherDirectory == store.directory {
			continue
		}
		if !other.IsDir() || !isKeyName(other.Name()) {
			left = append(left, otherDirectory)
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
	for _, other := range others[min(keptOtherIdentities, len(others)):] {
		left = append(left, removeStoreFiles(other.directory, nil, map[string]bool{usedFileName: true})...)
		// Ignored: a directory left holding what was not removed stays, and a later run's sweep tries it again.
		_ = os.Remove(other.directory)
	}
	return left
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
// is in use by no run that keeps packs, and goes at once.
func flatLayoutInUse(projectStoreDirectory string, now time.Time) bool {
	newest, known := newestPackTime(filepath.Join(projectStoreDirectory, packDirectoryName), now)
	return !known || now.Sub(newest) < flatLayoutIdle
}

// removeStoreFiles removes the files of directory, laid out as a store's, each by its name: an entry's in a shard
// directory, a pack's in `packs/<identity>`, a ran marker's in `ran/<identity>`, and the temporary file of any of them,
// then each of those directories once emptied, though never directory itself, and each regular file of directory
// itself that files names, or its temporary file. The names shared holds are another's, and stay untouched. It reports
// what it left that it does not recognize: anything but a directory a store makes, and in those, anything but a file a
// store writes there.
func removeStoreFiles(directory string, shared map[string]bool, files map[string]bool) []string {
	// Ignored: a directory that cannot be listed, or is gone, is left for a later run's sweep.
	entries, _ := os.ReadDir(directory)
	var left []string
	for _, entry := range entries {
		path := filepath.Join(directory, entry.Name())
		switch {
		case shared[entry.Name()]:
			// Another's, read by every identity, and never swept.
		case !entry.IsDir():
			if base, written := writtenName(entry.Name()); written && files[base] && entry.Type().IsRegular() {
				// Ignored: as removeKeyFiles.
				_ = os.Remove(path)
				continue
			}
			left = append(left, path)
		case entry.Name() == packDirectoryName || entry.Name() == ranDirectoryName:
			left = append(left, removePlaces(path)...)
		case isShardName(entry.Name()):
			left = append(left, removeKeyFiles(path, entry.Name())...)
		default:
			left = append(left, path)
		}
	}
	return left
}

// removePlaces removes directory, a store's `packs` or `ran`, holding a directory of files named by a key for each
// identity (PackPlace), file by file and then each directory once emptied, and reports what it left that it does not
// recognize.
func removePlaces(directory string) []string {
	// Ignored: as removeStoreFiles.
	identities, _ := os.ReadDir(directory)
	var left []string
	for _, identity := range identities {
		path := filepath.Join(directory, identity.Name())
		if !identity.IsDir() || !isKeyName(identity.Name()) {
			left = append(left, path)
			continue
		}
		left = append(left, removeKeyFiles(path, "")...)
	}
	// Ignored: a directory left holding what was not removed stays, and a later run's sweep tries it again.
	_ = os.Remove(directory)
	return left
}

// removeKeyFiles removes each regular file of directory named by a key beginning with prefix, or a temporary file of
// one (writeWhole), and then directory once emptied, and reports what it left that it does not recognize.
func removeKeyFiles(directory string, prefix string) []string {
	// Ignored: as removeStoreFiles.
	files, _ := os.ReadDir(directory)
	var left []string
	for _, file := range files {
		path := filepath.Join(directory, file.Name())
		if !file.Type().IsRegular() || !isKeyFileName(file.Name(), prefix) {
			left = append(left, path)
			continue
		}
		// Ignored: a file that cannot be removed is read by no run, and a later run's sweep tries it again.
		_ = os.Remove(path)
	}
	// Ignored: as removePlaces.
	_ = os.Remove(directory)
	return left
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
