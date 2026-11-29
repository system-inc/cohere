package sealed_git

import (
	"os"
	"path/filepath"
	"testing"
)

// Seal leaves git no global file and no system one: over an environment that named a global file of the person's and
// let the system's be read, both read sealed after it. The wanted values are spelled here, not read from
// sealedEnvironment, so a seal that set the wrong ones fails.
//
// Not parallel: it sets the process's environment, which test.Setenv refuses beside parallel tests, and its cleanup
// puts back.
func TestSealLeavesGitNoGlobalOrSystemConfiguration(test *testing.T) {
	test.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(test.TempDir(), "gitconfig"))
	test.Setenv("GIT_CONFIG_NOSYSTEM", "")
	if sealError := Seal(); sealError != nil {
		test.Fatal(sealError)
	}
	for name, wanted := range map[string]string{"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1"} {
		if got := os.Getenv(name); got != wanted {
			test.Errorf("%s is %q after Seal, want %q", name, got, wanted)
		}
	}
}
