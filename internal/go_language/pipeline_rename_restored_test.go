package go_language

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/rules"
)

// A run that renamed finds what a fresh run without a cache finds over the tree it left (#2w1kt0r), though its findings
// cache holds every package as it was before the rename: a run that fixes nothing fills the cache first, the run that
// renames restores from it what the rename left alone, and a run under `--no-cache` over the same tree is the answer
// both must give. An entry of the bytes the rename replaced would show as a finding that names the old name, or stands
// on its old line.
func TestARunThatRenamedFindsWhatAFreshRunFinds(test *testing.T) {
	test.Parallel()
	for _, fixture := range []string{"rename", "rename-platforms", "rename-contexts", "rename-errors"} {
		test.Run(fixture, func(test *testing.T) {
			test.Parallel()
			// Only the first has a package the rename leaves alone.
			requireRenamedAsFresh(test, copyFixture(test, filepath.Join("testdata", fixture)), fixture == "rename")
		})
	}
	test.Run("several packages and an extra build", func(test *testing.T) {
		test.Parallel()
		// The rename writes a. b imports it, and c, which windows builds a file of its own for, reaches neither. Each
		// has a finding of its own.
		root := test.TempDir()
		for file, contents := range map[string]string{
			"go.mod": "module example.com/renamed\n\ngo 1.21\n",
			"internal/a/a.go": "// Package a is a.\npackage a\n\nvar srcName = \"x\"\n\nvar unusedInA = 1\n\n" +
				"// Name is the name.\nfunc Name() string { return srcName }\n",
			"internal/b/b.go": "// Package b is b.\npackage b\n\nimport \"example.com/renamed/internal/a\"\n\n" +
				"var unusedInB = 1\n\n// Named is the name.\nfunc Named() string { return a.Name() }\n",
			"internal/c/c.go":         "// Package c is c.\npackage c\n\nvar unusedInC = 1\n",
			"internal/c/c_windows.go": "package c\n\nvar unusedOnWindows = 1\n",
		} {
			if makeError := os.MkdirAll(filepath.Join(root, filepath.Dir(file)), 0o755); makeError != nil {
				test.Fatal(makeError)
			}
			writeTo(test, filepath.Join(root, file), contents)
		}
		pipeline, found := requireRenamedAsFresh(test, root, true)
		if len(pipeline.buildRuns) < 2 {
			test.Errorf("the run checked %d builds, want windows beside the host", len(pipeline.buildRuns))
		}
		for _, unused := range []string{"unusedInA", "unusedInB", "unusedInC", "unusedOnWindows"} {
			if !strings.Contains(found, unused) {
				test.Errorf("no finding names %s:\n%s", unused, found)
			}
		}
	})
}

// requireRenamedAsFresh fills the cache with the module at root, runs a renaming run over it, and fails test unless
// that run renamed, finds what a run under `--no-cache` finds over the tree it left, exits as it does, and, with
// restores, restored a package after its rename. It returns the renaming run and what it found.
func requireRenamedAsFresh(test *testing.T, root string, restores bool) (*pipeline, string) {
	test.Helper()
	runOverExiting(test, root, rules.All(), nil, "--no-fix")
	pipeline, renamed, _, renamedExit := runOverExiting(test, root, rules.All(), nil)
	if !pipeline.renamed {
		test.Fatal("the run renamed nothing, so it shows nothing of a renamed run")
	}
	if restores && strings.Contains(renamed, `"cache":{"on":true,"hit":0,`) {
		test.Error("the run restored nothing after its rename, so its cache proves nothing here")
	}
	_, fresh, _, freshExit := runOverExiting(test, root, rules.All(), nil, "--no-fix", "--no-cache")
	found := strings.Join(findingLines(normalize(renamed, root)), "")
	if want := strings.Join(findingLines(normalize(fresh, root)), ""); found != want || renamedExit != freshExit {
		test.Errorf(
			"the run that renamed exits %d and found\n%s\na fresh run exits %d and finds\n%s",
			renamedExit,
			found,
			freshExit,
			want,
		)
	}
	return pipeline, found
}
