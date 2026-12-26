//go:build darwin || linux

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/go_language/project"
)

// newIgnoringFixture is a repository fixture with an origin and a library, both ignoring logs, caches and Finder's
// notes.
func newIgnoringFixture(test *testing.T) (*repositoryFixture, string) {
	test.Helper()
	const ignored = "*.log\n.cache/\n.build/\n.DS_Store\n"
	fixture := newRepositoryFixture(test)
	library := fixture.pinLibrary()
	fixture.commitOn(fixture.repository, map[string]string{".gitignore": ignored}, "base: what git ignores")
	// The library's own, read by every checkout of it.
	writeFixtureFile(test, filepath.Join(fixture.repository, ".git", "modules", "library", "info", "exclude"), ignored)
	fixture.withOrigin()
	return fixture, library
}

// A landed, idle worktree holding a file git ignores that isn't a cache stands (#qyvh3p9): git's status shows nothing
// of it, and the removal would take it. A make at the ceiling, here of one, says why once and the next says nothing. A
// make under it says nothing, and its sweep says why in the log each time, as the list does, and remove refuses it by
// the file and the command that deletes it, before it moves anything. In the worktree itself the file keeps no move,
// which leaves it where it is. In its own copy of the library it keeps the one that would take the copy back, before
// the worktree moves. With the file gone the worktree is retired.
func TestAFileGitIgnoresKeepsItsWorktree(test *testing.T) {
	test.Parallel()
	for name, place := range map[string]string{"in the worktree": ".", "in its copy": "library"} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			fixture, library := newIgnoringFixture(test)
			path := fixture.makesWithCopy("used")
			pin := fixture.git(filepath.Join(path, "library"), "rev-parse", "HEAD")
			trace := filepath.Join(path, place, "traces", "run.log")
			writeFixtureFile(test, trace, "an hour of tracing\n")
			if status := fixture.git(filepath.Join(path, place), "status", "--porcelain"); status != "" {
				test.Fatalf("git shows the file, so this shows nothing: %s", status)
			}
			fixture.ageWorktree(path, 3*time.Hour)
			why := "it holds traces/run.log, which git ignores"

			whole := fixture.environment
			fixture.environment = append(fixture.environment, worktreeCeilingVariable+"=1")
			release := fixture.holdsSweepOff()
			_, first, code := fixture.namedWorktree(fixture.repository, "one")
			if code != 2 || strings.Count(first, why) != 1 || !strings.Contains(first, "though its work landed") {
				test.Errorf("the first make exited %d, want 2 saying once why it stands:\n%s", code, first)
			}
			_, second, code := fixture.namedWorktree(fixture.repository, "one")
			if code != 2 || strings.Contains(second, worktreePrefix+"used") {
				test.Errorf("the second make exited %d, want 2 without a word of it:\n%s", code, second)
			}
			release()
			fixture.environment = whole
			for earlier, name := range []string{"one", "two"} {
				_, under, code := fixture.namedWorktree(fixture.repository, name)
				if code != 0 || strings.Contains(under, worktreePrefix+"used") {
					test.Errorf("a make under the ceiling exited %d, want 0 without a word of it:\n%s", code, under)
				}
				if log := fixture.swept(); strings.Count(log, why) != earlier+1 ||
					strings.Count(log, "though its work landed") != earlier+1 {
					test.Errorf("after %d sweeps the log doesn't say why it stands as many times:\n%s", earlier+1, log)
				}
			}
			fixture.standsAfter("used", true, first+second)
			if listed, _, _ := fixture.namedWorktree(fixture.repository, "list"); !strings.Contains(listed, why) {
				test.Errorf("the list doesn't say why it stands:\n%s", listed)
			}

			// With no way out of its place, a removal that got as far as moving it would say that instead.
			writeFixtureFile(test, fixture.leavingPlace(), "a file where worktrees leave\n")
			_, refused, code := fixture.namedWorktree(fixture.repository, "remove", "used")
			if code != 2 || !strings.Contains(refused, why) || !strings.Contains(refused, "delete it with rm '") ||
				!strings.Contains(refused, filepath.Join("traces", "run.log")+"'") {
				test.Errorf("removing it exited %d, want 2 with the file and what deletes it:\n%s", code, refused)
			}
			if removeError := os.Remove(fixture.leavingPlace()); removeError != nil {
				test.Fatal(removeError)
			}

			moves := []string{"used", withTypeScriptFlag}
			if place == "library" {
				_, kept, code := fixture.namedWorktree(fixture.repository, "used")
				if code != 2 || !strings.Contains(kept, why) {
					test.Errorf("the move that takes its copy back exited %d, want 2 naming the file:\n%s", code, kept)
				}
				fixture.copiedAt(path, library, pin)
			}
			if _, moved, code := fixture.namedWorktree(fixture.repository, moves...); code != 0 {
				test.Errorf("a move that takes nothing out exited %d:\n%s", code, moved)
			}
			contents, readError := os.ReadFile(trace)
			if readError != nil || string(contents) != "an hour of tracing\n" {
				test.Fatalf("the file reads %q (%v) after every road", contents, readError)
			}
			if removeError := os.Remove(trace); removeError != nil {
				test.Fatal(removeError)
			}
			fixture.ageWorktree(path, 3*time.Hour)
			_, said, _ := fixture.namedWorktree(fixture.repository, "three")
			fixture.standsAfter("used", false, said+fixture.swept())
		})
	}
}

