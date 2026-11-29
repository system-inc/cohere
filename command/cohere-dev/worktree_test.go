//go:build unix

package main

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// namedWorktree runs cohere-dev worktree in directory, and returns what it printed on each stream and its
// exit code.
func (fixture *repositoryFixture) namedWorktree(directory string, arguments ...string) (string, string, int) {
	fixture.test.Helper()
	command := exec.Command(fixture.wrapper, append([]string{"worktree"}, arguments...)...)
	command.Dir, command.Env = directory, fixture.environment
	var standardOutput bytes.Buffer
	var standardError bytes.Buffer
	command.Stdout, command.Stderr = &standardOutput, &standardError
	runError := command.Run()
	var exited *exec.ExitError
	if runError != nil && !errors.As(runError, &exited) {
		fixture.test.Fatalf("running cohere-dev worktree: %v", runError)
	}
	return standardOutput.String(), standardError.String(), command.ProcessState.ExitCode()
}

// namedWorktreePath is where the fixture's worktree of a name is made: beside the checkout of main.
func (fixture *repositoryFixture) namedWorktreePath(name string) string {
	return filepath.Join(filepath.Dir(fixture.repository), worktreePrefix+name)
}

// pinLibrary pins a library of two files into main as a submodule, checked out in the checkout of main, the
// way the repository fixture's submodule tests do, and returns its path there.
func (fixture *repositoryFixture) pinLibrary() string {
	fixture.test.Helper()
	library := fixture.test.TempDir()
	fixture.git(library, "init", "-q", "-b", "main")
	fixture.commit(library, "first.txt")
	fixture.commit(library, "second.txt")
	fixture.git(fixture.repository, "-c", "protocol.file.allow=always", "submodule", "add", "-q", library, "library")
	fixture.git(fixture.repository, "commit", "-q", "-m", "pin library")
	return filepath.Join(fixture.repository, "library")
}

// sameFile reports whether two paths name the same file, symlinks resolved: git may record a temporary
// directory through /private where the test's path has /var.
func sameFile(test *testing.T, one string, other string) bool {
	test.Helper()
	resolvedOne, oneError := filepath.EvalSymlinks(one)
	resolvedOther, otherError := filepath.EvalSymlinks(other)
	return oneError == nil && otherError == nil && resolvedOne == resolvedOther
}

// A new name makes a worktree at main beside the checkout of main, its submodule a symlink to that checkout's
// rather than a second copy, and prints its path as the only line on standard output, so a caller can cd to
// it. It runs from any worktree of the repository, here a's. With --branch the new worktree is on that branch, started
// by a real git switch -c in a tree whose submodule is a symlink.
func TestAWorktreeIsMadeAtMainWithItsSubmoduleLinked(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	library := fixture.pinLibrary()
	path := fixture.namedWorktreePath("tools")

	standardOutput, standardError, code := fixture.namedWorktree(fixture.worktree("a"), "tools", "--branch", "feature")
	if code != 0 {
		test.Fatalf("making a worktree exited %d:\n%s", code, standardError)
	}
	lines := strings.Split(strings.TrimSuffix(standardOutput, "\n"), "\n")
	if len(lines) != 1 || !sameFile(test, lines[0], path) {
		test.Errorf("standard output was %q, want %s as its only line", standardOutput, path)
	}
	if !strings.Contains(standardError, "created") {
		test.Errorf("it did not say it created the worktree:\n%s", standardError)
	}
	if branch := fixture.git(path, "branch", "--show-current"); branch != "feature" {
		test.Errorf("the new worktree is on %q, want the branch it was given, feature", branch)
	}
	if head, main := fixture.git(
		path,
		"rev-parse",
		"HEAD",
	), fixture.git(fixture.repository, "rev-parse", "main"); head != main {
		test.Errorf("the worktree is at %s, want main at %s", head, main)
	}
	info, statError := os.Lstat(filepath.Join(path, "library"))
	if statError != nil || info.Mode()&fs.ModeSymlink == 0 {
		test.Fatalf("the worktree's submodule is not a symlink (%v)", statError)
	}
	if !sameFile(test, filepath.Join(path, "library"), library) {
		test.Errorf("the worktree's submodule does not lead to the checkout of main's")
	}
	if _, statError := os.Stat(filepath.Join(path, "library", "second.txt")); statError != nil {
		test.Errorf("the linked submodule's files are not there: %v", statError)
	}
}

