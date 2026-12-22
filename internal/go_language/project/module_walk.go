package project

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/gitignore"
	"github.com/system-inc/cohere/internal/settings/settings_file"
)

// moduleWalk is one module as TakeCensus walked it, with what judges a file below it: the directories that are
// repositories of their own, the ignore files of the repository holding it, and the settings' ignore entries. The walk
// judges each file it counts by it, and the census keeps it, so any other path, as a C header the walk passes over, is
// judged by the same matchers (Census.LeftOut).
type moduleWalk struct {
	// directory is the module's as the workspace names it, and walked the one it resolves to, which the walk entered.
	directory string
	walked    string

	// repositoryRoot is the root of the repository walked lies in and scopes its matchers, "" and nil in no repository.
	repositoryRoot string
	scopes         *repositoryScopes

	// ownRepositories are the directories below walked that are repositories of their own, whose files are left out
	// unjudged: the ignore files of ours never govern them.
	ownRepositories []string

	ignores settings_file.IgnoreScope
}

// leftOut is why a file is not ours: the reason, and what decided, the git rule or the settings' entry, for whoever
// names an Exclusion's source.
type leftOut struct {
	reason  string
	gitRule gitignore.Source
	entry   settings_file.IgnoreEntry
}

// judge is why the file at walkedPath, below walked, named visited as the workspace names it, is not ours, a leftOut
// with no reason when nothing leaves it out. It is false for a file in a directory the walk never entered, which
// nothing here judges.
func (walk *moduleWalk) judge(walkedPath string, visited string) (leftOut, bool, error) {
	if walk.inOwnRepository(walkedPath) {
		return leftOut{reason: InRepositoryOfItsOwn}, true, nil
	}
	if walk.scopes != nil {
		relative, relativeError := repositoryRelative(walk.repositoryRoot, walkedPath)
		if relativeError != nil {
			return leftOut{}, false, relativeError
		}
		scope, entered := walk.scopes.entered[parentOf(relative)]
		if !entered {
			return leftOut{}, false, nil
		}
		if ignored, source := scope.Ignored(relative, false); ignored {
			return leftOut{reason: IgnoredByGit, gitRule: source}, true, nil
		}
	}
	if entry, ignored := walk.ignores.Matching(visited, false); ignored {
		return leftOut{reason: IgnoredReason(entry.Kind), entry: entry}, true, nil
	}
	return leftOut{}, true, nil
}

// inOwnRepository reports whether walkedPath is below one of the module's directories that is a repository of its own.
func (walk *moduleWalk) inOwnRepository(walkedPath string) bool {
	return slices.ContainsFunc(walk.ownRepositories, func(repository string) bool {
		return strings.HasPrefix(walkedPath, repository+string(filepath.Separator))
	})
}
