//go:build unix

package main

import (
	"slices"
	"testing"

	"github.com/system-inc/steward-go/source/report"
)

// A fill and a proof run the Go tests and the checks before them, and leave out the types for Linux, the documentation,
// cohere on the tree and the Swift package's tests (goVerdictsOnly, #macprove): each of the four ends Skipped in the
// report saying so, which the log says in no line of its own. An integration of the same merge still runs the
// self-check, and skips none of the four.
func TestAFillAndAProofLeaveTheIntegrationsOwnChecksOut(test *testing.T) {
	test.Parallel()
	integrationOnly := []string{"LinuxTypes", "Documentation", "SelfCheck", "SwiftTests"}
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	merge := fixture.merged()
	candidate := fixture.git(fixture.worktree("a"), "rev-parse", "HEAD")
	proved := fixture.runJob(
		[]string{"--task", fixtureTask},
		append(fixture.judging(report.RunReasonPreview, merge), integrateJobCommitVariable+"="+candidate)...,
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
		steps := fixture.ranSteps(ran)
		if !slices.Contains(steps, "Tests") || !slices.Contains(steps, "Vet") {
			test.Errorf("the %s's steps are %q, want the tests and vet among them", name, steps)
		}
		for _, check := range integrationOnly {
			if ended := fixture.stepEnd(ran, check); ended.Outcome != report.StepSkipped ||
				endReason(ended) != goVerdictsOnly {
				test.Errorf("the %s's report ends %s %s saying %q, want Skipped saying %q", name, check,
					ended.Outcome, endReason(ended), goVerdictsOnly)
			}
		}
		noDroppedLines(test, ran.errors)
	}
	if steps := fixture.ranSteps(integrated); !slices.Contains(steps, "SelfCheck") {
		test.Errorf("the integration's steps are %q, want the self-check among them", steps)
	}
	for _, check := range integrationOnly {
		if ended := fixture.stepEnd(integrated, check); ended.Outcome == report.StepSkipped {
			test.Errorf("the integration's report ends %s Skipped, saying %q", check, endReason(ended))
		}
	}
}
