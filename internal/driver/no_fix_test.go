package driver

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/cache_directory"
	"github.com/system-inc/cohere/internal/format/format_files"
)

// treeSnapshot reads every file under a root, so a run can be held to having written nothing at all:
// no changed byte, and no new file either.
func treeSnapshot(test *testing.T, root string) map[string]string {
	test.Helper()
	snapshot := map[string]string{}
	walkError := filepath.WalkDir(root, func(path string, entry fs.DirEntry, pathError error) error {
		// cohere's own cache for the project is outside `--no-fix`'s promise, which is about source: it is
		// cohere's to keep, and `--no-cache` is the flag that writes none of it. So is a nested
		// repository's, where the drift check keeps that repository's format record.
		if pathError == nil && entry.IsDir() && filepath.Base(filepath.Dir(path)) == ".cache" {
			if owner := filepath.Dir(
				filepath.Dir(path),
			); path == cache_directory.For(owner, ".") && (owner == root || format_files.HasOwnRepository(owner)) {
				return filepath.SkipDir
			}
		}
		if pathError != nil || entry.IsDir() {
			return pathError
		}
		contents, readError := os.ReadFile(path)
		if readError != nil {
			return readError
		}
		snapshot[path] = string(contents)
		return nil
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
	return snapshot
}

func assertTreeUnchanged(test *testing.T, root string, before map[string]string, output string) {
	test.Helper()
	after := treeSnapshot(test, root)
	for path, contents := range before {
		if after[path] != contents {
			test.Errorf(
				"--no-fix changed %s:\nbefore:\n%s\nafter:\n%s\noutput:\n%s",
				path,
				contents,
				after[path],
				output,
			)
		}
	}
	for path := range after {
		if _, existed := before[path]; !existed {
			test.Errorf("--no-fix created %s\noutput:\n%s", path, output)
		}
	}
}
