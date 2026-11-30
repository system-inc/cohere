// Package git_index_testing is for tests that need a repository whose index tracks given paths, written without a git
// child: each git child forks the test process, and on darwin a fork makes the whole heap fault again on its next write
// (#2htryg8), and a git child reads the machine's own git configuration. The fixtures in
// internal/gitignore/testdata/index are git's own bytes; this writes the small indexes a test needs around a tree.
package git_index_testing

import (
	"crypto/sha1"
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// entryStatBytes is the stat data and mode opening every index entry: ten 32-bit fields.
const entryStatBytes = 40

// nameLengthMask is the entry flags' bits holding the name's length, which saturates at the mask for a longer name.
const nameLengthMask = 0x0FFF

// Write writes a version 2 index of paths, each slash separated and relative to the repository's root, a regular file
// at stage 0, as gitDirectory's index, with SHA-1 object names and the checksum git writes, making gitDirectory when it
// is not there. Each entry's stat data is zero, as no file's is.
func Write(gitDirectory string, paths ...string) error {
	entries := make([]Entry, 0, len(paths))
	for _, path := range paths {
		entries = append(entries, Entry{Path: path})
	}
	return WriteEntries(gitDirectory, entries...)
}

// Entry is one path an index tracks, slash separated and relative to the repository's root, with the modification time
// its stat data records, as `git status` refreshes it: an index whose entries are the same but one's time is another's
// bytes, deciding nothing new. Mode is the entry's, a regular file's (RegularMode) when it names none.
type Entry struct {
	Path     string
	Modified time.Time
	Mode     uint32
}

// The entry modes git writes: a regular file, an executable one, and a submodule, a repository of its own at the
// entry's path (git's S_IFGITLINK).
const (
	RegularMode    = 0o100644
	ExecutableMode = 0o100755
	GitlinkMode    = 0o160000
)

// WriteEntries is Write for entries, each one's modification time its stat data's change and modification times.
func WriteEntries(gitDirectory string, entries ...Entry) error {
	sorted := slices.Clone(entries)
	slices.SortFunc(sorted, func(left Entry, right Entry) int { return strings.Compare(left.Path, right.Path) })
	contents := []byte("DIRC")
	contents = binary.BigEndian.AppendUint32(contents, 2)
	contents = binary.BigEndian.AppendUint32(contents, uint32(len(sorted)))
	for _, tracked := range sorted {
		entry := make([]byte, entryStatBytes+sha1.Size)
		if !tracked.Modified.IsZero() {
			// The change time, then the modification time, each seconds and nanoseconds.
			for offset := 0; offset < 16; offset += 8 {
				binary.BigEndian.PutUint32(entry[offset:offset+4], uint32(tracked.Modified.Unix()))
				binary.BigEndian.PutUint32(entry[offset+4:offset+8], uint32(tracked.Modified.Nanosecond()))
			}
		}
		mode := tracked.Mode
		if mode == 0 {
			mode = RegularMode
		}
		binary.BigEndian.PutUint32(entry[24:28], mode)
		entry = binary.BigEndian.AppendUint16(entry, uint16(min(len(tracked.Path), nameLengthMask)))
		entry = append(entry, tracked.Path...)
		// One to eight NUL bytes, to a multiple of eight.
		entry = append(entry, make([]byte, 8-len(entry)%8)...)
		contents = append(contents, entry...)
	}
	checksum := sha1.Sum(contents)
	contents = append(contents, checksum[:]...)
	if makeError := os.MkdirAll(gitDirectory, 0o755); makeError != nil {
		return makeError
	}
	return os.WriteFile(filepath.Join(gitDirectory, "index"), contents, 0o644)
}
