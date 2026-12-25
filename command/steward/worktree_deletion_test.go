//go:build darwin || linux

package main

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// These tests hold the deleter off by its lock, or wait for it by the same lock, so none sleeps for a deletion. The
// deleter is always the built binary: no test calls namedWorktree, which starts one, in its own process.

// holdsDeleterOff takes the deleter's lock of the fixture's pool, waiting for a deleter at work, and returns what lets
// it go. While it is held no make starts a deleter.
func (fixture *repositoryFixture) holdsDeleterOff() func() {
	fixture.test.Helper()
	lock, openError := os.OpenFile(fixture.poolPlace(deleterLock), os.O_CREATE|os.O_RDWR, 0o644)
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

// retiresLater makes each named worktree and sets it back three hours, so the next make retires it.
func (fixture *repositoryFixture) retiresLater(names ...string) {
	fixture.test.Helper()
	fixture.makeNamedWorktrees(names...)
	for _, name := range names {
		fixture.ageWorktree(fixture.namedWorktreePath(name), 3*time.Hour)
	}
}

// stillLeaving is each named worktree whose files lie where worktrees leave, by the attempt it is in.
func (fixture *repositoryFixture) stillLeaving() map[string]string {
	fixture.test.Helper()
	leaving := map[string]string{}
	for _, attempt := range fixture.attempts() {
		if found, globError := filepath.Glob(filepath.Join(attempt, worktreePrefix+"*", "base.txt")); globError != nil {
			fixture.test.Fatal(globError)
		} else if len(found) == 1 && strings.HasSuffix(attempt, goingSuffix) {
			leaving[worktreeName(filepath.Dir(found[0]))] = attempt
		}
	}
	return leaving
}

// noLeavingFolder fails the test while the folder worktrees leave through stands.
func (fixture *repositoryFixture) noLeavingFolder(said string) {
	fixture.test.Helper()
	if _, statError := os.Lstat(fixture.leavingPlace()); !errors.Is(statError, fs.ErrNotExist) {
		fixture.test.Errorf("the folder worktrees leave through still stands, holding %q (%v):\n%s",
			fixture.attempts(), statError, said)
	}
}

// deletionLog is what the deleters of the fixture's pool wrote, empty when none wrote anything.
func (fixture *repositoryFixture) deletionLog() string {
	fixture.test.Helper()
	contents, readError := os.ReadFile(fixture.poolPlace(deleterLog))
	if readError != nil && !errors.Is(readError, fs.ErrNotExist) {
		fixture.test.Fatal(readError)
	}
	return string(contents)
}

// A make that retires three worktrees returns with its path while their files still lie where worktrees leave
// (#fdzey9j), out of their places and forgotten by git. Here the test holds the deleter's lock across the make. Once
// the deleter has run nothing is left of them: no file, no folder, no registration, of theirs or of their copies.
func TestAMakeReturnsBeforeWhatItRetiredIsDeleted(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	library := fixture.pinLibrary()
	fixture.withOrigin()
	names := []string{"one", "two", "three"}
	for _, name := range names {
		fixture.makesWithCopy(name)
	}
	// Once all are made, or the make of one would retire the one before it.
	for _, name := range names {
		fixture.ageWorktree(fixture.namedWorktreePath(name), 3*time.Hour)
	}
	release := fixture.holdsDeleterOff()
	path, said, code := fixture.namedWorktree(fixture.repository, "new")
	if code != 0 || !sameFile(test, strings.TrimSuffix(path, "\n"), fixture.namedWorktreePath("new")) {
		test.Errorf("the make exited %d with %q as its standard output, want its path alone:\n%s", code, path, said)
	}
	leaving := fixture.stillLeaving()
	for _, name := range names {
		fixture.standsAfter(name, false, said)
		if leaving[name] == "" {
			test.Errorf("the files of %s were deleted before the make returned:\n%s", name, said)
		}
		for _, repository := range []string{fixture.repository, library} {
			if listed := fixture.git(repository, "worktree", "list", "--porcelain"); strings.Contains(listed,
				worktreePrefix+name) {
				test.Errorf("%s still registers %s as the make returns:\n%s", repository, name, listed)
			}
		}
	}
	if !strings.Contains(said, deleterLog) {
		test.Errorf("the make doesn't name the deletion's log:\n%s", said)
	}
	release()
	said += fixture.deletesWhatLeft(0)
	for _, name := range names {
		fixture.leftNothing(name, library, said)
		if log := fixture.deletionLog(); !strings.Contains(log, "finished the removal of "+worktreePrefix+name+
			", in ") {
			test.Errorf("the log doesn't say %s was deleted:\n%s", name, log)
		}
	}
	fixture.noLeavingFolder(said)
}

// A make starts the deleter itself, which holds its lock from before the make returns: whoever takes the lock after a
// make finds everything deleted. So does a make refused at the ceiling, of what an earlier one left.
func TestAMakeStartsTheDeleterMadeOrRefused(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	fixture.environment = append(fixture.environment, worktreeCeilingVariable+"=1")
	fixture.withOrigin()
	fixture.retiresLater("old")
	_, said, code := fixture.namedWorktree(fixture.repository, "new")
	fixture.holdsDeleterOff()()
	if code != 0 || strings.Count(fixture.deletionLog(), "finished the removal of ") != 1 {
		test.Errorf("the make exited %d, want 0 with what it retired deleted:\n%s\n%s", code, said,
			fixture.deletionLog())
	}
	fixture.noLeavingFolder(said)

	fixture.environment = append(fixture.environment, worktreeCeilingVariable+"=2")
	fixture.makeNamedWorktrees("left")
	fixture.environment = append(fixture.environment, worktreeCeilingVariable+"=1")
	fixture.stopsRemovalOutside("left")
	_, said, code = fixture.namedWorktree(fixture.repository, "refused")
	fixture.holdsDeleterOff()()
	if code != 2 || !strings.Contains(said, "1 named worktrees steward made stand beside ") {
		test.Errorf("a make at the ceiling exited %d, want 2 refusing it:\n%s", code, said)
	}
	if log := fixture.deletionLog(); strings.Count(log, "finished the removal of ") != 2 {
		test.Errorf("a make refused at the ceiling didn't have what was left deleted:\n%s\n%s", said, log)
	}
	fixture.noLeavingFolder(said)
}

// stopsRemovalOutside leaves the named worktree as a steward does that ended right after it decided to delete it, git
// not told yet. It moves the files itself, so a parallel test runs no removal in this process.
func (fixture *repositoryFixture) stopsRemovalOutside(name string) string {
	fixture.test.Helper()
	attempt := filepath.Join(fixture.leavingPlace(), newAttempt()+goingSuffix)
	if moveError := errors.Join(os.MkdirAll(attempt, 0o700), os.Rename(fixture.namedWorktreePath(name),
		filepath.Join(attempt, worktreePrefix+name))); moveError != nil {
		fixture.test.Fatal(moveError)
	}
	return attempt
}

// What is leaving counts toward no ceiling though its files still lie there, and the ceiling holds beside it: with a
// ceiling of three, three idle ones leave, three are made in their place, and a fourth is refused. A later make says
// what waits to be deleted, and the list says so too.
func TestWhatIsLeavingIsNotCountedAndTheCeilingHolds(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	fixture.environment = append(fixture.environment, worktreeCeilingVariable+"=3")
	fixture.withOrigin()
	fixture.retiresLater("one", "two", "three")
	defer fixture.holdsDeleterOff()()
	fixture.makeNamedWorktrees("four", "five", "six")
	_, said, code := fixture.namedWorktree(fixture.repository, "seven")
	if code != 2 || !strings.Contains(said, "3 named worktrees steward made stand beside ") {
		test.Errorf("a fourth worktree beside three that are leaving exited %d, want 2 refusing it:\n%s", code, said)
	}
	fixture.standsAfter("seven", false, said)
	listed, _, _ := fixture.namedWorktree(fixture.repository, "list")
	leaving := fixture.stillLeaving()
	for _, name := range []string{"one", "two", "three"} {
		if leaving[name] == "" {
			test.Errorf("%s isn't leaving any more, so this shows nothing:\n%s", name, said)
		}
		if !strings.Contains(said, worktreePrefix+name+" waits to be deleted in the background") {
			test.Errorf("the make doesn't say %s waits to be deleted:\n%s", name, said)
		}
		if !strings.Contains(listed, "waiting to be deleted in the background: "+worktreePrefix+name) {
			test.Errorf("the list doesn't say %s waits to be deleted:\n%s", name, listed)
		}
	}
}

// remove and archive delete the worktree they were asked for before they return, and leave one an earlier steward left
// to the deleter, so nobody waits for the files of a worktree they didn't name. Here the test holds the deleter's lock
// across the verb. Each starts the deleter itself, so with the lock free what was left goes too.
func TestRemoveAndArchiveDeleteTheirOwnAndLeaveTheRest(test *testing.T) {
	test.Parallel()
	for _, verb := range []string{removeSubcommand, archiveSubcommand} {
		test.Run(verb, func(test *testing.T) {
			test.Parallel()
			if verb == archiveSubcommand {
				newArchiveFixture(test)
			}
			fixture := newRepositoryFixture(test)
			library := fixture.pinLibrary()
			fixture.withOrigin()
			fixture.makeNamedWorktrees("earlier", "named", "next")
			for _, name := range []string{"named", "next"} {
				if verb == archiveSubcommand {
					// It archives only what holds work, where remove refuses that.
					writeFixtureFile(test, filepath.Join(fixture.namedWorktreePath(name), "draft.txt"), "a draft\n")
				}
				fixture.ageWhole(fixture.namedWorktreePath(name), 8*24*time.Hour)
			}
			fixture.stopsRemovalOutside("earlier")
			release := fixture.holdsDeleterOff()
			_, said, code := fixture.namedWorktree(fixture.repository, verb, "named")
			release()
			if code != 0 {
				test.Errorf("%s exited %d:\n%s", verb, code, said)
			}
			fixture.standsAfter("named", false, said)
			if left := fixture.stillLeaving(); len(left) != 1 || left["earlier"] == "" {
				test.Errorf("%q is left where worktrees leave, want only what the earlier steward left:\n%s", left,
					said)
			}
			if !strings.Contains(said, "the files of what left are deleted in the background") {
				test.Errorf("%s doesn't say what is deleted in the background:\n%s", verb, said)
			}

			_, said, code = fixture.namedWorktree(fixture.repository, verb, "next")
			fixture.holdsDeleterOff()()
			if code != 0 || !strings.Contains(fixture.deletionLog(), "finished the removal of "+worktreePrefix+
				"earlier, in ") {
				test.Errorf("%s exited %d, want 0 with what was left deleted:\n%s\n%s", verb, code, said,
					fixture.deletionLog())
			}
			for _, name := range []string{"earlier", "named", "next"} {
				fixture.leftNothing(name, library, said)
			}
			fixture.noLeavingFolder(said)
		})
	}
}

// A deletion that fails is in the log once and what is left stays, so the deleter ends, exiting 1, and deletes what
// else there is: one that holds what no removal put there, one with a file it may not delete, and one whose files go
// and whose folder can't.
func TestADeletionThatFailsIsLoggedAndLeft(test *testing.T) {
	test.Parallel()
	for name, one := range map[string]struct {
		spoil func(test *testing.T, attempt string) string
		said  string
	}{
		"a stranger in it": {func(test *testing.T, attempt string) string {
			test.Helper()
			notes := filepath.Join(attempt, "notes.txt")
			writeFixtureFile(test, notes, "somebody's\n")
			return notes
		}, "is nothing steward put there"},
		"a folder nobody may write in": {func(test *testing.T, attempt string) string {
			test.Helper()
			if os.Geteuid() == 0 {
				test.Skip("root deletes from any folder")
			}
			kept := filepath.Join(attempt, worktreePrefix+"bad", "locked", "kept.txt")
			writeFixtureFile(test, kept, "kept\n")
			if changeModeError := os.Chmod(filepath.Dir(kept), 0o555); changeModeError != nil {
				test.Fatal(changeModeError)
			}
			test.Cleanup(func() {
				// Ignored: a folder left read-only fails the temporary folder's removal, which says it.
				_ = os.Chmod(filepath.Dir(kept), 0o755)
			})
			return kept
		}, "permission denied"},
		"its folder can't go": {func(test *testing.T, attempt string) string {
			test.Helper()
			if os.Geteuid() == 0 {
				test.Skip("root deletes from any folder")
			}
			// The folder worktrees leave through is read-only, so what is in an attempt goes and its folder can't.
			leaving := filepath.Dir(attempt)
			if changeModeError := os.Chmod(leaving, 0o555); changeModeError != nil {
				test.Fatal(changeModeError)
			}
			test.Cleanup(func() {
				// Ignored: as above.
				_ = os.Chmod(leaving, 0o755)
			})
			return attempt
		}, "its folder can't be removed"},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			fixture := newRepositoryFixture(test)
			fixture.withOrigin()
			fixture.makeNamedWorktrees("bad", "good")
			bad := fixture.stopsRemovalOutside("bad")
			good := fixture.stopsRemovalOutside("good")
			kept := one.spoil(test, bad)
			said := fixture.deletesWhatLeft(1)
			// Matched by the attempt's name: git names the path through /private where the test's has /tmp.
			if log := fixture.deletionLog(); strings.Count(log, filepath.Base(bad)+", to be tried again") != 1 ||
				!strings.Contains(log, one.said) {
				test.Errorf("the log doesn't say once that %s was left for %q:\n%s", bad, one.said, log)
			}
			if _, statError := os.Lstat(kept); statError != nil {
				test.Errorf("what couldn't be deleted lost %s: %v\n%s", kept, statError, said)
			}
			// Ignored: a folder that is gone, as it is where one can go, holds nothing.
			if beside, _ := attemptNames(good); len(beside) > 0 {
				test.Errorf("what could be deleted beside it still holds %q:\n%s", beside, said)
			}
		})
	}
}

