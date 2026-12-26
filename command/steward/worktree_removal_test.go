//go:build darwin || linux

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/go_language/project"
)

// These tests stop a removal at a step by returning an error where the step is told (worktreeRemoval.reached), which
// ends it there as a steward that ends there does: nothing after it runs, and its lock is let go. The next steward is
// the built binary.
//
// None is parallel: a removal waits for a repository's registrations through holdingRegistrations, which writes the
// package-wide streams when it has to wait.

// errorStopped is what a test stops a removal with.
var errorStopped = errors.New("the test stops the removal here")

// leavingPlace is the folder the fixture's worktrees leave through.
func (fixture *repositoryFixture) leavingPlace() string {
	return filepath.Join(filepath.Dir(fixture.repository), leavingFolderName)
}

// removalOf is the removal of the named worktree as takeOutWorktree makes it, looking for what a retirement looks for.
func (fixture *repositoryFixture) removalOf(name string) worktreeRemoval {
	fixture.test.Helper()
	path := fixture.namedWorktreePath(name)
	checkouts, checkoutsError := checkoutsIn(fixture.repository, path)
	if checkoutsError != nil {
		fixture.test.Fatal(checkoutsError)
	}
	return worktreeRemoval{path: path, name: filepath.Base(path), leaving: fixture.leavingPlace(), checkouts: checkouts,
		look: stillHoldsNoWork(fixture.repository, fixture.git(fixture.repository, "rev-parse", originMain))}
}

// stopsAt runs removal until step, runs then where it stops, and fails the test unless it got there.
func (fixture *repositoryFixture) stopsAt(removal worktreeRemoval, step removalStep, then func()) {
	fixture.test.Helper()
	removal.reached = func(reached removalStep) error {
		if reached != step {
			return nil
		}
		if then != nil {
			then()
		}
		return errorStopped
	}
	if _, stopError := removal.run(); !errors.Is(stopError, errorStopped) {
		fixture.test.Fatalf("the removal ended with %v before it got to %s", stopError, step)
	}
}

// attempts is each attempt in the fixture's leaving folder, by its path.
func (fixture *repositoryFixture) attempts() []string {
	fixture.test.Helper()
	found, globError := filepath.Glob(filepath.Join(fixture.leavingPlace(), "[0-9]*"))
	if globError != nil {
		fixture.test.Fatal(globError)
	}
	return found
}

// leftNothing fails the test when anything of the named worktree is left where worktrees leave, or registered by the
// repository or the library's, saying what the steward that finished it said.
func (fixture *repositoryFixture) leftNothing(name string, library string, said string) {
	fixture.test.Helper()
	if left := fixture.attempts(); len(left) > 0 {
		fixture.test.Errorf("%q is left where worktrees leave:\n%s", left, said)
	}
	for _, repository := range []string{fixture.repository, library} {
		if listed := fixture.git(repository, "worktree", "list", "--porcelain"); strings.Contains(listed,
			leavingFolderName) || strings.Contains(listed, worktreePrefix+name) {
			fixture.test.Errorf("%s still registers a checkout of %s:\n%s", repository, name, listed)
		}
	}
}

// makesWithCopy makes the named worktree with its own copy of the library, and returns its path.
func (fixture *repositoryFixture) makesWithCopy(name string) string {
	fixture.test.Helper()
	if _, said, code := fixture.namedWorktree(fixture.repository, name, withTypeScriptFlag); code != 0 {
		fixture.test.Fatalf("making the worktree %s exited %d:\n%s", name, code, said)
	}
	return fixture.namedWorktreePath(name)
}

// writesInto writes file, a slash path, in the one worktree that is leaving now, as a program that stood in it does.
func (fixture *repositoryFixture) writesInto(file string, contents string) {
	fixture.test.Helper()
	places, globError := filepath.Glob(filepath.Join(fixture.leavingPlace(), "*", worktreePrefix+"*"))
	if globError != nil || len(places) != 1 {
		fixture.test.Fatalf("%q are leaving (%v), want one worktree", places, globError)
	}
	writeFixtureFile(fixture.test, filepath.Join(places[0], filepath.FromSlash(file)), contents)
}

