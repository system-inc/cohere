//go:build unix

package main

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// namedWorktree runs steward worktree in directory, and returns what it printed on each stream and its
// exit code.
func (fixture *repositoryFixture) namedWorktree(directory string, arguments ...string) (string, string, int) {
	fixture.test.Helper()
	command := exec.Command(fixture.wrapper, append([]string{"worktree"}, arguments...)...)
	command.Dir, command.Env = directory, fixture.environment
	var standardOutput bytes.Buffer
	var standardError bytes.Buffer
	command.Stdout, command.Stderr = &standardOutput, &standardError
	fixture.waitsForSweep()
	runError := command.Run()
	var exited *exec.ExitError
	if runError != nil && !errors.As(runError, &exited) {
		fixture.test.Fatalf("running steward worktree: %v", runError)
	}
	return standardOutput.String(), standardError.String(), command.ProcessState.ExitCode()
}

// poolPlace is where file is in the pool's directory of the fixture's own home.
func (fixture *repositoryFixture) poolPlace(file string) string {
	return filepath.Join(userCacheDirectoryIn(fixture.home), "cohere", "test-slots", file)
}

// waitsForSweep has the end of the test wait for a sweep one of its makes started, before the folders it works in are
// taken away, so none outlives its test.
func (fixture *repositoryFixture) waitsForSweep() {
	if fixture.sweepWaited {
		return
	}
	fixture.sweepWaited = true
	// As it is now, before a test puts a git of its own on the path.
	environment := slices.Clone(fixture.environment)
	fixture.test.Cleanup(func() {
		if _, statError := os.Lstat(fixture.poolPlace(sweepLock)); statError != nil {
			// No sweep was ever started.
			return
		}
		// One that leaves what a test planted exits 1, and has waited all the same.
		if said, code := fixture.runsSweep(environment); code != 0 && code != 1 {
			fixture.test.Errorf("waiting for the sweep as the test ends exited %d:\n%s", code, said)
		}
	})
}

