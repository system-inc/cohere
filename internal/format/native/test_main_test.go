package native

import (
	"fmt"
	"os"
	"testing"

	"github.com/system-inc/cohere/internal/settings/carried_sets"
	"github.com/system-inc/cohere/internal/testing/fixture_copy"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
	"github.com/system-inc/cohere/internal/testing/test_log"
)

// TestMain seals every go command this package's tests start away from the machine's Go configuration, its cache
// program, flags and go env file (own_go_cache.Seal), since a test never reads the machine's configuration.
func TestMain(suite *testing.M) {
	// These tests read the rule sets cohere carries, which a program installs at its start.
	carried_sets.Install()
	sealError := own_go_cache.Seal()
	if sealError != nil {
		// Ignored: the process exits with this line as its whole report, and a write to stderr that fails has nowhere
		// else to go.
		_, _ = fmt.Fprintln(os.Stderr, sealError)
		os.Exit(2)
	}
	code := test_log.End(suite.Run(), os.Stderr)
	fixtureCopiesError := fixture_copy.Remove()
	if fixtureCopiesError != nil {
		// Ignored: the process exits with this line as its whole report, and a write to stderr that fails has nowhere
		// else to go.
		_, _ = fmt.Fprintln(os.Stderr, fixtureCopiesError)
		os.Exit(2)
	}

	os.Exit(code)
}
