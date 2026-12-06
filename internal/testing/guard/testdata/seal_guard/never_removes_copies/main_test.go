// Package planted is the seal guard's fixture of a TestMain that seals and runs its tests but never calls
// fixture_copy.Remove, so the copies its tests made outlive the run: the fixture copies rule refuses it.
package planted

import (
	"os"
	"testing"

	"github.com/system-inc/cohere/internal/testing/own_go_cache"
)

// TestMain seals and runs the tests, and leaves their copies where they are.
func TestMain(suite *testing.M) {
	if sealError := own_go_cache.Seal(); sealError != nil {
		os.Exit(2)
	}
	os.Exit(suite.Run())
}
