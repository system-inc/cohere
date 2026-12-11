package driver

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/system-inc/cohere/internal/format/format_files"
	"github.com/system-inc/cohere/internal/gitignore"
	"github.com/system-inc/cohere/internal/settings/settings_file"
)

// countSwiftUnderTestdata is how many `.swift` files sit below a directory named testdata under root, after the
// ignore rules of the repository root is in and the root's ignorePatterns, the list discovery's census reads, so a
// file the project calls not its own (a vendored submodule's fixtures) is never counted: the files discovery never
// enters, so its census does not count them and
// no engine, cohere-swift included, checks them. It is taken only where a run refuses for want of a Swift engine, to
// say what the census's count leaves out, and never on a normal run.
//
// A directory holding its own `.git` is a repository of its own and is not entered, as in discovery's walk, and the
// directories no walk of the tree's enters (neverDescended) are skipped, testdata itself being the one this walk is
// for.
func countSwiftUnderTestdata(root string, ignorePatterns []string) (int, error) {
	repository := gitignore.RepositoryOf(root)
	if repository == "" {
		repository = root
	}
	scope, newIgnoreScopeError := newIgnoreScope(repository)
	if newIgnoreScopeError != nil {
		return 0, newIgnoreScopeError
	}
	// Ignored: repository is root or a directory above it, both absolute, and Rel fails only between paths with no
	// relative way from one to the other.
	prefix, _ := filepath.Rel(repository, root)
	if prefix = filepath.ToSlash(prefix); prefix != "." {
		var enterError error
		if scope, enterError = scope.Enter(prefix); enterError != nil {
			return 0, enterError
		}
	}
	return countSwiftIn(root, ".", ".", scope, ignorePatterns, false)
}

// countSwiftIn counts the `.swift` files below directory, relative to root, that lie under a testdata directory.
// inRepository is directory relative to the repository the scope answers for, ignorePatterns the root's, matched
// against a file's path relative to root, and withinTestdata is whether directory is already below one, so its Swift
// files are the ones counted.
func countSwiftIn(
	root string,
	directory string,
	inRepository string,
	scope ignoreScope,
	ignorePatterns []string,
	withinTestdata bool,
) (int, error) {
	entries, readDirectoryError := os.ReadDir(filepath.Join(root, directory))
	if readDirectoryError != nil {
		return 0, fmt.Errorf("reading %s: %w", filepath.Join(root, directory), readDirectoryError)
	}
	total := 0
	for _, entry := range entries {
		childInRepository := path.Join(inRepository, entry.Name())
		if inRepository == "." {
			childInRepository = entry.Name()
		}
		if !entry.IsDir() {
			if withinTestdata && strings.HasSuffix(entry.Name(), ".swift") &&
				!scope.Ignored(childInRepository, false) &&
				!settings_file.MatchAny(ignorePatterns, path.Join(directory, entry.Name())) {
				total++
			}
			continue
		}
		// A directory holding its own `.git` is a repository of its own, a submodule as often as not, whose ignore
		// rules the scope cannot enter: it is stepped past before entering, as discovery's walk steps past it.
		if entry.Name() == ".git" || (neverDescended[entry.Name()] && entry.Name() != "testdata") ||
			scope.Ignored(childInRepository, true) ||
			format_files.HasOwnRepository(filepath.Join(root, directory, entry.Name())) {
			continue
		}
		entered, enterError := scope.Enter(childInRepository)
		if enterError != nil {
			return 0, enterError
		}
		counted, countError := countSwiftIn(
			root,
			path.Join(directory, entry.Name()),
			childInRepository,
			entered,
			ignorePatterns,
			withinTestdata || entry.Name() == "testdata",
		)
		if countError != nil {
			return 0, countError
		}
		total += counted
	}
	return total, nil
}