// A move takes the worktree to main with git switch, and with no other git that writes, relinks a submodule the switch
// left an empty directory, as git leaves one when a move changes its pin, and says how many files the move changed, as
// git's diff of the two heads names them. That a file the move did not change keeps its modification time, which Go's
// test cache keys it on and which is the verb's point, is git's own behavior: switch rewrites only the paths whose
// entries differ between the two trees (git's unpack-trees). The recorded git writes nothing, so it can't show that,
// and no test here holds it against a real git.
func TestAMoveSwitchesToMainRelinksItsSubmoduleAndCountsTheFilesItChanged(test *testing.T) {
	test.Parallel()
	fixture := newRecordedWorktreeFixture(test)
	path := fixture.path("tools")
	writeFiles(test, fixture.mainCheckout, map[string]string{"library/first.txt": "first.txt\n"})
	writeFiles(test, path, map[string]string{"base.txt": "base.txt\n"})
	if createDirectoryError := os.Mkdir(filepath.Join(path, "library"), 0o755); createDirectoryError != nil {
		test.Fatal(createDirectoryError)
	}

	standardOutput, standardError, code := fixture.worktree(fixture.movedAnswers(path, "changing.txt"), "tools")
	if code != 0 {
		test.Fatalf("moving the worktree exited %d:\n%s", code, standardError)
	}
	if moved := "cohere-dev: moved " + path + " from " + shortCommit(recordedWorktreeHead) + " to " +
		shortCommit(recordedMainHead) + ", 1 file changed\n"; !strings.Contains(standardError, moved) {
		test.Errorf("it did not say it moved the worktree to main and changed one file:\n%s", standardError)
	}
	if standardOutput != path+"\n" {
		test.Errorf("standard output was %q, want %s as its only line", standardOutput, path)
	}
	if info, statError := os.Lstat(
		filepath.Join(path, "library"),
	); statError != nil || info.Mode()&fs.ModeSymlink == 0 {
		test.Fatalf("the worktree's submodule is not a symlink after the move (%v)", statError)
	}
	if !sameFile(test, filepath.Join(path, "library"), filepath.Join(fixture.mainCheckout, "library")) {
		test.Errorf("the worktree's submodule does not lead to the checkout of main's")
	}
}

// A worktree with a changed tracked file, or a file git does not track, is refused by name and left as it
// was: a move would carry the change somewhere it was not made, or bury the file under work it has no part in.
// The recorded git answers only the reads before the refusal, so a switch or any other write would fail the run.
func TestAMoveRefusesADirtyWorktree(test *testing.T) {
	test.Parallel()
	fixture := newRecordedWorktreeFixture(test)
	path := fixture.path("tools")
	for _, row := range []struct {
		file   string
		files  map[string]string
		status string
	}{
		{"base.txt", map[string]string{"base.txt": "edited\n"}, " M base.txt"},
		{"notes.txt", map[string]string{"base.txt": "base.txt\n", "notes.txt": "mine\n"}, "?? notes.txt"},
	} {
		writeFiles(test, path, row.files)
		answers := fixture.located(path)
		answers[gitCallKey(path, "status", "--porcelain", "--ignore-submodules=all")] = gitAnswer{output: row.status}

		standardOutput, standardError, code := fixture.worktree(answers, "tools")
		if code != 2 || !strings.Contains(standardError, row.file) || standardOutput != "" {
			test.Errorf(
				"a worktree with %s not committed was not refused by name (exit %d):\n%s%s",
				row.file,
				code,
				standardOutput,
				standardError,
			)
		}
		for file, contents := range row.files {
			if read, readError := os.ReadFile(filepath.Join(path, file)); readError != nil || string(read) != contents {
				test.Errorf("%s holds %q (%v) after the refusal, want %q", file, read, readError, contents)
			}
		}
	}
}

// A worktree holding a commit main does not is refused, the commit named, and left where it was: a move
// would leave the commit reachable from nothing. The recorded git answers only the reads before the refusal, so a
// switch would fail the run.
func TestAMoveRefusesAWorktreeWithACommitNotOnMain(test *testing.T) {
	test.Parallel()
	fixture := newRecordedWorktreeFixture(test)
	path := fixture.path("tools")
	writeFiles(test, path, map[string]string{"base.txt": "base.txt\n", "unlanded.txt": "unlanded.txt\n"})
	answers := fixture.located(path)
	answers[gitCallKey(path, "status", "--porcelain", "--ignore-submodules=all")] = gitAnswer{}
	answers[gitCallKey(path, "log", "--oneline", "--cherry-pick", "--right-only", "main...HEAD")] = gitAnswer{
		output: recordedOwnCommit + " add unlanded.txt",
	}

	standardOutput, standardError, code := fixture.worktree(answers, "tools")
	if code != 2 ||
		!strings.Contains(standardError, recordedOwnCommit) ||
		!strings.Contains(standardError, "add unlanded.txt") ||
		!strings.Contains(standardError, "land them") ||
		standardOutput != "" {
		test.Errorf(
			"a worktree with a commit not on main was not refused, naming it (exit %d):\n%s%s",
			code,
			standardOutput,
			standardError,
		)
	}
}

