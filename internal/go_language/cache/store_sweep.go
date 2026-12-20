package cache

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// RemoveOtherIdentities removes the directories of the project's store that runs of other executable identities than
// the store's read, all but those of the keptOtherIdentities whose newest pack is the newest, once a run for the store
// (ShardStamps), and reports what it left that it does not recognize. Each new executable, a release or a rebuild,
// writes a whole set of entries keyed by its identity, 13,000 to 17,000 files at cohere's root, which no run of another
// executable reads, so without the sweep a tree keeps every set it ever wrote (#h3dxwph), while two executables taking
// turns over one tree each read their own set again at their next run (#frh9sp4). A pack's time is when a run last
// wrote or read it (MarkPackUsed), so the identities kept are the most recently used; one whose directory holds no pack
// reads as the oldest, and identities as new are chosen by their directories' names, so every sweep keeps the same
// ones. Its own identity's directory is never removed, nor `go/content` and `go/listings`, which every identity shares.
// The project's store calls it, which nothing else trims; the system cache's trim ages its entries out, and its store
// sweeps nothing, nor does the store of listings alone.
//
// It removes too the files of a store laid out directly in `go`, in shards, `packs` and `ran`, as it removes a removed
// identity's: no store reads there, since each keeps its files in its identity's directory or a shared one.
//
// It removes nothing recursively and follows no link: each file it removes is one a store writes, by its name, a key's
// hex or a key's temporary file, where the store writes it, and each directory once emptied. A link, a file named
// otherwise or a directory it does not know stays, with every directory above it, and is what it reports, so the
// caller can say so once.
func (store *Store) RemoveOtherIdentities() []string {
	if store.projectStoreDirectory == "" || !store.stamps.firstSweep(store.projectStoreDirectory) {
		return nil
	}
	identitiesDirectory := filepath.Join(store.projectStoreDirectory, identitiesDirectoryName)
	// Ignored: a store with no directory of identities has nothing to remove, and one that cannot be listed is swept
	// by a later run's.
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
		others = append(others, otherIdentity{directory: otherDirectory, newest: newestPackTime(otherDirectory)})
	}
	slices.SortFunc(others, func(left otherIdentity, right otherIdentity) int {
		// The newest first, so the kept are the most recently used; the directory then decides between two as new.
		if order := right.newest.Compare(left.newest); order != 0 {
			return order
		}
		return strings.Compare(left.directory, right.directory)
	})
	for _, other := range others[min(keptOtherIdentities, len(others)):] {
		left = append(left, removeStoreFiles(other.directory, nil)...)
		// Ignored: a directory left holding what was not removed stays, and a later run's sweep tries it again.
		_ = os.Remove(other.directory)
	}
	shared := map[string]bool{identitiesDirectoryName: true, contentDirectoryName: true, listingsDirectoryName: true}
	return append(left, removeStoreFiles(store.projectStoreDirectory, shared)...)
}

// otherIdentity is the directory of another executable identity as a sweep found it, and the time of its newest pack,
// zero when it holds none.
type otherIdentity struct {
	directory string
	newest    time.Time
}

// newestPackTime is the time of the newest pack in the identity's directory, zero when it holds none: only a regular
// file named by a key, in a directory of `packs` named by a key, is a pack, so a pack's temporary file left behind, a
// link or a directory never makes an identity read as used.
func newestPackTime(identityDirectory string) time.Time {
	var newest time.Time
	packsDirectory := filepath.Join(identityDirectory, packDirectoryName)
	// Ignored: a directory that cannot be listed holds no pack a sweep can see, and reads as the oldest.
	places, _ := os.ReadDir(packsDirectory)
	for _, place := range places {
		if !place.IsDir() || !isKeyName(place.Name()) {
			continue
		}
		// Ignored: as above.
		packs, _ := os.ReadDir(filepath.Join(packsDirectory, place.Name()))
		for _, pack := range packs {
			if !pack.Type().IsRegular() || !isKeyName(pack.Name()) {
				continue
			}
			// A pack removed since the listing, or one whose time cannot be read, tells nothing of when it was used.
			information, informationError := pack.Info()
			if informationError == nil && information.ModTime().After(newest) {
				newest = information.ModTime()
			}
		}
	}
	return newest
}

// removeStoreFiles removes the files of directory, laid out as a store's, each by its name: an entry's in a shard
// directory, a pack's in `packs/<identity>`, a ran marker's in `ran/<identity>`, and the temporary file of any of them,
// then each of those directories once emptied, though never directory itself. The names shared holds are another's,
// and stay untouched. It reports what it left that it does not recognize: anything but a directory a store makes, and
// in those, anything but a file a store writes there.
func removeStoreFiles(directory string, shared map[string]bool) []string {
	// Ignored: a directory that cannot be listed, or is gone, is left for a later run's sweep.
	entries, _ := os.ReadDir(directory)
	var left []string
	for _, entry := range entries {
		path := filepath.Join(directory, entry.Name())
		switch {
		case shared[entry.Name()]:
			// Another's, read by every identity, and never swept.
		case !entry.IsDir():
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
	key, rest, temporary := strings.Cut(name, ".")
	if !isKeyName(key) || !strings.HasPrefix(key, prefix) {
		return false
	}
	if !temporary {
		return true
	}
	random, suffix, _ := strings.Cut(rest, ".")
	return random != "" && suffix == "temporary"
}

// isShardName is whether name is a shard directory's, the two hex characters of a key's first byte (path).
func isShardName(name string) bool {
	decoded, decodeError := hex.DecodeString(name)
	return decodeError == nil && len(decoded) == 1 && name == strings.ToLower(name)
}
