package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/system-inc/cohere/internal/gitignore"
)

// A whole tree reader that reads the repository (#tbhxvrw): load's census matches the tree as a run does, through
// internal/gitignore, which reads the laid worktree's git directory as well as its ignore files. The proof vouches
// exactly what gitignore reads there, and refuses every other read of it, `HEAD`, refs or objects among them, since
// those answer from what no part of the key holds:
//
//   - the `.git` marker at the tree's root, by Lstat and by Stat (gitignore.RepositoryOf, gitignore.New), and an open
//     of it when it is a worktree's `gitdir:` file, which gitignore reads to find the git directory it names;
//   - that git directory itself, by stat, the target of the `gitdir:` line;
//   - `<git directory>/commondir`, which names the directory a worktree shares with its main checkout;
//   - `<git directory>/index`, the tracked paths, vouched by the condition a skip is decided under: a laid tree that
//     is its `HEAD` alone, whose index tracks exactly `HEAD`'s paths, which the names part keys;
//   - `<common directory>/config`, read for the object format, and `<common directory>/info/exclude`, an ignore file
//     of the repository's own, each keyed by its content (wholeTreeKey), absent or not.
//
// Each path comes from gitignore's own resolution (gitignore.IndexFile, gitignore.ExcludeFileOf), so the list can't
// drift from what gitignore reads.

// wholeTreeRepository is the repository of a laid tree as gitignore reads it: the `.git` marker and whether it is a
// worktree's file, the git directory and the common directory it resolves to, and the sha256 of the common directory's
// config and info/exclude, `absent` for one the repository lacks.
type wholeTreeRepository struct {
	marker          string
	markerIsFile    bool
	gitDirectory    string
	commonDirectory string
	configuration   string
	exclude         string
}

// readWholeTreeRepository is the repository of the tree at root as gitignore reads it, or why it has none a key could
// hold: a root with no `.git`, or a config or info/exclude that can't be read.
func readWholeTreeRepository(root string) (*wholeTreeRepository, error) {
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
	for _, part := range []struct {
		path   string
		digest *string
	}{
		{filepath.Join(repository.commonDirectory, "config"), &repository.configuration},
		{excludePath, &repository.exclude},
	} {
		contents, readError := os.ReadFile(part.path)
		switch {
		case errors.Is(readError, fs.ErrNotExist):
			*part.digest = "absent"
		case readError != nil:
			return nil, fmt.Errorf("the tree's repository: %w", readError)
		default:
			hash := sha256.Sum256(contents)
			*part.digest = hex.EncodeToString(hash[:])
		}
	}
	return repository, nil
}

// read is whether absolute lies in repository, at its `.git` marker or below its git or common directory, and if so
// why a reader that reads the repository may not read it, a stat when stat is set and else an open, empty when it may
// (the list above). A path outside the repository is no read of it, and a nil repository holds none.
func (repository *wholeTreeRepository) read(absolute string, stat bool) (string, bool) {
	if repository == nil {
		return "", false
	}
	resolved := resolvedPath(absolute)
	is := func(path string) bool { return resolved == resolvedPath(path) }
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
	case !withinDirectory(absolute, repository.marker) && !withinDirectory(absolute, repository.gitDirectory) &&
		!withinDirectory(absolute, repository.commonDirectory):
		return "", false
	}
	return "a read of the repository gitignore never makes, which no part of the key holds", true
}
