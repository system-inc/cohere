package schema

import (
	"fmt"
	"os"
	"testing"

	"github.com/system-inc/cohere/internal/settings/carried_sets"
	"github.com/system-inc/cohere/internal/testing/fixture_copy"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
	"github.com/system-inc/cohere/internal/testing/sealed_git"
)

// TestMain seals git's configuration before any test runs: the test binary links cohere-go, for the rule names a go
// block may give (go_language.RuleNames), whose `git ls-files` at a go.work's root sets no environment of its own
// (sealed_git). And every go command this package's tests start away from the machine's Go configuration, its cache
// program, flags and go env file (own_go_cache.Seal), since a test never reads the machine's configuration.
func TestMain(suite *testing.M) {
	// These tests read the rule sets cohere carries, which a program installs at its start.
	carried_sets.Install()
	if gitSealError := sealed_git.Seal(); gitSealError != nil {
		panic(gitSealError)
	}
	sealError := own_go_cache.Seal()
	if sealError != nil {
		// Ignored: the process exits with this line as its whole report, and a write to stderr that fails has nowhere
		// else to go.
		_, _ = fmt.Fprintln(os.Stderr, sealError)
		os.Exit(2)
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
