package driver

import (
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/cache_directory"
)

// cacheTableFiles lists a project's cache table files, one per section and per recorded run, sorted.
func cacheTableFiles(test *testing.T, root string) []string {
	test.Helper()
	files, globError := filepath.Glob(filepath.Join(cache_directory.For(root, "."), "*.gob"))
	if globError != nil {
		test.Fatal(globError)
	}
	return files
}