// A removal stopped at any step leaves the worktree whole, with its own copy of its submodule, or one the next make
// has finished (#qyvh3p9). Until the decision to delete it is made it is whole, in its place or out of it, and the make
// puts it back as it was. After, the make says its deletion goes on in the background, where what is left is deleted,
// however little that is, and nothing registers it any longer. In between it is no worktree: the list doesn't count it,
// and says it was stopped.
//
// Not parallel: the removal runs in this process, and may write the package-wide streams.
func TestARemovalStoppedAtAnyStepIsWholeOrFinished(test *testing.T) {
	for _, stop := range []struct {
		name  string
		step  removalStep
		whole bool
		half  bool
	}{
		{"its folder made", removalPlaced, true, false},
		{"moved, before git is told", removalMoved, true, false},
		{"moved, and git told", removalRegistered, true, false},
		{"no program in it", removalAsked, true, false},
		{"looked at", removalLooked, true, false},
		{"decided", removalGoing, false, false},
		{"forgotten by git", removalUnregistered, false, false},
		{"half deleted", removalUnregistered, false, true},
		{"deleted, but for its folder", removalDeleted, false, false},
	} {
		// Not parallel: as the test above, the removal runs in this process.
		test.Run(stop.name, func(test *testing.T) {
			fixture := newRepositoryFixture(test)
			library := fixture.pinLibrary()
			fixture.withOrigin()
			path := fixture.makesWithCopy("old")
			pin := fixture.git(filepath.Join(path, "library"), "rev-parse", "HEAD")
			before, beforeCopy := fixture.readBefore(path), fixture.readBefore(filepath.Join(path, "library"))
			fixture.stopsAt(fixture.removalOf("old"), stop.step, func() {
				if !stop.half {
					return
				}
				for _, gone := range []string{"base.txt", ".git", filepath.Join("library", "first.txt")} {
					places, globError := filepath.Glob(filepath.Join(fixture.leavingPlace(), "*", worktreePrefix+"old",
						gone))
					if globError != nil || len(places) != 1 || os.Remove(places[0]) != nil {
						test.Fatalf("%q is %s of the leaving worktree (%v), want one to delete", places, gone,
							globError)
					}
				}
			})

			listed, listError, code := fixture.namedWorktree(fixture.repository, "list")
			if code != 0 {
				test.Errorf("the list beside a stopped removal exited %d:\n%s%s", code, listed, listError)
			}
			if standing := stop.step == removalPlaced; strings.Contains(listed, "\n  old  ") != standing {
				test.Errorf("the list counts the worktree, want %v:\n%s", standing, listed)
			}
			if out := stop.step != removalPlaced && stop.step != removalDeleted; out != strings.Contains(listed,
				"a removal of "+worktreePrefix+"old was stopped") {
				test.Errorf("the list says a removal was stopped, want %v:\n%s", out, listed)
			}

			_, said, code := fixture.namedWorktree(fixture.repository, "next")
			if code != 0 {
				test.Fatalf("the next make exited %d:\n%s", code, said)
			}
			fixture.standsAfter("old", stop.whole, said)
			if !stop.whole {
				if goesOn := strings.Contains(said, "the deletion of "+worktreePrefix+"old was stopped, and goes on "+
					"in the background"); goesOn != (stop.step != removalDeleted) {
					test.Errorf("the make says a stopped deletion goes on: %v, want %v:\n%s", goesOn, !goesOn, said)
				}
				said += fixture.deletesWhatLeft(0)
				fixture.leftNothing("old", library, said)
				return
			}
			fixture.leftWhole(path, before, said)
			fixture.leftWhole(filepath.Join(path, "library"), beforeCopy, said)
			fixture.copiedAt(path, library, pin)
			if left := fixture.attempts(); len(left) > 0 {
				test.Errorf("%q is left where worktrees leave:\n%s", left, said)
			}
			if stop.step != removalPlaced && !strings.Contains(said, worktreePrefix+"old back, whole") {
				test.Errorf("the make doesn't say it put the worktree back:\n%s", said)
			}
			// It is a worktree like any other again, so it is removed, copy and all.
			if _, removed, code := fixture.namedWorktree(fixture.repository, "remove", "old"); code != 0 {
				test.Errorf("removing it once it is back exited %d:\n%s", code, removed)
			}
			fixture.leftNothing("old", library, said)
		})
	}
}

// A move that takes a worktree's own copy of its submodule back to the shared checkout takes the copy out by the same
// road, so stopped at any step it leaves no half copy: the next move finishes it, its files deleted in the background,
// and links the shared checkout, and nothing registers the copy any longer.
//
// Not parallel: the removal runs in this process, and may write the package-wide streams.
func TestTakingOutACopyStoppedAtAnyStepIsFinishedByTheNextMove(test *testing.T) {
	for _, step := range []removalStep{removalPlaced, removalMoved, removalRegistered, removalGoing,
		removalUnregistered} {
		// Not parallel: as the test above, the removal runs in this process.
		test.Run(string(step), func(test *testing.T) {
			fixture := newRepositoryFixture(test)
			library := fixture.pinLibrary()
			fixture.withOrigin()
			path := fixture.makesWithCopy("used")
			pin := fixture.git(filepath.Join(path, "library"), "rev-parse", "HEAD")
			link := project.Gitlink{Path: "library", Pin: pin}
			fixture.stopsAt(fixture.copyRemovalOf(path, link), step, nil)
			_, said, code := fixture.namedWorktree(fixture.repository, "used")
			if code != 0 {
				test.Fatalf("the next move exited %d:\n%s", code, said)
			}
			fixture.sharedAt(path, pin)
			said += fixture.deletesWhatLeft(0)
			if left := fixture.attempts(); len(left) > 0 {
				test.Errorf("%q is left where worktrees leave:\n%s", left, said)
			}
			if listed := fixture.git(library, "worktree", "list", "--porcelain"); strings.Contains(listed,
				leavingFolderName) || strings.Contains(listed, worktreePrefix+"used") {
				test.Errorf("the library still registers the copy:\n%s", listed)
			}
		})
	}
}

