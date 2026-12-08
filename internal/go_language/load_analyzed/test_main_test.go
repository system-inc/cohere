package load_analyzed

import (
	"fmt"
	"os"
	"testing"

	"github.com/system-inc/cohere/internal/testing/fixture_copy"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
	"github.com/system-inc/cohere/internal/testing/sealed_git"
	"github.com/system-inc/cohere/internal/testing/test_log"
)

// TestMain seals git's configuration (sealed_git), as load's own tests do: every load starts go, and every git this
// process or a child of it starts reads no configuration of the machine's. And the machine's Go configuration
// (own_go_cache.Seal): every go a load starts would read a runner's cache program, its flags and its go env file
// (#v0ncj77).
func TestMain(tests *testing.M) {
	if sealError := sealed_git.Seal(); sealError != nil {
		panic(sealError)
	}
	goCacheError := own_go_cache.Seal()
	if goCacheError != nil {
		panic(goCacheError)
	}
	// Its log keeps only the lines go reads back, so a replay of its results takes seconds (#pp8rm6e): each load
	// type-checks the standard library from source, and go's test log records every file of it the load opens.
	code := test_log.Trim(tests.Run(), os.Stderr)
	fixtureCopiesError := fixture_copy.Remove()
	if fixtureCopiesError != nil {
		// Ignored: the process exits with this line as its whole report, and a write to stderr that fails has nowhere
		// else to go.
		_, _ = fmt.Fprintln(os.Stderr, fixtureCopiesError)
		os.Exit(2)
	}

	os.Exit(code)
}
