// Package planted is the seal guard's fixture of a TestMain that calls own_go_cache.Seal only once its tests have run,
// too late to keep anything from them: the TestMain rule refuses it, and the fixture copies rule passes it.
package planted

import (
	"os"
	"testing"

	"github.com/system-inc/cohere/internal/testing/fixture_copy"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
)

func TestMain(suite *testing.M) {
	code := suite.Run()
	_ = own_go_cache.Seal()
	if fixtureCopiesError := fixture_copy.Remove(); fixtureCopiesError != nil {
		os.Exit(2)
	}
	os.Exit(code)
}