// copyRemovalOf is the removal of the worktree at path's own copy of link's submodule, the library, as takeOutCopy
// makes it.
func (fixture *repositoryFixture) copyRemovalOf(path string, link project.Gitlink) worktreeRemoval {
	repository := filepath.Join(fixture.repository, ".git", "modules", "library")
	return worktreeRemoval{path: filepath.Join(path, "library"), name: filepath.Base(path),
		leaving: fixture.leavingPlace(), copied: true, checkouts: []registeredCheckout{{repository: repository}},
		look: func(moved string) error { return copyHoldsNothing(moved, link) }}
}

// A copy whose removal was stopped before it was decided on, and written into since by a program that still stands in
// it, is somebody's: the next move links the shared checkout and leaves the copy where it is, named, with what was
// written.
//
// Not parallel: the removal runs in this process, and may write the package-wide streams.
func TestACopyWrittenIntoAfterItsRemovalStoppedIsLeft(test *testing.T) {
	fixture := newRepositoryFixture(test)
	fixture.pinLibrary()
	fixture.withOrigin()
	path := fixture.makesWithCopy("used")
	pin := fixture.git(filepath.Join(path, "library"), "rev-parse", "HEAD")
	fixture.stopsAt(fixture.copyRemovalOf(path, project.Gitlink{Path: "library", Pin: pin}), removalMoved, func() {
		fixture.writesInto("late.txt", "late\n")
	})
	attempts := fixture.attempts()
	if len(attempts) != 1 {
		test.Fatalf("%q are leaving, want one", attempts)
	}
	_, said, code := fixture.namedWorktree(fixture.repository, "used")
	if code != 0 || !strings.Contains(said, "own copy of library, and it holds something") {
		test.Errorf("the next move exited %d, want 0 naming the copy it left:\n%s", code, said)
	}
	fixture.sharedAt(path, pin)
	late := filepath.Join(attempts[0], worktreePrefix+"used", "late.txt")
	if contents, readError := os.ReadFile(late); readError != nil || string(contents) != "late\n" {
		test.Errorf("what was written reads %q (%v):\n%s", contents, readError, said)
	}
}

// What a program standing in a worktree writes after the checks let it go, as it is moved, is found by the last look,
// where the worktree is then, and the worktree goes back whole with it (#qyvh3p9): a file, an edit git was told to pass
// by, a staged pin, and a file in its own copy of the submodule. The refusal speaks of the worktree's own place.
//
// Not parallel: the removal runs in this process, and may write the package-wide streams.
func TestWorkWrittenAsAWorktreeLeavesPutsItBack(test *testing.T) {
	for name, one := range map[string]struct {
		write func(fixture *repositoryFixture, moved string)
		file  string
		said  string
	}{
		"a file": {func(fixture *repositoryFixture, _ string) { fixture.writesInto("late.txt", "late\n") }, "late.txt",
			"has changes or untracked files"},
		"a hidden edit": {func(fixture *repositoryFixture, moved string) {
			fixture.git(moved, "update-index", "--assume-unchanged", "base.txt")
			fixture.writesInto("base.txt", "late\n")
		}, "base.txt", "changes to base.txt (assume-unchanged)"},
		"a staged pin": {func(fixture *repositoryFixture, moved string) {
			fixture.git(moved, "update-index", "--cacheinfo",
				"160000,"+fixture.git(filepath.Join(moved, "library"), "rev-parse", "HEAD~1")+",library")
		}, "", "has another pin staged for library"},
		"in its copy": {func(fixture *repositoryFixture, _ string) {
			fixture.writesInto("library/late.txt", "late\n")
		}, "library/late.txt", "submodule library has changes or untracked files"},
	} {
		// Not parallel: as the test above, the removal runs in this process.
		test.Run(name, func(test *testing.T) {
			fixture := newRepositoryFixture(test)
			library := fixture.pinLibrary()
			fixture.withOrigin()
			path := fixture.makesWithCopy("used")
			removal := fixture.removalOf("used")
			look := removal.look
			removal.look = func(moved string) error {
				one.write(fixture, moved)
				return look(moved)
			}
			gone, removalError := removal.run()
			var refused *removalRefused
			if gone || !errors.As(removalError, &refused) || !strings.Contains(removalError.Error(), one.said) ||
				strings.Contains(removalError.Error(), leavingFolderName) {
				test.Errorf("it is gone: %v, with %v, want it refused of its own place, saying %q", gone, removalError,
					one.said)
			}
			fixture.standsAfter("used", true, "")
			if one.file != "" {
				if contents, readError := os.ReadFile(filepath.Join(path, one.file)); readError != nil ||
					string(contents) != "late\n" {
					test.Errorf("what was written came back as %q (%v)", contents, readError)
				}
			}
			fixture.copiedAt(path, library, fixture.git(filepath.Join(path, "library"), "rev-parse", "HEAD"))
			if left := fixture.attempts(); len(left) > 0 {
				test.Errorf("%q is left where worktrees leave", left)
			}
		})
	}
}

