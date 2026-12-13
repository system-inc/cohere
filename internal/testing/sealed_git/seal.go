// Package sealed_git keeps a test binary's git children, and theirs, out of the machine's git configuration: the
// person's global file and the system's set signing, hooks, the default branch and what is ignored, which no test may
// read. It runs them without automatic maintenance too, which would keep writing into a test's repository after the
// git that started it returned. cohere-go's `git ls-files` at a go.work's root (internal/go_language/project's
// gitlink.go) sets no environment of its own, so it reads whatever its process inherited. A package whose test binary
// links that package calls Seal from its TestMain, which internal/testing/guard holds.
package sealed_git

import (
	"fmt"
	"os"
)

// withoutMaintenance is the `GIT_CONFIG_PARAMETERS` Seal sets, in git's own quoting: automatic maintenance and
// automatic garbage collection off. git 2.54's commit, and its fetch and merge, start a detached `git maintenance run
// --auto` that keeps writing into `.git` after the git that started it has returned, so a test's TempDir cleanup could
// find `.git/objects/info` filling while it removed it and fail the test (#hss44t2, #hszthcw, #arznxp5).
const withoutMaintenance = "'maintenance.auto'='false' 'gc.auto'='0'"

// sealedEnvironment is what Seal sets, in order: no global file, no system one, and no automatic maintenance.
var sealedEnvironment = [][2]string{
	{"GIT_CONFIG_GLOBAL", os.DevNull},
	{"GIT_CONFIG_NOSYSTEM", "1"},
	{"GIT_CONFIG_PARAMETERS", withoutMaintenance},
}

// Seal sets `GIT_CONFIG_GLOBAL` to the null device, `GIT_CONFIG_NOSYSTEM`, and `GIT_CONFIG_PARAMETERS` to
// withoutMaintenance in this process's environment, which every process it starts inherits, so each git among them
// reads no configuration but a repository's own and maintenance's two settings. It replaces any
// `GIT_CONFIG_PARAMETERS` the process inherited, configuration from outside the test that no test reads. A test that
// hands a child its own `GIT_CONFIG_PARAMETERS` replaces Seal's for that child, so it joins withoutMaintenance's
// settings to its own when that child's git writes into a repository a test removes.
func Seal() error {
	for _, setting := range sealedEnvironment {
		if setError := os.Setenv(setting[0], setting[1]); setError != nil {
			return fmt.Errorf("sealing git's configuration with %s: %w", setting[0], setError)
		}
	}
	return nil
}
