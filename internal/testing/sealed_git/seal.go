// Package sealed_git keeps a test binary's git children, and theirs, out of the machine's git configuration: the
// person's global file and the system's set signing, hooks, the default branch and what is ignored, which no test may
// read. cohere-go's `git ls-files` at a go.work's root (internal/go_language/project's gitlink.go) sets no environment
// of its own, so it reads whatever its process inherited. A package whose test binary links that package calls Seal
// from its TestMain, which internal/testing/guard holds.
package sealed_git

import (
	"fmt"
	"os"
)

// sealedEnvironment is what Seal sets, in order: no global file, and no system one.
var sealedEnvironment = [][2]string{{"GIT_CONFIG_GLOBAL", os.DevNull}, {"GIT_CONFIG_NOSYSTEM", "1"}}

// Seal sets `GIT_CONFIG_GLOBAL` to the null device and `GIT_CONFIG_NOSYSTEM` in this process's environment, which every
// process it starts inherits, so each git among them reads no configuration but a repository's own.
func Seal() error {
	for _, setting := range sealedEnvironment {
		if setError := os.Setenv(setting[0], setting[1]); setError != nil {
			return fmt.Errorf("sealing git's configuration with %s: %w", setting[0], setError)
		}
	}
	return nil
}