// programStandsIn starts a program of the test's own that stands in directory until the function returned ends it.
func programStandsIn(test *testing.T, directory string) (int, func()) {
	test.Helper()
	program := processTreeHelper(append(os.Environ(), processTreeBlockedVariable+"=1"))
	program.Dir = directory
	input, pipeError := program.StdinPipe()
	if pipeError != nil {
		test.Fatal(pipeError)
	}
	if startError := program.Start(); startError != nil {
		test.Fatal(startError)
	}
	ended := false
	end := func() {
		if ended {
			return
		}
		ended = true
		// It reads until its input closes, then ends.
		if endError := errors.Join(input.Close(), program.Wait()); endError != nil {
			test.Error(endError)
		}
	}
	test.Cleanup(end)
	return program.Process.Pid, end
}

// needsPlacesTold skips the test on a machine that doesn't tell where programs stand, as a Linux box that hides
// processes.
func needsPlacesTold(test *testing.T) {
	test.Helper()
	if _, readError := workingFolders(); errors.Is(readError, errorPlacesHidden) {
		test.Skipf("nobody can be asked where a program stands here: %v", readError)
	}
}

// Once the folder a program stands in is renamed with everything above it, the kernel tells the program's folder by
// where it is now, and a look at the new place finds it (#qyvh3p9). A kernel that told the old path would leave the
// last look at a worktree finding nobody, and this test red.
func TestAProgramsFolderIsToldByWhereItWentTo(test *testing.T) {
	test.Parallel()
	needsPlacesTold(test)
	beside, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	before, after := filepath.Join(beside, "before"), filepath.Join(beside, "leaving", "after")
	if makeError := errors.Join(os.MkdirAll(filepath.Join(before, "deep", "in it"), 0o755),
		os.Mkdir(filepath.Dir(after), 0o755)); makeError != nil {
		test.Fatal(makeError)
	}
	pid, _ := programStandsIn(test, filepath.Join(before, "deep", "in it"))
	if process, standing, readError := standsIn([]string{before}, workingFolders); !standing || process.pid != pid {
		test.Fatalf("before the rename it finds %+v (%v), want process %d", process, readError, pid)
	}
	if renameError := os.Rename(before, after); renameError != nil {
		test.Fatal(renameError)
	}
	folders, readError := workingFolders()
	if readError != nil {
		test.Fatal(readError)
	}
	index := slices.IndexFunc(folders, func(process workingFolder) bool { return process.pid == pid })
	if index < 0 {
		test.Fatalf("process %d isn't among the %d read", pid, len(folders))
	}
	test.Logf("after the rename its folder is told as %s", folders[index].folder)
	told, toldError := os.Stat(folders[index].folder)
	stands, standsError := os.Stat(filepath.Join(after, "deep", "in it"))
	if toldError != nil || standsError != nil || !os.SameFile(told, stands) {
		test.Errorf("its folder is told as %s, which isn't the one it stands in (%v, %v)", folders[index].folder,
			toldError, standsError)
	}
	if process, standing, readError := standsIn([]string{after}, workingFolders); !standing || process.pid != pid {
		test.Errorf("a look at the new place finds %+v (%v), want process %d", process, readError, pid)
	}
}

