//go:build unix

package main

import (
	"slices"
	"strings"
	"testing"
)

// A fill and a proof run the Go tests and the checks before them, and leave out the documentation, cohere on the tree
// and the Swift package's tests (goVerdictsOnly, #macprove): each of the three is said skipped once on the account, and
// none is a step. An integration of the same merge still runs the self-check as a step, and says none skipped.
func TestAFillAndAProofLeaveTheIntegrationsOwnChecksOut(test *testing.T) {
	test.Parallel()
	integrationOnly := []string{"documentation", "self-check", "swift-tests"}
	skipped := func(check string) string {
		return integrateJobMarker + check + " skipped: " + goVerdictsOnly + "\n"
	}
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	merge := fixture.merged()
	candidate := fixture.git(fixture.worktree("a"), "rev-parse", "HEAD")
	proved := fixture.runJob(
		[]string{"--proof", merge, "--task", fixtureTask},
		integrateJobCommitVariable+"="+candidate,
	)
	integrated := fixture.integrateJob(merge)
	if proved.exit != 0 || integrated.exit != 0 {
		test.Fatalf("the proof exited %d and the integration %d:\n%s\n%s", proved.exit, integrated.exit, proved.errors,
			integrated.errors)
	}
	fixture.git(fixture.repository, "update-ref", "refs/heads/main", merge)
	fixture.historyHolds(merge)
	filled := fixture.fill()
	if filled.exit != 0 {
		test.Fatalf("the fill exited %d:\n%s", filled.exit, filled.errors)
	}
	for name, ran := range map[string]integrateJobRan{"fill": filled, "proof": proved} {
		steps := accountSteps(ran.errors)
		if !slices.Contains(steps, "tests") || !slices.Contains(steps, "vet") {
			test.Errorf("the %s's steps are %q, want the tests and vet among them", name, steps)
		}
		for _, check := range integrationOnly {
			if strings.Count(ran.errors, skipped(check)) != 1 || slices.Contains(steps, check) {
				test.Errorf("the %s doesn't say %q once, or ran %s as a step:\n%s", name, skipped(check), check,
					ran.errors)
			}
		}
	}
	if !slices.Contains(accountSteps(integrated.errors), "self-check") {
		test.Errorf("the integration's steps are %q, want the self-check among them", accountSteps(integrated.errors))
	}
	for _, check := range integrationOnly {
		if strings.Contains(integrated.errors, skipped(check)) {
			test.Errorf("the integration says %q:\n%s", skipped(check), integrated.errors)
		}
	}
}
