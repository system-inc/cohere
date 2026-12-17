package settings_chain

import (
	"fmt"
	"os"
	"testing"

	"github.com/system-inc/cohere/internal/settings/sets"
	"github.com/system-inc/cohere/internal/testing/fixture_copy"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
)

// TestMain seals every go command this package's tests start away from the machine's Go configuration, its cache
// program, flags and go env file (own_go_cache.Seal), since a test never reads the machine's configuration. It
// installs the sets cohere carries first, as a program does, since the chains these tests read extend them; directly,
// since carried_sets, which a program calls, imports this package.
func TestMain(suite *testing.M) {
	UseSets(sets.Files)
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
