//go:build unix

// The stand-in tools here are files with and without an execute bit, which only Unix reads as executable or not.

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// lookupFixture is a `PATH` of three directories, absolute, and a relative one, holding tools a lookup must tell
// apart: one in the first and the last directory, one only in the second, one with no execute bit, one that is a
// directory, and one only in the relative directory, which Go refuses.
func lookupFixture(test *testing.T) (string, string) {
	test.Helper()
	root := test.TempDir()
	first, second, third := filepath.Join(root, "first"), filepath.Join(root, "second"), filepath.Join(root, "third")
	files := map[string]os.FileMode{
		filepath.Join(first, "both"):              0o755,
		filepath.Join(third, "both"):              0o755,
		filepath.Join(second, "middle"):           0o755,
		filepath.Join(first, "unexecutable"):      0o644,
		filepath.Join(root, "relative", "nearby"): 0o755,
	}
	for path, mode := range files {
		if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
		if writeError := os.WriteFile(path, []byte("#!/bin/sh\n"), mode); writeError != nil {
			test.Fatal(writeError)
		}
	}
	if makeError := os.MkdirAll(filepath.Join(second, "folder"), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	searchPath := strings.Join([]string{first, second, "relative", third}, string(os.PathListSeparator))
	return root, searchPath
}

// lookupNames are the names lookupFixture tells apart, each found, refused or missing, and one with a separator.
var lookupNames = []string{"both", "middle", "unexecutable", "folder", "nearby", "missing", "./relative/nearby"}

// A run's lookup answers as Go's own exec.LookPath does, name for name, on the same `PATH` and from the same
// directory: the found path, or an error that is exec.ErrDot exactly where Go's is.
//
// Not parallel: exec.LookPath reads the process's `PATH` and resolves a relative directory against the process's own,
// so this test sets both, which test.Setenv and test.Chdir refuse in a parallel test and put back after.
func TestARunsLookupFindsWhatGosLookPathFinds(test *testing.T) {
	root, searchPath := lookupFixture(test)
	test.Chdir(root)
	test.Setenv("PATH", searchPath)
	for _, name := range lookupNames {
		want, wantError := exec.LookPath(name)
		got, gotError := lookPathIn(runtime.GOOS, searchPath, "", name)
		if got != want || (gotError == nil) != (wantError == nil) ||
			errors.Is(gotError, exec.ErrDot) != errors.Is(wantError, exec.ErrDot) {
			test.Errorf("looking up %s answered %q, %v, and exec.LookPath %q, %v", name, got, gotError, want,
				wantError)
		}
	}
}

// A run looks its children up on the `PATH` its own environment names, never the process's: a run handed one tool's
// directory finds that tool and none the process's `PATH` holds.
func TestARunLooksUpItsChildrenOnItsOwnPath(test *testing.T) {
	test.Parallel()
	root, searchPath := lookupFixture(test)
	invocation := newCohereInvocation(testInvocation.streams, nil, []string{"PATH=" + searchPath},
		testInvocation.started)
	found, lookPathError := invocation.lookPath("middle")
	if want := filepath.Join(root, "second", "middle"); lookPathError != nil || found != want {
		test.Errorf("the run found %q, %v, want %s from its own PATH", found, lookPathError, want)
	}
	// sh is on every Unix process's PATH, and on none of the run's.
	if found, lookPathError := invocation.lookPath("sh"); !errors.Is(lookPathError, exec.ErrNotFound) {
		test.Errorf("the run found %q, %v, a tool only the process's PATH holds", found, lookPathError)
	}
}
