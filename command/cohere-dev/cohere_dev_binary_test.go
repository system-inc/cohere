package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"

	"github.com/system-inc/cohere/internal/testing/build_inputs"
)

// sharedWrapper is this command, built once for the whole package run and removed by TestMain (test_main_test.go).
// Every test that drives cohere-dev as a child runs this one: each built its own, a full link of several seconds
// apiece (#5qnyq40). None writes into the binary or replaces it, so one serves them all; a test that needs a binary
// of its own builds it itself.
var sharedWrapper struct {
	once       sync.Once
	directory  string
	path       string
	output     []byte
	buildError error
}

// cohereDevBinary returns this command's binary, built on the first call. A build failure is every caller's Fatal
// rather than a skip: a skipped test reads exactly like a passing one.
func cohereDevBinary(test testing.TB) string {
	test.Helper()
	// The binary's own code is mostly dead in this test binary, so Go keys the result on its sources only through
	// this (#4p82x8d).
	build_inputs.Record(test, ".", ".")
	sharedWrapper.once.Do(func() {
		sharedWrapper.directory, sharedWrapper.buildError = os.MkdirTemp("", "cohere-dev-test-binary-")
		if sharedWrapper.buildError != nil {
			return
		}
		sharedWrapper.path = filepath.Join(sharedWrapper.directory, "cohere-dev")
		build := exec.Command("go", "build", "-o", sharedWrapper.path, ".")
		sharedWrapper.output, sharedWrapper.buildError = build.CombinedOutput()
	})
	if sharedWrapper.buildError != nil {
		test.Fatalf("building cohere-dev: %v\n%s", sharedWrapper.buildError, sharedWrapper.output)
	}
	return sharedWrapper.path
}
