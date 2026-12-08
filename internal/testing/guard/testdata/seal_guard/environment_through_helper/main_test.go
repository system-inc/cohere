// Package planted's TestMain seals before its tests run and removes the fixture copies after, so the TestMain rules
// pass it and only what its other files run at the package's init is judged.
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
