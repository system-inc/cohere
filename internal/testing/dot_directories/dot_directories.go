// Package dot_directories plants files in dot directories for a test of a walk that says it skips them: a whole tree
// reader whose key leaves out every path below a dot directory on that word (command/steward's
// whole_tree_readers.Reader.SkipsDotDirectories, #wk51swm) shows with it that its walk enters none.
package dot_directories

import (
	"os"
	"path/filepath"
	"testing"
)

// kept is the directory, below a root, Plant writes the one file outside every dot directory in.
const kept = "kept"

// planted are the directories, slash paths below a root, Plant writes a file in: kept, beside the dot directories,
// which a walk that skips them reaches, a dot directory at the root, as `.github` is, and a dot directory below a
// directory the walk enters.
var planted = []string{kept, ".github", kept + "/.cache"}

// Plant writes a file named name holding contents in each directory of planted below root, then seals each dot
// directory, so a walk that enters one fails on its listing as well as reaching a file it never should, and returns
// the slash path, below root, of the file a walk that skips dot directories reaches. The seals are lifted as the test
// ends, so its temporary directory can be removed. A test run as root reads through a seal, and is left with the
// file's absence from what its walk reached.
func Plant(test testing.TB, root string, name string, contents string) string {
	test.Helper()
	for _, directory := range planted {
		place := filepath.Join(root, filepath.FromSlash(directory), name)
		if makeError := os.MkdirAll(filepath.Dir(place), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
		if writeError := os.WriteFile(place, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	for _, directory := range planted {
		if directory == kept {
			continue
		}
		sealed := filepath.Join(root, filepath.FromSlash(directory))
		if sealError := os.Chmod(sealed, 0); sealError != nil {
			test.Fatal(sealError)
		}
		test.Cleanup(func() {
			if liftError := os.Chmod(sealed, 0o755); liftError != nil {
				test.Errorf("lifting the seal on %s: %v", sealed, liftError)
			}
		})
	}
	return kept + "/" + name
}
