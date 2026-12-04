//go:build unix

package main

import (
	"strings"
	"testing"
)

// A head main already holds is refused with no gate (#mk56rcq): one a landing on main already carries, named by that
// landing, main itself, and one whose merge onto main changes nothing, since its change landed by another road. A head
// main lacks, whose merge changes main, is no landing main holds.
func TestMainHoldsAHeadALandingCarriedOrWhoseChangeItHas(test *testing.T) {
	test.Parallel()
	fixture := newRepositoryFixture(test)
	headA := fixture.git(fixture.worktree("a"), "rev-parse", "HEAD")
	mergeOf := func(mainCommit string, head string) string {
		test.Helper()
		tree, _, _ := strings.Cut(fixture.git(fixture.repository, "merge-tree", "--write-tree", mainCommit, head), "\n")
		return tree
	}
	before := fixture.git(fixture.repository, "rev-parse", "main")
	if held, heldError := heldByMain(fixture.repository, before, headA, mergeOf(before, headA)); heldError != nil ||
		held != "" {
		test.Errorf("main lacking a's head holds it: %q (%v)", held, heldError)
	}

	fixture.git(fixture.repository, "merge", "-q", "--no-ff", "-m", "Land #"+fixtureTask+": a.txt added", "a")
	landed := fixture.git(fixture.repository, "rev-parse", "main")
	carrier := fixture.git(fixture.repository, "log", "-1", "--format=%h %s", "main")
	held, heldError := heldByMain(fixture.repository, landed, headA, mergeOf(landed, headA))
	if heldError != nil || held != "main already holds "+shortCommit(headA)+", landed by "+carrier {
		test.Errorf("main after a's landing says %q (%v), want it held, landed by %s", held, heldError, carrier)
	}
	if held, heldError := heldByMain(fixture.repository, headA, headA, mergeOf(headA, headA)); heldError != nil ||
		held != "main is "+shortCommit(headA)+" itself" {
		test.Errorf("main at a's head says %q (%v), want main is it itself", held, heldError)
	}

	// b carries a's change as a commit of its own, so main lacks b's head but already holds its change. -x names the
	// commit it was picked from, so the pick is another commit even within the second a's was made in.
	worktreeB := fixture.worktree("b")
	fixture.git(worktreeB, "switch", "-q", "--detach", "a~1")
	fixture.git(worktreeB, "cherry-pick", "-x", "a")
	headB := fixture.git(worktreeB, "rev-parse", "HEAD")
	held, heldError = heldByMain(fixture.repository, landed, headB, mergeOf(landed, headB))
	if heldError != nil || !strings.Contains(held, "changes nothing: main already holds every change it makes") {
		test.Errorf("b's empty landing says %q (%v), want it held as changing nothing", held, heldError)
	}
}
