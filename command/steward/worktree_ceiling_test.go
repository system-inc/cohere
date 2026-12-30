//go:build unix

package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// ageWorktree sets back by ago every time steward reads as the worktree at path's last activity (worktreeLastActive):
// its head's, its index's, its head log's and steward's own marker's, in its own git directory.
func (fixture *repositoryFixture) ageWorktree(path string, ago time.Duration) {
	fixture.test.Helper()
	gitDirectory := fixture.git(path, "rev-parse", "--absolute-git-dir")
	then := time.Now().Add(-ago)
	for _, name := range []string{"HEAD", "index", filepath.Join("logs", "HEAD"), stewardActiveMarker} {
		changeTimesError := os.Chtimes(filepath.Join(gitDirectory, name), then, then)
		if changeTimesError != nil && !errors.Is(changeTimesError, fs.ErrNotExist) {
			fixture.test.Fatal(changeTimesError)
		}
	}
}

// A new worktree has each named worktree retired whose work has landed and that git hasn't touched for two hours
// (#51bjpvt), and the log says so: one clean at origin/main and three hours idle goes. One as idle that holds a file
// git doesn't track, and one clean and touched a minute ago, both stay.
func TestANewWorktreeRetiresTheLandedIdleOnes(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	fixture.withOrigin()
	fixture.makeNamedWorktrees("old", "busy", "recent")
	writeFixtureFile(test, filepath.Join(fixture.namedWorktreePath("busy"), "draft.txt"), "work in progress\n")
	fixture.ageWorktree(fixture.namedWorktreePath("old"), 3*time.Hour)
	fixture.ageWorktree(fixture.namedWorktreePath("busy"), 3*time.Hour)
	fixture.ageWorktree(fixture.namedWorktreePath("recent"), time.Minute)
	_, standardError, code := fixture.namedWorktree(fixture.repository, "new")
	if code != 0 {
		test.Fatalf("making the new worktree exited %d:\n%s", code, standardError)
	}
	standardError += fixture.swept()
	if _, statError := os.Lstat(fixture.namedWorktreePath("old")); !errors.Is(statError, fs.ErrNotExist) {
		test.Errorf("the landed worktree idle three hours still stands (%v):\n%s", statError, standardError)
	}
	// Matched by the worktree's name: git names the path through /private where the test's has /tmp.
	if !strings.Contains(standardError, "/"+worktreePrefix+"old, landed and untouched since ") {
		test.Errorf("the log doesn't say the idle one was retired:\n%s", standardError)
	}
	for _, name := range []string{"busy", "recent", "new"} {
		if _, statError := os.Lstat(fixture.namedWorktreePath(name)); statError != nil {
			test.Errorf("the worktree %s was retired: %v\n%s", name, statError, standardError)
		}
	}
}

// Past the machine's ceiling of named worktrees a new one is refused, saying how many stand and naming the oldest idle
// ones with the command that removes each, and a move of one that stands is never refused: it adds none (#51bjpvt).
// Here the ceiling is two: a third is refused while both are in use, then refused naming the one left idle three hours
// with work in it, which retiring can't take, and moving either still works.
func TestPastTheCeilingANewWorktreeIsRefusedAndAMoveIsNot(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	fixture.environment = append(fixture.environment, worktreeCeilingVariable+"=2")
	fixture.withOrigin()
	fixture.makeNamedWorktrees("one", "two")
	_, standardError, code := fixture.namedWorktree(fixture.repository, "three")
	if code != 2 || !strings.Contains(standardError, "2 named worktrees steward made stand beside ") ||
		!strings.Contains(standardError, "none has stood untouched for 2h0m0s, so each is in use") {
		test.Fatalf("a third worktree past a ceiling of two exited %d, want 2 saying both are in use:\n%s", code,
			standardError)
	}
	if _, statError := os.Lstat(fixture.namedWorktreePath("three")); !errors.Is(statError, fs.ErrNotExist) {
		test.Errorf("the refused worktree was made (%v)", statError)
	}
	writeFixtureFile(test, filepath.Join(fixture.namedWorktreePath("one"), "draft.txt"), "work in progress\n")
	fixture.ageWorktree(fixture.namedWorktreePath("one"), 3*time.Hour)
	_, standardError, code = fixture.namedWorktree(fixture.repository, "three")
	if code != 2 || !strings.Contains(standardError, ": go run ./command/steward worktree remove one\n") {
		test.Errorf("past the ceiling with one idle it exited %d, want 2 naming one to remove:\n%s", code,
			standardError)
	}
	if _, moveError, moveCode := fixture.namedWorktree(fixture.repository, "two"); moveCode != 0 {
		test.Errorf("moving a worktree that stands, at the ceiling, exited %d:\n%s", moveCode, moveError)
	}
}