// A program that gets into a worktree after steward first asked, and stands in it once it is out of its place, puts it
// back, whole, for a retirement and an archive alike, and so it does in the copy of a submodule. One that stood in it
// from the start keeps it from being moved at all. Once the program has ended the worktree goes.
//
// Not parallel: the removal runs in this process, and may write the package-wide streams.
func TestAProgramInAWorktreeThatIsLeavingPutsItBack(test *testing.T) {
	for name, one := range map[string]struct {
		needsTold bool
		place     string
	}{"a retirement": {false, "."}, "an archive": {true, "."}, "in its copy": {false, "library"}} {
		// Not parallel: as the test above, the removal runs in this process.
		test.Run(name, func(test *testing.T) {
			needsPlacesTold(test)
			fixture := newRepositoryFixture(test)
			library := fixture.pinLibrary()
			fixture.withOrigin()
			path := fixture.makesWithCopy("used")
			pin := fixture.git(filepath.Join(path, "library"), "rev-parse", "HEAD")
			removal := fixture.removalOf("used")
			removal.needsTold = one.needsTold
			pid := 0
			end := func() { /* No program stands in it until the removal is under way. */ }
			removal.reached = func(step removalStep) error {
				if step == removalPlaced {
					pid, end = programStandsIn(test, filepath.Join(path, one.place))
				}
				return nil
			}
			refusedFor := func(removal worktreeRemoval) {
				test.Helper()
				gone, removalError := removal.run()
				if want := fmt.Sprintf("process %d (", pid); gone || removalError == nil ||
					!strings.Contains(removalError.Error(), want) ||
					!strings.Contains(removalError.Error(), "stands in it") {
					test.Fatalf("it is gone: %v, with %v, want it put back for process %d", gone, removalError, pid)
				}
				fixture.standsAfter("used", true, removalError.Error())
				fixture.copiedAt(path, library, pin)
				if left := fixture.attempts(); len(left) > 0 {
					test.Errorf("%q is left where worktrees leave", left)
				}
			}
			refusedFor(removal)
			removal.reached = func(step removalStep) error {
				test.Errorf("with a program in it from the start it got to %s", step)
				return nil
			}
			refusedFor(removal)
			end()
			removal.reached = nil
			if gone, removalError := removal.run(); !gone || removalError != nil {
				test.Errorf("once the program ended it is gone: %v, with %v", gone, removalError)
			}
			fixture.leftNothing("used", library, "")
		})
	}
}

// A file written after the rename by a program that has left by the time it is looked for is found, since the files are
// read only after nobody is in the worktree: here the program writes as steward asks where programs stand, and is gone
// in the answer. And one that ended as it was asked, leaving a child that wasn't listed, is found by the second asking.
//
// Not parallel: the removal runs in this process, and may write the package-wide streams.
func TestTheLastLookAsksForProgramsBeforeItReads(test *testing.T) {
	fixture := newRepositoryFixture(test)
	fixture.withOrigin()
	fixture.makeNamedWorktrees("used")
	removal := fixture.removalOf("used")
	asked := 0
	removal.standing = func() ([]workingFolder, error) {
		asked++
		// The first is asked where it stands, the second and third once it is moved.
		if asked == 3 {
			fixture.writesInto("late.txt", "late\n")
		}
		return nil, nil
	}
	gone, removalError := removal.run()
	if gone || removalError == nil || !strings.Contains(removalError.Error(), "has changes or untracked files") {
		test.Errorf("with a file written as programs were asked for it is gone: %v, with %v", gone, removalError)
	}
	late := filepath.Join(fixture.namedWorktreePath("used"), "late.txt")
	if contents, readError := os.ReadFile(late); readError != nil || string(contents) != "late\n" {
		test.Fatalf("what was written came back as %q (%v)", contents, readError)
	}
	if removeError := os.Remove(late); removeError != nil {
		test.Fatal(removeError)
	}
	asked = 0
	removal.standing = func() ([]workingFolder, error) {
		asked++
		if asked < 3 {
			return nil, nil
		}
		places, globError := filepath.Glob(filepath.Join(fixture.leavingPlace(), "*", worktreePrefix+"used"))
		if globError != nil || len(places) != 1 {
			test.Fatalf("%q are leaving (%v), want one", places, globError)
		}
		resolved, resolveError := filepath.EvalSymlinks(places[0])
		return []workingFolder{{pid: 41, name: "child", folder: resolved}}, resolveError
	}
	gone, removalError = removal.run()
	if gone || removalError == nil || !strings.Contains(removalError.Error(), "process 41 (child) stands in it") {
		test.Errorf("with a child listed at the second asking it is gone: %v, with %v", gone, removalError)
	}
	fixture.standsAfter("used", true, "")
}

// Where it can't be told who stands where, an archive's worktree always stands. A retirement's stands where that
// passes, asked in its place or out of it, and goes on a machine that never tells, or no make there would retire any.
//
// Not parallel: the removal runs in this process, and writes the package-wide streams.
func TestWhatIsntToldKeepsAnArchiveAndNoRetirementForGood(test *testing.T) {
	passing := errors.New("ps can't be read just now")
	hidden := fmt.Errorf("%w: hidepid", errorPlacesHidden)
	for name, one := range map[string]struct {
		needsTold bool
		failure   error
		from      int
		gone      bool
	}{
		"an archive, never told":                   {true, hidden, 1, false},
		"an archive, never told once moved":        {true, hidden, 2, false},
		"a retirement, never told":                 {false, hidden, 1, true},
		"a retirement, not told now":               {false, passing, 1, false},
		"a retirement, not told once it was moved": {false, passing, 2, false},
	} {
		// Not parallel: as the test above, the removal runs in this process.
		test.Run(name, func(test *testing.T) {
			fixture := newRepositoryFixture(test)
			fixture.withOrigin()
			fixture.makeNamedWorktrees("used")
			removal := fixture.removalOf("used")
			removal.needsTold = one.needsTold
			asked := 0
			removal.standing = func() ([]workingFolder, error) {
				asked++
				if asked >= one.from {
					return nil, one.failure
				}
				return nil, nil
			}
			gone, removalError := removal.run()
			if gone != one.gone || (removalError == nil) != one.gone {
				test.Errorf("it is gone: %v, with %v, want gone: %v", gone, removalError, one.gone)
			}
			said := fmt.Sprint(removalError)
			if !one.gone && !strings.Contains(said, "whether a program stands in it can't be told") {
				test.Errorf("it stands for another reason: %s", said)
			}
			fixture.standsAfter("used", !one.gone, said)
			if left := fixture.attempts(); len(left) > 0 {
				test.Errorf("%q is left where worktrees leave", left)
			}
		})
	}
}

