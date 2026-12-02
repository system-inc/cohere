package load_analyzed

import (
	"os"
	"path/filepath"
	"testing"
)

// writtenFixture writes files, by their slash-separated paths, below a temporary directory of test's own, which it
// returns.
func writtenFixture(test *testing.T, files map[string]string) string {
	test.Helper()
	directory := test.TempDir()
	for name, contents := range files {
		path := filepath.Join(directory, filepath.FromSlash(name))
		if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
			test.Fatalf("making the directory of %s: %v", name, makeError)
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			test.Fatalf("writing %s: %v", name, writeError)
		}
	}
	return directory
}