// What is decided on while a deleter is at work is deleted by it before it ends, since a make starts no second one:
// here a git standing in for the machine's holds the deleter on its first deletion while another worktree leaves.
func TestTheDeleterAtWorkTakesWhatLeavesMeanwhile(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	fixture.withOrigin()
	fixture.makeNamedWorktrees("first", "second")
	fixture.stopsRemovalOutside("first")
	whole := fixture.environment
	held, once := filepath.Join(test.TempDir(), "held"), filepath.Join(test.TempDir(), "once")
	fixture.standInGit("'--git-dir='*' worktree list '*) if [ ! -e '" + once + "' ]; then : > '" + once + "'; : > '" +
		held + "'; while [ -f '" + held + "' ]; do sleep 0.05; done; fi ;;")
	deleter := exec.Command(fixture.wrapper, deleteLeavingVerb)
	deleter.Dir, deleter.Env = fixture.repository, fixture.environment
	fixture.environment = whole
	if startError := deleter.Start(); startError != nil {
		test.Fatal(startError)
	}
	// A readiness wait: the bound is only for a deleter that never asks git to forget anything.
	for deadline := time.Now().Add(5 * time.Minute); !exists(held); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			test.Error("waited 5 minutes for the deleter to ask git what it registers, and it never did")
			break
		}
	}
	// The deleter holds the registrations while its git is held, so a make would wait: what one leaves is laid by hand.
	fixture.stopsRemovalOutside("second")
	if removeError := os.Remove(held); removeError != nil {
		test.Error(removeError)
	}
	if waitError := deleter.Wait(); waitError != nil {
		test.Errorf("the deleter ended with %v:\n%s", waitError, fixture.deletionLog())
	}
	fixture.noLeavingFolder(fixture.deletionLog())
}