// A worktree whose commit came home to main by cherry-pick, as a lead brings a hand's unit home, moves: the
// commit has a new hash on main, and its patch is there. What cohere-dev asks is the log of the worktree's commits
// whose patch main does not hold (`--cherry-pick --right-only main...HEAD`), which git answers empty here, where
// `main..HEAD` would still list the commit.
func TestAMoveTakesAWorktreeWhoseCommitWasCherryPickedOntoMain(test *testing.T) {
	test.Parallel()
	fixture := newRecordedWorktreeFixture(test)
	path := fixture.path("tools")
	writeFiles(test, path, map[string]string{"base.txt": "base.txt\n", "picked.txt": "picked.txt\n"})

	_, standardError, code := fixture.worktree(fixture.movedAnswers(path, "later.txt"), "tools")
	if code != 0 {
		test.Fatalf("a worktree whose commit main holds by cherry-pick was refused (exit %d):\n%s", code, standardError)
	}
	if moved := "to " + shortCommit(recordedMainHead) + ", 1 file changed"; !strings.Contains(standardError, moved) {
		test.Errorf("it did not say it moved the worktree to main:\n%s", standardError)
	}
}

// A path that exists and is not one of the repository's worktrees, here a directory of someone else's files, is
// refused and left alone: whatever it is, it is not this verb's to move. The recorded git lists only the checkout of
// main and answers no worktree add, so the path could not be made a worktree.
func TestAWorktreeRefusesAPathThatIsNotOneOfTheRepositorys(test *testing.T) {
	test.Parallel()
	fixture := newRecordedWorktreeFixture(test)
	path := fixture.path("tools")
	writeFiles(test, path, map[string]string{"theirs.txt": "theirs\n"})

	standardOutput, standardError, code := fixture.worktree(fixture.located(), "tools")
	if code != 2 || !strings.Contains(standardError, "is not a worktree of") || standardOutput != "" {
		test.Errorf(
			"a path that is not a worktree of the repository was not refused (exit %d):\n%s%s",
			code,
			standardOutput,
			standardError,
		)
	}
	if contents, readError := os.ReadFile(
		filepath.Join(path, "theirs.txt"),
	); readError != nil || string(contents) != "theirs\n" {
		test.Errorf("the refused path's file holds %q (%v)", contents, readError)
	}
}

// A name that can't be part of a directory's name, or is the remove subcommand's, is refused, and nothing is
// made. It is refused before git is asked anything, so the recorded git holds no answer at all.
func TestAWorktreeRefusesABadName(test *testing.T) {
	test.Parallel()
	fixture := newRecordedWorktreeFixture(test)
	for _, arguments := range [][]string{
		{"Tools"},
		{"_tools"},
		{"tools/inner"},
		{"to ols"},
		{"../tools"},
		{},
		{"--branch", "x", "remove"},
		{"remove", "remove"},
	} {
		standardOutput, standardError, code := fixture.worktree(map[string]gitAnswer{}, arguments...)
		if code != 2 || !strings.Contains(standardError, "usage: cohere-dev worktree") || standardOutput != "" {
			test.Errorf(
				"worktree %q was not refused with exit 2 and the usage (exit %d):\n%s%s",
				arguments,
				code,
				standardOutput,
				standardError,
			)
		}
	}
	entries, readDirectoryError := os.ReadDir(filepath.Dir(fixture.mainCheckout))
	if readDirectoryError != nil {
		test.Fatal(readDirectoryError)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), worktreePrefix) {
			test.Errorf("a refused name made %s", entry.Name())
		}
	}
}

// --branch starts that branch at main in the worktree after a move, by git switch -c there, and a branch that exists
// already is refused in git's own words. A make with --branch is TestAWorktreeIsMadeAtMainWithItsSubmoduleLinked's,
// against a real git.
func TestAWorktreeStartsTheBranchItIsGiven(test *testing.T) {
	test.Parallel()
	fixture := newRecordedWorktreeFixture(test)
	path := fixture.path("tools")
	writeFiles(test, path, map[string]string{"base.txt": "base.txt\n"})
	movedOnto := func(branch string, switched gitAnswer, arguments ...string) (string, string, int) {
		test.Helper()
		answers := fixture.movedAnswers(path, "later.txt")
		answers[gitCallKey(path, "switch", "-c", branch)] = switched
		return fixture.worktree(answers, append([]string{"tools"}, arguments...)...)
	}
	onBranchAtMain := func(branch string, standardOutput string, standardError string, code int) {
		test.Helper()
		if code != 0 {
			test.Fatalf("moving the worktree onto branch %s exited %d:\n%s", branch, code, standardError)
		}
		if !strings.Contains(standardError, "to "+shortCommit(recordedMainHead)) ||
			!strings.Contains(standardError, path+" is on a new branch "+branch+"\n") {
			test.Errorf("it did not say it moved the worktree to main and onto %s:\n%s", branch, standardError)
		}
		if standardOutput != path+"\n" {
			test.Errorf("standard output was %q, want %s as its only line", standardOutput, path)
		}
	}
	standardOutput, standardError, code := movedOnto(
		"feature",
		gitAnswer{output: "Switched to a new branch 'feature'"},
		"--branch",
		"feature",
	)
	onBranchAtMain("feature", standardOutput, standardError, code)

	if _, standardError, code := movedOnto(
		"feature",
		gitAnswer{output: "fatal: a branch named 'feature' already exists", exit: 128},
		"--branch",
		"feature",
	); code == 0 || !strings.Contains(standardError, "already exists") {
		test.Errorf("a branch that exists was not refused in git's words (exit %d):\n%s", code, standardError)
	}
	standardOutput, standardError, code = movedOnto(
		"next",
		gitAnswer{output: "Switched to a new branch 'next'"},
		"--branch=next",
	)
	onBranchAtMain("next", standardOutput, standardError, code)
}

