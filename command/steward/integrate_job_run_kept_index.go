package main

import (
	"bytes"
	"crypto/sha1"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// A kept tree's move once read the merge into a fresh index and had git's refresh hash every file against it, on git's
// one thread: 3.6 s on Shackler, cohere's 1.0 and TypeScript's 2.6 (#qwm3wc2). So the copy writes the checkout's index
// itself (writeCheckoutIndex): it hashes every tracked file across every core, and gives an entry its file's stat only
// when it proved the file's bytes are the blob's, so git trusts what was proven and hashes nothing. Every entry it
// couldn't prove holds no stat, as `read-tree` writes one, so the forced checkout after writes that file. Nothing of
// git's is read back to decide what is proven: the bytes are read and hashed here, and the stat recorded is the one the
// handle that read them gave after the read.

// keptIndexVersion is the version of git's index format the copy writes: 2, whose entries hold no extended flags.
const keptIndexVersion = 2

// keptIndexFlagsNameLength is the most an entry's flags can say of its path's length; a longer path says this, and
// git reads the path to its NUL.
const keptIndexFlagsNameLength = 0xFFF

// keptRecentChange is how long before its bytes are read a file's change time must be for the file to be proven
// (verifyKeptFile). Two stats taken around a read tell a write between them only when the clock that stamps change
// times moves between them, and Linux stamps them from a coarse kernel clock, a few milliseconds a tick, while some
// file systems keep whole seconds: a same-size write in the read's own tick, its modification time put back, leaves
// both stats alike (#7dc333b, J-wac74g8 on Pupa). A change that recent is never trusted, so the checkout writes the
// file.
const keptRecentChange = time.Second

// keptBlob is one entry of a checkout's commit as `git ls-tree -r` lists it: its path from the checkout's root, its
// mode as the index holds it (100644, 100755, 120000 or 160000), and its id, in hex and as bytes.
type keptBlob struct {
	path   string
	mode   uint32
	id     string
	object [sha1.Size]byte
}

// keptStat is what a stat of a path says, every field git's index keeps of it and the mode, which says its kind and
// executable bit. The zero keptStat is the stat an entry holds when nothing was proven of its file.
type keptStat struct {
	changedSeconds      int64
	changedNanoseconds  int64
	modifiedSeconds     int64
	modifiedNanoseconds int64
	device              uint64
	inode               uint64
	user                uint32
	group               uint32
	size                int64
	mode                uint32
}

// keptModifiedAt says whether stat's modification time is when, to the nanosecond.
func keptModifiedAt(stat keptStat, when time.Time) bool {
	return stat.modifiedSeconds == when.Unix() && stat.modifiedNanoseconds == int64(when.Nanosecond())
}

// keptIndexEntry is one entry of the index the copy writes: the commit's blob, and its file's stat when the file was
// proven the blob's (proven), or the zero stat.
type keptIndexEntry struct {
	blob   keptBlob
	stat   keptStat
	proven bool
}

// writeCheckoutIndex writes checkout's index for its commit, every file proven or not (proveKeptEntries), each run of
// git through git: the commit's entries listed, and the index's path read, both in its place. Every file is read and
// stamped through an os.Root of its place, opened from the directory an lstat of the place read (openPlaceRoot). Its
// objects must be named by sha1, the only format the index is written in here, which cohere's and TypeScript's
// repositories are. now is the clock the proof and the write read, time.Now in a run. It returns what the stamp after
// every checkout reads (keptSettled): the entries as the proof left them, the listing, its directories among it, which
// the stamp draws their times from, so the commit is listed once, the time the index was written at, which says the
// entries it holds no stat of (keptIndexHoldsStat), and every `.git` the proof removed. A symbolic link the proof
// found where the commit holds a file, a directory or a submodule writes no index, and is returned as
// keptLinksStanding, the doubt the tree is copied afresh for. Its three parts are timed apart in times, each named for
// checkout's label: the listing (the object format and the commit's entries), the hash (the proof of every file), and
// the index (its path and its write), so the copy's account says which of them a slow settle spent its time in.
func writeCheckoutIndex(
	git gitReader,
	times *copyTimes,
	checkout keptCheckout,
	now func() time.Time,
) (keptSettled, error) {
	var listing string
	var entries []keptIndexEntry
	if listingError := times.timed(checkout.label+"listing", func() error {
		format, formatError := git(checkout.place, "rev-parse", "--show-object-format")
		if formatError != nil {
			return fmt.Errorf("%w: %s", formatError, format)
		}
		if format != "sha1" {
			return fmt.Errorf("its objects are named by %q, and the copy writes an index only for sha1", format)
		}
		listed, listError := git(checkout.place, "ls-tree", "-r", "-t", "-z", "--full-tree", checkout.commit)
		if listError != nil {
			return fmt.Errorf("%w: %s", listError, listed)
		}
		listing = listed
		var entriesError error
		entries, entriesError = keptIndexEntries(listing)
		return entriesError
	}); listingError != nil {
		return keptSettled{}, listingError
	}
	var removed []string
	if hashError := times.timed(checkout.label+"hash", func() error {
		seen, statError := os.Lstat(checkout.place)
		if statError != nil {
			return statError
		}
		root, openError := openPlaceRoot(checkout.place, seen)
		if openError != nil {
			return openError
		}
		standing, proofRemoved, proofError := proveKeptEntries(root, entries, nil, now)
		if proofError = errors.Join(proofError, root.Close()); proofError != nil {
			return proofError
		}
		if len(standing) > 0 {
			return keptLinksStanding{standing: standing}
		}
		removed = proofRemoved
		return nil
	}); hashError != nil {
		return keptSettled{}, hashError
	}
	var written time.Time
	if indexError := times.timed(checkout.label+"index", func() error {
		index, pathError := git(checkout.place, "rev-parse", "--git-path", "index")
		if pathError != nil {
			return fmt.Errorf("%w: %s", pathError, index)
		}
		if !filepath.IsAbs(index) {
			index = filepath.Join(checkout.place, index)
		}
		var writeError error
		written, writeError = writeKeptIndex(index, entries, now)
		return writeError
	}); indexError != nil {
		return keptSettled{}, indexError
	}
	return keptSettled{checkout: checkout, entries: entries, listing: listing, written: written, removed: removed}, nil
}

// openPlaceRoot opens an os.Root of place, refused unless seen, what an lstat of place read, is a real directory, and
// the root holds that same directory (os.SameFile), so a link at place, or a place swapped between that lstat and the
// open, is never the one a proof reads.
func openPlaceRoot(place string, seen fs.FileInfo) (*os.Root, error) {
	if !seen.IsDir() {
		return nil, fmt.Errorf("%s is no directory", place)
	}
	root, openError := os.OpenRoot(place)
	if openError != nil {
		return nil, openError
	}
	opened, statError := root.Stat(".")
	if statError == nil && !os.SameFile(opened, seen) {
		statError = fmt.Errorf("%s is no longer the directory its lstat read", place)
	}
	if statError != nil {
		return nil, errors.Join(statError, root.Close())
	}
	return root, nil
}

// keptIndexEntries is the entries of listing, `git ls-tree -r -t -z --full-tree` output: a blob, a link or a gitlink
// each, none proven yet, sorted by their paths' bytes as git's index holds them, every directory passed over, since an
// index holds none. A path git's own `read-tree` refuses, one with an empty, `.`, `..` or `.git` part, is refused here
// too, a directory's among them, so no path read from the commit can name a file outside the checkout or inside its
// `.git`, nor a directory the stamp after the checkout stamps (stampMovedTrees).
func keptIndexEntries(listing string) ([]keptIndexEntry, error) {
	entries := []keptIndexEntry{}
	for _, line := range strings.Split(listing, "\x00") {
		if line == "" {
			continue
		}
		header, path, found := strings.Cut(line, "\t")
		fields := strings.Fields(header)
		if !found || len(fields) != 3 {
			return nil, fmt.Errorf("git ls-tree said %q, not a mode, a type, an id and a path", line)
		}
		for _, part := range strings.Split(path, "/") {
			if part == "" || part == "." || part == ".." || strings.EqualFold(part, ".git") {
				return nil, fmt.Errorf("the commit holds the path %q, which no checkout may write", path)
			}
		}
		mode, parseError := strconv.ParseUint(fields[0], 8, 32)
		if parseError != nil {
			return nil, fmt.Errorf("git ls-tree said the mode %q for %s: %w", fields[0], path, parseError)
		}
		switch {
		case fields[1] == "tree" && mode == 0o040000:
			continue
		case fields[1] == "commit" && mode == 0o160000, fields[1] == "blob" && mode == 0o120000:
		case fields[1] == "blob" && mode&0o170000 == 0o100000:
			// A blob's mode is one of two in the index, whatever an old tree wrote, as git's create_ce_mode reads it:
			// executable by its owner or not.
			if mode&0o100 != 0 {
				mode = 0o100755
			} else {
				mode = 0o100644
			}
		default:
			return nil, fmt.Errorf("git ls-tree said %s is a %s of mode %s, which no index entry holds", path,
				fields[1], fields[0])
		}
		decoded, decodeError := hex.DecodeString(fields[2])
		if decodeError != nil || len(decoded) != sha1.Size {
			return nil, fmt.Errorf("git ls-tree said %q for %s, which is no sha1 id", fields[2], path)
		}
		entries = append(entries, keptIndexEntry{blob: keptBlob{path: path, mode: uint32(mode), id: fields[2],
			object: [sha1.Size]byte(decoded)}})
	}
	slices.SortFunc(entries, func(first keptIndexEntry, second keptIndexEntry) int {
		return strings.Compare(first.blob.path, second.blob.path)
	})
	return entries, nil
}

// proveKeptEntries proves each of entries, a file or a link at its path beneath root, the checkout's place, across
// every core (acrossCores, verifyKeptFile, verifyKeptLink), and marks proven each one whose bytes are its blob's, with
// the stat to record. Every entry is read through its own directory's root, opened from root a directory at a time
// (keptRoots), so nothing swapped above the place once root is open, nor any directory beneath it swapped for a link,
// can take the proof outside it; an entry whose directory can't be opened so is unproven. A file is read and stamped
// through that root; a link is only read, never stamped, by its path from root's name, once its directory's root is
// open. A gitlink is never proven: its entry holds no stat, as `read-tree` writes one. between is verifyKeptFile's,
// nil in a run, and now its clock.
//
// Every directory the commit holds is opened so, since each holds an entry, and every file and gitlink is read by an
// lstat through it, so the proof also finds every symbolic link standing where the commit holds a file, a directory or
// a submodule, which only something the last job ran could have put there in its place. It returns each, named from
// the place with what the commit holds there and sorted. Once every entry is proven or not, it removes the `.git` the
// last job could have planted in any of those directories (keptRoots.removePlantedGits), and returns each it removed,
// and the error a removal or closing the directories' roots gave.
func proveKeptEntries(
	root *os.Root,
	entries []keptIndexEntry,
	between func(path string),
	now func() time.Time,
) ([]string, []string, error) {
	roots := &keptRoots{place: root}
	linked := make([]bool, len(entries))
	acrossCores(len(entries), func(index int, buffer []byte) {
		entry := &entries[index]
		name := filepath.FromSlash(entry.blob.path)
		directory, base, rootError := roots.fileRoot(name)
		if rootError != nil {
			return
		}
		switch entry.blob.mode {
		case 0o160000:
			linked[index] = keptLinkAt(directory, base)
		case 0o120000:
			entry.stat, entry.proven = verifyKeptLink(filepath.Join(root.Name(), name), entry.blob)
		default:
			entry.stat, entry.proven = verifyKeptFile(directory, base, entry.blob, buffer, between, now)
			// Read again only when unproven, which a warm move leaves few of, so a proven file costs no lstat more.
			linked[index] = !entry.proven && keptLinkAt(directory, base)
		}
	})
	standing := []string{}
	for _, directory := range roots.linkedDirectories() {
		standing = append(standing, directory+" where the merge has a directory")
	}
	gitlinks := []string{}
	for index, entry := range entries {
		if entry.blob.mode == 0o160000 {
			gitlinks = append(gitlinks, entry.blob.path)
		}
		if !linked[index] {
			continue
		}
		kind := "file"
		if entry.blob.mode == 0o160000 {
			kind = "submodule"
		}
		standing = append(standing, entry.blob.path+" where the merge has a "+kind)
	}
	slices.Sort(standing)
	removed, removeError := roots.removePlantedGits(gitlinks)
	return standing, removed, errors.Join(removeError, roots.close())
}

// keptLinkAt says whether a symbolic link stands at name in directory, a directory's root, by an lstat through it.
func keptLinkAt(directory *os.Root, name string) bool {
	information, statError := directory.Lstat(name)
	return statError == nil && information.Mode()&fs.ModeSymlink != 0
}

// gitBlobHash is the id git gives a blob of contents: the sha1 of `blob`, its size, a NUL and the contents.
func gitBlobHash(contents []byte) [sha1.Size]byte {
	hash := sha1.New()
	hash.Write([]byte("blob " + strconv.Itoa(len(contents)) + "\x00"))
	hash.Write(contents)
	return [sha1.Size]byte(hash.Sum(nil))
}

// writeKeptIndex writes entries, sorted, as the git index at index, the way git writes one: to `index.lock` beside it,
// created only if no lock is there, then renamed over it. A lock already there is another git's, or one a failed
// write left, so the write fails and leaves it. now is the clock, time.Now in a run, read just before the index is
// encoded (encodeKeptIndex), and returned as the time it was written at, which says which entries hold their stat
// (keptIndexHoldsStat).
func writeKeptIndex(index string, entries []keptIndexEntry, now func() time.Time) (time.Time, error) {
	lock := index + ".lock"
	file, createError := os.OpenFile(lock, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
	if createError != nil {
		return time.Time{}, createError
	}
	written := now()
	_, writeError := file.Write(encodeKeptIndex(entries, written))
	if writeError = errors.Join(writeError, file.Close()); writeError == nil {
		writeError = os.Rename(lock, index)
	}
	if writeError != nil {
		// The lock is the one this write created, so it is removed, and the next git to lock the index can.
		return time.Time{}, errors.Join(writeError, os.Remove(lock))
	}
	return written, nil
}

// keptIndexHoldsStat says whether the index written at written holds entry's stat: only a proven entry does, and only
// when its modification time is before the second written was taken in, since git reads an entry that new as racy,
// its stat unable to tell a write in the same second. Every other entry holds the zero stat, so the forced checkout
// writes it, and the stamp after the checkout hashes it again (stampSettledFiles): one predicate, so what the index
// leaves for the checkout and what the stamp reads again can't drift apart.
func keptIndexHoldsStat(entry keptIndexEntry, written time.Time) bool {
	return entry.proven && entry.stat.modifiedSeconds < written.Unix()
}

// encodeKeptIndex is entries as git's index format version 2: a header, each entry at stage 0, and a sha1 of it all
// after, no extension between. An entry's flags hold only its path's length, so none is marked assume-valid,
// skip-worktree or extended, and git checks every one. An entry the index holds the stat of (keptIndexHoldsStat) has
// every field cut to 32 bits as git cuts it; every other holds the zero stat, and the checkout writes it. Seconds, not
// nanoseconds, since a git built without nanosecond times reads only those.
func encodeKeptIndex(entries []keptIndexEntry, written time.Time) []byte {
	var encoded bytes.Buffer
	encoded.WriteString("DIRC")
	encoded.Write(binary.BigEndian.AppendUint32(nil, keptIndexVersion))
	encoded.Write(binary.BigEndian.AppendUint32(nil, uint32(len(entries))))
	for _, entry := range entries {
		stat := keptStat{}
		if keptIndexHoldsStat(entry, written) {
			stat = entry.stat
		}
		start := encoded.Len()
		for _, field := range []uint32{uint32(stat.changedSeconds), uint32(stat.changedNanoseconds),
			uint32(stat.modifiedSeconds), uint32(stat.modifiedNanoseconds), uint32(stat.device), uint32(stat.inode),
			entry.blob.mode, stat.user, stat.group, uint32(stat.size)} {
			encoded.Write(binary.BigEndian.AppendUint32(nil, field))
		}
		encoded.Write(entry.blob.object[:])
		encoded.Write(binary.BigEndian.AppendUint16(nil, uint16(min(len(entry.blob.path), keptIndexFlagsNameLength))))
		encoded.WriteString(entry.blob.path)
		// One NUL ends the path, and more pad the entry to a multiple of eight bytes.
		padded := (encoded.Len() - start + 8) &^ 7
		encoded.Write(make([]byte, padded-(encoded.Len()-start)))
	}
	trailer := sha1.Sum(encoded.Bytes())
	encoded.Write(trailer[:])
	return encoded.Bytes()
}
