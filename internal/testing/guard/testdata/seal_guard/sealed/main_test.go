// Package planted is the seal guard's fixture of a sealed test package: its TestMain calls own_go_cache.Seal before
// the tests run and fixture_copy.Remove after, and every rule passes it.
package planted

import (
	"os"
	"testing"

	"github.com/system-inc/cohere/internal/testing/fixture_copy"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
)

func TestMain(suite *testing.M) {
	if sealError := own_go_cache.Seal(); sealError != nil {
		os.Exit(2)
	}
	code := suite.Run()
	if fixtureCopiesError := fixture_copy.Remove(); fixtureCopiesError != nil {
		os.Exit(2)
	}
	os.Exit(code)
}