// A landed, idle worktree a program stands in is left when a make's sweep retires, without being moved and without a
// word of the make's, and the log and remove's refusal name the process. With the program ended it goes.
func TestAWorktreeAProgramStandsInIsNeitherRetiredNorRemoved(test *testing.T) {
	test.Parallel()
	needsPlacesTold(test)
	fixture := newRepositoryFixture(test)
	fixture.withOrigin()
	fixture.makeNamedWorktrees("used")
	path := fixture.namedWorktreePath("used")
	fixture.ageWorktree(path, 3*time.Hour)
	pid, end := programStandsIn(test, path)
	_, said, code := fixture.namedWorktree(fixture.repository, "one")
	log := fixture.swept()
	fixture.standsAfter("used", true, log)
	if code != 0 || strings.Contains(said, worktreePrefix+"used") {
		test.Errorf("a make beside it exited %d, want 0 without a word of it:\n%s", code, said)
	}
	if !strings.Contains(log, fmt.Sprintf("used standing: process %d (", pid)) {
		test.Errorf("the log doesn't say it was left for process %d:\n%s", pid, log)
	}
	_, said, code = fixture.namedWorktree(fixture.repository, "remove", "used")
	fixture.standsAfter("used", true, said)
	if code != 2 || !strings.Contains(said, fmt.Sprintf("process %d (", pid)) {
		test.Errorf("removing it exited %d, want 2 naming process %d:\n%s", code, pid, said)
	}
	end()
	fixture.ageWorktree(path, 3*time.Hour)
	_, said, _ = fixture.namedWorktree(fixture.repository, "two")
	fixture.standsAfter("used", false, said+fixture.swept())
}

// A copy whose removal was stopped, and a program stands in, is left where it is by the next move, which names the
// program and links the shared checkout. The one after the program ended finishes it.
//
// Not parallel: the removal runs in this process, and may write the package-wide streams.
func TestACopyAProgramStandsInIsLeftUntilItEnds(test *testing.T) {
	needsPlacesTold(test)
	fixture := newRepositoryFixture(test)
	fixture.pinLibrary()
	fixture.withOrigin()
	path := fixture.makesWithCopy("used")
	pin := fixture.git(filepath.Join(path, "library"), "rev-parse", "HEAD")
	fixture.stopsAt(fixture.copyRemovalOf(path, project.Gitlink{Path: "library", Pin: pin}), removalMoved, nil)
	attempts := fixture.attempts()
	if len(attempts) != 1 {
		test.Fatalf("%q are leaving, want one", attempts)
	}
	pid, end := programStandsIn(test, filepath.Join(attempts[0], worktreePrefix+"used"))
	_, said, code := fixture.namedWorktree(fixture.repository, "used")
	if code != 0 || !strings.Contains(said, fmt.Sprintf("process %d (", pid)) ||
		!slices.Equal(fixture.attempts(), attempts) {
		test.Errorf("the next move exited %d, want 0 leaving the copy for process %d:\n%s", code, pid, said)
	}
	fixture.sharedAt(path, pin)
	end()
	_, said, _ = fixture.namedWorktree(fixture.repository, "used")
	said += fixture.deletesWhatLeft(0)
	if left := fixture.attempts(); len(left) > 0 {
		test.Errorf("%q is left once the program ended:\n%s", left, said)
	}
}