// The deleter a make starts holds its lock from its start, handed over by the make, before it has asked git anything:
// here a git standing in for the machine's holds it on the first thing it asks, and nobody else can take the lock. The
// stand-in tells the deleter's asking from the make's by `GOMAXPROCS`, which the make has and starts the deleter
// without (outsideAToken).
func TestTheDeleterHoldsItsLockFromItsStart(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	fixture.withOrigin()
	fixture.retiresLater("old")
	held, once := filepath.Join(test.TempDir(), "held"), filepath.Join(test.TempDir(), "once")
	fixture.environment = append(fixture.environment, "GOMAXPROCS=2")
	fixture.standInGit("*) if [ -z \"$GOMAXPROCS\" ] && [ ! -e '" + once + "' ]; then : > '" + once + "'; : > '" +
		held + "'; while [ -f '" + held + "' ]; do sleep 0.05; done; fi ;;")
	_, said, code := fixture.namedWorktree(fixture.repository, "new")
	if code != 0 {
		test.Errorf("the make exited %d:\n%s", code, said)
	}
	// A readiness wait: the bound is only for a make that starts no deleter.
	for deadline := time.Now().Add(5 * time.Minute); !exists(held); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			test.Fatalf("waited 5 minutes for the make's deleter to ask git anything, and it never did:\n%s", said)
		}
	}
	lock, openError := os.OpenFile(fixture.poolPlace(deleterLock), os.O_RDWR, 0o644)
	if openError != nil {
		test.Fatal(openError)
	}
	taken, lockError := tryLockFile(lock)
	if taken || lockError != nil {
		test.Errorf("with a deleter just started its lock is free: %v (%v)", taken, lockError)
	}
	if stopError := errors.Join(lock.Close(), os.Remove(held)); stopError != nil {
		test.Fatal(stopError)
	}
	fixture.holdsDeleterOff()()
	fixture.noLeavingFolder(said)
}