// A ceiling that isn't a positive whole number is refused before anything is made.
func TestAWorktreeCeilingThatIsntAPositiveNumberIsRefused(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	fixture.environment = append(fixture.environment, worktreeCeilingVariable+"=0")
	fixture.withOrigin()
	_, standardError, code := fixture.namedWorktree(fixture.repository, "tools")
	if code != 2 || !strings.Contains(standardError, worktreeCeilingVariable+` is "0", not a positive whole number`) {
		test.Errorf("a ceiling of 0 exited %d, want 2 refusing it:\n%s", code, standardError)
	}
}

// standsAfter fails the test unless the named worktree stands when stands, or is gone when not, saying what the make
// that ran last printed.
func (fixture *repositoryFixture) standsAfter(name string, stands bool, said string) {
	fixture.test.Helper()
	_, statError := os.Lstat(fixture.namedWorktreePath(name))
	if gone := errors.Is(statError, fs.ErrNotExist); gone == stands {
		fixture.test.Errorf("the worktree %s stands: %v, want %v (%v):\n%s", name, !gone, stands, statError, said)
	}
}

// One sweep retires at most three named worktrees, the oldest idle first (#07h4w8g): git reads each one whole before it
// goes, so retiring every idle one of hundreds would hold the disk for hours. A make at the ceiling retires at most
// three as well, before it returns, saying first that it waits for that and why. Of five landed and idle, the three
// idle longest go and the two idle least stay.
func TestAtMostThreeWorktreesAreRetiredTheOldestFirst(test *testing.T) {
	test.Parallel()
	for name, atCeiling := range map[string]bool{"by a sweep": false, "at the ceiling": true} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			fixture := newRepositoryFixture(test)
			fixture.withOrigin()
			names := []string{"first", "second", "third", "fourth", "fifth"}
			fixture.makeNamedWorktrees(names...)
			for index, name := range names {
				fixture.ageWorktree(fixture.namedWorktreePath(name), time.Duration(7-index)*time.Hour)
			}
			if atCeiling {
				fixture.environment = append(fixture.environment, worktreeCeilingVariable+"=5")
				// So what is gone was retired by the make itself.
				defer fixture.holdsSweepOff()()
			}
			_, said, code := fixture.namedWorktree(fixture.repository, "new")
			if code != 0 {
				test.Fatalf("making the new worktree exited %d:\n%s", code, said)
			}
			waits := strings.Index(said, "steward: this waits while up to 3 landed idle worktrees are retired first: "+
				"5 named worktrees steward made stand, and the machine holds 5 at most ("+worktreeCeilingVariable+")\n")
			if atCeiling && (waits < 0 || waits > strings.Index(said, "steward: retired ")) ||
				!atCeiling && strings.Contains(said, "this waits") {
				test.Errorf("the make says it waits, and why, before it retires any: %v, want %v:\n%s", waits >= 0,
					atCeiling, said)
			}
			if !atCeiling {
				said += fixture.swept()
			}
			for index, name := range names {
				fixture.standsAfter(name, index >= 3, said)
			}
			fixture.standsAfter("new", true, said)
		})
	}
}

