//go:build unix

package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// keptHashRepository is a repository whose commit holds base.txt, same.txt, changed.txt, a symbolic link and a gitlink,
// with changed.txt then rewritten in its checkout, and the git that runs in it, with no one's settings.
func keptHashRepository(test *testing.T) (string, func(directory string, arguments ...string) string) {
	test.Helper()
	repository, git := gitlinkRepository(test)
	for path, contents := range map[string]string{"same.txt": "same\n", "changed.txt": "as committed\n"} {
		writeFixtureFile(test, filepath.Join(repository, path), contents)
	}
	if linkError := os.Symlink("base.txt", filepath.Join(repository, "link.txt")); linkError != nil {
		test.Fatal(linkError)
	}
	git(repository, "add", ".")
	git(repository, "update-index", "--add", "--cacheinfo", "160000,"+git(repository, "rev-parse", "HEAD")+",library")
	git(repository, "commit", "-q", "-m", "files, a link and a gitlink")
	writeFixtureFile(test, filepath.Join(repository, "changed.txt"), "changed after\n")
	return repository, git
}

// The parallel hash measured for #qwm3wc2 hashes every file of the commit's blobs as git does and counts the one whose
// bytes changed after the commit, passing over the symbolic link and the gitlink, which aren't files to hash.
func TestTheKeptTreesParallelHashCountsAChangedFile(test *testing.T) {
	test.Parallel()
	repository, _ := keptHashRepository(test)
	count, hashError := hashKeptFiles(repository, "HEAD")
	if want := (keptHashCount{files: 3, mismatched: 1, unread: 0, workers: runtime.NumCPU()}); hashError != nil ||
		count != want {
		test.Errorf("the hash counted %+v (%v), want %+v", count, hashError, want)
	}
}

// A file the hash can't read is counted unread, not mismatched, and the hash goes on to the rest.
func TestTheKeptTreesParallelHashCountsAnUnreadableFile(test *testing.T) {
	test.Parallel()
	if os.Geteuid() == 0 {
		test.Skip("root reads a file whatever its mode, so none can be made unreadable")
	}
	repository, _ := keptHashRepository(test)
	same := filepath.Join(repository, "same.txt")
	if changeError := os.Chmod(same, 0o000); changeError != nil {
		test.Fatal(changeError)
	}
	count, hashError := hashKeptFiles(repository, "HEAD")
	if want := (keptHashCount{files: 3, mismatched: 1, unread: 1, workers: runtime.NumCPU()}); hashError != nil ||
		count != want {
		test.Errorf("the hash counted %+v (%v), want %+v", count, hashError, want)
	}
}

// A commit whose blobs can't be listed is said on the line in place of its numbers.
func TestTheKeptTreesParallelHashSaysAListingItCouldntMake(test *testing.T) {
	test.Parallel()
	repository, _ := keptHashRepository(test)
	line := keptTreeParallelHash(keptCheckout{label: "TypeScript ", place: repository, commit: strings.Repeat("0", 40)})
	if want := "kept tree TypeScript parallel hash couldn't list its blobs: git ls-tree "; !strings.HasPrefix(line,
		want) {
		test.Errorf("the line is %q, want one opening %q", line, want)
	}
}