// An attempt another steward holds is that steward's: the deleter leaves it, writes nothing of it, and ends.
func TestTheDeleterPassesByWhatAnotherStewardHolds(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	fixture.withOrigin()
	fixture.makeNamedWorktrees("old")
	attempt := fixture.stopsRemovalOutside("old")
	release, held, holdError := holdAttempt(attempt)
	if holdError != nil || !held {
		test.Fatalf("holding the attempt as its steward does: %v, %v", held, holdError)
	}
	said := fixture.deletesWhatLeft(0)
	if fixture.stillLeaving()["old"] != attempt || fixture.deletionLog() != "" {
		test.Errorf("the deleter touched or named what another steward holds:\n%s\n%s", said, fixture.deletionLog())
	}
	release()
	fixture.deletesWhatLeft(0)
	fixture.noLeavingFolder(said)
}

// Told it was handed the lock, the deleter deletes nothing unless it was: with no file handed over, or another file.
func TestADeleterToldOfALockItWasNotHandedDeletesNothing(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	fixture.withOrigin()
	fixture.makeNamedWorktrees("old")
	attempt := fixture.stopsRemovalOutside("old")
	fixture.holdsDeleterOff()()
	other, createError := os.Create(filepath.Join(test.TempDir(), "another"))
	if createError != nil {
		test.Fatal(createError)
	}
	// Ignored: nothing is written to it.
	defer other.Close()
	for name, files := range map[string][]*os.File{"nothing": nil, "another file": {other}} {
		deleter := exec.Command(fixture.wrapper, deleteLeavingVerb, lockHandedFlag)
		deleter.Dir, deleter.Env, deleter.ExtraFiles = fixture.repository, fixture.environment, files
		output, runError := deleter.CombinedOutput()
		var exited *exec.ExitError
		if !errors.As(runError, &exited) || exited.ExitCode() != 2 ||
			!strings.Contains(string(output), lockHandedFlag+" was said, and ") {
			test.Errorf("handed %s it ended with %v, want 2 saying so:\n%s", name, runError, output)
		}
		if fixture.stillLeaving()["old"] != attempt {
			test.Errorf("handed %s it deleted what is leaving:\n%s", name, output)
		}
	}
}
