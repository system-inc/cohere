package go_listing_test

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// TestMain seals every go command this package's tests start away from the machine's Go configuration, as cohere's
// own_go_cache.Seal does, which this module can't import: the tests' shared Go cache, named for the toolchain under
// the temporary directory and made by go when it first needs it, no cache program, no `GOFLAGS` and no go env file. A
// runner's cache program would otherwise serve the fixture's go list through itself, or fail it when it can't start
// (#v0ncj77).
func TestMain(suite *testing.M) {
	for name, value := range map[string]string{
		"GOCACHE":     filepath.Join(os.TempDir(), "cohere-test-go-cache", runtime.Version()),
		"GOCACHEPROG": "",
		"GOENV":       "off",
	} {
		if setError := os.Setenv(name, value); setError != nil {
			// Ignored: the process exits with this line as its whole report, and a write to stderr that fails has
			// nowhere else to go.
			_, _ = fmt.Fprintln(os.Stderr, setError)
			os.Exit(2)
		}
	}
	if unsetError := os.Unsetenv("GOFLAGS"); unsetError != nil {
		// Ignored: as above.
		_, _ = fmt.Fprintln(os.Stderr, unsetError)
		os.Exit(2)
	}
	os.Exit(suite.Run())
}
