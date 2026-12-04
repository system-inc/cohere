package own_go_cache

import (
	"fmt"
	"os"
	"testing"
)

// TestMain seals every go command this package's tests start away from the machine's Go configuration, its cache
// program, flags and go env file (Seal), since a test never reads the machine's configuration.
func TestMain(suite *testing.M) {
	removeGoCache, sealError := Seal()
	if sealError != nil {
		// Ignored: the process exits with this line as its whole report, and a write to stderr that fails has nowhere
		// else to go.
		_, _ = fmt.Fprintln(os.Stderr, sealError)
		os.Exit(2)
	}
	code := suite.Run()
	removeGoCache()
	os.Exit(code)
}