// Only the worktrees steward made count toward the ceiling, so the hundreds made before it marked them never lock a
// hand out while they retire a few at a time (#07h4w8g). With a ceiling of two, three worktrees git made alone, in use,
// refuse no make, and two steward made refuse a third.
func TestOnlyWorktreesStewardMadeCountTowardTheCeiling(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	fixture.environment = append(fixture.environment, worktreeCeilingVariable+"=2")
	fixture.withOrigin()
	for _, name := range []string{"older_1", "older_2", "older_3"} {
		fixture.git(fixture.repository, "worktree", "add", "-q", "--detach", fixture.namedWorktreePath(name))
	}
	fixture.makeNamedWorktrees("one", "two")
	_, standardError, code := fixture.namedWorktree(fixture.repository, "three")
	if code != 2 || !strings.Contains(standardError, "2 named worktrees steward made stand beside ") {
		test.Errorf("a third worktree past two steward made exited %d, want 2 refusing it:\n%s", code, standardError)
	}
	fixture.standsAfter("three", false, standardError)
}

// Landed is read by patch id (#07h4w8g): a worktree whose commit came home to origin/main by cherry-pick, under another
// hash, is retired once idle, and one holding a commit origin/main doesn't is kept, by a make's retiring and by remove
// alike.
func TestRetiringTakesACherryPickedWorktreeAndKeepsAnUnlandedOne(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	fixture.withOrigin()
	fixture.makeNamedWorktrees("picked", "unlanded")
	fixture.commit(fixture.namedWorktreePath("picked"), "picked.txt")
	fixture.commit(fixture.namedWorktreePath("unlanded"), "unlanded.txt")
	fixture.commit(fixture.repository, "later.txt")
	fixture.git(
		fixture.repository,
		"cherry-pick",
		fixture.git(fixture.namedWorktreePath("picked"), "rev-parse", "HEAD"),
	)
	fixture.land()
	fixture.ageWorktree(fixture.namedWorktreePath("picked"), 3*time.Hour)
	fixture.ageWorktree(fixture.namedWorktreePath("unlanded"), 3*time.Hour)
	_, standardError, code := fixture.namedWorktree(fixture.repository, "new")
	if code != 0 {
		test.Fatalf("making the new worktree exited %d:\n%s", code, standardError)
	}
	standardError += fixture.swept()
	fixture.standsAfter("picked", false, standardError)
	fixture.standsAfter("unlanded", true, standardError)
	_, standardError, code = fixture.namedWorktree(fixture.repository, "remove", "unlanded")
	if code != 2 || !strings.Contains(standardError, "add unlanded.txt") {
		test.Errorf("removing a worktree holding an unlanded commit exited %d, want 2 naming it:\n%s", code,
			standardError)
	}
	fixture.standsAfter("unlanded", true, standardError)
}

