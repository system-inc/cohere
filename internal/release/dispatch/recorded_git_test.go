package dispatch

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// The launcher asks git beside the `HEAD` it reads from files: a commit's tree (`git archive`), an object a commit
// names (`git rev-parse`), and whether a working tree is modified (`git status`). A test answers from a replay of what
// git really printed, a table keyed by the exact argument list, so every flag the launcher passes is held: an argument
// list the table has no answer for fails the test, naming it. In process the replay is the git a Paths runs; in a
// launched child it is this test binary, reached through a link named git on the child's own PATH, reading the same
// table from the file gitReplayVariable names.
//
// Every answer was recorded on 2026-11-25 with git 2.54.0 (Apple Git-157) on this Mac, isolated from any configuration
// and with fixed author and committer dates, over fixtures made once by hand, as each fixture's comment says. The
// archives are git's own tar bytes, in testdata/recorded_git.

// gitReplayVariable names the file a launched child's git replays from.
const gitReplayVariable = "COHERE_DISPATCH_TEST_GIT_REPLAY"

// gitReplay is git's recorded answers.
type gitReplay struct {
	test *testing.T
	lock sync.Mutex

	// Directories name each directory git is asked in by the placeholder the keys use for it.
	Directories map[string]string `json:"directories"`

	// Answers are what git printed, by key: the directory's placeholder and every argument, one space apart.
	Answers map[string][]byte `json:"answers"`

	// Failures are what git printed to standard error, by the same keys, for each question git failed: it printed
	// nothing to standard output and exited 128.
	Failures map[string]string `json:"failures"`
}

// newGitReplay is a replay with no answers yet, for git asked in directories, each named by its placeholder.
//
// Each directory is named as given and with its links resolved, the way a launched child finds it (macOS's /tmp and
// /var are links to /private).
func newGitReplay(test *testing.T, directories map[string]string) *gitReplay {
	named := map[string]string{}
	for directory, placeholder := range directories {
		named[directory] = placeholder
		if resolved, resolveError := filepath.EvalSymlinks(directory); resolveError == nil {
			named[resolved] = placeholder
		}
	}
	return &gitReplay{test: test, Directories: named, Answers: map[string][]byte{}, Failures: map[string]string{}}
}

// answer records what git printed when asked arguments in the directory placeholder names, from now on in place of any
// failure recorded for the same question.
func (replay *gitReplay) answer(placeholder string, output []byte, arguments ...string) {
	replay.lock.Lock()
	defer replay.lock.Unlock()
	key := strings.Join(append([]string{placeholder}, arguments...), " ")
	delete(replay.Failures, key)
	replay.Answers[key] = output
}

// fail records that git failed when asked arguments in the directory placeholder names, printing standardError, from
// now on in place of any answer recorded for the same question.
func (replay *gitReplay) fail(placeholder string, standardError string, arguments ...string) {
	replay.lock.Lock()
	defer replay.lock.Unlock()
	key := strings.Join(append([]string{placeholder}, arguments...), " ")
	delete(replay.Answers, key)
	replay.Failures[key] = standardError
}

// run is git asked arguments in directory, as Paths runs it: the recorded answer written to standardOutput, a recorded
// failure in the shape runGit gives it, or an error, and a failed test, naming the argument list nothing recorded.
func (replay *gitReplay) run(directory string, standardOutput io.Writer, arguments ...string) error {
	replay.lock.Lock()
	output, refusal := replayGit(replay.Directories, replay.Answers, replay.Failures, directory, arguments)
	replay.lock.Unlock()
	if failure, failed := errors.AsType[recordedFailure](refusal); failed {
		return fmt.Errorf("git %s: exit status 128: %s", strings.Join(arguments, " "), failure.standardError)
	}
	if refusal != nil {
		replay.test.Error(refusal)
		return refusal
	}
	_, writeError := standardOutput.Write(output)
	return writeError
}

// writeFile writes the table where a launched child's git reads it, returning the variable that names it.
func (replay *gitReplay) writeFile() string {
	replay.test.Helper()
	replay.lock.Lock()
	defer replay.lock.Unlock()
	contents, marshalError := json.Marshal(replay)
	if marshalError != nil {
		replay.test.Fatal(marshalError)
	}
	path := filepath.Join(replay.test.TempDir(), "git-replay.json")
	writeFile(replay.test, path, string(contents))
	return gitReplayVariable + "=" + path
}

// replayGit is the recorded answer to git asked arguments in directory, or the recordedFailure git gave.
func replayGit(
	directories map[string]string,
	answers map[string][]byte,
	failures map[string]string,
	directory string,
	arguments []string,
) ([]byte, error) {
	placeholder, named := directories[directory]
	if !named {
		return nil, fmt.Errorf("git was asked %q in %s, a directory no recording names", arguments, directory)
	}
	key := strings.Join(append([]string{placeholder}, arguments...), " ")
	if standardError, failed := failures[key]; failed {
		return nil, recordedFailure{standardError: standardError}
	}
	output, recorded := answers[key]
	if !recorded {
		return nil, fmt.Errorf("git was asked `%s`, which no recording answers", key)
	}
	return output, nil
}

// recordedArchive is a tar git printed, from testdata/recorded_git.
func recordedArchive(test *testing.T, name string) []byte {
	test.Helper()
	contents, readError := os.ReadFile(filepath.Join("testdata", "recorded_git", name))
	if readError != nil {
		test.Fatal(readError)
	}
	return contents
}

// recordedGitDirectory is a directory holding one file, git, a link to this test binary, which replays git when it is
// run by that name. Put first on a launched child's PATH, it is the git that child runs.
func recordedGitDirectory(test *testing.T) string {
	test.Helper()
	executable, executableError := os.Executable()
	if executableError != nil {
		test.Fatal(executableError)
	}
	directory := test.TempDir()
	if symlinkError := os.Symlink(executable, filepath.Join(directory, "git"+executableSuffix)); symlinkError != nil {
		test.Fatal(symlinkError)
	}
	return directory
}

// playsRecordedGit reports whether this test binary was run as git.
func playsRecordedGit() bool {
	return strings.TrimSuffix(filepath.Base(os.Args[0]), executableSuffix) == "git"
}

// playRecordedGit is git run as `git -C <directory> <arguments>` in a launched child: the answer the table in the file
// gitReplayVariable names holds for it.
func playRecordedGit(arguments []string) ([]byte, error) {
	if len(arguments) < 2 || arguments[0] != "-C" {
		return nil, fmt.Errorf("git was asked %q without -C, so no directory is named", arguments)
	}
	path := os.Getenv(gitReplayVariable)
	if path == "" {
		return nil, errors.New(gitReplayVariable + " names no replay")
	}
	contents, readError := os.ReadFile(path)
	if readError != nil {
		return nil, readError
	}
	replay := gitReplay{}
	if unmarshalError := json.Unmarshal(contents, &replay); unmarshalError != nil {
		return nil, unmarshalError
	}
	return replayGit(replay.Directories, replay.Answers, replay.Failures, arguments[1], arguments[2:])
}
