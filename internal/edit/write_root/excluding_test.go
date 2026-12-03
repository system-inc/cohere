package write_root

import (
	"os"
	"path/filepath"
	"testing"
)

// A root that excludes a file answers why, by the file's path as given and by its real path, so a link reaching it is
// excluded too, and answers no for every other file. A root that excludes nothing excludes no file.
func TestExcludingAnswersForTheFileAndItsRealPath(test *testing.T) {
	test.Parallel()
	root, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	vendored := filepath.Join(root, "vendored.go")
	kept := filepath.Join(root, "kept.go")
	for _, file := range []string{vendored, kept} {
		if writeError := os.WriteFile(file, []byte("package fixture\n"), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	link := filepath.Join(root, "link.go")
	if linkError := os.Symlink(vendored, link); linkError != nil {
		test.Fatal(linkError)
	}
	writeRoot, newError := New(root)
	if newError != nil {
		test.Fatal(newError)
	}
	if _, excluded := writeRoot.Excluded(vendored, vendored); excluded {
		test.Error("a root that excludes nothing excluded a file")
	}
	excluding := writeRoot.Excluding(map[string]string{vendored: "excluded by ignorePatterns, thirdParty"})
	if reason, excluded := excluding.Excluded(vendored, vendored); !excluded ||
		reason != "excluded by ignorePatterns, thirdParty" {
		test.Errorf("the excluded file answered %q, %t", reason, excluded)
	}
	if _, excluded := excluding.Excluded(link, vendored); !excluded {
		test.Error("a link to the excluded file was not excluded by its real path")
	}
	if _, excluded := excluding.Excluded(kept, kept); excluded {
		test.Error("a file the run kept was excluded")
	}
}
