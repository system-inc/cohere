package listed_directories

import (
	"os"
	"path/filepath"
	"strings"
)

// loggedReads are the reads Open makes only to be logged, each path once.
type loggedReads struct {
	read map[string]bool
}

func (reads loggedReads) open(path string) {
	if path == "" || reads.read[path] {
		return
	}
	reads.read[path] = true
	// Ignored: a path that cannot be opened, or closed, was read by go list or reported by it, and this read exists
	// only to be logged.
	if file, openError := os.Open(path); openError == nil {
		if closeError := file.Close(); closeError != nil {
			return
		}
	}
}

func (reads loggedReads) stat(path string) {
	if path == "" || reads.read[path] {
		return
	}
	reads.read[path] = true
	// Ignored: a path that cannot be stated was read by go list or reported by it, and this read exists only to be
	// logged.
	_, _ = os.Stat(path)
}

// walk states each directory the walk of each `/...` among patterns looks in and opens the names files keeps of
// those go/build reads a header of there, or, where the walk cannot read a directory unlogged, opens each directory.
func (reads loggedReads) walk(
	workspace string,
	patterns []string,
	packages []Package,
	files func([]string) []string,
) {
	for _, pattern := range patterns {
		prefix, wildcard := strings.CutSuffix(pattern, "/...")
		if !wildcard || strings.Contains(prefix, "...") {
			continue
		}
		for _, base := range wildcardBases(workspace, prefix, packages) {
			if walked, unlogged := unloggedWalk(base); unlogged {
				for _, directory := range walked {
					reads.stat(directory.path)
					for _, name := range files(directory.headerRead) {
						reads.open(filepath.Join(directory.path, name))
					}
				}
				continue
			}
			// Ignored: a walk that fails reads less, and go list already answered for the directories it read.
			directories, _ := PackageDirectories(base, func(string) bool { return true })
			for _, directory := range directories {
				// The walk opened each to read its entries already; this open keeps the read whatever the walk does.
				reads.open(directory)
			}
		}
	}
}
