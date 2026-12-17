package documentation_data

import (
	"fmt"
	"os"
	"testing"

	"github.com/system-inc/cohere/internal/settings/carried_sets"
	"github.com/system-inc/cohere/internal/testing/fixture_copy"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
	"github.com/system-inc/cohere/internal/testing/sealed_git"
)

// TestMain seals git's configuration before any test runs: the test binary links cohere-go, whose `git ls-files` at a
// go.work's root sets no environment of its own, so without this it reads the machine's global and system git
// configuration (sealed_git). And it keeps the machine's Go configuration from every go command a test starts: a Go
// cache of the process's own with no cache program, none of the machine's `GOFLAGS` and no go env file (own_go_cache).
func TestMain(suite *testing.M) {
	// These tests read the rule sets cohere carries, which a program installs at its start.
	carried_sets.Install()
	if sealError := sealed_git.Seal(); sealError != nil {
		panic(sealError)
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

	os.Exit(code)
}
