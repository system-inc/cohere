package settings_file

import (
	"path/filepath"
	"strings"
)

// IgnoreScope is one settings file's ignore entries and the directory their patterns are relative to, the
// settings file's own. It is the one place a path is asked whether the project's `ignorePatterns` leave it out, so
// every walk that writes or reports a file asks the same question the same way: the format walk's ignorePatterns
// layer (internal/format/format_files) and cohere-go's census (internal/go_language/project), which once never asked
// it, so a fix rewrote vendored files an entry left out (#en9z6vh).
type IgnoreScope struct {
	// File is the settings file the entries were read from, absolute, empty for a scope no file wrote.
	File string

	// From is the directory every pattern is relative to, absolute.
	From string

	// Entries are the file's ignorePatterns, its chain's first, each with its kind and reason.
	Entries []IgnoreEntry
}

// Matching is the first entry whose pattern matches path, an absolute path read relative to From, and whether one
// did. A path outside From matches none. A directory matches only an entry that takes everything below it, `name/**`
// or `**`, since a pattern matches files and one matching a directory's name says nothing of its contents.
func (scope IgnoreScope) Matching(path string, directory bool) (IgnoreEntry, bool) {
	if len(scope.Entries) == 0 {
		return IgnoreEntry{}, false
	}
	relative, relativeError := filepath.Rel(scope.From, path)
	if relativeError != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return IgnoreEntry{}, false
	}
	relative = filepath.ToSlash(relative)
	for _, entry := range scope.Entries {
		if directory && !TakesWholeDirectory(entry.Pattern) {
			continue
		}
		if Match(entry.Pattern, relative) {
			return entry, true
		}
	}
	return IgnoreEntry{}, false
}
