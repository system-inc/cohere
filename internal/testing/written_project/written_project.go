// Package written_project writes a test's project: its files below a new temporary root, by slash path, so each test
// of the settings reader and of settings_file builds its fixture the same way rather than a copy of the helper each
// package keeps.
package written_project

import (
	"os"
	"path/filepath"
	"testing"
)

// Files writes each of files, its slash path to its contents, below a new temporary directory of test, the
// directories each needs made first, and returns that directory, the project's root. A write that fails ends the test.
func Files(test testing.TB, files map[string]string) string {
	test.Helper()
	root := test.TempDir()
	for name, contents := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if createDirectoryError := os.MkdirAll(filepath.Dir(path), 0o755); createDirectoryError != nil {
			test.Fatal(createDirectoryError)
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	return root
}
