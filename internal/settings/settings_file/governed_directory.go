package settings_file

import (
	"os"
	"path"
	"path/filepath"

	"github.com/system-inc/cohere/internal/gitignore"
)

// GovernedDirectory is one directory WalkGoverned lists, as its visitor sees it: the directory, its entries, and what
// the walk's ignores say of each entry.
type GovernedDirectory struct {
	// Path is the directory, absolute, and Entries what it holds.
	Path    string
	Entries []os.DirEntry

	// walkRoot is the walk's directory, which ignorePatterns are relative to.
	walkRoot       string
	ignorePatterns []string

	// inRepository is Path as matcher keys it, relative to the repository and slash separated, and matcher git's
	// rules entered at Path, nil outside any repository.
	inRepository string
	matcher      *gitignore.Matcher
}

// IgnoredByPatterns reports whether the governing chain's ignorePatterns match the file name in the directory.
func (listed GovernedDirectory) IgnoredByPatterns(name string) bool {
	return listed.ignoredByPatterns(filepath.Join(listed.Path, name), false)
}

// IgnoredByGit reports whether git's rules, as the repository's `.gitignore` files, its exclude file and its index
// decide, leave the entry name in the directory out. Nothing is, outside any repository.
func (listed GovernedDirectory) IgnoredByGit(name string, isDirectory bool) bool {
	if listed.matcher == nil {
		return false
	}
	ignored, _ := listed.matcher.Ignored(path.Join(listed.inRepository, name), isDirectory)
	return ignored
}

// ignoredByPatterns reports whether the ignorePatterns leave candidate, absolute, out: a directory only by a pattern
// that takes the whole of it, and a file by any.
func (listed GovernedDirectory) ignoredByPatterns(candidate string, isDirectory bool) bool {
	relative, relativeError := filepath.Rel(listed.walkRoot, candidate)
	if relativeError != nil {
		return false
	}
	relative = filepath.ToSlash(relative)
	if isDirectory {
		for _, pattern := range listed.ignorePatterns {
			if TakesWholeDirectory(pattern) && Match(pattern, relative) {
				return true
			}
		}
		return false
	}
	return MatchAny(listed.ignorePatterns, relative)
}