// runsSweep runs a sweep in the foreground in environment, which waits for one at work, deletes what is left and
// retires nothing. It says what it does in the log, as one a make starts does. It returns that and its exit code.
func (fixture *repositoryFixture) runsSweep(environment []string) (string, int) {
	fixture.test.Helper()
	// The bound is only for a sweep that never ends.
	bounded, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	command := exec.CommandContext(bounded, fixture.wrapper, sweepWorktreesVerb)
	command.Dir, command.Env = fixture.repository, environment
	before := fixture.sweepLogged()
	log, openError := os.OpenFile(fixture.poolPlace(sweepLog), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if openError != nil {
		fixture.test.Fatal(openError)
	}
	command.Stdout, command.Stderr = log, log
	runError := errors.Join(command.Run(), log.Close())
	said := strings.TrimPrefix(fixture.sweepLogged(), before)
	var exited *exec.ExitError
	if runError != nil && !errors.As(runError, &exited) || bounded.Err() != nil {
		fixture.test.Errorf("running the sweep: %v\n%s", errors.Join(runError, bounded.Err()), said)
	}
	return said, command.ProcessState.ExitCode()
}

// sweepLogged is what the sweeps of the fixture's pool said, empty when none said anything.
func (fixture *repositoryFixture) sweepLogged() string {
	fixture.test.Helper()
	contents, readError := os.ReadFile(fixture.poolPlace(sweepLog))
	if readError != nil && !errors.Is(readError, fs.ErrNotExist) {
		fixture.test.Fatal(readError)
	}
	return string(contents)
}

// holdsSweepOff takes the sweep's lock of the fixture's pool, waiting for a sweep at work, and returns what lets it go.
// While it is held no make starts a sweep.
func (fixture *repositoryFixture) holdsSweepOff() func() {
	fixture.test.Helper()
	lock, openError := os.OpenFile(fixture.poolPlace(sweepLock), os.O_CREATE|os.O_RDWR, 0o644)
	if openError != nil {
		fixture.test.Fatal(openError)
	}
	if waitError := waitForLock(lock); waitError != nil {
		fixture.test.Fatal(waitError)
	}
	return func() {
		unlockFile(lock)
		// Ignored: the lock file is never written, and its lock is let go above.
		_ = lock.Close()
	}
}

// swept waits until the sweep the last make started is done, by its lock, which that make took before it returned, and
// returns what every sweep of the fixture's pool said. Where the make started none it returns at once.
func (fixture *repositoryFixture) swept() string {
	fixture.test.Helper()
	fixture.holdsSweepOff()()
	return fixture.sweepLogged()
}

// deletesWhatLeft waits until every file a make left for the background is deleted, fails the test unless the sweep
// then exits with want, and returns what it said.
func (fixture *repositoryFixture) deletesWhatLeft(want int) string {
	fixture.test.Helper()
	said, code := fixture.runsSweep(fixture.environment)
	if code != want {
		fixture.test.Errorf("the sweep exited %d, want %d:\n%s", code, want, said)
	}
	return said
}

// namedWorktreePath is where the fixture's worktree of a name is made: beside the checkout of main.
func (fixture *repositoryFixture) namedWorktreePath(name string) string {
	return filepath.Join(filepath.Dir(fixture.repository), worktreePrefix+name)
}

// pinLibrary pins a library of two files into main as a submodule, checked out in the checkout of main, the
// way the repository fixture's submodule tests do, and returns its path there.
func (fixture *repositoryFixture) pinLibrary() string {
	fixture.test.Helper()
	checkout, _ := fixture.pinLibraryFrom()
	return checkout
}

// pinLibraryFrom pins the library as pinLibrary does, and returns both its path in the checkout of main and the
// repository it was cloned from, its origin, where a test commits what the checkout of main has never fetched.
func (fixture *repositoryFixture) pinLibraryFrom() (string, string) {
	fixture.test.Helper()
	library := fixture.test.TempDir()
	fixture.git(library, "init", "-q", "-b", "main")
	fixture.commit(library, "first.txt")
	fixture.commit(library, "second.txt")
	fixture.git(fixture.repository, "-c", "protocol.file.allow=always", "submodule", "add", "-q", library, "library")
	fixture.git(fixture.repository, "commit", "-q", "-m", "pin library")
	return filepath.Join(fixture.repository, "library"), library
}

// copiedAt fails the test unless the worktree's library is a checkout of its own, not a symlink, copied from the
// checkout of main's library repository, its head at pin.
func (fixture *repositoryFixture) copiedAt(path string, library string, pin string) {
	fixture.test.Helper()
	fixture.copiedAtPlace(path, "library", library, pin)
}

// copiedAtPlace is copiedAt for a worktree whose commit holds the library at place, slash-separated, beneath it.
func (fixture *repositoryFixture) copiedAtPlace(path string, place string, library string, pin string) {
	fixture.test.Helper()
	copied := filepath.Join(path, filepath.FromSlash(place))
	fileInformation, statError := os.Lstat(copied)
	if statError != nil || fileInformation.Mode()&fs.ModeSymlink != 0 || !fileInformation.IsDir() {
		fixture.test.Fatalf("the worktree's submodule is not a directory of its own (%v)", statError)
	}
	listed := fixture.git(library, "worktree", "list", "--porcelain")
	isListed := false
	for _, line := range strings.Split(listed, "\n") {
		if worktree, found := strings.CutPrefix(line, "worktree "); found && sameFile(fixture.test, worktree, copied) {
			isListed = true
		}
	}
	if !isListed {
		fixture.test.Errorf("the worktree's submodule is not a worktree of the checkout of main's library:\n%s", listed)
	}
	if head := fixture.git(copied, "rev-parse", "HEAD"); head != pin {
		fixture.test.Errorf("the worktree's submodule is at %s, want its pin %s", head, pin)
	}
}

// withOrigin gives the fixture's repository an origin holding its main, as GitHub holds ours: a bare
// repository the test makes, so the verb's fetch never leaves the machine. It returns origin's path.
func (fixture *repositoryFixture) withOrigin() string {
	fixture.test.Helper()
	origin := fixture.test.TempDir()
	fixture.git(origin, "init", "-q", "--bare", "-b", "main")
	fixture.git(fixture.repository, "remote", "add", "origin", origin)
	fixture.land()
	return origin
}

// land pushes the checkout of main's main to origin, as a pull request through the merge queue puts it there.
func (fixture *repositoryFixture) land() {
	fixture.test.Helper()
	fixture.git(fixture.repository, "push", "-q", "origin", "main")
}

// landElsewhere lands a commit adding file on origin's main from a clone of origin's own, as another hand's pull
// request does, so origin's main is ahead of the checkout of main's main. It returns the commit.
func (fixture *repositoryFixture) landElsewhere(origin string, file string) string {
	fixture.test.Helper()
	clone := filepath.Join(fixture.test.TempDir(), "clone")
	fixture.git(filepath.Dir(clone), "clone", "-q", origin, clone)
	fixture.commit(clone, file)
	fixture.git(clone, "push", "-q", "origin", "HEAD:main")
	return fixture.git(clone, "rev-parse", "HEAD")
}

// sameFile reports whether two paths name the same file, symlinks resolved: git may record a temporary
// directory through /private where the test's path has /var.
func sameFile(test *testing.T, one string, other string) bool {
	test.Helper()
	resolvedOne, oneError := filepath.EvalSymlinks(one)
	resolvedOther, otherError := filepath.EvalSymlinks(other)
	return oneError == nil && otherError == nil && resolvedOne == resolvedOther
}

// A new name makes a worktree at origin/main beside the checkout of main, its submodule a checkout of its own at
// the pin, copied from that checkout's submodule repository rather than cloned again (#18dtbfz), and prints its path
// as the only line on standard output, so a caller can cd to it. It runs from any worktree of the repository, here
// a's.
func TestAWorktreeIsMadeAtOriginMainWithItsSubmoduleCopiedAtItsPin(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	library := fixture.pinLibrary()
	origin := fixture.withOrigin()
	path := fixture.namedWorktreePath("tools")

	standardOutput, standardError, code := fixture.namedWorktree(fixture.worktree("a"), "tools", withTypeScriptFlag)
	if code != 0 {
		test.Fatalf("making a worktree exited %d:\n%s", code, standardError)
	}
	lines := strings.Split(strings.TrimSuffix(standardOutput, "\n"), "\n")
	if len(lines) != 1 || !sameFile(test, lines[0], path) {
		test.Errorf("standard output was %q, want %s as its only line", standardOutput, path)
	}
	if !strings.Contains(standardError, "created") || !strings.Contains(standardError, "at origin/main") {
		test.Errorf("it did not say it created the worktree at origin/main:\n%s", standardError)
	}
	if head, originMain := fixture.git(
		path,
		"rev-parse",
		"HEAD",
	), fixture.git(origin, "rev-parse", "main"); head != originMain {
		test.Errorf("the worktree is at %s, want origin/main at %s", head, originMain)
	}
	fixture.copiedAt(path, library, fixture.git(path, "rev-parse", "HEAD:library"))
	if _, statError := os.Stat(filepath.Join(path, "library", "second.txt")); statError != nil {
		test.Errorf("the copied submodule's files are not there: %v", statError)
	}
}

// The point of the verb: a worktree moved to a new origin/main has the changed file's new content, and a file
// the move did not change keeps its modification time, which Go's test cache keys it on. Recreating the
// worktree would write every file anew and miss the cache. The worktree's submodule is a copied checkout, and
// origin/main's pin does not move, so this also shows git switch works in such a tree and leaves it a copied checkout.
func TestAMovedWorktreeKeepsTheModificationTimesOfFilesThatDidNotChange(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	library := fixture.pinLibrary()
	fixture.commit(fixture.repository, "changing.txt")
	origin := fixture.withOrigin()
	path := fixture.namedWorktreePath("tools")
	if _, standardError, code := fixture.namedWorktree(fixture.repository, "tools", withTypeScriptFlag); code != 0 {
		test.Fatalf("making a worktree exited %d:\n%s", code, standardError)
	}
	// A time no write could give it by accident.
	past := time.Date(2020, time.January, 2, 3, 4, 5, 0, time.UTC)
	if changeTimesError := os.Chtimes(filepath.Join(path, "base.txt"), past, past); changeTimesError != nil {
		test.Fatal(changeTimesError)
	}

	if writeError := os.WriteFile(
		filepath.Join(fixture.repository, "changing.txt"),
		[]byte("changed\n"),
		0o644,
	); writeError != nil {
		test.Fatal(writeError)
	}
	fixture.git(fixture.repository, "add", "changing.txt")
	fixture.git(fixture.repository, "commit", "-q", "-m", "change changing.txt")
	fixture.land()
	standardOutput, standardError, code := fixture.namedWorktree(fixture.repository, "tools", withTypeScriptFlag)
	if code != 0 {
		test.Fatalf("moving the worktree exited %d:\n%s", code, standardError)
	}
	if !strings.Contains(standardError, "moved") ||
		!strings.Contains(standardError, "to origin/main") ||
		!strings.Contains(standardError, "1 file changed") {
		test.Errorf("it did not say it moved the worktree to origin/main and changed one file:\n%s", standardError)
	}
	if !sameFile(test, strings.TrimSpace(standardOutput), path) {
		test.Errorf("standard output was %q, want %s", standardOutput, path)
	}
	if contents, readError := os.ReadFile(
		filepath.Join(path, "changing.txt"),
	); readError != nil || string(contents) != "changed\n" {
		test.Errorf("the changed file holds %q (%v), want origin/main's new content", contents, readError)
	}
	fileInformation, statError := os.Stat(filepath.Join(path, "base.txt"))
	if statError != nil {
		test.Fatal(statError)
	}
	if !fileInformation.ModTime().Equal(past) {
		test.Errorf(
			"the file the move did not change was rewritten: its modification time is %s, want %s",
			fileInformation.ModTime(),
			past,
		)
	}
	if head, originMain := fixture.git(
		path,
		"rev-parse",
		"HEAD",
	), fixture.git(origin, "rev-parse", "main"); head != originMain {
		test.Errorf("the worktree is at %s, want origin/main at %s", head, originMain)
	}
	fixture.copiedAt(path, library, fixture.git(path, "rev-parse", "HEAD:library"))
}

// A worktree with a changed tracked file, or a file git does not track, is refused by name and left as it
// was: a move would carry the change somewhere it was not made, or bury the file under work it has no part in.
func TestAMoveRefusesADirtyWorktree(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	fixture.withOrigin()
	path := fixture.namedWorktreePath("tools")
	if _, standardError, code := fixture.namedWorktree(fixture.repository, "tools"); code != 0 {
		test.Fatalf("making a worktree exited %d:\n%s", code, standardError)
	}
	fixture.commit(fixture.repository, "later.txt")
	fixture.land()
	before := fixture.git(path, "rev-parse", "HEAD")
	refusedUnchanged := func(file string, contents string) {
		test.Helper()
		standardOutput, standardError, code := fixture.namedWorktree(fixture.repository, "tools")
		if code != 2 || !strings.Contains(standardError, file) || standardOutput != "" {
			test.Errorf(
				"a worktree with %s not committed was not refused by name (exit %d):\n%s%s",
				file,
				code,
				standardOutput,
				standardError,
			)
		}
		if after := fixture.git(path, "rev-parse", "HEAD"); after != before {
			test.Errorf("the refused worktree moved from %s to %s", before, after)
		}
		if read, readError := os.ReadFile(filepath.Join(path, file)); readError != nil || string(read) != contents {
			test.Errorf("%s holds %q (%v) after the refusal, want %q", file, read, readError, contents)
		}
		if _, statError := os.Stat(filepath.Join(path, "later.txt")); statError == nil {
			test.Error("the refused worktree has origin/main's later commit's file")
		}
	}

	if writeError := os.WriteFile(filepath.Join(path, "base.txt"), []byte("edited\n"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	refusedUnchanged("base.txt", "edited\n")

	if writeError := os.WriteFile(filepath.Join(path, "base.txt"), []byte("base.txt\n"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	if writeError := os.WriteFile(filepath.Join(path, "notes.txt"), []byte("mine\n"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	refusedUnchanged("notes.txt", "mine\n")
}

// A worktree holding a commit origin/main does not is refused, the commit named, and left where it was: a
// move would leave the commit reachable from nothing.
func TestAMoveRefusesAWorktreeWithACommitNotOnOriginMain(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	fixture.withOrigin()
	path := fixture.namedWorktreePath("tools")
	if _, standardError, code := fixture.namedWorktree(fixture.repository, "tools"); code != 0 {
		test.Fatalf("making a worktree exited %d:\n%s", code, standardError)
	}
	fixture.commit(path, "unlanded.txt")
	unlanded := fixture.git(path, "rev-parse", "--short", "HEAD")
	fixture.commit(fixture.repository, "later.txt")
	fixture.land()

	standardOutput, standardError, code := fixture.namedWorktree(fixture.repository, "tools")
	if code != 2 ||
		!strings.Contains(standardError, unlanded) ||
		!strings.Contains(standardError, "add unlanded.txt") ||
		!strings.Contains(standardError, "land them") ||
		standardOutput != "" {
		test.Errorf(
			"a worktree with a commit not on origin/main was not refused, naming it (exit %d):\n%s%s",
			code,
			standardOutput,
			standardError,
		)
	}
	if head := fixture.git(path, "rev-parse", "--short", "HEAD"); head != unlanded {
		test.Errorf("the refused worktree moved from %s to %s", unlanded, head)
	}
}

// A worktree whose commit came home to origin/main by cherry-pick, as a lead brings a hand's unit home, moves:
// the commit has a new hash on origin/main, and its patch is there.
func TestAMoveTakesAWorktreeWhoseCommitWasCherryPickedOntoOriginMain(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	origin := fixture.withOrigin()
	path := fixture.namedWorktreePath("tools")
	if _, standardError, code := fixture.namedWorktree(fixture.repository, "tools"); code != 0 {
		test.Fatalf("making a worktree exited %d:\n%s", code, standardError)
	}
	fixture.commit(path, "picked.txt")
	fixture.commit(fixture.repository, "later.txt")
	fixture.git(fixture.repository, "cherry-pick", fixture.git(path, "rev-parse", "HEAD"))
	fixture.land()

	if _, standardError, code := fixture.namedWorktree(fixture.repository, "tools"); code != 0 {
		test.Fatalf(
			"a worktree whose commit origin/main holds by cherry-pick was refused (exit %d):\n%s",
			code,
			standardError,
		)
	}
	if head, originMain := fixture.git(
		path,
		"rev-parse",
		"HEAD",
	), fixture.git(origin, "rev-parse", "main"); head != originMain {
		test.Errorf("the worktree is at %s, want origin/main at %s", head, originMain)
	}
}

// The reason the verb fetches: main moves only through GitHub's merge queue, so origin's main runs ahead of the
// checkout of main's own branch. A new worktree is checked out at origin's commit, not the local branch's, and a moved
// one follows origin again when it moves on.
func TestAWorktreeIsMadeAtOriginMainWhenItIsAheadOfTheLocalMain(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	origin := fixture.withOrigin()
	path := fixture.namedWorktreePath("tools")
	localMain := fixture.git(fixture.repository, "rev-parse", "main")
	ahead := fixture.landElsewhere(origin, "landed.txt")

	if _, standardError, code := fixture.namedWorktree(fixture.repository, "tools"); code != 0 {
		test.Fatalf("making a worktree exited %d:\n%s", code, standardError)
	}
	if head := fixture.git(path, "rev-parse", "HEAD"); head != ahead {
		test.Errorf(
			"the new worktree is at %s, want origin/main at %s, not the local main at %s",
			head,
			ahead,
			localMain,
		)
	}
	if _, statError := os.Stat(filepath.Join(path, "landed.txt")); statError != nil {
		test.Errorf("the new worktree lacks the file origin/main landed: %v", statError)
	}

	further := fixture.landElsewhere(origin, "further.txt")
	if _, standardError, code := fixture.namedWorktree(fixture.repository, "tools"); code != 0 {
		test.Fatalf("moving the worktree exited %d:\n%s", code, standardError)
	}
	if head := fixture.git(path, "rev-parse", "HEAD"); head != further {
		test.Errorf("the moved worktree is at %s, want origin/main at %s", head, further)
	}
	if after := fixture.git(fixture.repository, "rev-parse", "main"); after != localMain {
		test.Errorf("the checkout of main's main moved from %s to %s; the verb only fetches", localMain, after)
	}
}

// A fetch that fails is refused in git's words and makes no worktree: checking one out at a base that may be stale,
// silently, is what put two hands 395 commits behind.
func TestAWorktreeRefusesWhenOriginCannotBeFetched(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	fixture.git(fixture.repository, "remote", "add", "origin", filepath.Join(test.TempDir(), "missing.git"))
	path := fixture.namedWorktreePath("tools")

	standardOutput, standardError, code := fixture.namedWorktree(fixture.repository, "tools")
	if code == 0 || !strings.Contains(standardError, "fetching origin's main") || standardOutput != "" {
		test.Errorf(
			"a worktree whose origin can't be fetched was not refused (exit %d):\n%s%s",
			code,
			standardOutput,
			standardError,
		)
	}
	if !strings.Contains(standardError, "missing.git") {
		test.Errorf("the refusal did not carry git's own words, which name the remote:\n%s", standardError)
	}
	if _, statError := os.Lstat(path); !errors.Is(statError, fs.ErrNotExist) {
		test.Errorf("a refused fetch left a worktree at %s (%v)", path, statError)
	}
	if listing := fixture.git(fixture.repository, "worktree", "list"); strings.Contains(listing, worktreePrefix) {
		test.Errorf("a refused fetch made a worktree:\n%s", listing)
	}
}

// A worktree whose commit landed by pull request is on origin/main and not on the checkout of main's own
// branch, which nothing advances. It moves: the commit is landed, and refusing it as unlanded would hold the
// hand's worktree for good.
func TestAMoveTakesAWorktreeWhoseCommitLandedOnOriginMainAlone(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	origin := fixture.withOrigin()
	path := fixture.namedWorktreePath("tools")
	if _, standardError, code := fixture.namedWorktree(fixture.repository, "tools"); code != 0 {
		test.Fatalf("making a worktree exited %d:\n%s", code, standardError)
	}
	fixture.commit(path, "landed.txt")
	fixture.git(path, "push", "-q", "origin", "HEAD:main")
	landed := fixture.git(path, "rev-parse", "HEAD")
	if held := fixture.git(fixture.repository, "branch", "--contains", landed); held != "" {
		test.Fatalf("the local main holds the landed commit, so this shows nothing: %s", held)
	}
	further := fixture.landElsewhere(origin, "further.txt")

	if _, standardError, code := fixture.namedWorktree(fixture.repository, "tools"); code != 0 {
		test.Fatalf("a worktree whose commit origin/main holds was refused (exit %d):\n%s", code, standardError)
	}
	if head := fixture.git(path, "rev-parse", "HEAD"); head != further {
		test.Errorf("the worktree is at %s, want origin/main at %s", head, further)
	}
}

// A worktree's submodule is copied at the pin its own commit names, whatever the checkout of main's submodule holds
// (#18dtbfz): that checkout can hold an older pin of TypeScript, and a worktree linked to it would build against a
// compiler its commit doesn't pin. The checkout of main's submodule is left where it was.
func TestAWorktreeCopiesItsPinWhateverTheCheckoutOfMainHolds(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	library := fixture.pinLibrary()
	fixture.withOrigin()
	pin := fixture.git(library, "rev-parse", "HEAD")
	fixture.git(library, "switch", "-q", "--detach", "HEAD~1")
	held := fixture.git(library, "rev-parse", "HEAD")
	path := fixture.namedWorktreePath("tools")

	_, standardError, code := fixture.namedWorktree(fixture.repository, "tools", withTypeScriptFlag)
	if code != 0 {
		test.Fatalf("making a worktree exited %d:\n%s", code, standardError)
	}
	fixture.copiedAt(path, library, pin)
	if _, statError := os.Stat(filepath.Join(path, "library", "second.txt")); statError != nil {
		test.Errorf("the worktree's submodule lacks the pin's file: %v", statError)
	}
	if after := fixture.git(library, "rev-parse", "HEAD"); after != held {
		test.Errorf("the checkout of main's submodule moved from %s to %s", held, after)
	}
}

// A move that changes the pin moves the worktree's copied submodule with it, git rewriting only what differs, and a
// pin the checkout of main's submodule repository has never fetched is fetched into it from the submodule's origin
// first, the checkout of main's submodule staying where it was.
func TestAMovedWorktreesSubmoduleFollowsItsPin(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	library, upstream := fixture.pinLibraryFrom()
	fixture.withOrigin()
	path := fixture.namedWorktreePath("tools")
	if _, standardError, code := fixture.namedWorktree(fixture.repository, "tools", withTypeScriptFlag); code != 0 {
		test.Fatalf("making a worktree exited %d:\n%s", code, standardError)
	}
	held := fixture.git(library, "rev-parse", "HEAD")
	fixture.commit(upstream, "third.txt")
	pin := fixture.git(upstream, "rev-parse", "HEAD")
	fixture.git(fixture.repository, "update-index", "--cacheinfo", "160000,"+pin+",library")
	fixture.git(fixture.repository, "commit", "-q", "-m", "pin library's third commit")
	fixture.land()
	if _, holdsError := exec.Command(
		"git",
		"-C",
		library,
		"cat-file",
		"-e",
		pin+"^{commit}",
	).Output(); holdsError == nil {
		test.Fatalf("the checkout of main's library already holds %s, so this shows no fetch", pin)
	}

	_, standardError, code := fixture.namedWorktree(fixture.repository, "tools", withTypeScriptFlag)
	if code != 0 {
		test.Fatalf("moving the worktree across the pin exited %d:\n%s", code, standardError)
	}
	fixture.copiedAt(path, library, pin)
	if _, statError := os.Stat(filepath.Join(path, "library", "third.txt")); statError != nil {
		test.Errorf("the moved submodule lacks the new pin's file: %v", statError)
	}
	for _, said := range []string{"fetched library's pin " + shortCommit(pin), "to its pin " + shortCommit(pin)} {
		if !strings.Contains(standardError, said) {
			test.Errorf("the move doesn't say %q:\n%s", said, standardError)
		}
	}
	if after := fixture.git(library, "rev-parse", "HEAD"); after != held {
		test.Errorf("the checkout of main's submodule moved from %s to %s", held, after)
	}
}

// A worktree's submodule is found by its name, not by its path: origin's main moves the library from library to
// libraries/library, as main moved the compiler from TypeScript to libraries/typescript_go, while the checkout of main,
// at its older main, still holds it at library. The worktree is checked out at origin/main with the library at its new
// path, at its pin, a worktree of the checkout of main's library repository, which stays where it was, and remove
// retires it from that repository.
func TestAWorktreeCopiesASubmoduleTheCheckoutOfMainHoldsAtAnotherPath(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	library := fixture.pinLibrary()
	origin := fixture.withOrigin()
	pin := fixture.git(library, "rev-parse", "HEAD")
	localMain := fixture.git(fixture.repository, "rev-parse", "main")
	clone := filepath.Join(test.TempDir(), "clone")
	fixture.git(filepath.Dir(clone), "clone", "-q", origin, clone)
	fixture.git(clone, "update-index", "--add", "--cacheinfo", "160000,"+pin+",libraries/library")
	fixture.git(clone, "update-index", "--force-remove", "library")
	fixture.git(clone, "config", "--file", ".gitmodules", "submodule.library.path", "libraries/library")
	fixture.git(clone, "add", ".gitmodules")
	fixture.git(clone, "commit", "-q", "-m", fixtureSubject("move library under libraries"))
	fixture.git(clone, "push", "-q", "origin", "HEAD:main")
	moved := fixture.git(clone, "rev-parse", "HEAD")
	path := fixture.namedWorktreePath("tools")

	_, standardError, code := fixture.namedWorktree(fixture.repository, "tools", withTypeScriptFlag)
	if code != 0 {
		test.Fatalf("making a worktree whose commit moved its submodule exited %d:\n%s", code, standardError)
	}
	if head := fixture.git(path, "rev-parse", "HEAD"); head != moved {
		test.Errorf("the worktree is at %s, want origin/main's move at %s", head, moved)
	}
	fixture.copiedAtPlace(path, "libraries/library", library, pin)
	if _, statError := os.Stat(filepath.Join(path, "libraries", "library", "second.txt")); statError != nil {
		test.Errorf("the worktree's submodule lacks the pin's file at its new path: %v", statError)
	}
	if _, statError := os.Lstat(filepath.Join(path, "library")); !errors.Is(statError, fs.ErrNotExist) {
		test.Errorf("the worktree holds something at the library's old path (%v)", statError)
	}
	if after := fixture.git(fixture.repository, "rev-parse", "main"); after != localMain {
		test.Errorf("the checkout of main's main moved from %s to %s", localMain, after)
	}
	if head := fixture.git(library, "rev-parse", "HEAD"); head != pin {
		test.Errorf("the checkout of main's library moved from %s to %s", pin, head)
	}

	if _, standardError, code := fixture.namedWorktree(fixture.repository, "remove", "tools"); code != 0 {
		test.Fatalf("removing the worktree exited %d:\n%s", code, standardError)
	}
	if listed := fixture.git(library, "worktree", "list", "--porcelain"); strings.Contains(listed,
		worktreePrefix+"tools") {
		test.Errorf("the checkout of main's library still lists the removed worktree's submodule:\n%s", listed)
	}
}

// A worktree the verb made before #18dtbfz has its submodule as a symlink to the checkout of main's; its next move
// unlinks it, never what it points to, and copies the submodule at its pin.
func TestAMoveReplacesASubmoduleSymlinkWithACopiedCheckout(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	library := fixture.pinLibrary()
	fixture.withOrigin()
	path := fixture.namedWorktreePath("tools")
	if _, standardError, code := fixture.namedWorktree(fixture.repository, "tools", withTypeScriptFlag); code != 0 {
		test.Fatalf("making a worktree exited %d:\n%s", code, standardError)
	}
	copied := filepath.Join(path, "library")
	fixture.git(library, "worktree", "remove", copied)
	if symlinkError := os.Symlink(library, copied); symlinkError != nil {
		test.Fatal(symlinkError)
	}
	fixture.commit(fixture.repository, "later.txt")
	fixture.land()

	if _, standardError, code := fixture.namedWorktree(fixture.repository, "tools", withTypeScriptFlag); code != 0 {
		test.Fatalf("moving a worktree whose submodule is a symlink exited %d:\n%s", code, standardError)
	}
	fixture.copiedAt(path, library, fixture.git(path, "rev-parse", "HEAD:library"))
	for _, file := range []string{"first.txt", "second.txt", ".git"} {
		if _, statError := os.Stat(filepath.Join(library, file)); statError != nil {
			test.Errorf("the checkout of main's submodule lost %s: %v", file, statError)
		}
	}
}

// A copied submodule holding a change or a file git doesn't track is refused by name before anything moves: the
// worktree stays at its commit and the file stays in the submodule.
func TestAMoveRefusesACopiedSubmoduleHoldingWork(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	fixture.pinLibrary()
	fixture.withOrigin()
	path := fixture.namedWorktreePath("tools")
	if _, standardError, code := fixture.namedWorktree(fixture.repository, "tools", withTypeScriptFlag); code != 0 {
		test.Fatalf("making a worktree exited %d:\n%s", code, standardError)
	}
	before := fixture.git(path, "rev-parse", "HEAD")
	notes := filepath.Join(path, "library", "notes.txt")
	if writeError := os.WriteFile(notes, []byte("mine\n"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	fixture.commit(fixture.repository, "later.txt")
	fixture.land()

	_, standardError, code := fixture.namedWorktree(fixture.repository, "tools", withTypeScriptFlag)
	if code != 2 ||
		!strings.Contains(standardError, "notes.txt") ||
		!strings.Contains(standardError, "submodule library") {
		test.Errorf("a copied submodule holding work was not refused by name (exit %d):\n%s", code, standardError)
	}
	if after := fixture.git(path, "rev-parse", "HEAD"); after != before {
		test.Errorf("the refused worktree moved from %s to %s", before, after)
	}
	if read, readError := os.ReadFile(notes); readError != nil || string(read) != "mine\n" {
		test.Errorf("the submodule's file holds %q (%v) after the refusal", read, readError)
	}
}

// A path that exists and is not one of the repository's worktrees, here another repository, is refused and
// left alone: whatever it is, it is not this verb's to move.
func TestAWorktreeRefusesAPathThatIsNotOneOfTheRepositorys(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	fixture.withOrigin()
	path := fixture.namedWorktreePath("tools")
	fixture.git(filepath.Dir(path), "init", "-q", "-b", "main", path)
	if writeError := os.WriteFile(filepath.Join(path, "theirs.txt"), []byte("theirs\n"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}

	standardOutput, standardError, code := fixture.namedWorktree(fixture.repository, "tools")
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
	if listing := fixture.git(fixture.repository, "worktree", "list"); strings.Contains(listing, worktreePrefix) {
		test.Errorf("the refused path was made a worktree:\n%s", listing)
	}
}

// A name that can't be part of a directory's name, or is the remove subcommand's, is refused, and nothing is
// made.
func TestAWorktreeRefusesABadName(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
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
		standardOutput, standardError, code := fixture.namedWorktree(fixture.repository, arguments...)
		if code != 2 || !strings.Contains(standardError, "usage: steward worktree") || standardOutput != "" {
			test.Errorf(
				"worktree %q was not refused with exit 2 and the usage (exit %d):\n%s%s",
				arguments,
				code,
				standardOutput,
				standardError,
			)
		}
	}
	entries, readDirectoryError := os.ReadDir(filepath.Dir(fixture.repository))
	if readDirectoryError != nil {
		test.Fatal(readDirectoryError)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), worktreePrefix) {
			test.Errorf("a refused name made %s", entry.Name())
		}
	}
}

// --branch leaves the worktree on a new branch at origin/main, after a make or a move, and a branch that
// exists already is refused in git's own words.
func TestAWorktreeStartsTheBranchItIsGiven(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	origin := fixture.withOrigin()
	path := fixture.namedWorktreePath("tools")
	if _, standardError, code := fixture.namedWorktree(fixture.repository, "tools", "--branch", "feature"); code != 0 {
		test.Fatalf("making a worktree on a branch exited %d:\n%s", code, standardError)
	}
	onBranchAtOriginMain := func(branch string) {
		test.Helper()
		if current := fixture.git(path, "symbolic-ref", "--short", "HEAD"); current != branch {
			test.Errorf("the worktree is on %q, want %q", current, branch)
		}
		if head, originMain := fixture.git(
			path,
			"rev-parse",
			"HEAD",
		), fixture.git(origin, "rev-parse", "main"); head != originMain {
			test.Errorf("the worktree is at %s, want origin/main at %s", head, originMain)
		}
	}
	onBranchAtOriginMain("feature")

	fixture.commit(fixture.repository, "later.txt")
	fixture.land()
	if _, standardError, code := fixture.namedWorktree(fixture.repository, "tools", "--branch", "feature"); code == 0 ||
		!strings.Contains(standardError, "already exists") {
		test.Errorf("a branch that exists was not refused in git's words (exit %d):\n%s", code, standardError)
	}
	if _, standardError, code := fixture.namedWorktree(fixture.repository, "tools", "--branch=next"); code != 0 {
		test.Fatalf("moving a worktree onto a new branch exited %d:\n%s", code, standardError)
	}
	onBranchAtOriginMain("next")
}

// remove retires a clean worktree: its directory goes, git no longer lists it, its copied submodule is retired
// from the checkout of main's submodule repository, and that checkout keeps every file.
func TestRemoveRetiresACleanWorktreeAndKeepsMainsSubmodule(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	library := fixture.pinLibrary()
	fixture.withOrigin()
	path := fixture.namedWorktreePath("tools")
	if _, standardError, code := fixture.namedWorktree(fixture.repository, "tools", withTypeScriptFlag); code != 0 {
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
	if listed := fixture.git(library, "worktree", "list", "--porcelain"); strings.Contains(listed,
		worktreePrefix+"tools") {
		test.Errorf("the checkout of main's library still lists the removed worktree's submodule:\n%s", listed)
	}
}

// remove refuses, as a move does, a worktree with work in it, here a file not committed in its submodule, then one
// in the worktree, then a commit not on origin/main, and leaves it in place, its copied submodule still in place.
func TestRemoveRefusesAWorktreeHoldingWork(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	library := fixture.pinLibrary()
	fixture.withOrigin()
	path := fixture.namedWorktreePath("tools")
	if _, standardError, code := fixture.namedWorktree(fixture.repository, "tools", withTypeScriptFlag); code != 0 {
		test.Fatalf("making a worktree exited %d:\n%s", code, standardError)
	}
	refusedInPlace := func(named string) {
		test.Helper()
		_, standardError, code := fixture.namedWorktree(fixture.repository, "remove", "tools")
		if code != 2 || !strings.Contains(standardError, named) {
			test.Errorf(
				"removing a worktree holding work was not refused naming %q (exit %d):\n%s",
				named,
				code,
				standardError,
			)
		}
		if _, statError := os.Stat(filepath.Join(path, "base.txt")); statError != nil {
			test.Errorf("the refused worktree lost its files: %v", statError)
		}
		fixture.copiedAt(path, library, fixture.git(path, "rev-parse", "HEAD:library"))
		if listing := fixture.git(
			fixture.repository,
			"worktree",
			"list",
			"--porcelain",
		); !strings.Contains(listing, worktreePrefix+"tools") {
			test.Errorf("git no longer lists the refused worktree:\n%s", listing)
		}
	}

	submoduleNotes := filepath.Join(path, "library", "draft.txt")
	if writeError := os.WriteFile(submoduleNotes, []byte("mine\n"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	refusedInPlace("draft.txt")
	if removeError := os.Remove(submoduleNotes); removeError != nil {
		test.Fatal(removeError)
	}

	if writeError := os.WriteFile(filepath.Join(path, "notes.txt"), []byte("mine\n"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	refusedInPlace("notes.txt")

	fixture.git(path, "add", "notes.txt")
	fixture.git(path, "commit", "-q", "-m", "keep my notes")
	refusedInPlace("keep my notes")
}
