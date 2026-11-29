//go:build unix

package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The commits and objects the recorded git names: the named worktree's head before a move, main's, a commit of the
// worktree's own, the pin of main's submodule, library, and the blob of every file the index lists.
const (
	recordedWorktreeHead = "4f1c2a9e0b3d5f7a9c1e3b5d7f9a1c3e5b7d9f1a"
	recordedMainHead     = "9a8b7c6d5e4f3a2b1c0d9e8f7a6b5c4d3e2f1a0b"
	recordedOwnCommit    = "5e6f7a8"
	recordedLibraryPin   = "2b4d6f8a0c1e3a5c7e9b1d3f5a7c9e1b3d5f7a9c"
	recordedBlob         = "e69de29bb2d1d6434b8b29ae775ad8c2e48c5391"
)

// recordedIndex is the named worktree's index as `git ls-files --stage -z` lists it: two files and the submodule.
const recordedIndex = "100644 " + recordedBlob + " 0\tbase.txt\x00" +
	"100644 " + recordedBlob + " 0\tchanging.txt\x00" +
	"160000 " + recordedLibraryPin + " 0\tlibrary\x00"

// recordedWorktreeFixture is a checkout of main and the directory beside it where named worktrees go, for a test that
// runs a built cohere-dev worktree over a recorded git. The paths are real directories, since cohere-dev stats, reads
// and resolves them, and every git call is answered from the test's table (recordedGitOnPath), so a run starts no real
// git and a call the table does not hold fails it.
type recordedWorktreeFixture struct {
	test         *testing.T
	wrapper      string
	mainCheckout string
}

func newRecordedWorktreeFixture(test *testing.T) *recordedWorktreeFixture {
	test.Helper()
	// Resolved: the recorded git keys each call by its working directory with symlinks resolved, and macOS reaches its
	// temporary directory through one.
	root, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	fixture := &recordedWorktreeFixture{
		test:         test,
		wrapper:      builtWrapper(test),
		mainCheckout: filepath.Join(root, "main"),
	}
	writeFiles(test, fixture.mainCheckout, map[string]string{"base.txt": "base.txt\n"})
	writeFiles(test, fixture.otherCheckout(), map[string]string{"base.txt": "base.txt\n"})
	return fixture
}

// otherCheckout is a worktree of the repository on a branch of its own, other, which git lists before the checkout of
// main, so a run that took any branch's checkout for main's would ask its git there, which the recorded git refuses.
func (fixture *recordedWorktreeFixture) otherCheckout() string {
	return filepath.Join(filepath.Dir(fixture.mainCheckout), "other")
}

// path is where the worktree of a name is: beside the checkout of main.
func (fixture *recordedWorktreeFixture) path(name string) string {
	return filepath.Join(filepath.Dir(fixture.mainCheckout), worktreePrefix+name)
}

// located is git's answers to what every run asks first, from the checkout of main where each test runs it: the
// repository's top, and its worktrees, the other checkout on its branch, the checkout of main on main and each one
// given detached.
func (fixture *recordedWorktreeFixture) located(worktrees ...string) map[string]gitAnswer {
	listed := []string{
		"worktree " + fixture.otherCheckout() + "\nHEAD " + recordedWorktreeHead + "\nbranch refs/heads/other",
		"worktree " + fixture.mainCheckout + "\nHEAD " + recordedMainHead + "\nbranch refs/heads/main",
	}
	for _, worktree := range worktrees {
		listed = append(listed, "worktree "+worktree+"\nHEAD "+recordedWorktreeHead+"\ndetached")
	}
	return map[string]gitAnswer{
		gitCallKey(fixture.mainCheckout, "rev-parse", "--show-toplevel"):    {output: fixture.mainCheckout},
		gitCallKey(fixture.mainCheckout, "worktree", "list", "--porcelain"): {output: strings.Join(listed, "\n\n")},
	}
}

// movedAnswers is git's answers to a whole move of the worktree at path to main, the worktree clean and holding no
// commit main does not: its head before the switch and main's after it, the switch, its index, and changed, the files
// git's diff of the two heads names.
func (fixture *recordedWorktreeFixture) movedAnswers(path string, changed string) map[string]gitAnswer {
	answers := fixture.located(path)
	answers[gitCallKey(path, "status", "--porcelain", "--ignore-submodules=all")] = gitAnswer{}
	answers[gitCallKey(path, "log", "--oneline", "--cherry-pick", "--right-only", "main...HEAD")] = gitAnswer{}
	answers[gitCallKey(path, "rev-parse", "HEAD")] = gitAnswer{
		output: recordedWorktreeHead,
		then:   []gitAnswer{{output: recordedMainHead}},
	}
	answers[gitCallKey(path, "switch", "--detach", "main")] = gitAnswer{
		output: "HEAD is now at " + recordedMainHead[:7] + " change changing.txt",
	}
	answers[gitCallKey(path, "ls-files", "--stage", "-z")] = gitAnswer{output: recordedIndex}
	answers[gitCallKey(path, "diff", "--name-only", recordedWorktreeHead, recordedMainHead)] = gitAnswer{
		output: changed,
	}
	return answers
}

// worktree runs cohere-dev worktree with arguments from the checkout of main, git answered from answers, and returns
// what it printed on each stream and its exit code. A call answers does not hold fails the test: the recorded git
// refuses it, and cohere-dev says git's refusal in the failure it reports. So does an answer the run never asks for,
// once the test is done (recordedGitOnPath), so a table holds exactly the calls its path makes.
func (fixture *recordedWorktreeFixture) worktree(
	answers map[string]gitAnswer,
	arguments ...string,
) (string, string, int) {
	fixture.test.Helper()
	bin := fixture.test.TempDir()
	recordedGitOnPath(fixture.test, bin, answers)
	command := exec.Command(fixture.wrapper, append([]string{"worktree"}, arguments...)...)
	command.Dir = fixture.mainCheckout
	command.Env = append(outsideThePool(os.Environ()), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	var standardOutput bytes.Buffer
	var standardError bytes.Buffer
	command.Stdout, command.Stderr = &standardOutput, &standardError
	runError := command.Run()
	var exited *exec.ExitError
	if runError != nil && !errors.As(runError, &exited) {
		fixture.test.Fatalf("running cohere-dev worktree: %v", runError)
	}
	if strings.Contains(standardError.String(), "the recorded git has no answer for") {
		fixture.test.Errorf(
			"cohere-dev worktree %q asked git what the test recorded no answer for:\n%s",
			arguments,
			standardError.String(),
		)
	}
	return standardOutput.String(), standardError.String(), command.ProcessState.ExitCode()
}
