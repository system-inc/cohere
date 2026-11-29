package main

import (
	"os"
	"testing"

	"github.com/system-inc/cohere/internal/testing/sealed_git"
)

// TestMain seals git's configuration before any test runs, and removes the wrapper the tests share (sharedWrapper)
// once every test has run. The test binary links cohere-go, whose `git ls-files` at a go.work's root sets no
// environment of its own, so without the seal it reads the machine's global and system git configuration
// (sealed_git).
func TestMain(suite *testing.M) {
	if sealError := sealed_git.Seal(); sealError != nil {
		panic(sealError)
	}
	code := suite.Run()
	if sharedWrapper.directory != "" {
		// Ignored: a temporary directory of this test binary's own, which costs only its space if it outlives the
		// run, and the run's verdict is already decided.
		_ = os.RemoveAll(sharedWrapper.directory)
	}
	os.Exit(code)
}
