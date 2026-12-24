package generated_project

import (
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/system-inc/cohere/internal/testing/fixture_copy"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
	"github.com/system-inc/cohere/internal/testing/sealed_git"
)

// TestMain seals every go command this package's tests start away from the machine's Go configuration, its cache
// program, flags and go env file (own_go_cache.Seal), and every git from the machine's git settings (sealed_git.Seal),
// since a test never reads the machine's configuration.
func TestMain(suite *testing.M) {
	sealError := errors.Join(own_go_cache.Seal(), sealed_git.Seal())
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
