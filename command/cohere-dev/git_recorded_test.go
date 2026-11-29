//go:build unix

package main

import (
	"errors"
	"fmt"
	"maps"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/executable_testing"
)

// gitAnswer is git's recorded answer to one call: what it printed, and its exit, 0 when it succeeded.
type gitAnswer struct {
	output string
	exit   int
}

// gitCallKey is a call to git as a table of recorded answers keys it: the directory it runs in, a colon, and its
// arguments joined by spaces.
func gitCallKey(directory string, arguments ...string) string {
	return directory + ": " + strings.Join(arguments, " ")
}

// errorReporter is what recordedGit fails a test through: a *testing.T, or a stand-in that proves the failure.
type errorReporter interface {
	Errorf(format string, arguments ...any)
}

// recordedGit answers each call from answers, keyed by gitCallKey, as gitOutput would: the output, and an error naming
// the exit when it isn't 0. A call it holds no answer for fails the test, so a test reads no git it didn't record and
// starts none.
func recordedGit(test errorReporter, answers map[string]gitAnswer) gitReader {
	return func(directory string, arguments ...string) (string, error) {
		key := gitCallKey(directory, arguments...)
		answer, recorded := answers[key]
		if !recorded {
			// Errorf, not Fatalf: the reader may be called from a goroutine of the code under test.
			test.Errorf("git was asked %q, which the test recorded no answer for", key)
			return "", errors.New("no recorded answer")
		}
		if answer.exit != 0 {
			return answer.output, fmt.Errorf("git %s: exit status %d", strings.Join(arguments, " "), answer.exit)
		}
		return answer.output, nil
	}
}

// recordedGitOnPath writes answers as a git in bin, for a test that runs a built cohere-dev as a child with bin first
// on its PATH. It answers each call from answers, keyed by gitCallKey with the child's working directory, symlinks
// resolved, and refuses any other call with exit 2, saying so on standard error, so the child starts no real git.
func recordedGitOnPath(test *testing.T, bin string, answers map[string]gitAnswer) {
	test.Helper()
	var script strings.Builder
	script.WriteString("#!/bin/sh\ncase \"$(pwd -P): $*\" in\n")
	for _, key := range slices.Sorted(maps.Keys(answers)) {
		answer := answers[key]
		fmt.Fprintf(&script, "%s) printf '%%s\\n' %s; exit %d ;;\n", shellQuoted(key), shellQuoted(answer.output),
			answer.exit)
	}
	script.WriteString("esac\necho \"the recorded git has no answer for: $(pwd -P): $*\" >&2\nexit 2\n")
	if writeError := executable_testing.WriteFile(filepath.Join(bin, "git"), []byte(script.String()),
		0o755); writeError != nil {
		test.Fatal(writeError)
	}
}

// The recorded git answers what it holds, its exit an error as gitOutput's would be, and fails the test on a call it
// holds no answer for, naming it; the one on the PATH does the same from a child's working directory.
func TestARecordedGitAnswersOnlyWhatItHolds(test *testing.T) {
	test.Parallel()
	answers := map[string]gitAnswer{
		gitCallKey("/a", "rev-parse", "HEAD"):             {output: "0123"},
		gitCallKey("/a", "ls-tree", "HEAD", "--", "it's"): {output: "nothing", exit: 128},
	}
	git := recordedGit(test, answers)
	if output, gitError := git("/a", "rev-parse", "HEAD"); output != "0123" || gitError != nil {
		test.Errorf("a recorded success read %q, %v", output, gitError)
	}
	if output, gitError := git("/a", "ls-tree", "HEAD", "--", "it's"); output != "nothing" || gitError == nil ||
		!strings.Contains(gitError.Error(), "exit status 128") {
		test.Errorf("a recorded failure read %q, %v", output, gitError)
	}
	unrecorded := &reportedErrors{}
	if _, gitError := recordedGit(unrecorded, answers)("/b", "rev-parse", "HEAD"); gitError == nil ||
		!slices.Equal(unrecorded.said, []string{
			`git was asked "/b: rev-parse HEAD", which the test recorded no answer for`,
		}) {
		test.Errorf("a call with no recorded answer read %v, and said %q", gitError, unrecorded.said)
	}
	bin, directory := test.TempDir(), test.TempDir()
	resolved, resolveError := filepath.EvalSymlinks(directory)
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	recordedGitOnPath(test, bin, map[string]gitAnswer{
		gitCallKey(resolved, "rev-parse", "HEAD"):             {output: "0123"},
		gitCallKey(resolved, "ls-tree", "HEAD", "--", "it's"): {output: "nothing", exit: 128},
	})
	for _, row := range []struct {
		arguments []string
		output    string
		exit      int
	}{
		{[]string{"rev-parse", "HEAD"}, "0123\n", 0},
		{[]string{"ls-tree", "HEAD", "--", "it's"}, "nothing\n", 128},
		{[]string{"rev-parse", "main"}, "the recorded git has no answer for: " + resolved + ": rev-parse main\n", 2},
	} {
		command := exec.Command(filepath.Join(bin, "git"), row.arguments...)
		command.Dir = directory
		output, runError := command.CombinedOutput()
		exit := 0
		if exited := (*exec.ExitError)(nil); errors.As(runError, &exited) {
			exit = exited.ExitCode()
		}
		if string(output) != row.output || exit != row.exit || (exit == 0 && runError != nil) {
			test.Errorf("the git on the PATH answered %v with %q, %v; want %q, exit %d", row.arguments, output,
				runError, row.output, row.exit)
		}
	}
}

// reportedErrors stands in for a test, keeping what recordedGit says when it fails one.
type reportedErrors struct {
	said []string
}

func (reported *reportedErrors) Errorf(format string, arguments ...any) {
	reported.said = append(reported.said, fmt.Sprintf(format, arguments...))
}
