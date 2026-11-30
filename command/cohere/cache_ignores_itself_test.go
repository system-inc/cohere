package main

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/cache_directory"
	"github.com/system-inc/cohere/internal/gitignore"
	"github.com/system-inc/cohere/internal/testing/git_index_testing"
)

// gitInRepository runs git in repository with git's global and system configuration read from nowhere, so no
// person's excludes file decides what the test sees, and returns its output.
func gitInRepository(test *testing.T, repository string, arguments ...string) string {
	test.Helper()
	command := exec.Command("git", arguments...)
	command.Dir = repository
	command.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
	output, runError := command.CombinedOutput()
	if runError != nil {
		test.Fatalf("git %s: %v\n%s", strings.Join(arguments, " "), runError, output)
	}
	return string(output)
}

// statusPaths is what `git status --porcelain --untracked-files=all` lists at root, decided without git, slash
// separated: every file below root its index does not track (gitignore.TrackedPaths) and git's ignore rules do not
// exclude, a directory they exclude taking everything in it (gitignore.Matcher, which decides as git does), in walk
// order; a repository of its own below root as git shows one, a submodule the index tracks by its path when its own
// status is not empty and an untracked one as its directory; and then, in the index's order, each tracked file that
// is gone, as `path (deleted)`, or holds other bytes than the blob its entry names, as `path (modified)`, the blob
// hashed as git hashes one (git_index_testing.BlobObject). A submodule's entry names a commit, which no fixture has,
// so a submodule is judged by its own status alone, as git judges one whose commit has not moved, and is deleted when
// its directory is gone. The index must name each file's blob (git_index_testing.Tracked).
func statusPaths(test *testing.T, root string) []string {
	test.Helper()
	tracked, trackedError := gitignore.TrackedPaths(root)
	if trackedError != nil {
		test.Fatalf("reading the index: %v", trackedError)
	}
	matcher, newError := gitignore.New(root)
	if newError != nil {
		test.Fatalf("reading the ignore rules: %v", newError)
	}
	untracked := []string{}
	walkError := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkError error) error {
		if walkError != nil || path == root {
			return walkError
		}
		relative, relativeError := filepath.Rel(root, path)
		if relativeError != nil {
			return relativeError
		}
		relative = filepath.ToSlash(relative)
		if entry.IsDir() && relative == ".git" {
			return filepath.SkipDir
		}
		if _, statError := os.Stat(filepath.Join(path, ".git")); entry.IsDir() && statError == nil {
			switch {
			case !slices.Contains(tracked, relative):
				untracked = append(untracked, relative+"/")
			case len(statusPaths(test, path)) > 0:
				untracked = append(untracked, relative)
			}
			return filepath.SkipDir
		}
		if slices.Contains(tracked, relative) {
			return nil
		}
		ignored, _, ignoredError := matcher.IgnoredPath(relative, entry.IsDir())
		switch {
		case ignoredError != nil:
			return ignoredError
		case ignored && entry.IsDir():
			return filepath.SkipDir
		case !ignored && !entry.IsDir():
			untracked = append(untracked, relative)
		}
		return nil
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
	return append(untracked, trackedChanges(test, root)...)
}

// trackedChanges is each entry of root's index whose file is gone, as `path (deleted)`, or holds other bytes than the
// blob the entry names, as `path (modified)`, in the index's order, and nothing for a root with no index.
func trackedChanges(test *testing.T, root string) []string {
	test.Helper()
	entries, readError := git_index_testing.ReadEntries(filepath.Join(root, ".git"))
	if errors.Is(readError, fs.ErrNotExist) {
		return nil
	}
	if readError != nil {
		test.Fatalf("reading the index's entries: %v", readError)
	}
	changes := []string{}
	for _, entry := range entries {
		path := filepath.Join(root, filepath.FromSlash(entry.Path))
		if entry.Mode == git_index_testing.GitlinkMode {
			if _, statError := os.Stat(path); errors.Is(statError, fs.ErrNotExist) {
				changes = append(changes, entry.Path+" (deleted)")
			}
			continue
		}
		if entry.Object == [len(entry.Object)]byte{} {
			test.Fatalf("the index names no blob for %s, so what it holds cannot be compared: write the index's "+
				"entries with git_index_testing.Tracked", entry.Path)
		}
		contents, contentsError := os.ReadFile(path)
		switch {
		case errors.Is(contentsError, fs.ErrNotExist):
			changes = append(changes, entry.Path+" (deleted)")
		case contentsError != nil:
			test.Fatal(contentsError)
		case git_index_testing.BlobObject(contents) != entry.Object:
			changes = append(changes, entry.Path+" (modified)")
		}
	}
	return changes
}

