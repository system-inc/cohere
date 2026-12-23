package boundaries

import "path/filepath"

// rootSpellings is the project's root as it was written, and its real path where that is another.
//
// The resolver returns a package's file by its real path and a project file by the path it was reached through, so
// under a root that is itself reached through a link the two disagree: measured in the test harness, `./b` resolved
// under /tmp and a package under /private/tmp. Measuring only against the root as written would put every package
// outside the project, where it is skipped for the wrong reason and the external check is never asked.
func rootSpellings(root string) []string {
	realRoot, resolveSymlinksError := filepath.EvalSymlinks(root)
	if resolveSymlinksError != nil || realRoot == root {
		return []string{root}
	}
	return []string{root, realRoot}
}
