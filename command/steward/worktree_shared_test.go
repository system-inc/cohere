//go:build unix

package main

import (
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
// next move retires it, says so, and makes it again at the pin.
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
	if !strings.Contains(standardError, "not its pin "+shortCommit(pin)+", so it is retired and made again") {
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
	for _, name := range []string{"one", "two"} {
		command := exec.Command(fixture.wrapper, "worktree", name)
		command.Dir, command.Env = fixture.repository, fixture.environment
		if startError := command.Start(); startError != nil {
			test.Fatal(startError)
		}
		started = append(started, command)
	}
	for _, command := range started {
		if waitError := command.Wait(); waitError != nil {
			test.Errorf("a hand making its worktree ended with %v", waitError)
		}
	}
	pin := fixture.git(fixture.namedWorktreePath("one"), "rev-parse", "HEAD:library")
	fixture.sharedAt(fixture.namedWorktreePath("one"), pin)
	fixture.sharedAt(fixture.namedWorktreePath("two"), pin)
	if pins := fixture.sharedPins(); len(pins) != 1 || pins[0] != pin {
		test.Errorf("the shared folder holds %q, want the one pin %s and no making folder", pins, pin)
	}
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
