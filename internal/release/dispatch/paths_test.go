package dispatch

import (
	"os"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/release/packaging"
)

// The git a dispatch run starts is given the run's environment, which rides on Paths (#5e6zvke): ResolveSwiftBinary
// sets it from the Run it is handed, and the runner hands it to git. Here the run's environment alone names the replay
// the recorded git answers from, and the process's names none, so a git given the process's environment, as one with
// no Env of its own is, answers nothing and the test fails.
//
// Not parallel: it puts the recorded git first on the process's `PATH`, which is also the run's here since the run's
// environment is the process's with the replay added, so this proves the environment git is given and not where it is
// found (TestAskingSwiftItsVersionAsksTheSwiftTheRunsEnvironmentNames), and blanks the process's replay variable.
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

// ResolveSwiftBinary is where a run's environment enters Paths (#5e6zvke): a committed resolution asks git for
// cohere-swift's inputs through paths' runner, and that git is given the run's environment. The recorded git answers
// that one question, from a replay the run's environment alone names, so a resolution that hands git the run's
// environment reads the inputs and goes on to the worktree, whose first question the replay does not answer, and one
// that hands it the process's stops at the inputs, its git finding no replay.
//
// Not parallel: the fixture and the recorded git set the process's environment.
func TestAResolutionGivesItsGitTheRunsEnvironment(test *testing.T) {
	fixture := newSwiftFixture(test)
	head := fixture.head(test)
	specifications := make([]string, 0, len(release.SwiftPackageInputs))
	for _, input := range release.SwiftPackageInputs {
		specifications = append(specifications, head+":"+input)
	}
	asked := append([]string{"rev-parse"}, specifications...)
	replay := newGitReplay(test, map[string]string{fixture.repository: "<repository>"})
	replay.answer("<repository>", []byte(gitCommand(test, fixture.repository, asked...)), asked...)
	test.Setenv("PATH", recordedGitDirectory(test)+string(os.PathListSeparator)+os.Getenv("PATH"))
	test.Setenv(gitReplayVariable, "")
	run := Run{Progress: Report, Environment: append(os.Environ(), replay.writeFile())}
	_, _, resolveError := ResolveSwiftBinary(run, fixture.paths, head, 2, testSwiftVersionOutput)
	if resolveError == nil || strings.Contains(resolveError.Error(), "names no replay") ||
		!strings.Contains(resolveError.Error(), "which no recording answers") {
		test.Fatalf("want the inputs read through the run's environment and the worktree refused, got %v", resolveError)
	}
}
