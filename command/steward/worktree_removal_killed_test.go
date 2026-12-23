//go:build unix

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// A steward killed while git removes a worktree leaves it whole or gone, never a folder that looks alive with its files
// going (#qyvh3p9): here a git standing in for the machine's deletes one file of what it is asked to remove, as git
// does first, and holds there, and the test kills steward. After the next make the worktree is either gone or clean
// with every file.
func TestAStewardKilledInsideGitsRemovalLeavesNoHalfWorktree(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	fixture.withOrigin()
	fixture.makeNamedWorktrees("old")
	path := fixture.namedWorktreePath("old")
	whole := fixture.environment
	held := filepath.Join(test.TempDir(), "held")
	fixture.standInGit("*'worktree remove '*) for last; do :; done; rm -f \"$last/base.txt\"; : > '" + held +
		"'; while [ -f '" + held + "' ]; do sleep 0.05; done; exit 1 ;;")
	removing := exec.Command(fixture.wrapper, "worktree", "remove", "old")
	removing.Dir, removing.Env = fixture.repository, fixture.environment
	if startError := removing.Start(); startError != nil {
		test.Fatal(startError)
	}
	// A readiness wait: the bound is only for a steward that never asks git to remove anything.
	for deadline := time.Now().Add(5 * time.Minute); ; time.Sleep(20 * time.Millisecond) {
		if _, statError := os.Lstat(held); statError == nil {
			break
		}
		if time.Now().After(deadline) {
			test.Error("waited 5 minutes for steward to ask git to remove the worktree, and it never did")
			break
		}
	}
	killError := removing.Process.Kill()
	// Ignored: a killed process waits as an error.
	_ = removing.Wait()
	// The stand-in still held ends once its file is gone.
	if stopError := errors.Join(killError, os.Remove(held)); stopError != nil {
		test.Fatalf("killing steward inside git's removal: %v", stopError)
	}
	fixture.environment = whole
	_, said, code := fixture.namedWorktree(fixture.repository, "next")
	if code != 0 {
		test.Fatalf("the next make exited %d:\n%s", code, said)
	}
	if _, statError := os.Lstat(path); statError != nil {
		return
	}
	if status := fixture.git(path, "status", "--porcelain"); status != "" {
		test.Errorf("the worktree stands with files gone:\n%s\n%s", status, said)
	}
}
