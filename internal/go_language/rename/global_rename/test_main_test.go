package global_rename

import (
	"fmt"
	"os"
	"testing"

	"github.com/system-inc/cohere/internal/testing/fixture_copy"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
)

// TestMain gives every go command this package's tests start a Go cache of the process's own, with no cache program,
// and none of the machine's `GOFLAGS`: the go run of the encoded-output tests and every load of a fixture read the
// process's environment, and a box's cache program serves those through itself, printing its own line on their stderr
// (#mebtakg), as a person's flags would change what they answer.
func TestMain(suite *testing.M) {
	goCacheError := own_go_cache.Seal()
	if goCacheError != nil {
		// Ignored: the process exits with this line as its whole report, and a write to stderr that fails has nowhere
		// else to go.
		_, _ = fmt.Fprintln(os.Stderr, goCacheError)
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
