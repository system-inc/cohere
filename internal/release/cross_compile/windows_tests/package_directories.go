package windows_tests

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/go_language/package_walk"
)

// PackageDirectories are the directories below root that `go list ./...` could name a package in, slash separated
// and relative to root, sorted: every directory go's walk enters (package_walk.Directories) that holds a Go file.
// It is a superset of what go list names for any target, never equal to it: a directory whose every Go file a target's
// build constraints leave out is here, and go list leaves it out. A directory here that go list leaves out costs a
// judging that reads nothing, and one go list names that is missing here would never be judged, so only the superset
// matters (superset_test.go proves it on the real tree). It reads only directory listings, so Go's test cache reruns a
// test that calls it only when an entry is added, removed or renamed.
func PackageDirectories(root string) ([]string, error) {
	walked, whole := package_walk.Directories(root)
	if !whole {
		return nil, fmt.Errorf("go's walk of %s could not read all of it, so a package directory could be missed", root)
	}
	var directories []string
	for _, directory := range walked {
		entries, readError := os.ReadDir(directory)
		if readError != nil {
			return nil, readError
		}
		holdsGo := slices.ContainsFunc(entries, func(entry os.DirEntry) bool {
			return !entry.IsDir() && strings.HasSuffix(entry.Name(), ".go")
		})
		if !holdsGo {
			continue
		}
		relative, relativeError := filepath.Rel(root, directory)
		if relativeError != nil {
			return nil, relativeError
		}
		directories = append(directories, filepath.ToSlash(relative))
	}
	slices.Sort(directories)
	return directories, nil
}
