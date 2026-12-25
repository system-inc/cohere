package main

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/format/formatted_extensions"
	"github.com/system-inc/cohere/internal/settings/settings_chain"
	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/typescript_submodule"
)

// What submit's cohere checks (#3ckdkby): enough to refuse in seconds what would waste an integration cycle, and
// no second gate, since the integrate job runs cohere over the whole merge on Shackler's warm cache.
//
// cohere checks the packages that hold a changed Go file, whole, the changed TypeScript files with their program's
// type-check, and every other changed file cohere formats, Markdown, JSON, YAML, CSS and GraphQL: a finding can land
// in a file the change never touched, as a declaration whose last use was deleted or a file whose name a renamed type
// no longer matches, and a package is the grain Go's findings are made at. A finding across packages stays the job's.

// submitChangedFiles are the files head changes against where it leaves origin's main, which submit fetched, as
// `git diff --name-only` names them, deleted ones among them.
func submitChangedFiles(worktree string, head string) ([]string, error) {
	base, baseError := gitOutput(worktree, "merge-base", "origin/"+submitBase, head)
	if baseError != nil {
		return nil, fmt.Errorf("reading where %s leaves origin's %s: %w", shortCommit(head), submitBase, baseError)
	}
	names, diffError := gitOutput(worktree, "diff", "--name-only", "--no-renames", base, head)
	if diffError != nil {
		return nil, fmt.Errorf("reading what %s changes: %w", shortCommit(head), diffError)
	}
	return strings.FieldsFunc(names, func(character rune) bool { return character == '\n' }), nil
}

// submitCohereTargets are what submit's cohere checks of changed, in order: the folder of each changed Go file, its
// package, `.` for the root's, and each changed file cohere's formatter formats; and the Swift files it leaves to the
// job, since checking one builds cohere-swift. A file the change deleted is left out, and so is one in a testdata
// folder or the compiler's submodule, which cohere never checks as ours, though a deleted Go file's package is still
// checked, since its siblings may have lost their last use. So is a file the root's Cohere.ts ignorePatterns leave
// out (submitIgnored): cohere checks a file named by itself whatever its ignores say (#wax4mdn), and the job's run
// over the whole tree never reads one, so naming it would refuse a change the job passes. A copied port's gaps
// inputs, kept as their bytes, were refused that way.
//
// What the formatter formats is asked of formatted_extensions, which a test holds equal to what its printers are
// registered for, so submit checks every kind the job's cohere does, TypeScript, JavaScript and Adamic's `.a` with
// Markdown, JSON, YAML, CSS and GraphQL, and a kind the formatter takes on is checked here the day it is. The formatter
// itself isn't asked, since linking it reran every test of steward's for each change to a printer. A list of submit's
// own held only the code: pull request #715 changed only README.md, submit said nothing of it was cohere's to check,
// and the integration refused it 33 seconds in, a queue cycle spent on `README.md:1:1 fix --fix would rewrite this
// file: format`.
func submitCohereTargets(root string, changed []string) ([]string, []string, error) {
	targets, swift := []string{}, []string{}
	ignored, ignoredError := submitIgnored(root)
	if ignoredError != nil {
		return nil, nil, ignoredError
	}
	for _, changedPath := range changed {
		if strings.HasPrefix(changedPath, typescript_submodule.Path+"/") ||
			slices.Contains(strings.Split(changedPath, "/"), "testdata") {
			continue
		}
		extension := filepath.Ext(changedPath)
		if extension != ".go" && ignored(changedPath) {
			continue
		}
		if extension == ".go" {
			if directory := path.Dir(changedPath); submitIsDirectory(root, directory) &&
				!slices.Contains(targets, directory) {
				targets = append(targets, directory)
			}
			continue
		}
		// A file the change deletes has nothing to check.
		if _, statError := os.Lstat(filepath.Join(root, filepath.FromSlash(changedPath))); statError != nil {
			continue
		}
		switch {
		case extension == ".swift":
			swift = append(swift, changedPath)
		case formatted_extensions.Holds(changedPath):
			targets = append(targets, changedPath)
		}
	}
	slices.Sort(targets)
	return targets, swift, nil
}

// submitIgnored reports whether a path, relative to root, is one the ignorePatterns of the root's settings file leave
// out, as cohere's own walk asks it (settings_file.IgnoreScope). A configuration that can't be read leaves nothing out,
// so cohere reads every file and says what's wrong with it. One that extends a rule set is refused: steward installs no
// set, so it can't read that set's ignorePatterns, and cohere, which does, would read the file without complaint while
// submit checked files its ignores leave out (#fhsb5ay).
func submitIgnored(root string) (func(changedPath string) bool, error) {
	entries, entriesError := settings_chain.IgnoreEntriesOf(settings_file.PathIn(root), root)
	if errors.Is(entriesError, settings_chain.ErrorNoSetsInstalled) {
		return nil, fmt.Errorf("submit reads the ignorePatterns of %s itself, and steward installs no rule set: "+
			"%w", settings_file.PathIn(root), entriesError)
	}
	if entriesError != nil {
		return func(string) bool { return false }, nil
	}
	scope := settings_file.IgnoreScope{From: root, Entries: entries}
	return func(changedPath string) bool {
		_, matched := scope.Matching(filepath.Join(root, filepath.FromSlash(changedPath)), false)
		return matched
	}, nil
}

// submitIsDirectory reports whether directory, relative to root, is still a folder of the tree.
func submitIsDirectory(root string, directory string) bool {
	information, statError := os.Stat(filepath.Join(root, filepath.FromSlash(directory)))
	return statError == nil && information.IsDir()
}
