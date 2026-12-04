package documentation_data

import (
	"os"
	"testing"

	"github.com/system-inc/cohere/internal/testing/own_go_cache"
	"github.com/system-inc/cohere/internal/testing/sealed_git"
)

// TestMain seals git's configuration before any test runs: the test binary links cohere-go, whose `git ls-files` at a
// go.work's root sets no environment of its own, so without this it reads the machine's global and system git
// configuration (sealed_git). And it keeps the machine's Go configuration from every go command a test starts: a Go
// cache of the process's own with no cache program, none of the machine's `GOFLAGS` and no go env file (own_go_cache).
func TestMain(suite *testing.M) {
	if sealError := sealed_git.Seal(); sealError != nil {
		panic(sealError)
	}
	removeGoCache, goCacheError := own_go_cache.Seal()
	if goCacheError != nil {
		panic(goCacheError)
	}
	code := suite.Run()
	removeGoCache()
	os.Exit(code)
}