// A worktree whose commit landed under another patch, its files on origin/main as it left them, is retired once idle:
// here cut again together with another commit (#51bjpvt). One that puts a file back as main had it before the worktree
// left is kept, though main once held that content, and so is one with a single file of two landed.
func TestRetiringTakesARecutWorktreeAndKeepsOneThatPutsAFileBack(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	fixture.withOrigin()
	fixture.commitOn(fixture.repository, map[string]string{"kept.txt": "as it was\n"}, "tools: the first")
	fixture.commitOn(fixture.repository, map[string]string{"kept.txt": "as it is\n"}, "tools: the second")
	fixture.land()
	fixture.makeNamedWorktrees("recut", "putback", "half")
	fixture.commitOn(fixture.namedWorktreePath("recut"), map[string]string{"recut.txt": "the work\n"}, "tools: work")
	fixture.commitOn(fixture.namedWorktreePath("putback"), map[string]string{"kept.txt": "as it was\n"}, "tools: back")
	fixture.commitOn(fixture.namedWorktreePath("half"), map[string]string{"recut.txt": "the work\n",
		"unlanded.txt": "more work\n"}, "tools: half")
	fixture.commitOn(fixture.repository, map[string]string{"recut.txt": "the work\n", "other.txt": "another's\n"},
		"tools: both together")
	fixture.land()
	for _, name := range []string{"recut", "putback", "half"} {
		fixture.ageWorktree(fixture.namedWorktreePath(name), 3*time.Hour)
	}
	_, standardError, code := fixture.namedWorktree(fixture.repository, "new")
	if code != 0 {
		test.Fatalf("making the new worktree exited %d:\n%s", code, standardError)
	}
	standardError += fixture.swept()
	fixture.standsAfter("recut", false, standardError)
	fixture.standsAfter("putback", true, standardError)
	fixture.standsAfter("half", true, standardError)
	if strings.Count(standardError, " standing: it holds commits origin/main doesn't\n") != 2 {
		test.Errorf("the log doesn't say of the two left that they hold commits:\n%s", standardError)
	}
	_, standardError, code = fixture.namedWorktree(fixture.repository, "remove", "putback")
	if code != 2 || !strings.Contains(standardError, "tools: back") {
		test.Errorf("removing the worktree that puts a file back exited %d, want 2 naming its commit:\n%s", code,
			standardError)
	}
}

// A sweep that finds a worktree's commits unlanded has it passed by for a day while its head stands: here its work
// lands right after, and the next make's sweep, if it starts one, reads others alone. A day on, or once its head moves,
// it is read again and retired.
func TestAWorktreeFoundUnlandedIsReadAgainADayLaterOrOnceItsHeadMoves(test *testing.T) {
	test.Parallel()
	for name, change := range map[string]func(fixture *repositoryFixture, path string){
		"a day later": func(fixture *repositoryFixture, path string) {
			marker := filepath.Join(fixture.git(path, "rev-parse", "--absolute-git-dir"), stewardUnlandedMarker)
			then := time.Now().Add(-worktreeUnlandedFor)
			if changeTimesError := os.Chtimes(marker, then, then); changeTimesError != nil {
				fixture.test.Fatal(changeTimesError)
			}
		},
		"its head moved": func(fixture *repositoryFixture, path string) {
			fixture.git(path, "commit", "-q", "--amend", "-m", fixtureSubject("the same work, said again"))
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			fixture := newRepositoryFixture(test)
			fixture.withOrigin()
			fixture.makeNamedWorktrees("work")
			work := fixture.namedWorktreePath("work")
			fixture.commitOn(work, map[string]string{"work.txt": "the work\n"}, "tools: work")
			made := 0
			remake := func() string {
				made++
				fixture.ageWorktree(work, 3*time.Hour)
				_, standardError, code := fixture.namedWorktree(fixture.repository, fmt.Sprintf("new%d", made))
				if code != 0 {
					test.Fatalf("making a worktree exited %d:\n%s", code, standardError)
				}
				return standardError + fixture.swept()
			}
			fixture.standsAfter("work", true, remake())
			fixture.commitOn(fixture.repository, map[string]string{"work.txt": "the work\n"}, "tools: landed")
			fixture.land()
			fixture.standsAfter("work", true, remake())
			change(fixture, work)
			fixture.standsAfter("work", false, remake())
		})
	}
}

