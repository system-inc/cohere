package documentation_data

import (
	"os"
	"testing"

	"github.com/system-inc/cohere/internal/testing/sealed_git"
)

// TestMain seals git's configuration before any test runs: the test binary links cohere-go, whose `git ls-files` at a
// go.work's root sets no environment of its own, so without this it reads the machine's global and system git
// configuration (sealed_git).
func TestMain(suite *testing.M) {
	if sealError := sealed_git.Seal(); sealError != nil {
		panic(sealError)
	}
	os.Exit(suite.Run())
}
