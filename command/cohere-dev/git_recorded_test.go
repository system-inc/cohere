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
	"sync"
	"testing"

	"github.com/system-inc/cohere/internal/testing/executable_testing"
)

// gitAnswer is git's recorded answer to one call: what it printed, and its exit, 0 when it succeeded. An output holding
// a zero byte is a -z listing, each record ending in one, and is given byte for byte, as git prints it; any other is
// given as a line. then is what the same call answers when it is made again, in order, the last of them for every call
// after: a move reads `HEAD` before its switch and again after it.
type gitAnswer struct {
	output string
	exit   int
	then   []gitAnswer
}

// answerAt is answer's answer to a call made for the time given, counted from 0.
func answerAt(answer gitAnswer, made int) gitAnswer {
	if made == 0 || len(answer.then) == 0 {
		return answer
	}
	return answer.then[min(made, len(answer.then))-1]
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
	// made counts the calls to each key, for an answer with then; the reader may be called from several goroutines.
	var madeLock sync.Mutex
	made := map[string]int{}
	return func(directory string, arguments ...string) (string, error) {
		key := gitCallKey(directory, arguments...)
		recordedAnswer, recorded := answers[key]
		if !recorded {
			// Errorf, not Fatalf: the reader may be called from a goroutine of the code under test.
			test.Errorf("git was asked %q, which the test recorded no answer for", key)
			return "", errors.New("no recorded answer")
		}
		madeLock.Lock()
		answer := answerAt(recordedAnswer, made[key])
		made[key]++
		madeLock.Unlock()
		if answer.exit != 0 {
			return answer.output, fmt.Errorf("git %s: exit status %d", strings.Join(arguments, " "), answer.exit)
		}
		return answer.output, nil
	}
}

// recordedGitOnPath writes answers as a git in bin, for a test that runs a built cohere-dev as a child with bin first
// on its PATH. It answers each call from answers, keyed by gitCallKey with the child's working directory, symlinks
// resolved, and refuses any other call with exit 2, saying so on standard error, so the child starts no real git. An
// answer with then counts its calls in a file in bin.
func recordedGitOnPath(test *testing.T, bin string, answers map[string]gitAnswer) {
	test.Helper()
	var script strings.Builder
	script.WriteString("#!/bin/sh\ncase \"$(pwd -P): $*\" in\n")
	for index, key := range slices.Sorted(maps.Keys(answers)) {
		answer := answers[key]
		if len(answer.then) == 0 {
			fmt.Fprintf(&script, "%s) %s ;;\n", shellQuoted(key), givenAnswer(answer))
			continue
		}
		counter := shellQuoted(filepath.Join(bin, fmt.Sprintf("made-%d", index)))
		fmt.Fprintf(&script, "%s) made=$(cat %s 2>/dev/null || echo 0); echo $((made + 1)) > %s\ncase $made in\n",
			shellQuoted(key), counter, counter)
		for made := range answer.then {
			fmt.Fprintf(&script, "%d) %s ;;\n", made, givenAnswer(answerAt(answer, made)))
		}
		fmt.Fprintf(&script, "*) %s ;;\nesac ;;\n", givenAnswer(answerAt(answer, len(answer.then))))
	}
	script.WriteString("esac\necho \"the recorded git has no answer for: $(pwd -P): $*\" >&2\nexit 2\n")
	if writeError := executable_testing.WriteFile(filepath.Join(bin, "git"), []byte(script.String()),
		0o755); writeError != nil {
		test.Fatal(writeError)
	}
}

// givenAnswer is the shell that gives one recorded answer and exits as it did: a -z listing's records each with the
// zero byte after it, any other output as a line.
func givenAnswer(answer gitAnswer) string {
	if strings.Contains(answer.output, "\x00") {
		records := strings.Split(strings.TrimSuffix(answer.output, "\x00"), "\x00")
		quoted := make([]string, 0, len(records))
		for _, record := range records {
			quoted = append(quoted, shellQuoted(record))
		}
		return fmt.Sprintf("printf '%%s\\000' %s; exit %d", strings.Join(quoted, " "), answer.exit)
	}
	return fmt.Sprintf("printf '%%s\\n' %s; exit %d", shellQuoted(answer.output), answer.exit)
}

// The recorded git answers what it holds, its exit an error as gitOutput's would be, a call made again its later
// answers in order, and fails the test on a call it holds no answer for, naming it; the one on the PATH does the same
// from a child's working directory, and gives a -z listing byte for byte.
func TestARecordedGitAnswersOnlyWhatItHolds(test *testing.T) {
	test.Parallel()
	answers := map[string]gitAnswer{
		gitCallKey("/a", "rev-parse", "HEAD"):             {output: "0123"},
		gitCallKey("/a", "ls-tree", "HEAD", "--", "it's"): {output: "nothing", exit: 128},
		gitCallKey("/a", "rev-parse", "--short", "HEAD"):  {output: "before", then: []gitAnswer{{output: "after"}}},
	}
	git := recordedGit(test, answers)
	if output, gitError := git("/a", "rev-parse", "HEAD"); output != "0123" || gitError != nil {
		test.Errorf("a recorded success read %q, %v", output, gitError)
	}
	for _, want := range []string{"before", "after", "after"} {
		if output, gitError := git("/a", "rev-parse", "--short", "HEAD"); output != want || gitError != nil {
			test.Errorf("a call made again read %q, %v; want %q", output, gitError, want)
		}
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
	listing := "100644 " + strings.Repeat("a", 40) + " 0\tit's here\x00" +
		"160000 " + strings.Repeat("b", 40) + " 0\tlibrary\x00"
	recordedGitOnPath(test, bin, map[string]gitAnswer{
		gitCallKey(resolved, "rev-parse", "HEAD"):             {output: "0123"},
		gitCallKey(resolved, "ls-tree", "HEAD", "--", "it's"): {output: "nothing", exit: 128},
		gitCallKey(resolved, "rev-parse", "--short", "HEAD"):  {output: "before", then: []gitAnswer{{output: "after"}}},
		gitCallKey(resolved, "ls-files", "--stage", "-z"):     {output: listing},
	})
	for _, row := range []struct {
		arguments []string
		output    string
		exit      int
	}{
		{[]string{"rev-parse", "HEAD"}, "0123\n", 0},
		{[]string{"ls-tree", "HEAD", "--", "it's"}, "nothing\n", 128},
		{[]string{"rev-parse", "--short", "HEAD"}, "before\n", 0},
		{[]string{"rev-parse", "--short", "HEAD"}, "after\n", 0},
		{[]string{"rev-parse", "--short", "HEAD"}, "after\n", 0},
		{[]string{"ls-files", "--stage", "-z"}, listing, 0},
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
