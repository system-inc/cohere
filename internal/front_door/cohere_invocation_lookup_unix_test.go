//go:build unix

// The stand-in tools here are files with an execute bit, which only Unix reads as executable or not.

package front_door

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// A run looks its children up on the `PATH` its own environment names, never the process's: a run handed one tool's
// directory finds that tool and none the process's `PATH` holds.
func TestARunLooksUpItsChildrenOnItsOwnPath(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	tool := filepath.Join(root, "second", "middle")
	if makeError := os.MkdirAll(filepath.Dir(tool), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	if writeError := os.WriteFile(tool, []byte("#!/bin/sh\n"), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	searchPath := filepath.Join(root, "first") + string(os.PathListSeparator) + filepath.Join(root, "second")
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

// A run whose environment names `PATH` twice looks its children up on the last, which is the one a child is given, and
// not the first: the stand-in is only in the second directory, which only the last `PATH` names.
func TestARunLooksUpItsChildrenOnTheLastPathItNames(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	tool := filepath.Join(root, "second", "middle")
	if makeError := os.MkdirAll(filepath.Dir(tool), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	if writeError := os.WriteFile(tool, []byte("#!/bin/sh\n"), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	environment := []string{"PATH=" + filepath.Join(root, "first"), "PATH=" + filepath.Join(root, "second")}
	invocation := newCohereInvocation(testInvocation.streams, nil, environment, testInvocation.started)
	found, lookPathError := invocation.lookPath("middle")
	if lookPathError != nil || found != tool {
		test.Errorf("the run found %q, %v, want %s from the last PATH it names", found, lookPathError, tool)
	}
}