// Caches keep no worktree: with cohere's, SwiftPM's and Finder's files in it and in its copy of the library, one is
// retired by a make and another removed, without a word of them.
func TestACacheAloneKeepsNoWorktree(test *testing.T) {
	test.Parallel()
	fixture, _ := newIgnoringFixture(test)
	for _, name := range []string{"idle", "done"} {
		path := fixture.makesWithCopy(name)
		for _, file := range []string{".cache/cohere/go/ab/entry", "swift/.build/debug/log.log", ".DS_Store",
			"notes/.DS_Store", "library/.cache/cohere/entry", "library/.DS_Store"} {
			writeFixtureFile(test, filepath.Join(path, filepath.FromSlash(file)), "a cache\n")
		}
	}
	fixture.ageWorktree(fixture.namedWorktreePath("idle"), 3*time.Hour)
	for name, arguments := range map[string][]string{"idle": {"new"}, "done": {"remove", "done"}} {
		_, said, code := fixture.namedWorktree(fixture.repository, arguments...)
		said += fixture.swept()
		if code != 0 || strings.Contains(said, "git ignores") {
			test.Errorf("steward worktree %v exited %d, want 0 without a word of the caches:\n%s", arguments, code,
				said)
		}
		fixture.standsAfter(name, false, said)
	}
}

// A file git ignores saved while the first checks ran, or since, is found by the last look, where the checkout is then,
// and puts it back with the file: for a retirement, in the worktree and in its own copy of the library, for an archive,
// and for a move that takes the copy alone. The refusal names the file where it is again.
//
// Not parallel: the removal runs in this process, and may write the package-wide streams.
func TestAnIgnoredFileSavedAsItLeavesPutsItBack(test *testing.T) {
	for name, one := range map[string]struct {
		removal func(fixture *repositoryFixture, path string) worktreeRemoval
		file    string
		back    string
	}{
		"a retirement": {func(fixture *repositoryFixture, _ string) worktreeRemoval {
			return fixture.removalOf("used")
		}, "run.log", "run.log"},
		"a retirement, in its copy": {func(fixture *repositoryFixture, _ string) worktreeRemoval {
			return fixture.removalOf("used")
		}, "library/run.log", "library/run.log"},
		"an archive": {func(fixture *repositoryFixture, _ string) worktreeRemoval {
			removal := fixture.removalOf("used")
			removal.look = stillAsArchived([]standingCheckout{fixture.standingDraft("used")})
			return removal
		}, "run.log", "run.log"},
		"a copy alone": {func(fixture *repositoryFixture, path string) worktreeRemoval {
			pin := fixture.git(filepath.Join(path, "library"), "rev-parse", "HEAD")
			return fixture.copyRemovalOf(path, project.Gitlink{Path: "library", Pin: pin})
		}, "run.log", "library/run.log"},
	} {
		// Not parallel: as the test above, the removal runs in this process.
		test.Run(name, func(test *testing.T) {
			fixture, library := newIgnoringFixture(test)
			path := fixture.makesWithCopy("used")
			pin := fixture.git(filepath.Join(path, "library"), "rev-parse", "HEAD")
			removal := one.removal(fixture, path)
			removal.reached = func(step removalStep) error {
				if step == removalRegistered {
					fixture.writesInto(one.file, "late\n")
				}
				return nil
			}
			gone, removalError := removal.run()
			back := filepath.Join(path, filepath.FromSlash(one.back))
			var refused *removalRefused
			if gone || !errors.As(removalError, &refused) ||
				!strings.Contains(removalError.Error(), "it holds run.log, which git ignores") ||
				!strings.Contains(removalError.Error(), "rm '"+back+"'") {
				test.Errorf("it is gone: %v, with %v, want it put back for %s", gone, removalError, back)
			}
			if contents, readError := os.ReadFile(back); readError != nil || string(contents) != "late\n" {
				test.Errorf("what was saved came back as %q (%v)", contents, readError)
			}
			fixture.copiedAt(path, library, pin)
			if left := fixture.attempts(); len(left) > 0 {
				test.Errorf("%q is left where worktrees leave", left)
			}
		})
	}
}
