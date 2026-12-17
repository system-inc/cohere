package main

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
	"github.com/system-inc/cohere/internal/format/native"
	"github.com/system-inc/cohere/internal/settings/settings_chain"
	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/typescript_submodule"
)

// What submit checks (#3ckdkby, Kirk, with the Go Square's two cures): enough to refuse in seconds what would waste an
// integration cycle, and no second gate, since the integrate job runs every package and the full self-check on
// Shackler's warm cache.
//
// cohere checks the packages that hold a changed Go file, whole, the changed TypeScript files with their program's
// type-check, and every other changed file cohere formats, Markdown, JSON, YAML, CSS and GraphQL: a finding can land
// in a file the change never touched, as a declaration whose last use was deleted or a file whose name a renamed type
// no longer matches, and a package is the grain Go's findings are made at. A finding across packages stays the job's.
//
// The tests are every package of the module but the ones left to the job, and Go's test cache, which knows each test's
// imports and every file it reads, reruns only what the change moved. A reach of our own by imports would miss a test
// that reads another package's file by path, a golden file or the changelog, and is ours to get wrong.

// submitLightReaders are the whole-tree readers submit runs, each seconds on a warm cache: the guards a change most
// often trips, the source guards, the size guard and the environment variables' guard, and the formatter's estree and
// native, gated readers whose gates submit opens (submitTestsEnvironment), so their tree tests, the formatter's proofs
// over every TypeScript fixture, run too and a change to the formatter is checked before it queues. Every other
// whole-tree reader is left to the job (submitLeftToTheJob).
var submitLightReaders = []string{
	"internal/testing/guard",
	"internal/testing/guard/file_size",
	"internal/testing/guard/environment_variables",
	"internal/format/estree",
	"internal/format/native",
}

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

// submitLeftToTheJob is what submit leaves of the module's packages to the integrate job, by pattern: the fast tier's
// integrate-only packages, and every whole-tree reader but submitLightReaders.
func submitLeftToTheJob() []string {
	left := []string{}
	for _, entry := range integrateJobOnly {
		left = append(left, entry.pattern)
	}
	for _, reader := range whole_tree_readers.Readers {
		if !slices.Contains(submitLightReaders, reader.Directory) {
			left = append(left, "./"+reader.Directory)
		}
	}
	return left
}

// submitTestsEnvironment is the environment submit's tests run in: base, the fast tier's variable, and the gate of
// each of submitLightReaders that is gated (whole_tree_readers.Reader.Gate) at 1, in the list's order, so those
// readers' tree tests run in submit as the comment on submitLightReaders says. Go's own key then holds every
// directory their walks list in submit's tree, so they rerun there on most changes, seconds each. A gate is read only
// by its own package's tests (tree_gate.SkipUnlessOpen), so opening it moves no other package's key, and every other
// reader's gate stays shut, since submit leaves that reader to the job.
func submitTestsEnvironment(base []string) []string {
	environment := append(slices.Clone(base), fastTierVariable+"=1")
	for _, directory := range submitLightReaders {
		for _, reader := range whole_tree_readers.Readers {
			if reader.Directory == directory && reader.Gate != "" {
				environment = append(environment, reader.Gate+"=1")
			}
		}
	}
	return environment
}

// submitTested splits the module's packages into what submit tests and what it leaves to the job, each in order.
func submitTested(packages []string) ([]string, []string) {
	left := submitLeftToTheJob()
	tested, leftOut := []string{}, []string{}
	for _, pattern := range packages {
		if slices.Contains(left, pattern) {
			leftOut = append(leftOut, pattern)
			continue
		}
		tested = append(tested, pattern)
	}
	slices.Sort(tested)
	slices.Sort(leftOut)
	return tested, leftOut
}

// submitCohereTargets are what submit's cohere checks of changed, in order: the folder of each changed Go file, its
// package, `.` for the root's, and each changed file the house formatter formats; and the Swift files it leaves to the
// job, since checking one builds cohere-swift. A file the change deleted is left out, and so is one in a testdata
// folder or the compiler's submodule, which cohere never checks as ours, though a deleted Go file's package is still
// checked, since its siblings may have lost their last use. So is a file the root's Cohere.ts ignorePatterns leave
// out (submitIgnored): cohere checks a file named by itself whatever its ignores say (#wax4mdn), and the job's run
// over the whole tree never reads one, so naming it would refuse a change the job passes. A copied port's gaps
// inputs, kept as their bytes, were refused that way.
//
// What the formatter formats is asked of it (native.Formatter.Handles), the question cohere's own format walk keeps a
// file by, so submit checks every kind the job's cohere does, TypeScript, JavaScript and Adamic's `.a` with Markdown,
// JSON, YAML, CSS and GraphQL, and a kind the formatter takes on is checked here the day it is. A list of submit's own
// held only the code: pull request #715 changed only README.md, submit said nothing of it was cohere's to check, and
// the integration refused it 33 seconds in, a queue cycle spent on `README.md:1:1 fix --fix would rewrite this file:
// format`.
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
		case native.Formatter{}.Handles(changedPath):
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
