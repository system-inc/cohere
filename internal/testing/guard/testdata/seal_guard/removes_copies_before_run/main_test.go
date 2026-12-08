// Package planted is the seal guard's fixture of a TestMain that calls fixture_copy.Remove before its tests run, so
// the copies they make outlive the run: the fixture copies rule refuses it.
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
	if fixtureCopiesError := fixture_copy.Remove(); fixtureCopiesError != nil {
		os.Exit(2)
	}
	os.Exit(suite.Run())
}
