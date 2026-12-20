//go:build unix

package main

import (
	"bufio"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// sharedAt fails the test unless the worktree's library is a link to the fixture's shared checkout of pin, whose head
// is pin and whose folders and files are all read-only, and returns that checkout's path.
func (fixture *repositoryFixture) sharedAt(path string, pin string) string {
	fixture.test.Helper()
	shared := filepath.Join(fixture.shared, "library", pin)
	target, readLinkError := os.Readlink(filepath.Join(path, "library"))
	if readLinkError != nil || target != shared {
		fixture.test.Fatalf("the worktree's library links %q (%v), want the shared checkout %s", target, readLinkError,
			shared)
	}
	if head := fixture.git(shared, "rev-parse", "HEAD"); head != pin {
		fixture.test.Errorf("the shared checkout's head is %s, want its pin %s", head, pin)
	}
	writable := []string{}
	walkError := filepath.WalkDir(shared, func(walked string, entry fs.DirEntry, walkError error) error {
		if walkError != nil || entry.Type()&fs.ModeSymlink != 0 {
			return walkError
		}
		information, informationError := entry.Info()
		if informationError != nil {
			return informationError
		}
		if information.Mode().Perm()&0o222 != 0 {
			writable = append(writable, walked)
		}
		return nil
	})
	if walkError != nil || len(writable) > 0 {
		fixture.test.Errorf("the shared checkout holds what can be written (%v): %v", walkError, writable)
	}
	return shared
}

// makeNamedWorktrees makes each named worktree in turn, failing the test unless each is made.
func (fixture *repositoryFixture) makeNamedWorktrees(names ...string) {
	fixture.test.Helper()
	for _, name := range names {
		if _, standardError, code := fixture.namedWorktree(fixture.repository, name); code != 0 {
			fixture.test.Fatalf("making the worktree %s exited %d:\n%s", name, code, standardError)
		}
	}
}

// sharedPins is each folder the fixture's shared folder holds for the library, by name: a pin or a making folder.
func (fixture *repositoryFixture) sharedPins() []string {
	fixture.test.Helper()
	entries, readDirectoryError := os.ReadDir(filepath.Join(fixture.shared, "library"))
	if readDirectoryError != nil {
		fixture.test.Fatal(readDirectoryError)
	}
	names := []string{}
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

// A worktree's submodule is a link to one read-only checkout of its pin, shared by every worktree, never a checkout of
// its own (#51bjpvt): two worktrees made at the same pin link one checkout, at that pin, every folder and file of it
// read-only, so a write through either link is refused.
func TestWorktreesLinkOneReadOnlyCheckoutOfTheirPin(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	fixture.pinLibrary()
	fixture.withOrigin()
	for _, name := range []string{"tools", "other"} {
		if _, standardError, code := fixture.namedWorktree(fixture.repository, name); code != 0 {
			test.Fatalf("making the worktree %s exited %d:\n%s", name, code, standardError)
		}
	}
	tools := fixture.namedWorktreePath("tools")
	pin := fixture.git(tools, "rev-parse", "HEAD:library")
	shared := fixture.sharedAt(tools, pin)
	fixture.sharedAt(fixture.namedWorktreePath("other"), pin)
	if pins := fixture.sharedPins(); len(pins) != 1 || pins[0] != pin {
		test.Errorf("the shared folder holds %q, want the one pin %s", pins, pin)
	}
	if writeError := os.WriteFile(filepath.Join(tools, "library", "second.txt"), []byte("changed\n"),
		0o644); writeError == nil {
		test.Errorf("a write through the worktree's link changed the shared %s", shared)
	}
}

// A move across a new pin links the shared checkout of that pin, made from the checkout of main's library repository
// once its pin is fetched, and the old pin's checkout, linked by no worktree, is retired once an hour old, never
// sooner, since a hand that has just made one links it within seconds.
func TestAMoveLinksItsNewPinAndAnUnlinkedOldOneIsRetiredOnceOld(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	_, upstream := fixture.pinLibraryFrom()
	fixture.withOrigin()
	path := fixture.namedWorktreePath("tools")
	if _, standardError, code := fixture.namedWorktree(fixture.repository, "tools"); code != 0 {
		test.Fatalf("making a worktree exited %d:\n%s", code, standardError)
	}
	old := fixture.git(path, "rev-parse", "HEAD:library")
	fixture.commit(upstream, "third.txt")
	pin := fixture.git(upstream, "rev-parse", "HEAD")
	fixture.git(fixture.repository, "update-index", "--cacheinfo", "160000,"+pin+",library")
	fixture.git(fixture.repository, "commit", "-q", "-m", "pin library's third commit")
	fixture.land()
	if _, standardError, code := fixture.namedWorktree(fixture.repository, "tools"); code != 0 {
		test.Fatalf("moving the worktree across the pin exited %d:\n%s", code, standardError)
	}
	fixture.sharedAt(path, pin)
	if _, statError := os.Stat(filepath.Join(path, "library", "third.txt")); statError != nil {
		test.Errorf("the moved worktree's library lacks the new pin's file: %v", statError)
	}
	if pins := fixture.sharedPins(); !strings.Contains(strings.Join(pins, " "), old) {
		test.Errorf("the old pin's checkout was retired within the hour: the shared folder holds %q", pins)
	}
	hourAgo := time.Now().Add(-2 * time.Hour)
	if changeTimesError := os.Chtimes(filepath.Join(fixture.shared, "library", old), hourAgo,
		hourAgo); changeTimesError != nil {
		test.Fatal(changeTimesError)
	}
	_, standardError, code := fixture.namedWorktree(fixture.repository, "tools")
	if code != 0 {
		test.Fatalf("moving the worktree again exited %d:\n%s", code, standardError)
	}
	if pins := fixture.sharedPins(); len(pins) != 1 || pins[0] != pin {
		test.Errorf("the shared folder holds %q after the old pin aged, want only %s:\n%s", pins, pin, standardError)
	}
	if listed := fixture.git(fixture.repository, "-C", "library", "worktree", "list"); strings.Contains(listed, old) {
		test.Errorf("the retired checkout is still a worktree of the library's repository:\n%s", listed)
	}
}

// A shared checkout whose head isn't its pin, as one at the pin's path moved by hand would be, is never linked: the
// next move makes it again beside it, swaps it in, says so, and retires the old one.
func TestASharedCheckoutAtAnotherCommitIsMadeAgain(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	fixture.pinLibrary()
	fixture.withOrigin()
	path := fixture.namedWorktreePath("tools")
	if _, standardError, code := fixture.namedWorktree(fixture.repository, "tools"); code != 0 {
		test.Fatalf("making a worktree exited %d:\n%s", code, standardError)
	}
	pin := fixture.git(path, "rev-parse", "HEAD:library")
	shared := fixture.sharedAt(path, pin)
	makeWritable(test, shared)
	fixture.git(shared, "checkout", "-q", "--detach", "HEAD~1")
	_, standardError, code := fixture.namedWorktree(fixture.repository, "tools")
	if code != 0 {
		test.Fatalf("moving the worktree exited %d:\n%s", code, standardError)
	}
	if !strings.Contains(
		standardError,
		"not its pin "+shortCommit(pin)+", so it is made again beside it and swapped in",
	) {
		test.Errorf("the move doesn't say the shared checkout was at another commit:\n%s", standardError)
	}
	fixture.sharedAt(path, pin)
}

// A copy of its own the hand asked for is kept while it asks, and a move without the flag takes a clean one back to
// the shared checkout, retiring the copy from the library's repository.
func TestAMoveWithoutTheFlagTakesACleanCopyBackToTheSharedCheckout(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	library := fixture.pinLibrary()
	fixture.withOrigin()
	path := fixture.namedWorktreePath("tools")
	for range 2 {
		if _, standardError, code := fixture.namedWorktree(fixture.repository, "tools",
			withTypeScriptFlag); code != 0 {
			test.Fatalf("making the worktree with a copy of its own exited %d:\n%s", code, standardError)
		}
	}
	pin := fixture.git(path, "rev-parse", "HEAD:library")
	fixture.copiedAt(path, library, pin)
	_, standardError, code := fixture.namedWorktree(fixture.repository, "tools")
	if code != 0 {
		test.Fatalf("moving the worktree without the flag exited %d:\n%s", code, standardError)
	}
	fixture.sharedAt(path, pin)
	if !strings.Contains(standardError, "a copy of its own, for the shared checkout") {
		test.Errorf("the move doesn't say it retired the worktree's own copy:\n%s", standardError)
	}
}

// Two hands making worktrees at one pin at once share one checkout of it: each makes it under a making name and
// renames it into place, so the second's rename fails, it retires its own, and both link the one checkout, with no
// making folder left.
func TestTwoHandsMakingOnePinAtOnceShareOneCheckout(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	fixture.pinLibrary()
	fixture.withOrigin()
	started := []*exec.Cmd{}
	said := []*strings.Builder{}
	for _, name := range []string{"one", "two"} {
		command := exec.Command(fixture.wrapper, "worktree", name)
		command.Dir, command.Env = fixture.repository, fixture.environment
		standardError := &strings.Builder{}
		command.Stderr = standardError
		if startError := command.Start(); startError != nil {
			test.Fatal(startError)
		}
		started = append(started, command)
		said = append(said, standardError)
	}
	for index, command := range started {
		if waitError := command.Wait(); waitError != nil {
			test.Errorf("a hand making its worktree ended with %v:\n%s", waitError, said[index])
		}
	}
	pin := fixture.git(fixture.namedWorktreePath("one"), "rev-parse", "HEAD:library")
	fixture.sharedAt(fixture.namedWorktreePath("one"), pin)
	fixture.sharedAt(fixture.namedWorktreePath("two"), pin)
	if pins := fixture.sharedPins(); len(pins) != 1 || pins[0] != pin {
		test.Errorf("the shared folder holds %q, want the one pin %s and no making folder", pins, pin)
	}
}

// Making a shared checkout reads no other worktree its submodule's repository registers, so another hand's checkout
// it can't write, as one being retired at that moment is, never stops it (#74dhqk4): a checkout of the library
// registered beside, its .git file gone and its folder read-only, is left as it is, and the worktree links its shared
// checkout.
func TestMakingASharedCheckoutReadsNoOtherRegisteredCheckout(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	library := fixture.pinLibrary()
	fixture.withOrigin()
	pin := fixture.git(fixture.repository, "rev-parse", "HEAD:library")
	other := filepath.Join(test.TempDir(), "other")
	fixture.git(library, "worktree", "add", "-q", "--detach", other, pin)
	if removeError := os.Remove(filepath.Join(other, ".git")); removeError != nil {
		test.Fatal(removeError)
	}
	if changeModeError := os.Chmod(other, 0o555); changeModeError != nil {
		test.Fatal(changeModeError)
	}
	// Its folder is given back its write permission, so the test's temporary folder can be removed.
	test.Cleanup(func() {
		// Ignored: a folder left read-only fails the temporary folder's removal, which says it.
		_ = os.Chmod(other, 0o755)
	})
	path := fixture.namedWorktreePath("tools")
	if _, standardError, code := fixture.namedWorktree(fixture.repository, "tools"); code != 0 {
		test.Fatalf("making the worktree beside another hand's checkout exited %d:\n%s", code, standardError)
	}
	shared := fixture.sharedAt(path, pin)
	if _, statError := os.Lstat(filepath.Join(other, ".git")); !errors.Is(statError, fs.ErrNotExist) {
		test.Errorf("the other checkout was written to: its .git reads %v", statError)
	}
	// git lists a worktree whose registration names a place it isn't as prunable, so the shared checkout is listed
	// whole only when its registration was told where it is.
	listed := fixture.git(library, "worktree", "list", "--porcelain")
	whole := false
	for _, entry := range strings.Split(listed, "\n\n") {
		lines := strings.Split(entry, "\n")
		if worktree, found := strings.CutPrefix(lines[0], "worktree "); found && sameFile(test, worktree, shared) &&
			!strings.Contains(entry, "\nprunable") {
			whole = true
		}
	}
	if !whole {
		test.Errorf("the library's repository doesn't list the shared checkout at %s whole:\n%s", shared, listed)
	}
}

// A hand making a worktree holds the repository's worktree registrations while git reads them, and waits while
// another hand holds them, so it never reads a registration another hand's add is still writing (#74dhqk4): git's own
// worktree commands, and a fetch, stop at a registration whose commondir file is there and still empty. Held by the
// test with such a registration planted, the hand says it waits and reads nothing; let go with the registration
// gone, it makes its worktree.
func TestAHandWaitsWhileAnotherHoldsTheWorktreeRegistrations(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	fixture.pinLibrary()
	fixture.withOrigin()
	common := fixture.git(fixture.repository, "rev-parse", "--path-format=absolute", "--git-common-dir")
	lock, openError := os.OpenFile(filepath.Join(common, registrationsLockName), os.O_CREATE|os.O_RDWR, 0o644)
	if openError != nil {
		test.Fatal(openError)
	}
	// Ignored: the lock file is never written, and its lock goes with the descriptor.
	defer lock.Close()
	if taken, tryLockFileError := tryLockFile(lock); tryLockFileError != nil || !taken {
		test.Fatalf("the test couldn't take the registrations' lock (%v)", tryLockFileError)
	}
	half := filepath.Join(common, "worktrees", "half")
	if makeError := os.MkdirAll(half, 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	if writeError := os.WriteFile(filepath.Join(half, "gitdir"),
		[]byte(filepath.Join(test.TempDir(), "half", ".git")+"\n"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	if writeError := os.WriteFile(filepath.Join(half, "commondir"), nil, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	command := exec.Command(fixture.wrapper, "worktree", "tools")
	command.Dir, command.Env = fixture.repository, fixture.environment
	standardError, pipeError := command.StderrPipe()
	if pipeError != nil {
		test.Fatal(pipeError)
	}
	if startError := command.Start(); startError != nil {
		test.Fatal(startError)
	}
	said := &strings.Builder{}
	lines := bufio.NewScanner(standardError)
	waiting := false
	for !waiting && lines.Scan() {
		said.WriteString(lines.Text() + "\n")
		waiting = strings.Contains(lines.Text(), "waiting for another hand to let go of")
	}
	if !waiting {
		// Ignored: the hand ended without waiting, which is the failure said here.
		_ = command.Wait()
		test.Fatalf("the hand never waited for the registrations the test holds:\n%s", said)
	}
	for _, planted := range []string{filepath.Join(half, "gitdir"), filepath.Join(half, "commondir"), half} {
		if removeError := os.Remove(planted); removeError != nil {
			test.Fatal(removeError)
		}
	}
	unlockFile(lock)
	for lines.Scan() {
		said.WriteString(lines.Text() + "\n")
	}
	if scanError := lines.Err(); scanError != nil {
		test.Errorf("reading what the hand said: %v", scanError)
	}
	if waitError := command.Wait(); waitError != nil {
		test.Fatalf("the hand making its worktree once let go ended with %v:\n%s", waitError, said)
	}
	path := fixture.namedWorktreePath("tools")
	fixture.sharedAt(path, fixture.git(path, "rev-parse", "HEAD:library"))
}

// makeWritable gives every folder and file under folder its owner's write permission back, as a test that changes a
// shared checkout by hand needs.
func makeWritable(test *testing.T, folder string) {
	test.Helper()
	walkError := filepath.WalkDir(folder, func(path string, entry fs.DirEntry, walkError error) error {
		if walkError != nil || entry.Type()&fs.ModeSymlink != 0 {
			return walkError
		}
		information, informationError := entry.Info()
		if informationError != nil {
			return informationError
		}
		return os.Chmod(path, information.Mode().Perm()|0o200)
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
}

// A pin a worktree still links is never retired, however old (#51bjpvt, review must 1): a worktree links the pin of
// its day, main moves the pin, and another worktree made at the new pin sweeps the shared folder. The old pin, three
// hours untouched, stays while the first worktree links it.
func TestALinkedPinIsNeverRetiredHoweverOld(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	_, upstream := fixture.pinLibraryFrom()
	fixture.withOrigin()
	fixture.makeNamedWorktrees("tools")
	tools := fixture.namedWorktreePath("tools")
	old := fixture.git(tools, "rev-parse", "HEAD:library")
	threeHoursAgo := time.Now().Add(-3 * time.Hour)
	if changeTimesError := os.Chtimes(filepath.Join(fixture.shared, "library", old), threeHoursAgo,
		threeHoursAgo); changeTimesError != nil {
		test.Fatal(changeTimesError)
	}
	fixture.commit(upstream, "third.txt")
	pin := fixture.git(upstream, "rev-parse", "HEAD")
	fixture.git(fixture.repository, "update-index", "--cacheinfo", "160000,"+pin+",library")
	fixture.git(fixture.repository, "commit", "-q", "-m", "pin library's third commit")
	fixture.land()
	fixture.makeNamedWorktrees("other")
	fixture.sharedAt(fixture.namedWorktreePath("other"), pin)
	fixture.sharedAt(tools, old)
}

// A shared checkout is linked only when git sees nothing changed in it and its head can be read (review must 2): a
// file changed by hand under the right head, a file made writable inside its read-only folder, and a .git a crash
// broke are each found by the next move, which makes the checkout again beside it, swaps it in, and leaves every
// file read-only and every file's content the pin's.
func TestASharedCheckoutChangedUnderItsHeadIsMadeAgain(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name   string
		change func(test *testing.T, shared string)
		said   string
	}{
		{"a file changed under the right head", func(test *testing.T, shared string) {
			makeWritable(test, shared)
			writeFixtureFile(test, filepath.Join(shared, "second.txt"), "changed by hand\n")
		}, "holds files git sees changed or added"},
		{"a file made writable in a read-only folder", func(test *testing.T, shared string) {
			if chmodError := os.Chmod(filepath.Join(shared, "second.txt"), 0o644); chmodError != nil {
				test.Fatal(chmodError)
			}
		}, ""},
		{"a broken .git", func(test *testing.T, shared string) {
			makeWritable(test, shared)
			writeFixtureFile(test, filepath.Join(shared, ".git"), "gitdir: /nowhere\n")
		}, "has a head that can't be read"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newRepositoryFixture(test)
			fixture.pinLibrary()
			fixture.withOrigin()
			fixture.makeNamedWorktrees("tools")
			path := fixture.namedWorktreePath("tools")
			pin := fixture.git(path, "rev-parse", "HEAD:library")
			shared := fixture.sharedAt(path, pin)
			original, readError := os.ReadFile(filepath.Join(shared, "second.txt"))
			if readError != nil {
				test.Fatal(readError)
			}
			row.change(test, shared)
			_, standardError, code := fixture.namedWorktree(fixture.repository, "tools")
			if code != 0 {
				test.Fatalf("moving the worktree exited %d:\n%s", code, standardError)
			}
			if row.said != "" && !strings.Contains(standardError, row.said) {
				test.Errorf("the move doesn't say %q:\n%s", row.said, standardError)
			}
			fixture.sharedAt(path, pin)
			if now, nowError := os.ReadFile(filepath.Join(shared, "second.txt")); nowError != nil ||
				string(now) != string(original) {
				test.Errorf("the shared second.txt holds %q (%v), want the pin's %q", now, nowError, original)
			}
		})
	}
}

// A worktree whose submodule is a link reads clean to git (review must 3): the gitlink is marked skip-worktree, so
// `git status` exits 0 and says nothing of it, and `git commit -a` of a change beside it records the gitlink as the
// commit held it, a submodule at its pin, never a link. A copy of its own clears the mark.
func TestALinkedSubmoduleReadsCleanToGitAndCommitAllKeepsItsGitlink(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	fixture.pinLibrary()
	fixture.withOrigin()
	fixture.makeNamedWorktrees("tools")
	path := fixture.namedWorktreePath("tools")
	pin := fixture.git(path, "rev-parse", "HEAD:library")
	if status := fixture.git(path, "status", "--porcelain"); status != "" {
		test.Errorf("git status of a linked worktree says %q, want nothing", status)
	}
	writeFixtureFile(test, filepath.Join(path, "base.txt"), "changed beside the link\n")
	fixture.git(path, "commit", "-q", "-a", "-m", "a change beside the link")
	if entry := fixture.git(path, "ls-tree", "HEAD", "library"); !strings.HasPrefix(entry, "160000 commit "+pin) {
		test.Errorf("commit -a recorded the library as %q, want the gitlink 160000 at %s", entry, pin)
	}
	if marked := fixture.git(path, "ls-files", "-v", "library"); !strings.HasPrefix(marked, "S ") {
		test.Errorf("the linked gitlink reads %q in the index, want it marked skip-worktree (S)", marked)
	}
}