// A landed worktree whose git directory holds an empty folder of submodule repositories, as an old checkout leaves one,
// is removed (#51bjpvt). One whose folder holds a repository stays, by its name, since that may hold commits of its
// own.
func TestRemoveTakesAWorktreeWithAnEmptyFolderOfSubmoduleRepositories(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	fixture.withOrigin()
	fixture.makeNamedWorktrees("empty", "holding")
	for name, folder := range map[string]string{"empty": "modules", "holding": filepath.Join("modules", "library")} {
		gitDirectory := fixture.git(fixture.namedWorktreePath(name), "rev-parse", "--absolute-git-dir")
		if makeError := os.MkdirAll(filepath.Join(gitDirectory, folder), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
	}
	if _, standardError, code := fixture.namedWorktree(fixture.repository, "remove", "empty"); code != 0 {
		test.Errorf("removing the worktree with an empty folder exited %d:\n%s", code, standardError)
	}
	fixture.standsAfter("empty", false, "")
	if _, standardError, code := fixture.namedWorktree(fixture.repository, "remove", "holding"); code != 2 ||
		!strings.Contains(standardError, "holds a repository of its own under modules, library") {
		test.Errorf("removing the worktree whose folder holds one exited %d, want 2 naming it:\n%s", code,
			standardError)
	}
	fixture.standsAfter("holding", true, "")
}

// agedRegistration sets back by ago the index of the library repository's registration for the worktree of a name's
// copy, the time `git worktree prune --expire` reads, and fails the test when there is none.
func (fixture *repositoryFixture) agedRegistration(name string, ago time.Duration) {
	fixture.test.Helper()
	registrations := filepath.Join(fixture.repository, ".git", "modules", "library", "worktrees")
	entries, readDirectoryError := os.ReadDir(registrations)
	if readDirectoryError != nil {
		fixture.test.Fatal(readDirectoryError)
	}
	then := time.Now().Add(-ago)
	for _, entry := range entries {
		gitdir, readError := os.ReadFile(filepath.Join(registrations, entry.Name(), "gitdir"))
		if readError != nil || !strings.Contains(string(gitdir), "/"+worktreePrefix+name+"/") {
			continue
		}
		if changeTimesError := os.Chtimes(filepath.Join(registrations, entry.Name(), "index"), then,
			then); changeTimesError != nil {
			fixture.test.Fatal(changeTimesError)
		}
		return
	}
	fixture.test.Fatalf("the library's repository holds no registration for the worktree %s", name)
}

// A plain `git worktree remove --force`, as a hand's git runs it, clears the worktree's registration and leaves its
// copied submodule's in the submodule's repository (#07h4w8g). A make under the same name takes that registration's
// place, and steward's removal of another worktree leaves the submodule's repository holding no registration for
// either, its own copy removed and the old one pruned.
func TestRemovingAWorktreeLeavesNoRegistrationOfItsCopiedSubmodule(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	library := fixture.pinLibrary()
	fixture.withOrigin()
	tools := fixture.namedWorktreePath("tools")
	for _, name := range []string{"tools", "other"} {
		if _, standardError, code := fixture.namedWorktree(fixture.repository, name, withTypeScriptFlag); code != 0 {
			test.Fatalf("making the worktree %s exited %d:\n%s", name, code, standardError)
		}
	}
	fixture.git(fixture.repository, "worktree", "remove", "--force", tools)
	if listed := fixture.git(library, "worktree", "list", "--porcelain"); !strings.Contains(listed,
		worktreePrefix+"tools/") {
		test.Fatalf("a plain removal left the library no registration of the copy, so this shows nothing:\n%s", listed)
	}
	if _, standardError, code := fixture.namedWorktree(fixture.repository, "tools", withTypeScriptFlag); code != 0 {
		test.Fatalf("making a worktree again under the name a plain removal took exited %d:\n%s", code, standardError)
	}
	fixture.copiedAt(tools, library, fixture.git(tools, "rev-parse", "HEAD:library"))

	fixture.git(fixture.repository, "worktree", "remove", "--force", tools)
	fixture.agedRegistration("tools", 3*time.Hour)
	if _, standardError, code := fixture.namedWorktree(fixture.repository, "remove", "other"); code != 0 {
		test.Fatalf("removing the other worktree exited %d:\n%s", code, standardError)
	}
	listed := fixture.git(library, "worktree", "list", "--porcelain")
	for _, name := range []string{"tools", "other"} {
		if strings.Contains(listed, worktreePrefix+name+"/") {
			test.Errorf("the library still holds a registration of the worktree %s's copy:\n%s", name, listed)
		}
	}
}

// A hand that only reads or tests in a worktree touches none of git's files, so steward marks the worktree active at
// every verb a hand runs there (#07h4w8g): one whose git files are three hours old, where steward ran a moment ago, is
// kept.
func TestAWorktreeStewardRanInIsNotRetiredAsIdle(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	fixture.withOrigin()
	fixture.makeNamedWorktrees("reading")
	fixture.ageWorktree(fixture.namedWorktreePath("reading"), 3*time.Hour)
	// A test run there marks it, as every verb a hand runs in its worktree does: the fixture's go is its stand-in.
	command := exec.Command(fixture.wrapper, "test", "./...")
	command.Dir, command.Env = fixture.namedWorktreePath("reading"), fixture.environment
	if output, runError := command.CombinedOutput(); runError != nil {
		test.Fatalf("steward test in the worktree: %v\n%s", runError, output)
	}
	_, standardError, code := fixture.namedWorktree(fixture.repository, "new")
	if code != 0 {
		test.Fatalf("making the new worktree exited %d:\n%s", code, standardError)
	}
	fixture.standsAfter("reading", true, standardError+fixture.swept())
}

// Retiring never takes work (#07h4w8g). Each worktree here is idle, holds no commit of its own but a merge, and is kept
// on disk by a make's sweep: one with a tracked file changed and one with a file git doesn't track, which the
// retiring's own status read passes by; one whose copied submodule checkout holds a change, which that read leaves out
// and only retireWorktree's check sees; one whose copied submodule checkout holds a commit on its detached head that no
// ref holds; and one whose only commit is a merge holding a conflict's resolution, which has no patch id for
// origin/main to hold.
//
// Each is kept by more than one guard: the retiring's own read, retireWorktree's checks, and the same checks again once
// the worktree is out of its place (stillHoldsNoWork). So one guard dropped alone leaves this test green. The last is
// pinned alone by TestWorkWrittenAsAWorktreeLeavesPutsItBack.
func TestRetiringNeverTakesAWorktreeHoldingWork(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	fixture.pinLibrary()
	fixture.withOrigin()
	fixture.commit(fixture.repository, "later.txt")
	fixture.land()
	fixture.makeNamedWorktrees("changed", "untracked", "merged")
	for _, name := range []string{"copied", "forked"} {
		if _, standardError, code := fixture.namedWorktree(fixture.repository, name, withTypeScriptFlag); code != 0 {
			test.Fatalf("making the worktree %s exited %d:\n%s", name, code, standardError)
		}
	}
	writeFixtureFile(test, filepath.Join(fixture.namedWorktreePath("changed"), "base.txt"), "changed\n")
	writeFixtureFile(test, filepath.Join(fixture.namedWorktreePath("untracked"), "draft.txt"), "work in progress\n")
	writeFixtureFile(test, filepath.Join(fixture.namedWorktreePath("copied"), "library", "first.txt"),
		"changed in the fork\n")
	fixture.commit(filepath.Join(fixture.namedWorktreePath("forked"), "library"), "fork.txt")
	// A merge of two landed commits whose tree is neither's, as a conflict's resolution leaves it, made with git's
	// plumbing and checked out by moving the head onto it: the index already holds its tree, so the worktree is clean.
	merged := fixture.namedWorktreePath("merged")
	writeFixtureFile(test, filepath.Join(merged, "resolution.txt"), "the conflict, resolved\n")
	fixture.git(merged, "add", "resolution.txt")
	merge := fixture.git(merged, "commit-tree", fixture.git(merged, "write-tree"), "-p", "HEAD", "-p", "HEAD~1", "-m",
		fixtureSubject("merge holding a resolution"))
	fixture.git(merged, "update-ref", "--no-deref", "HEAD", merge)
	names := []string{"changed", "untracked", "copied", "forked", "merged"}
	for _, name := range names {
		fixture.ageWorktree(fixture.namedWorktreePath(name), 3*time.Hour)
	}
	_, standardError, code := fixture.namedWorktree(fixture.repository, "new")
	if code != 0 {
		test.Fatalf("making the new worktree exited %d:\n%s", code, standardError)
	}
	log := fixture.swept()
	for _, name := range names {
		fixture.standsAfter(name, true, log)
		if !strings.Contains(log, worktreePrefix+name) {
			test.Errorf("the log doesn't say why %s was left, so it may never have been judged:\n%s", name, log)
		}
	}
}

// remove refuses a worktree whose copied submodule checkout holds a commit on its detached head that no branch, remote
// branch or tag of the submodule's repository holds, naming it (#07h4w8g): git's own removal passes such a checkout,
// and the commit would be left reachable from nothing. The worktree and its copy stay as they were.
func TestRemoveRefusesACopiedSubmoduleHoldingAnUnpushedCommit(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	library := fixture.pinLibrary()
	fixture.withOrigin()
	path := fixture.namedWorktreePath("tools")
	if _, standardError, code := fixture.namedWorktree(fixture.repository, "tools", withTypeScriptFlag); code != 0 {
		test.Fatalf("making a worktree exited %d:\n%s", code, standardError)
	}
	fixture.commit(filepath.Join(path, "library"), "fork.txt")
	forked := fixture.git(filepath.Join(path, "library"), "rev-parse", "HEAD")
	_, standardError, code := fixture.namedWorktree(fixture.repository, "remove", "tools")
	if code != 2 || !strings.Contains(standardError, "holds commits no branch, remote branch or tag holds") ||
		!strings.Contains(standardError, "add fork.txt") {
		test.Errorf("removing a worktree whose copy holds an unpushed commit exited %d, want 2 naming it:\n%s", code,
			standardError)
	}
	fixture.standsAfter("tools", true, standardError)
	fixture.copiedAt(path, library, forked)
}

// A clean copied submodule checkout at its pin holds no work, though no ref of the submodule's repository holds the pin
// (#07h4w8g): submoduleHoldsPin fetches a pin by its hash, under no ref. Here the pin is a commit made in that
// repository under no ref at all, and the worktree, idle, is retired.
func TestRetiringTakesACleanCopyAtAPinNoReferenceHolds(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	library := fixture.pinLibrary()
	fixture.withOrigin()
	pin := fixture.git(library, "commit-tree", fixture.git(library, "rev-parse", "HEAD^{tree}"), "-p", "HEAD", "-m",
		"a pin under no ref")
	if holders := fixture.git(library, "for-each-ref", "--contains", pin); holders != "" {
		test.Fatalf("a ref holds the pin %s, so this shows nothing:\n%s", pin, holders)
	}
	fixture.git(fixture.repository, "update-index", "--cacheinfo", "160000,"+pin+",library")
	fixture.git(fixture.repository, "commit", "-q", "-m", "pin library under no ref")
	fixture.land()
	if _, standardError, code := fixture.namedWorktree(fixture.repository, "pinned", withTypeScriptFlag); code != 0 {
		test.Fatalf("making the worktree pinned exited %d:\n%s", code, standardError)
	}
	fixture.copiedAt(fixture.namedWorktreePath("pinned"), library, pin)
	fixture.ageWorktree(fixture.namedWorktreePath("pinned"), 3*time.Hour)
	_, standardError, code := fixture.namedWorktree(fixture.repository, "new")
	if code != 0 {
		test.Fatalf("making the new worktree exited %d:\n%s", code, standardError)
	}
	fixture.standsAfter("pinned", false, standardError+fixture.swept())
}
