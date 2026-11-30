package main

import (
	"io/fs"
	"slices"
	"testing"
)

// recordedStatusListing is what `git status --porcelain -z --untracked-files=no --ignore-submodules=all` printed in
// a scratch repository after a run's kinds of change: tsc/go.sum tidied, keep.txt made executable, go.mod deleted,
// old.txt renamed to new.txt and staged, "with space.txt" changed, and an untracked cache written under .cache.
// Recorded Nov 29 2026 on a Mac with git 2.54.0 (Apple Git-157), with no global or system configuration.
const recordedStatusListing = " D go.mod\x00 M keep.txt\x00R  new.txt\x00old.txt\x00 M tsc/go.sum\x00" +
	" M with space.txt\x00"

// Every changed tracked file in a status listing is named once, a path with a space whole, and the path a rename came
// from is passed over, since it is no file of the tree's. An empty listing names nothing, and a record too short to
// hold a status and a path is refused.
func TestChangedPathsAreReadFromAStatusListing(test *testing.T) {
	test.Parallel()
	changed, changedError := changedPathsOfStatus("/corpus", []byte(recordedStatusListing))
	if want := []string{"go.mod", "keep.txt", "new.txt", "tsc/go.sum", "with space.txt"}; changedError != nil ||
		!slices.Equal(changed, want) {
		test.Errorf("the listing named %q, %v; want %q", changed, changedError, want)
	}
	if changed, changedError := changedPathsOfStatus("/corpus", nil); changedError != nil || len(changed) != 0 {
		test.Errorf("an empty listing named %q, %v; want nothing", changed, changedError)
	}
	if changed, changedError := changedPathsOfStatus("/corpus", []byte(" M\x00")); changedError == nil {
		test.Errorf("a record with no path named %q, want it refused", changed)
	}
}

// A file is put back with the mode its tree entry records, read from the modes ls-tree printed (recordedTreeEntries):
// a regular file's permissions, an executable's, or a link. A tree or a submodule is no file to put back.
func TestATrackedFileIsPutBackWithItsTreeMode(test *testing.T) {
	test.Parallel()
	for path, want := range map[string]fs.FileMode{"go.mod": 0o644, "tool.sh": 0o755, "link": fs.ModeSymlink} {
		entry, isEntry := parsedTreeEntry(recordedTreeEntries[path])
		if mode, isFile := trackedFileMode(entry.mode); !isEntry || !isFile || mode != want {
			test.Errorf("%s is put back as %v, %v; want %v", path, mode, isFile, want)
		}
	}
	for _, path := range []string{"tsc", "TypeScript"} {
		entry, isEntry := parsedTreeEntry(recordedTreeEntries[path])
		if mode, isFile := trackedFileMode(entry.mode); !isEntry || isFile {
			test.Errorf("%s, a %s, is put back as %v", path, entry.kind, mode)
		}
	}
}
