package main

import (
	"fmt"
	"os"
	"testing"

	"github.com/system-inc/cohere/internal/testing/fixture_copy"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
	"github.com/system-inc/cohere/internal/testing/system_cache_testing"
)

// TestMain gives cohere every test here starts, through the dispatcher, a system cache of this test binary's
// own, which it inherits, so no run reads, trims or writes the person's (#syscache). Every go command the tests start,
// the shared binaries' builds among them, reads none of the machine's Go configuration either: a Go cache of the
// process's own with no cache program, no `GOFLAGS` and no go env file (own_go_cache). It removes the binaries the
// tests shared (buildBinary) once they are done.
func TestMain(suite *testing.M) {
	removeSystemCache, isolateError := system_cache_testing.Isolate()
	if isolateError != nil {
		panic(isolateError)
	}
	goCacheError := own_go_cache.Seal()
	if goCacheError != nil {
		panic(goCacheError)
	}
	code := suite.Run()
	fixtureCopiesError := fixture_copy.Remove()
	if fixtureCopiesError != nil {
		// Ignored: the process exits with this line as its whole report, and a write to stderr that fails has nowhere
		// else to go.
		_, _ = fmt.Fprintln(os.Stderr, fixtureCopiesError)
		os.Exit(2)
	}
	removeSystemCache()

	removeSharedBinaries()
	os.Exit(code)
}

// Every cohere the tests start reads a system cache of the tests' own, never the person's: `COHERE_SYSTEM_CACHE` is
// set, absolute, and outside their user cache directory.
func TestTheTestsSystemCacheIsNotTheUsers(test *testing.T) {
	test.Parallel()

	// Ignored: a machine with no user cache directory has none a test could reach.
	usersCache, _ := os.UserCacheDir()
	system_cache_testing.ExpectIsolated(test, usersCache)
}
