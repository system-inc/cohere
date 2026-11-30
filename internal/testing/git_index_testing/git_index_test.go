package git_index_testing

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A blob is named as git names it: `git hash-object` of an empty file and of one holding "hello\n".
func TestABlobIsNamedAsGitNamesIt(test *testing.T) {
	test.Parallel()
	for contents, want := range map[string]string{
		"":        "e69de29bb2d1d6434b8b29ae775ad8c2e48c5391",
		"hello\n": "ce013625030ba8dba906f756967f9e9ca394464a",
	} {
		object := BlobObject([]byte(contents))
		if got := hex.EncodeToString(object[:]); got != want {
			test.Errorf("the blob of %q is %s, want git's %s", contents, got, want)
		}
	}
}

// ReadEntries reads back what WriteEntries wrote: each entry's path, mode, object and time, sorted by path, with
// entries needing every length of padding among them.
func TestAnIndexReadsBackAsItWasWritten(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeError := os.WriteFile(filepath.Join(root, "a.ts"), []byte("export const a = 1;\n"), 0o644)
	if writeError != nil {
		test.Fatal(writeError)
	}
	tracked, trackedError := Tracked(root, "a.ts")
	if trackedError != nil {
		test.Fatal(trackedError)
	}
	modified := time.Unix(1_700_000_000, 5)
	written := append(tracked,
		Entry{Path: "library", Mode: GitlinkMode},
		Entry{Path: "bin/run", Mode: ExecutableMode, Modified: modified},
	)
	// Eight paths of eight lengths in a row, so their entries end at every offset padding must make up.
	for length := 1; length <= 8; length++ {
		written = append(written, Entry{Path: "padding/" + "abcdefgh"[:length]})
	}
	gitDirectory := filepath.Join(root, ".git")
	if writeError := WriteEntries(gitDirectory, written...); writeError != nil {
		test.Fatal(writeError)
	}
	read, readError := ReadEntries(gitDirectory)
	if readError != nil {
		test.Fatal(readError)
	}
	byPath := map[string]Entry{}
	for _, entry := range read {
		byPath[entry.Path] = entry
	}
	if len(read) != len(written) {
		test.Fatalf("read %d entries, wrote %d: %v", len(read), len(written), read)
	}
	for _, entry := range written {
		if entry.Mode == 0 {
			entry.Mode = RegularMode
		}
		got := byPath[entry.Path]
		if got.Mode != entry.Mode || got.Object != entry.Object || !got.Modified.Equal(entry.Modified) {
			test.Errorf("%s read back as %+v, written as %+v", entry.Path, got, entry)
		}
	}
	if read[0].Path != "a.ts" || read[0].Object != BlobObject([]byte("export const a = 1;\n")) {
		test.Errorf("the first entry is %+v, want a.ts naming its blob", read[0])
	}
}
