//go:build unix

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/executable_testing"
	treestamp "github.com/system-inc/steward-go/source/tree"
)

// submit's tests run in one kept tree (submit_tree.go, #3ckdkby): every member's submit tests at one path, stamped, so
// one member's run is what the next replays, where each testing in their own worktree evicted the others' results.

// submitTree is the fixture's kept tree, beside its checkout of main, the first worktree git lists.
func (fixture *submitFixture) submitTree() string {
	fixture.test.Helper()
	listing := fixture.git(fixture.worktree("a"), "worktree", "list", "--porcelain")
	first, _, _ := strings.Cut(listing, "\n")
	mainCheckout, listed := strings.CutPrefix(first, "worktree ")
	if !listed {
		fixture.test.Fatalf("git lists no worktree first: %q", listing)
	}
	return filepath.Join(filepath.Dir(mainCheckout), submitTreeName)
}

// resolvedSubmitTree is submitTree with its symbolic links resolved, as `pwd -P` says it.
func (fixture *submitFixture) resolvedSubmitTree() string {
	fixture.test.Helper()
	resolved, resolveError := filepath.EvalSymlinks(fixture.submitTree())
	if resolveError != nil {
		fixture.test.Fatal(resolveError)
	}
	return resolved
}

// placesStandIn is a tests check that keeps, a line a run, the directory it ran in and the `PWD` it was handed. It is
// awk, not a shell: a shell resets a `PWD` that doesn't name its directory as it starts, so it never says what it was
// handed, while go keys a test on the value it was handed.
func placesStandIn(test *testing.T) (string, string) {
	test.Helper()
	directory := test.TempDir()
	places := filepath.Join(directory, "places")
	standIn := filepath.Join(directory, "tests")
	if writeError := executable_testing.WriteFile(standIn, []byte("#!/usr/bin/awk -f\nBEGIN { \"pwd -P\" | "+
		"getline here; print here \" \" ENVIRON[\"PWD\"] >> \""+places+"\"; exit }\n"), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	return standIn, places
}

// Two authors' worktrees, each at a head of its own, test in the one kept tree, handed it as their `PWD`, which Go keys
// a test on: the second moves the tree to its own head, and every file in it is stamped from its blob, so the same
// content written by anyone reads the same.
func TestSubmitTestsInOneKeptTreeFromEveryWorktree(test *testing.T) {
	test.Parallel()
	fixture := newSubmitFixture(test)
	standIn, places := placesStandIn(test)
	first := fixture.submit([]string{submitTestsVariable + "=" + standIn}, "--task", fixtureTask, "--title",
		submitFixtureTitle, "--dry-run")
	if first.exit != 0 {
		test.Fatalf("the first submit exited %d:\n%s", first.exit, first.errors)
	}
	second := fixture.worktree("b")
	fixture.commitOn(second, map[string]string{"alpha/fourth.go": "package alpha\n"}, fixtureSubject("a fourth file"))
	ran := fixture.submitFrom(second, []string{submitTestsVariable + "=" + standIn}, "--task", fixtureTask, "--title",
		submitFixtureTitle, "--branch", "integrate/second", "--dry-run")
	if ran.exit != 0 {
		test.Fatalf("the second submit exited %d:\n%s", ran.exit, ran.errors)
	}
	tree, resolved := fixture.submitTree(), fixture.resolvedSubmitTree()
	// staticcheck reads no configuration under the user cache directory, so a tree there fails its rules' tests.
	for _, variable := range fixture.environment {
		if home, named := strings.CutPrefix(variable, homeVariable+"="); named {
			if cache := userCacheDirectoryIn(home); strings.HasPrefix(tree, cache) {
				test.Errorf("submit's tree %s is under the user cache directory %s", tree, cache)
			}
		}
	}
	want := resolved + " " + tree
	if lines := strings.Split(strings.TrimSpace(string(readMaybeMissing(test, places))), "\n"); len(lines) != 2 ||
		lines[0] != want || lines[1] != want {
		test.Errorf("the tests ran in, and were handed as their PWD, %q, want twice %q", lines, want)
	}
	if head, want := fixture.git(tree, "rev-parse", "HEAD"), fixture.git(second, "rev-parse", "HEAD"); head != want {
		test.Errorf("submit's tree is at %s after the second submit, want its head %s", head, want)
	}
	blob := fixture.git(tree, "rev-parse", "HEAD:alpha/fourth.go")
	stamp, timeError := treestamp.ObjectTime(blob)
	if timeError != nil {
		test.Fatal(timeError)
	}
	information, statError := os.Stat(filepath.Join(tree, "alpha", "fourth.go"))
	if statError != nil {
		test.Fatal(statError)
	}
	if !information.ModTime().Equal(stamp) {
		test.Errorf("alpha/fourth.go in submit's tree is timed %v, want its blob's stamp %v", information.ModTime(),
			stamp)
	}
}

// A file a test wrote into the kept tree is refused naming it, the tests never run in that tree, and the file is left
// where it is, since what a test wrote there is the finding.
func TestSubmitRefusesAKeptTreeATestWroteInto(test *testing.T) {
	test.Parallel()
	fixture := newSubmitFixture(test)
	standIn, places := placesStandIn(test)
	arguments := []string{"--task", fixtureTask, "--title", submitFixtureTitle, "--dry-run"}
	if first := fixture.submit([]string{submitTestsVariable + "=" + standIn}, arguments...); first.exit != 0 {
		test.Fatalf("the first submit exited %d:\n%s", first.exit, first.errors)
	}
	stray := filepath.Join(fixture.submitTree(), "alpha", "left.txt")
	if writeError := os.WriteFile(stray, []byte("a test's leftover\n"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	ran := fixture.submit([]string{submitTestsVariable + "=" + standIn}, arguments...)
	if ran.exit != 1 || !strings.Contains(ran.errors, "alpha/left.txt") ||
		!strings.Contains(ran.errors, "a test wrote into the tree it tested") {
		test.Errorf("submit exited %d and said, want 1 naming alpha/left.txt as a test's write:\n%s", ran.exit,
			ran.errors)
	}
	if lines := strings.Split(strings.TrimSpace(string(readMaybeMissing(test, places))), "\n"); len(lines) != 1 {
		test.Errorf("the tests ran %d times, want once, never in a tree a test wrote into: %q", len(lines), lines)
	}
	if _, statError := os.Stat(stray); statError != nil {
		test.Errorf("the leftover a test wrote is gone, want it left as the finding: %v", statError)
	}
}

// Something at the kept tree's path that isn't a worktree of the repository, a directory of someone's or a link, is
// refused, and nothing there is touched or tested in.
func TestSubmitRefusesAKeptTreeThatIsNoWorktreeOfItsRepository(test *testing.T) {
	test.Parallel()
	for _, kind := range []string{"a directory", "a link"} {
		test.Run(kind, func(test *testing.T) {
			test.Parallel()
			fixture := newSubmitFixture(test)
			standIn, places := placesStandIn(test)
			tree := fixture.submitTree()
			if makeError := os.MkdirAll(filepath.Dir(tree), 0o755); makeError != nil {
				test.Fatal(makeError)
			}
			kept := filepath.Join(tree, "kept.txt")
			switch kind {
			case "a directory":
				if makeError := os.Mkdir(tree, 0o755); makeError != nil {
					test.Fatal(makeError)
				}
			case "a link":
				elsewhere := test.TempDir()
				kept = filepath.Join(elsewhere, "kept.txt")
				if linkError := os.Symlink(elsewhere, tree); linkError != nil {
					test.Fatal(linkError)
				}
			}
			if writeError := os.WriteFile(kept, []byte("someone's\n"), 0o644); writeError != nil {
				test.Fatal(writeError)
			}
			ran := fixture.submit([]string{submitTestsVariable + "=" + standIn}, "--task", fixtureTask, "--title",
				submitFixtureTitle, "--dry-run")
			if ran.exit != 1 || !strings.Contains(ran.errors, "submit is not testing in it") {
				test.Errorf("submit exited %d, want 1 refusing the tree:\n%s", ran.exit, ran.errors)
			}
			if contents := string(readMaybeMissing(test, places)); contents != "" {
				test.Errorf("the tests ran in %q, want never", contents)
			}
			if contents, readError := os.ReadFile(kept); readError != nil || string(contents) != "someone's\n" {
				test.Errorf("what stood at the tree's path was touched: %q, %v", contents, readError)
			}
		})
	}
}

// A link at the kept tree's path to a member's own clean worktree of the repository is refused as a link, never taken
// as the tree: git lists that worktree, so only the link itself tells it apart, and moving it would carry the member's
// worktree to another head under them.
func TestSubmitRefusesAKeptTreeLinkedToAMembersWorktree(test *testing.T) {
	test.Parallel()
	fixture := newSubmitFixture(test)
	standIn, places := placesStandIn(test)
	member := fixture.worktree("b")
	before := fixture.git(member, "rev-parse", "HEAD")
	fixture.commitOn(fixture.worktree("a"), map[string]string{"alpha/fifth.go": "package alpha\n"},
		fixtureSubject("a fifth file"))
	tree := fixture.submitTree()
	if makeError := os.MkdirAll(filepath.Dir(tree), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	if linkError := os.Symlink(member, tree); linkError != nil {
		test.Fatal(linkError)
	}
	ran := fixture.submit([]string{submitTestsVariable + "=" + standIn}, "--task", fixtureTask, "--title",
		submitFixtureTitle, "--dry-run")
	if ran.exit != 1 || !strings.Contains(ran.errors, "is not a directory of its own") {
		test.Errorf("submit exited %d, want 1 refusing the link:\n%s", ran.exit, ran.errors)
	}
	if after := fixture.git(member, "rev-parse", "HEAD"); after != before {
		test.Errorf("the member's worktree moved from %s to %s", before, after)
	}
	if contents := string(readMaybeMissing(test, places)); contents != "" {
		test.Errorf("the tests ran in %q, want never", contents)
	}
}

// A file a test left under a path git ignores is refused too: in the kept tree nothing is the author's, and a later
// submit's tests reading that directory would judge another run's leftovers.
func TestSubmitRefusesAKeptTreeHoldingAnIgnoredLeftover(test *testing.T) {
	test.Parallel()
	fixture := newSubmitFixture(test)
	standIn, places := placesStandIn(test)
	fixture.commitOn(fixture.worktree("a"), map[string]string{".gitignore": "*.out\n"}, fixtureSubject("an ignore"))
	arguments := []string{"--task", fixtureTask, "--title", submitFixtureTitle, "--dry-run"}
	if first := fixture.submit([]string{submitTestsVariable + "=" + standIn}, arguments...); first.exit != 0 {
		test.Fatalf("the first submit exited %d:\n%s", first.exit, first.errors)
	}
	leftover := filepath.Join(fixture.submitTree(), "alpha", "run.out")
	if writeError := os.WriteFile(leftover, []byte("a run's output\n"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	ran := fixture.submit([]string{submitTestsVariable + "=" + standIn}, arguments...)
	if ran.exit != 1 || !strings.Contains(ran.errors, "alpha/run.out") {
		test.Errorf("submit exited %d, want 1 naming alpha/run.out:\n%s", ran.exit, ran.errors)
	}
	if lines := strings.Split(strings.TrimSpace(string(readMaybeMissing(test, places))), "\n"); len(lines) != 1 {
		test.Errorf("the tests ran %d times, want once, never beside an ignored leftover: %q", len(lines), lines)
	}
	if _, statError := os.Stat(leftover); statError != nil {
		test.Errorf("the ignored leftover is gone, want it left as the finding: %v", statError)
	}
}
