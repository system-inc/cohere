// Package planted is the seal guard's fixture of a TestMain that runs the tests without ever calling
// own_go_cache.Seal: the TestMain rule refuses it, and the fixture copies rule passes it.
package planted

import (
	"os"
	"testing"

	"github.com/system-inc/cohere/internal/testing/fixture_copy"
)

func TestMain(suite *testing.M) {
	code := suite.Run()
	if fixtureCopiesError := fixture_copy.Remove(); fixtureCopiesError != nil {
		os.Exit(2)
	}
	os.Exit(code)
}
