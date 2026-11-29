package main

import (
	"os"
	"testing"
)

// TestMain removes the wrapper the tests share (sharedWrapper) once every test has run.
func TestMain(suite *testing.M) {
	code := suite.Run()
	if sharedWrapper.directory != "" {
		// Ignored: a temporary directory of this test binary's own, which costs only its space if it outlives the
		// run, and the run's verdict is already decided.
		_ = os.RemoveAll(sharedWrapper.directory)
	}
	os.Exit(code)
}
