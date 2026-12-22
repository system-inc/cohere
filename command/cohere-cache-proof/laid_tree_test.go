//go:build unix

package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/testing/executable_testing"
)

// TestAFolderIsCopiedWhereCloningIsRefused: a sandbox that refuses clonefile, as an integrate job's does (J-q6bzrj7),
// still gets the whole copy, times kept and what the refused clone left taken out. The cp first on `PATH` refuses `-cR`
// in that sandbox's words, after leaving a partial file, and hands every other copy to the real cp.
//
// Not parallel: it puts a refusing cp first on `PATH`.
func TestAFolderIsCopiedWhereCloningIsRefused(test *testing.T) {
	bin := test.TempDir()
	const refusing = "#!/bin/sh\nif [ \"$1\" = -cR ]; then\n  for last; do :; done\n  mkdir -p \"$last\"\n" +
		"  : > \"$last/partial-clone\"\n  echo 'cp: clonefile failed: Operation not permitted' >&2\n  exit 1\nfi\n" +
		"exec /bin/cp \"$@\"\n"
	standInError := executable_testing.WriteFile(filepath.Join(bin, "cp"), []byte(refusing), 0o755)
	if standInError != nil {
		test.Fatal(standInError)
	}
	test.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	source, destination := test.TempDir(), filepath.Join(test.TempDir(), "copied")
	long := time.Unix(1_000_000_000, 0)
	writeError := writePlanted(source, "deep/made.txt", []byte("made"))
	if timesError := errors.Join(writeError, os.Chtimes(filepath.Join(source, "deep/made.txt"), long,
		long)); timesError != nil {
		test.Fatal(timesError)
	}
	if copyError := copyPath(source, destination); copyError != nil {
		test.Fatalf("a refused clone was no copy: %v", copyError)
	}
	contents, readError := os.ReadFile(filepath.Join(destination, "deep/made.txt"))
	if readError != nil || string(contents) != "made" {
		test.Errorf("the copy holds %q (%v), want what was copied", contents, readError)
	}
	information, statError := os.Stat(filepath.Join(destination, "deep/made.txt"))
	if statError != nil || !information.ModTime().Equal(long) {
		test.Errorf("the copy's time wasn't kept: %v (%v), want %v", information, statError, long)
	}
	if _, partialError := os.Lstat(filepath.Join(destination, "partial-clone")); !errors.Is(partialError,
		fs.ErrNotExist) {
		test.Errorf("what the refused clone left stayed in the copy (%v)", partialError)
	}
}

// TestACopyNeverTakesThePlaceOfWhatIsThere: a destination that is there already is refused and left as it was, since a
// copy that fails takes out what it made.
func TestACopyNeverTakesThePlaceOfWhatIsThere(test *testing.T) {
	test.Parallel()
	source, destination := test.TempDir(), test.TempDir()
	if writeError := writePlanted(destination, "mine.txt", []byte("mine")); writeError != nil {
		test.Fatal(writeError)
	}
	copyError := copyPath(source, destination)
	if copyError == nil || !strings.Contains(copyError.Error(), "is there already") {
		test.Errorf("a copy over what is there: %v, want it refused", copyError)
	}
	if _, statError := os.Stat(filepath.Join(destination, "mine.txt")); statError != nil {
		test.Errorf("what was there is gone: %v", statError)
	}
	missing := filepath.Join(test.TempDir(), "never")
	failed := copyPath(filepath.Join(source, "nothing"), missing)
	if _, statError := os.Lstat(missing); failed == nil || !errors.Is(statError, fs.ErrNotExist) {
		test.Errorf("a copy of nothing: %v, and %v at its destination", failed, statError)
	}
}
