//go:build unix

package dot_directories

import (
	"os"
	"path/filepath"
	"testing"
)

// Plant writes the file in each planted directory and returns the one outside every dot directory, and each dot
// directory is sealed against a listing, so a walk that enters one fails, its seal lifted once the test ends.
func TestPlantSealsEachDotDirectoryAndReturnsTheKeptFile(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	kept := Plant(test, root, "planted.go", "package planted\n")
	if kept != "kept/planted.go" {
		test.Errorf("the kept file is %q, want kept/planted.go", kept)
	}
	if contents, readError := os.ReadFile(filepath.Join(root, filepath.FromSlash(kept))); readError != nil ||
		string(contents) != "package planted\n" {
		test.Errorf("the kept file reads %q (%v)", contents, readError)
	}
	// Root reads through a seal, which a test run as root is told by the walk's own reach alone.
	if os.Geteuid() == 0 {
		return
	}
	for _, directory := range []string{".github", "kept/.cache"} {
		if _, listError := os.ReadDir(filepath.Join(root, filepath.FromSlash(directory))); listError == nil {
			test.Errorf("%s lists, want it sealed", directory)
		}
	}
}