// remove retires a clean worktree: its directory goes, git no longer lists it, and the checkout of main's
// submodule, which the worktree's symlink led to, keeps every file.
func TestRemoveRetiresACleanWorktreeAndKeepsMainsSubmodule(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	library := fixture.pinLibrary()
	path := fixture.namedWorktreePath("tools")
	if _, standardError, code := fixture.namedWorktree(fixture.repository, "tools"); code != 0 {
		test.Fatalf("making a worktree exited %d:\n%s", code, standardError)
	}

	standardOutput, standardError, code := fixture.namedWorktree(fixture.repository, "remove", "tools")
	if code != 0 || !strings.Contains(standardError, "removed") {
		test.Fatalf("removing a clean worktree exited %d:\n%s%s", code, standardOutput, standardError)
	}
	if _, statError := os.Lstat(path); !errors.Is(statError, fs.ErrNotExist) {
		test.Errorf("the removed worktree's directory is still there (%v)", statError)
	}
	if listing := fixture.git(
		fixture.repository,
		"worktree",
		"list",
		"--porcelain",
	); strings.Contains(listing, worktreePrefix+"tools") {
		test.Errorf("git still lists the removed worktree:\n%s", listing)
	}
	for _, file := range []string{"first.txt", "second.txt", ".git"} {
		if _, statError := os.Stat(filepath.Join(library, file)); statError != nil {
			test.Errorf("the checkout of main's submodule lost %s: %v", file, statError)
		}
	}
	if status := fixture.git(library, "status", "--porcelain"); status != "" {
		test.Errorf("the checkout of main's submodule changed:\n%s", status)
	}
}

// remove refuses, as a move does, a worktree with work in it, here a file not committed and then a commit
// not on main, and leaves it in place, its submodule still a symlink. The recorded git answers only the reads before
// the refusal, so git's worktree remove or prune would fail the run.
func TestRemoveRefusesAWorktreeHoldingWork(test *testing.T) {
	test.Parallel()
	fixture := newRecordedWorktreeFixture(test)
	path := fixture.path("tools")
	writeFiles(test, fixture.mainCheckout, map[string]string{"library/first.txt": "first.txt\n"})
	writeFiles(test, path, map[string]string{"base.txt": "base.txt\n", "notes.txt": "mine\n"})
	if symlinkError := os.Symlink(
		filepath.Join(fixture.mainCheckout, "library"),
		filepath.Join(path, "library"),
	); symlinkError != nil {
		test.Fatal(symlinkError)
	}
	for _, row := range []struct {
		named  string
		status string
		log    string
	}{
		{"notes.txt", "?? notes.txt", ""},
		{"keep my notes", "", recordedOwnCommit + " keep my notes"},
	} {
		answers := fixture.located(path)
		answers[gitCallKey(path, "status", "--porcelain", "--ignore-submodules=all")] = gitAnswer{output: row.status}
		// The log is asked only of a worktree whose status is clean.
		if row.status == "" {
			answers[gitCallKey(path, "log", "--oneline", "--cherry-pick", "--right-only", "main...HEAD")] = gitAnswer{
				output: row.log,
			}
		}

		_, standardError, code := fixture.worktree(answers, "remove", "tools")
		if code != 2 || !strings.Contains(standardError, row.named) {
			test.Errorf(
				"removing a worktree holding work was not refused naming %q (exit %d):\n%s",
				row.named,
				code,
				standardError,
			)
		}
		if _, statError := os.Stat(filepath.Join(path, "base.txt")); statError != nil {
			test.Errorf("the refused worktree lost its files: %v", statError)
		}
		if info, statError := os.Lstat(
			filepath.Join(path, "library"),
		); statError != nil || info.Mode()&fs.ModeSymlink == 0 {
			test.Errorf("the refused worktree's submodule is no longer a symlink (%v)", statError)
		}
	}
}