// A stopped copy finished on a machine that never tells where programs stand goes, and what steward says of it names
// that nobody was asked. Where that fails only for now, the copy stays.
//
// Not parallel: the removal runs in this process, and may write the package-wide streams.
func TestAStoppedCopyThatGoesUnaskedIsSaid(test *testing.T) {
	fixture := newRepositoryFixture(test)
	fixture.pinLibrary()
	fixture.withOrigin()
	path := fixture.makesWithCopy("used")
	pin := fixture.git(filepath.Join(path, "library"), "rev-parse", "HEAD")
	fixture.stopsAt(fixture.copyRemovalOf(path, project.Gitlink{Path: "library", Pin: pin}), removalMoved, nil)
	attempts := fixture.attempts()
	if len(attempts) != 1 {
		test.Fatalf("%q are leaving, want one", attempts)
	}
	finishes := func(failure error) (string, error) {
		return finishCopy(fixture.repository, attempts[0], filepath.Join(attempts[0], worktreePrefix+"used"),
			func() ([]workingFolder, error) { return nil, failure }, deletionBeforeReturning)
	}
	said, finishError := finishes(errors.New("ps can't be read just now"))
	if finishError == nil || !strings.Contains(finishError.Error(), "can't be told") ||
		!slices.Equal(fixture.attempts(), attempts) {
		test.Errorf("where it isn't told for now the copy goes, saying %q (%v)", said, finishError)
	}
	said, finishError = finishes(fmt.Errorf("%w: hidepid", errorPlacesHidden))
	if finishError != nil || !strings.Contains(said, "without asking whether a program stands in it: ") {
		test.Errorf("where it is never told it says %q (%v), want that nobody was asked", said, finishError)
	}
	if left := fixture.attempts(); len(left) > 0 {
		test.Errorf("%q is left where worktrees leave", left)
	}
}

// A removal a steward is at work on is its own: another's make neither finishes it nor puts it back, and says nothing.
// Once that steward has ended, the next make puts it back.
//
// Not parallel: the removal runs in this process, and may write the package-wide streams.
func TestARemovalAtWorkIsLeftToItsSteward(test *testing.T) {
	fixture := newRepositoryFixture(test)
	fixture.withOrigin()
	fixture.makeNamedWorktrees("old")
	fixture.stopsAt(fixture.removalOf("old"), removalRegistered, nil)
	attempts := fixture.attempts()
	if len(attempts) != 1 {
		test.Fatalf("%q are leaving, want one", attempts)
	}
	release, held, holdError := holdAttempt(attempts[0])
	if holdError != nil || !held {
		test.Fatalf("holding the attempt as its steward does: %v, %v", held, holdError)
	}
	_, said, code := fixture.namedWorktree(fixture.repository, "one")
	listed, _, _ := fixture.namedWorktree(fixture.repository, "list")
	fixture.standsAfter("old", false, said)
	if code != 0 || strings.Contains(said, worktreePrefix+"old") || !slices.Equal(fixture.attempts(), attempts) {
		test.Errorf("a make beside a removal at work exited %d and touched or named it:\n%s", code, said)
	}
	if !strings.Contains(listed, "being removed now: "+worktreePrefix+"old") {
		test.Errorf("the list doesn't say it is being removed:\n%s", listed)
	}
	release()
	_, said, _ = fixture.namedWorktree(fixture.repository, "two")
	fixture.standsAfter("old", true, said)
}

// What is left where worktrees leave and can't be finished is left as it is and named, and the make goes on: a worktree
// git no longer registers, one whose place another has taken, a folder decided on that holds what no removal put there,
// and a folder that is no removal at all. None is taken for a worktree.
//
// Not parallel: the removal runs in this process, and may write the package-wide streams.
func TestALeftoverThatCantBeFinishedIsLeftAndNamed(test *testing.T) {
	for name, one := range map[string]struct {
		step  removalStep
		spoil func(fixture *repositoryFixture, attempt string) string
		said  string
	}{
		"unregistered": {removalMoved, func(fixture *repositoryFixture, attempt string) string {
			registration := filepath.Join(fixture.repository, ".git", "worktrees", worktreePrefix+"old")
			away := filepath.Join(fixture.test.TempDir(), "away")
			if renameError := os.Rename(registration, away); renameError != nil {
				fixture.test.Fatal(renameError)
			}
			return filepath.Join(attempt, worktreePrefix+"old", "base.txt")
		}, "is left as it is"},
		"its place taken": {removalRegistered, func(fixture *repositoryFixture, attempt string) string {
			writeFixtureFile(fixture.test, filepath.Join(fixture.namedWorktreePath("old"), "another.txt"), "another\n")
			return filepath.Join(attempt, worktreePrefix+"old", "base.txt")
		}, "which can't be put back at "},
		"a stranger in it": {removalGoing, func(fixture *repositoryFixture, attempt string) string {
			writeFixtureFile(fixture.test, filepath.Join(attempt, "notes.txt"), "somebody's\n")
			return filepath.Join(attempt, "notes.txt")
		}, "is nothing steward put there"},
		"no removal": {"", func(fixture *repositoryFixture, _ string) string {
			file := filepath.Join(fixture.leavingPlace(), "somebody", "notes.txt")
			writeFixtureFile(fixture.test, file, "somebody's\n")
			return file
		}, "is no removal of steward's"},
	} {
		// Not parallel: as the test above, the removal runs in this process.
		test.Run(name, func(test *testing.T) {
			fixture := newRepositoryFixture(test)
			fixture.withOrigin()
			fixture.makeNamedWorktrees("old")
			attempt := ""
			if one.step != "" {
				fixture.stopsAt(fixture.removalOf("old"), one.step, nil)
				attempts := fixture.attempts()
				if len(attempts) != 1 {
					test.Fatalf("%q are leaving, want one", attempts)
				}
				attempt = attempts[0]
			}
			kept := one.spoil(fixture, attempt)
			_, said, code := fixture.namedWorktree(fixture.repository, "next")
			if code != 0 || !strings.Contains(said, one.said) || !strings.Contains(said, leavingFolderName) {
				test.Errorf("the make exited %d, want 0 naming what it left with %q:\n%s", code, one.said, said)
			}
			// The deletion in the background leaves it as well, and exits 1 when it was one decided on.
			said += fixture.deletesWhatLeft(map[bool]int{true: 1}[one.step == removalGoing])
			if _, statError := os.Lstat(kept); statError != nil {
				test.Errorf("what it left lost %s: %v\n%s", kept, statError, said)
			}
			fixture.standsAfter("next", true, said)
			listed, _, _ := fixture.namedWorktree(fixture.repository, "list")
			if attempt != "" && strings.Contains(listed, "\n  old  ") {
				test.Errorf("the list takes the leftover for a worktree:\n%s", listed)
			}
		})
	}
}

