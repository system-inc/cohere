package dispatch

import (
	"os"
	"testing"
)

// The git a dispatch run starts is given the run's environment, which rides on Paths (#5e6zvke): ResolveSwiftBinary
// sets it from the Run it is handed, and the runner hands it to git. Here the run's environment alone names the replay
// the recorded git answers from, and the process's names none, so a git given the process's environment, as one with
// no Env of its own is, answers nothing and the test fails.
//
// Not parallel: it puts the recorded git first on the process's PATH, which exec.Command searches for git whatever
// the child's own environment says, and blanks the process's replay variable.
func TestTheGitPathsStartsIsGivenTheRunsEnvironment(test *testing.T) {
	directory := test.TempDir()
	replay := newGitReplay(test, map[string]string{directory: "<directory>"})
	replay.answer("<directory>", []byte("the run's answer\n"), "rev-parse", "HEAD")
	test.Setenv("PATH", recordedGitDirectory(test)+string(os.PathListSeparator)+os.Getenv("PATH"))
	test.Setenv(gitReplayVariable, "")
	// The later of two entries for one name wins in what a child is given, so the replay this run names stands.
	paths := Paths{ModuleDirectory: directory, environment: append(os.Environ(), replay.writeFile())}
	answer, askError := askGit(paths, directory, "rev-parse", "HEAD")
	if askError != nil || answer != "the run's answer\n" {
		test.Fatalf("git through the run's Paths answered %q (error %v), not the run's replay", answer, askError)
	}
}
