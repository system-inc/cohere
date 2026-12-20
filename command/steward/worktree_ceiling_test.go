//go:build unix

package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// ageWorktree sets back by ago every time steward reads as the worktree at path's last activity (worktreeLastActive):
// its head's, its index's and its head log's, in its own git directory.
func (fixture *repositoryFixture) ageWorktree(path string, ago time.Duration) {
	fixture.test.Helper()
	gitDirectory := fixture.git(path, "rev-parse", "--absolute-git-dir")
	then := time.Now().Add(-ago)
	for _, name := range []string{"HEAD", "index", filepath.Join("logs", "HEAD")} {
		changeTimesError := os.Chtimes(filepath.Join(gitDirectory, name), then, then)
		if changeTimesError != nil && !errors.Is(changeTimesError, fs.ErrNotExist) {
			fixture.test.Fatal(changeTimesError)
		}
	}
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

// A new worktree first retires each named worktree whose work has landed and that git hasn't touched for two hours,
// saying so (#51bjpvt): one clean at origin/main and three hours idle goes. One as idle that holds a file git doesn't
// track, and one clean and touched a minute ago, both stay.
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
	if _, statError := os.Lstat(fixture.namedWorktreePath("old")); !errors.Is(statError, fs.ErrNotExist) {
		test.Errorf("the landed worktree idle three hours still stands (%v):\n%s", statError, standardError)
	}
	// Matched by the worktree's name: git names the path through /private where the test's has /tmp.
	if !strings.Contains(standardError, "/"+worktreePrefix+"old, landed and untouched since ") {
		test.Errorf("the new worktree doesn't say it retired the idle one:\n%s", standardError)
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
	if code != 2 || !strings.Contains(standardError, "2 named worktrees stand beside ") ||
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
