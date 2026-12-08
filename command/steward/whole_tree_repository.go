package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/system-inc/cohere/internal/git_tree"
	"github.com/system-inc/cohere/internal/gitignore"
)

// A whole tree reader that reads the repository (#tbhxvrw): load's census matches the tree as a run does, through
// internal/gitignore, which reads the copied worktree's git directory as well as its ignore files. The proof vouches
// exactly what gitignore reads there, and refuses every other read of it, `HEAD`, refs or objects among them, since
// those answer from what no part of the key holds:
//
//   - the `.git` marker at the tree's root, by Lstat and by Stat (gitignore.RepositoryOf, gitignore.New), and an open
//     of it when it is a worktree's `gitdir:` file, which gitignore reads to find the git directory it names;
//   - that git directory itself, by stat, the target of the `gitdir:` line;
//   - `<git directory>/commondir`, which names the directory a worktree shares with its main checkout;
//   - `<git directory>/index`, the tracked paths, vouched only when gitignore reads it whole and it tracks exactly the
//     paths of `HEAD`'s tree, which the names part keys (readWholeTreeRepository). A clean status alone says the
//     second and not the first: gitignore falls back to the ignore files without a word on an index it can't read, a
//     split or a sparse one, which would move what the census calls tracked under the same key;
//   - `<common directory>/config`, of which gitignore reads the object format alone, keyed by that value
//     (gitignore.ObjectFormat), so a remote or a worktree setting moves no key;
//   - `<common directory>/info/exclude`, an ignore file of the repository's own, keyed by its content, absent or not
//     (wholeTreeKey).
//
// Each path comes from gitignore's own resolution (gitignore.IndexFile, gitignore.ExcludeFileOf), so the list can't
// drift from what gitignore reads.

// wholeTreeRepository is the repository of a copied tree as gitignore reads it: the `.git` marker and whether it is a
// worktree's file, the git directory and the common directory it resolves to, the object format its config names as
// gitignore reads it (gitignore.ObjectFormat), and the sha256 of its info/exclude, `absent` when it has none.
type wholeTreeRepository struct {
	marker          string
	markerIsFile    bool
	gitDirectory    string
	commonDirectory string
	objectFormat    string
	exclude         string
}

// readWholeTreeRepository is the repository of the tree at root, whose `HEAD` listing is, as gitignore reads it, or why
// it has none a key could hold: a root with no `.git`, a config or info/exclude that can't be read, an index gitignore
// can't read, split or sparse among them, or one whose tracked paths are not listing's.
func readWholeTreeRepository(root string, listing *treeListing) (*wholeTreeRepository, error) {
	marker := filepath.Join(root, ".git")
	information, statError := os.Stat(marker)
	if statError != nil {
		return nil, fmt.Errorf("the tree's repository: %w", statError)
	}
	excludePath, _ := gitignore.ExcludeFileOf(marker, information.IsDir())
	if excludePath == "" {
		return nil, fmt.Errorf("the tree's `.git` at %s names no git directory gitignore can read", marker)
	}
	repository := &wholeTreeRepository{marker: marker, markerIsFile: !information.IsDir(),
		gitDirectory:    filepath.Dir(gitignore.IndexFile(marker, information.IsDir())),
		commonDirectory: filepath.Dir(filepath.Dir(excludePath))}
	objectFormat, formatError := gitignore.ObjectFormat(repository.gitDirectory)
	if formatError != nil {
		return nil, fmt.Errorf("the tree's repository: %w", formatError)
	}
	repository.objectFormat = objectFormat
	// The index as gitignore reads it, never through a fallback: an index it can't read leaves the census deciding by
	// ignore files alone, which no part of the key would say.
	tracked, trackedError := gitignore.TrackedPaths(root)
	if trackedError != nil {
		return nil, fmt.Errorf("the tree's index isn't one gitignore reads whole: %w", trackedError)
	}
	if difference := trackedDifference(tracked, listing); difference != "" {
		return nil, fmt.Errorf("the tree's index doesn't track exactly its `HEAD`'s paths: %s", difference)
	}
	contents, readError := os.ReadFile(excludePath)
	switch {
	case errors.Is(readError, fs.ErrNotExist):
		repository.exclude = "absent"
	case readError != nil:
		return nil, fmt.Errorf("the tree's repository: %w", readError)
	default:
		hash := sha256.Sum256(contents)
		repository.exclude = hex.EncodeToString(hash[:])
	}
	return repository, nil
}

// trackedDifference is the first path tracked, the index's sorted by bytes, holds and listing's tree doesn't, or the
// tree holds and tracked doesn't, said with which, empty when they are the same paths. The tree's directories are no
// index entry, and a gitlink is one in both.
func trackedDifference(tracked []string, listing *treeListing) string {
	listed := []string{}
	for _, entryPath := range slices.Sorted(maps.Keys(listing.objects)) {
		// The commit itself, which listing keeps under the empty path, is no path of the tree.
		if entryPath != "" && listing.modes[entryPath] != git_tree.ModeTree {
			listed = append(listed, entryPath)
		}
	}
	for index := range max(len(tracked), len(listed)) {
		switch {
		case index >= len(listed):
			return tracked[index] + " is tracked and not in the tree"
		case index >= len(tracked):
			return listed[index] + " is in the tree and not tracked"
		case tracked[index] < listed[index]:
			return tracked[index] + " is tracked and not in the tree"
		case tracked[index] > listed[index]:
			return listed[index] + " is in the tree and not tracked"
		}
	}
	return ""
}

// read is whether absolute lies in repository, at its `.git` marker or below its git or common directory, and if so
// why a reader that reads the repository may not read it, a stat when stat is set and else an open, empty when it may
// (the list above). A path outside the repository is no read of it, and a nil repository holds none. Each path is
// resolved by paths, the proof's memo (pathResolutions), so the marker and the directories resolve once a log.
func (repository *wholeTreeRepository) read(paths *pathResolutions, absolute string, stat bool) (string, bool) {
	if repository == nil {
		return "", false
	}
	resolved := paths.resolved(absolute)
	is := func(path string) bool { return resolved == paths.resolved(path) }
	switch {
	case is(repository.marker):
		// An open of a `.git` directory would list it, refs and objects among its names; only a `gitdir:` file's.
		if stat || repository.markerIsFile {
			return "", true
		}
	case is(repository.gitDirectory):
		if stat {
			return "", true
		}
	case is(filepath.Join(repository.gitDirectory, "commondir")), is(filepath.Join(repository.gitDirectory, "index")),
		is(filepath.Join(repository.commonDirectory, "config")),
		is(filepath.Join(repository.commonDirectory, "info", "exclude")):
		return "", true
	case !paths.within(absolute, repository.marker) && !paths.within(absolute, repository.gitDirectory) &&
		!paths.within(absolute, repository.commonDirectory):
		return "", false
	}
	return "a read of the repository gitignore never makes, which no part of the key holds", true
}
