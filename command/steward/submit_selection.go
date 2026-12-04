package main

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/typescript_language/source_name"
	"github.com/system-inc/cohere/internal/typescript_submodule"
)

// What submit checks (#3ckdkby, Kirk, with the Go Square's two cures): enough to refuse in seconds what would waste an
// integration cycle, and no second gate, since the integrate job runs every package and the full self-check on
// Shackler's warm cache.
//
// cohere checks the packages that hold a changed Go file, whole, and the changed TypeScript files with their program's
// type-check: a finding can land in a file the change never touched, as a declaration whose last use was deleted or a
// file whose name a renamed type no longer matches, and a package is the grain Go's findings are made at. A finding
// across packages stays the job's.
//
// The tests are every package of the module but the ones left to the job, and Go's test cache, which knows each test's
// imports and every file it reads, reruns only what the change moved. A reach of our own by imports would miss a test
// that reads another package's file by path, a golden file or the changelog, and is ours to get wrong.

// submitLightReaders are the whole-tree readers submit runs, each seconds on a warm cache and each the guard a change
// most often trips: the source guards, the size guard and the environment variables' guard. Every other whole-tree
// reader is left to the job (submitLeftToTheJob).
var submitLightReaders = []string{
	"internal/testing/guard",
	"internal/testing/guard/file_size",
	"internal/testing/guard/environment_variables",
}

// submitCohereExtensions are the files submit's cohere checks on the head, by the extension each is treated as
// (source_name.TreatedAs, so Adamic's `.a` is TypeScript's): Go, by its package, and TypeScript, which cohere checks in
// seconds on a warm cache. A Swift file is said as left to the job, since checking it builds cohere-swift.
var submitCohereExtensions = []string{".go", ".ts", ".tsx", ".mts", ".cts", ".js", ".jsx", ".mjs", ".cjs"}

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
	for _, reader := range wholeTreeReaders {
		if !slices.Contains(submitLightReaders, reader.directory) {
			left = append(left, "./"+reader.directory)
		}
	}
	return left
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
// package, `.` for the root's, and each changed TypeScript file; and the Swift files it leaves to the job. A file the
// change deleted is left out, and so is one in a testdata folder or the compiler's submodule, which cohere never checks
// as ours, though a deleted Go file's package is still checked, since its siblings may have lost their last use.
func submitCohereTargets(root string, changed []string) ([]string, []string) {
	targets, swift := []string{}, []string{}
	for _, changedPath := range changed {
		if strings.HasPrefix(changedPath, typescript_submodule.Path+"/") ||
			slices.Contains(strings.Split(changedPath, "/"), "testdata") {
			continue
		}
		extension := filepath.Ext(source_name.TreatedAs(changedPath))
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
		case slices.Contains(submitCohereExtensions, extension):
			targets = append(targets, changedPath)
		}
	}
	slices.Sort(targets)
	return targets, swift
}

// submitIsDirectory reports whether directory, relative to root, is still a folder of the tree.
func submitIsDirectory(root string, directory string) bool {
	information, statError := os.Stat(filepath.Join(root, filepath.FromSlash(directory)))
	return statError == nil && information.IsDir()
}
