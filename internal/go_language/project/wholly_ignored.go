package project

import (
	"path/filepath"
	"strings"

	"github.com/system-inc/cohere/internal/settings/settings_file"
)

// WhollyIgnored reports whether the ignorePatterns governing the Go root at directory leave out every Go file go sees
// there, and how many files that is. It asks what cohere-go asks, the same scope (IgnoresFor) over the same census
// (TakeCensus), so discovery skips exactly the module whose run would check nothing because the project declared all
// of its Go not its own (#en9z6vh). A root with no Go file, one with a file of ours, assembly included, or one
// with a file left out for any other reason, git's ignore rules among them, is not wholly ignored: its run goes on, and
// a run that checks nothing for those reasons still fails.
//
// Only a root some entry could reach pays for the census: an entry whose pattern begins with a wildcard, or whose
// literal prefix lies at, above or below the root.
func WhollyIgnored(directory string) (bool, int, error) {
	scope, _, scopeError := IgnoresFor(directory, "")
	if scopeError != nil || !reachesInto(scope, directory) {
		return false, 0, scopeError
	}
	workspace, readError := ReadWorkspace(directory)
	if readError != nil {
		return false, 0, readError
	}
	census, censusError := TakeCensus(workspace, scope)
	if censusError != nil {
		return false, 0, censusError
	}
	if len(census.Files) == 0 || len(census.OursWithAssembly()) > 0 {
		return false, 0, nil
	}
	for _, exclusion := range census.Excluded {
		if _, ignored := IgnoredKindOf(exclusion.Reason); !ignored {
			return false, 0, nil
		}
	}
	return true, len(census.Excluded), nil
}

// reachesInto reports whether any of scope's entries could match a path at or below directory: its pattern begins
// with a wildcard, or its literal prefix, read from the settings file's directory, is directory, above it or below it.
func reachesInto(scope settings_file.IgnoreScope, directory string) bool {
	for _, entry := range scope.Entries {
		prefix := settings_file.LiteralPrefix(entry.Pattern)
		if prefix == "" {
			return true
		}
		literal := filepath.Join(scope.From, filepath.FromSlash(prefix))
		if within(directory, literal) || within(literal, directory) {
			return true
		}
	}
	return false
}

// within reports whether path is directory or below it.
func within(path string, directory string) bool {
	relative, relativeError := filepath.Rel(directory, path)
	return relativeError == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}
