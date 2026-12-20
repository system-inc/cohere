package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"

	"github.com/system-inc/cohere/internal/testing/build_inputs"
)

// sharedBinary is one binary the tests run, built once for the whole package run into a directory of its own that
// TestMain removes. Every test runs the same build: each used to build its own, the dispatcher in four tests and
// cohere in three of them, seven builds where two do. Declared here, on every platform, rather than beside the tests
// that build them, which run on Unix only, because TestMain removes them on every platform.
type sharedBinary struct {
	name       string
	once       sync.Once
	directory  string
	path       string
	output     []byte
	buildError error
}

// sharedBinaries are the binaries the tests run, by the package path each is built from, relative to this package.
// Only read once the package's tests start, so tests running in parallel share it without a lock.
var sharedBinaries = map[string]*sharedBinary{
	".":                                  {name: "cohere-dispatch"},
	"../../internal/testing/stub_cohere": {name: "cohere"},
	// The real cohere, with every rule linked, which only the tests built with cohere_rules start.
	"../cohere": {name: "cohere-real"},
}

// buildBinary returns the binary of the package at packagePath, built from the working tree on the first call. A
// build failure is fatal on every call, the first and those after it, rather than a skip.
func buildBinary(test *testing.T, packagePath string) string {
	test.Helper()
	shared, isShared := sharedBinaries[packagePath]
	if !isShared {
		test.Fatalf("%s is no binary sharedBinaries builds", packagePath)
	}
	// The binary's own code is mostly dead in this test binary, so Go keys the result on its sources only
	// through this (#4p82x8d).
	build_inputs.Record(test, ".", packagePath)
	shared.once.Do(func() {
		shared.directory, shared.buildError = os.MkdirTemp("", "cohere-dispatch-test-binary-")
		if shared.buildError != nil {
			return
		}
		shared.path = filepath.Join(shared.directory, shared.name)
		shared.output, shared.buildError = exec.Command("go", "build", "-o", shared.path, packagePath).CombinedOutput()
	})
	if shared.buildError != nil {
		test.Fatalf("building %s: %v\n%s", packagePath, shared.buildError, shared.output)
	}
	return shared.path
}

// removeSharedBinaries removes the directory of every binary buildBinary built, for TestMain once the tests are
// done.
func removeSharedBinaries() {
	for _, shared := range sharedBinaries {
		if shared.directory != "" {
			// Ignored: a temporary directory of this test binary's own, which costs only its space if it outlives
			// the run, and the run's verdict is already decided.
			_ = os.RemoveAll(shared.directory)
		}
	}
}
