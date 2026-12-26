package settings_file

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/system-inc/cohere/internal/disk_reads"
	"github.com/system-inc/cohere/internal/gitignore"
)

// governedWalkSkips are the directory names WalkGoverned never enters beside the ones whose name begins with a dot:
// the rest of the ones no walk of cohere's enters (format_files.NeverEntered, which imports this package, so the names
// are repeated here), and Go's fixtures.
var governedWalkSkips = map[string]bool{"node_modules": true, "testdata": true}

// GovernedWalk is what WalkGoverned found, and what it read to find it, for a run cache to declare: a file created or
// deleted in a directory it listed moves that listing, and an edit to an ignore file it read, or a `git add -f` the
// index records, changes what it may enter.
type GovernedWalk struct {
	// Found is whether the walk's visitor answered true for some directory.
	Found bool

	// Directories is every directory the walk listed, absolute.
	Directories []string

	// IgnoreFiles is each `.gitignore` of a directory it entered, the repository's exclude file and its index, each as
	// the walk found it.
	IgnoreFiles []gitignore.LookedFor

	// Index is the repository's index the walk read whole, IndexRoot the repository's root and IndexScope the walk's
	// directory relative to it, slash separated, "" for the root. Index is "" when the walk read none.
	Index      string
	IndexRoot  string
	IndexScope string
}

// WalkGoverned lists directory, a settings file's, and every folder below it the same file governs and the run reads,
// nearest first, handing visit each one, and stops at the first visit answers true for (#r1wsj43). ignorePatterns are
// the governing chain's, relative to directory.
//
// It is the walk discovery makes, with the same meaning: a directory git's rules leave out, as the repository's
// `.gitignore` files, its exclude file and its index decide, is never entered, nor one a whole-directory ignorePattern
// matches. Nor does it enter a nested repository, which its own settings govern, a folder holding a settings file of
// its own, a directory no walk of cohere's enters, or one whose name begins with a dot.
func WalkGoverned(
	directory string,
	ignorePatterns []string,
	visit func(listed GovernedDirectory) bool,
) (GovernedWalk, error) {
	var walk GovernedWalk
	cleanDirectory := filepath.Clean(directory)
	repository := gitignore.RepositoryOf(cleanDirectory)
	reads := disk_reads.New()
	var matcher *gitignore.Matcher
	if repository != "" {
		repositoryMatcher, newError := gitignore.NewThrough(reads, repository)
		if newError != nil {
			return walk, newError
		}
		prefix, prefixError := filepath.Rel(repository, cleanDirectory)
		if prefixError != nil {
			return walk, prefixError
		}
		walk.IndexScope = filepath.ToSlash(prefix)
		if walk.IndexScope == "." {
			walk.IndexScope = ""
		}
		entered, enterError := repositoryMatcher.Enter(walk.IndexScope)
		if enterError != nil {
			return walk, enterError
		}
		matcher = entered
		for walking := cleanDirectory; isWithin(walking, repository); walking = filepath.Dir(walking) {
			walk.IgnoreFiles = gitignore.AppendLookedFor(walk.IgnoreFiles, reads,
				filepath.Join(walking, gitignore.IgnoreFileName))
			if walking == repository {
				break
			}
		}
		marker := filepath.Join(repository, ".git")
		if information, statError := os.Stat(marker); statError == nil {
			if excludePath, _ := gitignore.ExcludeFileOf(marker, information.IsDir()); excludePath != "" {
				walk.IgnoreFiles = gitignore.AppendLookedFor(walk.IgnoreFiles, reads, excludePath)
			}
		}
		if repositoryMatcher.IndexFile() != "" {
			walk.IgnoreFiles = gitignore.AppendLookedFor(walk.IgnoreFiles, reads,
				repositoryMatcher.IndexFile())
			if repositoryMatcher.IndexFallback() == nil {
				walk.Index, walk.IndexRoot = repositoryMatcher.IndexFile(), repositoryMatcher.Root()
			}
		}
	}
	pending := []GovernedDirectory{{
		Path:           cleanDirectory,
		walkRoot:       cleanDirectory,
		ignorePatterns: ignorePatterns,
		inRepository:   walk.IndexScope,
		matcher:        matcher,
	}}
	for len(pending) > 0 {
		current := pending[0]
		pending = pending[1:]
		entries, readDirectoryError := os.ReadDir(current.Path)
		if readDirectoryError != nil {
			return walk, fmt.Errorf("reading %s: %w", current.Path, readDirectoryError)
		}
		walk.Directories = append(walk.Directories, current.Path)
		current.Entries = entries
		if visit(current) {
			walk.Found = true
			return walk, nil
		}
		for _, entry := range entries {
			if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") || governedWalkSkips[entry.Name()] {
				continue
			}
			child := filepath.Join(current.Path, entry.Name())
			if IsRepositoryRoot(child) || isRegularFile(PathIn(child)) || current.ignoredByPatterns(child, true) {
				continue
			}
			childInRepository := path.Join(current.inRepository, entry.Name())
			childMatcher := current.matcher
			if current.matcher != nil {
				if ignored, _ := current.matcher.Ignored(childInRepository, true); ignored {
					continue
				}
				entered, enterError := current.matcher.Enter(childInRepository)
				if enterError != nil {
					return walk, enterError
				}
				childMatcher = entered
				walk.IgnoreFiles = gitignore.AppendLookedFor(walk.IgnoreFiles, reads,
					filepath.Join(child, gitignore.IgnoreFileName))
			}
			pending = append(pending, GovernedDirectory{
				Path:           child,
				walkRoot:       cleanDirectory,
				ignorePatterns: ignorePatterns,
				inRepository:   childInRepository,
				matcher:        childMatcher,
			})
		}
	}
	return walk, nil
}