// A worktree that can't leave whole in one rename, or that git itself would keep, is refused in words and stands
// (#qyvh3p9): one git locked, one whose place is a link to it elsewhere, one whose .git names its registration by a
// path from where it stands, and any when the folder they leave through can't be made.
func TestAWorktreeThatCantLeaveWholeIsRefused(test *testing.T) {
	test.Parallel()
	for name, one := range map[string]struct {
		hold func(fixture *repositoryFixture, path string)
		code int
		said string
	}{
		"locked": {func(fixture *repositoryFixture, path string) {
			fixture.git(fixture.repository, "worktree", "lock", path)
		}, 2, " is locked; git worktree unlock "},
		"elsewhere": {func(fixture *repositoryFixture, path string) {
			elsewhere := filepath.Join(fixture.test.TempDir(), "elsewhere")
			if moveError := errors.Join(os.Rename(path, elsewhere), os.Symlink(elsewhere, path)); moveError != nil {
				fixture.test.Fatal(moveError)
			}
		}, 2, "is a link or a file, not a folder holding a worktree"},
		"named from where it stands": {func(fixture *repositoryFixture, path string) {
			relative, relativeError := filepath.Rel(path, filepath.Join(fixture.repository, ".git", "worktrees",
				worktreePrefix+"held"))
			if relativeError != nil {
				fixture.test.Fatal(relativeError)
			}
			writeFixtureFile(fixture.test, filepath.Join(path, ".git"), "gitdir: "+relative+"\n")
		}, 2, "which would name nothing once it is moved"},
		"no way out": {func(fixture *repositoryFixture, _ string) {
			writeFixtureFile(fixture.test, fixture.leavingPlace(), "a file where the folder goes\n")
		}, 1, "making the folder it leaves through"},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			fixture := newRepositoryFixture(test)
			fixture.withOrigin()
			fixture.makeNamedWorktrees("held")
			path := fixture.namedWorktreePath("held")
			one.hold(fixture, path)
			_, said, code := fixture.namedWorktree(fixture.repository, "remove", "held")
			if code != one.code || !strings.Contains(said, one.said) {
				test.Errorf("removing it exited %d, want %d saying %q:\n%s", code, one.code, one.said, said)
			}
			fixture.standsAfter("held", true, said)
			if contents, readError := os.ReadFile(filepath.Join(path, "base.txt")); readError != nil ||
				string(contents) != "base.txt\n" {
				test.Errorf("the refused worktree holds %q (%v)", contents, readError)
			}
			if status := fixture.git(path, "status", "--porcelain"); status != "" {
				test.Errorf("the refused worktree isn't as it was:\n%s", status)
			}
		})
	}
}

// Another pin staged for a submodule and not committed is a change like any other, though the status steward reads
// leaves submodules out: it is refused on every road, by the submodule, and removed once it is taken back as the
// refusal says.
func TestAStagedPinKeepsItsWorktree(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	library := fixture.pinLibrary()
	fixture.withOrigin()
	fixture.makeNamedWorktrees("pinning")
	path := fixture.namedWorktreePath("pinning")
	fixture.git(path, "update-index", "--cacheinfo", "160000,"+fixture.git(library, "rev-parse", "HEAD~1")+",library")
	fixture.keepsOnEveryRoad("pinning", "has another pin staged for library and not committed",
		" reset --quiet HEAD -- library")
	fixture.git(path, "reset", "--quiet", "HEAD", "--", "library")
	_, said, code := fixture.namedWorktree(fixture.repository, "remove", "pinning")
	if code != 0 {
		test.Errorf("removing it with the pin taken back exited %d:\n%s", code, said)
	}
	fixture.standsAfter("pinning", false, said)
}
