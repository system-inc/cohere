package own_census

import (
	"os"
	"testing"

	"github.com/system-inc/cohere/internal/testing/own_go_cache"
	"github.com/system-inc/cohere/internal/testing/sealed_git"
)

// TestMain seals git's configuration before any test runs: the test binary links cohere-go, whose `git ls-files` at a
// go.work's root sets no environment of its own, so without this it reads the machine's global and system git
// configuration (sealed_git). And the machine's Go configuration (own_go_cache.Seal): reading the toolchain's targets
// starts go, which would read a runner's cache program, its flags and its go env file (#v0ncj77).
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
