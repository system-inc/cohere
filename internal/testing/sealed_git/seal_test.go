package sealed_git

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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
	// Seal sets this one too, and the cleanup puts it back, so no test after this one inherits it.
	test.Setenv("GIT_CONFIG_PARAMETERS", "")
	if sealError := Seal(); sealError != nil {
		test.Fatal(sealError)
	}
	for name, wanted := range map[string]string{"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1"} {
		if got := os.Getenv(name); got != wanted {
			test.Errorf("%s is %q after Seal, want %q", name, got, wanted)
		}
	}
}

// Seal turns git's automatic maintenance and garbage collection off for every git the tests start: over an
// environment whose `GIT_CONFIG_PARAMETERS` turned both on, a fresh repository's git, started with os.Environ() as the
// tests start theirs, reads `maintenance.auto` as false and `gc.auto` as 0, set by Seal and by nothing the repository
// holds. The wanted values are spelled here, not read from withoutMaintenance, so a seal that set the wrong ones fails.
//
// Not parallel: it sets the process's environment, which test.Setenv refuses beside parallel tests, and its cleanup
// puts back.
func TestSealRunsEveryGitWithoutAutomaticMaintenance(test *testing.T) {
	test.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(test.TempDir(), "gitconfig"))
	test.Setenv("GIT_CONFIG_NOSYSTEM", "")
	test.Setenv("GIT_CONFIG_PARAMETERS", "'maintenance.auto'='true' 'gc.auto'='6700'")
	if sealError := Seal(); sealError != nil {
		test.Fatal(sealError)
	}
	repository := test.TempDir()
	git := func(arguments ...string) string {
		test.Helper()
		command := exec.Command("git", arguments...)
		command.Dir, command.Env = repository, os.Environ()
		output, gitError := command.CombinedOutput()
		if gitError != nil {
			test.Fatalf("git %s: %v\n%s", strings.Join(arguments, " "), gitError, output)
		}
		return strings.TrimSpace(string(output))
	}
	git("init", "-q", "-b", "main")
	for name, wanted := range map[string]string{"maintenance.auto": "false", "gc.auto": "0"} {
		if got := git("config", "--get", name); got != wanted {
			test.Errorf("a test's git reads %s as %q after Seal, want %q", name, got, wanted)
		}
	}
}