// A cold cache-on run in a repository whose rules say nothing of `.cache/` leaves git status as it found it (#6vhp0vd):
// the run that creates `.cache/cohere` writes an ignore file in it holding `*`, at a TypeScript root and at a Go root,
// whose child writes its own store there too. Each run is shown to have kept a cache, so the clean status is not a
// run that wrote nothing, and the control takes the ignore file away, where git shows the cache. The repository is an
// index tracking the fixture, written without git, and its status is read as git reads it (statusPaths). The run
// is in process; the Go root's cohere-go is a child, the built cohere.
func TestAColdRunLeavesNoUntrackedCache(test *testing.T) {
	test.Parallel()
	for _, fixture := range []struct {
		name  string
		files map[string]string
		// kept is a path under the cache directory the run must have written.
		kept string
	}{
		{
			name: "TypeScript",
			files: map[string]string{
				"tsconfig.json":       incrementalFixtureConfiguration,
				"CohereSettings.json": "{ \"rules\": {} }\n",
				"index.ts":            "export const value = 1;\n",
			},
			kept: "findings.gob",
		},
		{
			name: "Go",
			files: map[string]string{
				goModuleMarker:   "module example.com/cached\n\ngo 1.27\n",
				"alpha/alpha.go": "// Package alpha is one.\npackage alpha\n\n// Size is one.\nconst Size = 1\n",
			},
			kept: "go",
		},
	} {
		test.Run(fixture.name, func(test *testing.T) {
			test.Parallel()
			root := test.TempDir()
			writeTree(test, root, fixture.files)
			// `git add --all` of the fixture.
			entries, trackedError := git_index_testing.Tracked(root, slices.Collect(maps.Keys(fixture.files))...)
			if trackedError != nil {
				test.Fatal(trackedError)
			}
			if writeError := git_index_testing.WriteEntries(
				filepath.Join(root, ".git"),
				entries...,
			); writeError != nil {
				test.Fatalf("writing the index: %v", writeError)
			}
			// A Go root's run starts cohere-go, which is the built cohere.
			run := inProcessRun{}
			if _, isGo := fixture.files[goModuleMarker]; isGo {
				run.children = buildCohere(test)
			}
			// The child mark is emptied, since a front door that inherited it would refuse to start cohere-go. The
			// fixtures' JSON is not in the house format, and formatting is not this test's subject.
			output, exitCode := runInProcessAs(test, run, root, []string{goChildVariable + "="},
				verboseArguments([]string{"--no-fix", "--no-format"})...)
			if exitCode != 0 {
				test.Fatalf("exit %d from a clean fixture:\n%s", exitCode, output)
			}
			if _, statError := os.Stat(filepath.Join(cache_directory.For(root, "."), fixture.kept)); statError != nil {
				test.Fatalf("the run kept no %s in its cache, so a clean status proves nothing (%v):\n%s",
					fixture.kept, statError, output)
			}
			if untracked := statusPaths(test, root); len(untracked) > 0 {
				test.Errorf("a cold run left git status dirty:\n%s\n--- the run\n%s", strings.Join(untracked, "\n"),
					output)
			}
			if strings.Contains(output, "does not ignore .cache/") {
				test.Errorf("a cache that ignores itself was said to be tracked:\n%s", output)
			}

			if removeError := os.Remove(
				filepath.Join(cache_directory.For(root, "."), ".gitignore"),
			); removeError != nil {
				test.Fatal(removeError)
			}
			if untracked := statusPaths(test, root); !slices.ContainsFunc(untracked, func(path string) bool {
				return strings.HasPrefix(path, ".cache/")
			}) {
				test.Errorf(
					"without the ignore file git does not show the cache, so the test proves nothing:\n%s",
					strings.Join(untracked, "\n"),
				)
			}
		})
	}
}
