package driver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/cache_directory"
	"github.com/system-inc/cohere/internal/testing/git_index_testing"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// A run gives a library whose own rules say nothing of `.cache` its cache, and leaves both the library's git status
// and the root's as they were (#f6y78ws): the directory is made inside another repository's checkout, so the
// library's own status is the one that says whether it was left dirty, and the root sees the library as a submodule
// whose content changed when it was. A file in the cache is ignored with it, and the control takes the library's
// ignore file away, where both show it. Each status is read as git reads it, without git (statusPaths).
func TestALibrarysCacheLeavesBothRepositoriesClean(test *testing.T) {
	test.Parallel()
	root, library := libraryFixture(test)
	status := func(repository string) string {
		test.Helper()
		return strings.Join(statusPaths(test, repository), "\n")
	}
	if before := status(root) + status(library); before != "" {
		test.Fatalf("the fixture is not clean before the run:\n%s", before)
	}

	// The fixtures' JSON is not in the standard format, and formatting is not this test's subject.
	output, exitCode := runCohereInProcessWithEnvironment(test, root, nil, "--no-fix", "--no-format")
	if exitCode != 0 {
		test.Fatalf("exit %d from a clean fixture:\n%s", exitCode, output)
	}
	ignoreFile := filepath.Join(cache_directory.For(library, "."), ".gitignore")
	if contents, readError := os.ReadFile(ignoreFile); readError != nil ||
		string(contents) != cache_directory.IgnoreFileContents {
		test.Fatalf("the library got no cache ignoring itself: %q (%v)\n%s", contents, readError, output)
	}
	for _, repository := range []string{library, root} {
		if after := status(repository); after != "" {
			test.Errorf("the run left %s dirty:\n%s\n--- the run\n%s", repository, after, output)
		}
	}

	// A file in the cache, as the library's format record is written there by a check that formats. Ignored with it,
	// and without the ignore file what the control shows, since git never shows an empty directory.
	if writeError := os.WriteFile(
		filepath.Join(cache_directory.For(library, "."), "format.gob"),
		[]byte("a record"),
		0o644,
	); writeError != nil {
		test.Fatal(writeError)
	}
	for _, repository := range []string{library, root} {
		if after := status(repository); after != "" {
			test.Errorf("a file in the library's cache left %s dirty:\n%s", repository, after)
		}
	}
	if removeError := os.Remove(ignoreFile); removeError != nil {
		test.Fatal(removeError)
	}
	if after := status(library); !strings.Contains(after, ".cache/") {
		test.Errorf("without the ignore file the library's status does not show the cache, so it proves nothing:\n%s",
			after)
	}
	if after := status(root); !strings.Contains(after, "library") {
		test.Errorf("without the ignore file the root's status does not show the library, so it proves nothing:\n%s",
			after)
	}
}

// libraryFixture is a committed root holding a TypeScript project and a library as a committed submodule, both
// repositories clean, the library's own rules saying nothing of `.cache`. Each repository is its index, written
// without git (git_index_testing), each file's entry naming its blob, and the root's tracking the library as a
// submodule by its gitlink. It returns the root
// and the library.
func libraryFixture(test *testing.T) (string, string) {
	test.Helper()
	root := test.TempDir()
	library := filepath.Join(root, "library")
	writeTree(test, library, map[string]string{"Library.ts": "export const library = 1;\n"})
	libraryEntries, trackedError := git_index_testing.Tracked(library, "Library.ts")
	if trackedError != nil {
		test.Fatal(trackedError)
	}
	if writeError := git_index_testing.WriteEntries(
		filepath.Join(library, ".git"),
		libraryEntries...,
	); writeError != nil {
		test.Fatalf("writing the library's index: %v", writeError)
	}
	writeTree(test, root, map[string]string{
		"tsconfig.json": incrementalFixtureConfiguration,
		"Cohere.ts":     settings_fixture.CohereTypeScript("{ \"rules\": {} }\n"),
		"index.ts":      "export const value = 1;\n",
		".gitmodules":   "[submodule \"library\"]\n\tpath = library\n\turl = ../library\n",
	})
	entries, rootTrackedError := git_index_testing.Tracked(root, "tsconfig.json", "Cohere.ts", "index.ts",
		".gitmodules")
	if rootTrackedError != nil {
		test.Fatal(rootTrackedError)
	}
	entries = append(entries, git_index_testing.Entry{Path: "library", Mode: git_index_testing.GitlinkMode})
	if writeError := git_index_testing.WriteEntries(filepath.Join(root, ".git"), entries...); writeError != nil {
		test.Fatalf("writing the root's index: %v", writeError)
	}
	return root, library
}

// A run that only answers, `--version`, a rule list, the resolved configuration or the cache dump, checks nothing,
// so it makes no cache in any library (#spdcohere). `cohere --version` made each library's `.cache/cohere`, and the
// quiet bench, which runs it in its copy to pin the child, read the copy's tree as changed under its runs and lost
// the night. A checking run still makes it, which TestALibrarysCacheLeavesBothRepositoriesClean holds.
func TestARunThatOnlyAnswersMakesNoCacheInALibrary(test *testing.T) {
	test.Parallel()
	for _, flag := range answerOnlyFlags {
		test.Run(flag, func(test *testing.T) {
			test.Parallel()
			root, library := libraryFixture(test)
			output, _ := runCohereInProcessWithEnvironment(test, root, nil, "--"+flag)
			for _, repository := range []string{library, root} {
				if _, statError := os.Stat(filepath.Join(repository, ".cache")); statError == nil {
					test.Errorf("cohere --%s made %s's .cache:\n%s", flag, repository, output)
				}
			}
		})
	}
}
