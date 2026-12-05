// Package planted is the seal guard's fixture of a TestMain that runs the tests without ever calling
// own_go_cache.Seal: the TestMain rule refuses it.
package planted

import (
	"os"
	"testing"
)

func TestMain(suite *testing.M) {
	os.Exit(suite.Run())
}
