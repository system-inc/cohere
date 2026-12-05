package go_listing_test

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// TestMain seals every go command this package's tests start away from the machine's Go configuration, as cohere's
// own_go_cache.Seal does, which this module can't import: a Go cache of the process's own, named and made by go when
// it first needs one, no cache program, no `GOFLAGS` and no go env file. A runner's cache program would otherwise
// serve the fixture's go list through itself, or fail it when it can't start (#v0ncj77).
func TestMain(suite *testing.M) {
	var suffix [8]byte
	// Ignored: crypto/rand's Read never returns an error, and always fills the slice.
	_, _ = rand.Read(suffix[:])
	directory := filepath.Join(os.TempDir(), "cohere-test-go-cache-"+hex.EncodeToString(suffix[:]))
	for name, value := range map[string]string{"GOCACHE": directory, "GOCACHEPROG": "", "GOENV": "off"} {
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
	code := suite.Run()
	// Ignored: a temporary directory of this test binary's own, which costs only its space if it outlives the run.
	// A directory go never made is nothing to remove.
	_ = os.RemoveAll(directory)
	os.Exit(code)
}
