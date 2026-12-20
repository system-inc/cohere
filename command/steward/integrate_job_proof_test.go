//go:build unix

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/steward-go/source/report"
	"github.com/system-inc/steward-go/source/steward"
)

// The proof's tests, beside the integrate job's and the fill's: a proof judges GitHub's test merge of a pull request
// waiting in the queue as an integration judges a merge, and lands nothing (#chcdkq3), so its refusals, its one line
// of output and its skipped measurement are pinned here.

// A proof, a Preview, judges the test merge it is handed as STEWARD_CHANGE_COMMIT, so it takes no --message, since
// it integrates nothing, and its change is a whole sha, and there is one: each is refused as verify reads its options,
// in words, exiting 2, before anything is copied or run.
func TestAProofRefusesAMessageAShortChangeOrNone(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name string
		// handed is the proof's arguments and variables, from the fixture's merge.
		handed func(fixture *integrateJobFixture, merge string) ([]string, []string)
		want   func(merge string) string
	}{
		{name: "a message", handed: func(fixture *integrateJobFixture, merge string) ([]string, []string) {
			return []string{"--message", "a module proved"}, fixture.judging(report.RunReasonPreview, merge)
		}, want: func(string) string {
			return "verify takes --message for an Integrate alone, what it integrates, and " +
				steward.VariableRunReason + " is Preview"
		}},
		{name: "a short change", handed: func(fixture *integrateJobFixture, merge string) ([]string, []string) {
			return nil, append(fixture.judging(report.RunReasonPreview, merge),
				steward.VariableChangeCommit+"="+shortCommit(merge))
		}, want: func(merge string) string {
			return steward.VariableChangeCommit + ` is "` + shortCommit(merge) + `", and a commit is 40 lowercase ` +
				"hex digits"
		}},
		{name: "no change", handed: func(*integrateJobFixture, string) ([]string, []string) {
			return nil, []string{steward.VariableRunReason + "=" + string(report.RunReasonPreview)}
		}, want: func(string) string {
			return steward.VariableRunReason + " is Preview, and " + steward.VariableChangeCommit +
				" names no change to judge"
		}},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			merge := fixture.merged()
			arguments, variables := row.handed(fixture, merge)
			ran := fixture.runJob(append(arguments, "--task", fixtureTask), variables...)
			if want := row.want(merge); ran.exit != 2 || !strings.Contains(ran.errors, want) {
				test.Fatalf("a proof handed %s exited %d, want 2 saying %q:\n%s", row.name, ran.exit, want,
					ran.errors)
			}
			if _, statError := os.Stat(filepath.Join(fixture.home, integrateJobScratch)); statError == nil {
				test.Errorf("a proof handed %s made its scratch before it refused", row.name)
			}
		})
	}
}

// A green proof of a merge says the tree it copied, the merge's, as its one line of output, `proved <tree>`: none of
// the finisher's lines, never `integrated` or `landed`, and no measurement, its report's Measure step Skipped. It runs
// where no main parent is checked: the runner's commit is the candidate here, which an integration would refuse, since
// a proof's first parent is the main GitHub merged onto. Its tests are handed the merge.
func TestAProofPassesItsMergeAndSaysProved(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	merge := fixture.merged()
	candidate := fixture.git(fixture.worktree("a"), "rev-parse", "HEAD")
	ran := fixture.runJob(
		[]string{"--task", fixtureTask},
		append(fixture.judging(report.RunReasonPreview, merge), integrateJobCommitVariable+"="+candidate)...,
	)
	if ran.exit != 0 {
		test.Fatalf("the proof exited %d, its last line %q:\n%s", ran.exit, ran.lastLine, ran.errors)
	}
	tree := fixture.git(fixture.repository, "rev-parse", merge+"^{tree}")
	// Its one line of its own is its last, after the steward library's lines for a person.
	if ran.lastLine != "proved "+tree || strings.Count(ran.output, "proved ") != 1 || ran.integrated != "" {
		test.Errorf("the proof printed %q, want only `proved %s`", ran.output, tree)
	}
	for _, refused := range []string{"integrated ", "landed", integrateJobMarker + "performance ",
		integrateJobMarker + "tree ", integrateJobMarker + "message "} {
		if strings.Contains(ran.output, refused) || strings.Contains(ran.errors, refused) {
			test.Errorf("the proof says %q:\n%s\n%s", refused, ran.output, ran.errors)
		}
	}
	if measure := fixture.stepEnd(ran, "Measure"); measure.Outcome != report.StepSkipped ||
		endReason(measure) != "a proof measures nothing" {
		test.Errorf("the report's Measure step ended %s saying %q, want Skipped saying a proof measures nothing",
			measure.Outcome, endReason(measure))
	}
	noDroppedLines(test, ran.errors)
	if calls := string(readMaybeMissing(test, filepath.Join(fixture.replies, "calls"))); calls != "build\ntests\n" {
		test.Errorf("the proof's scripts ran %q, want the build and the tests alone", calls)
	}
	if tested := fixture.arguments("tests"); len(tested) == 0 || tested[0] != merge {
		test.Errorf("the proof's tests were handed %q, want the merge %s first", tested, merge)
	}
}

// A Preview handed only the runner's variables, its task as STEWARD_TASK and no argument at all, as Loom's runner runs
// it, proves the merge, says `proved <tree>` and measures nothing, its report's Measure step Skipped.
func TestAProofHandedOnlyTheRunnersVariablesProvesItsChange(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	merge := fixture.merged()
	candidate := fixture.git(fixture.worktree("a"), "rev-parse", "HEAD")
	ran := fixture.runJob(nil, append(fixture.judging(report.RunReasonPreview, merge),
		integrateJobCommitVariable+"="+candidate, steward.VariableTask+"="+fixtureTask)...)
	if ran.exit != 0 {
		test.Fatalf("the Proof exited %d, its last line %q:\n%s", ran.exit, ran.lastLine, ran.errors)
	}
	tree := fixture.git(fixture.repository, "rev-parse", merge+"^{tree}")
	if ran.lastLine != "proved "+tree || ran.integrated != "" {
		test.Errorf("the Proof printed %q, want only `proved %s`", ran.output, tree)
	}
	if measure := fixture.stepEnd(ran, "Measure"); measure.Outcome != report.StepSkipped ||
		endReason(measure) != "a proof measures nothing" {
		test.Errorf("the report's Measure step ended %s saying %q, want Skipped saying a proof measures nothing",
			measure.Outcome, endReason(measure))
	}
	if tested := fixture.arguments("tests"); len(tested) == 0 || tested[0] != merge {
		test.Errorf("the Proof's tests were handed %q, want the merge %s first", tested, merge)
	}
}

// A proof of a commit that isn't a merge of two parents is refused before anything is copied: GitHub's test merge is
// one, and a proof of anything else would judge a tree no pull request makes.
func TestAProofRefusesACommitOfOneParent(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	candidate := fixture.git(fixture.worktree("a"), "rev-parse", "HEAD")
	fixture.historyHolds(candidate)
	ran := fixture.runJob([]string{"--task", fixtureTask}, fixture.judging(report.RunReasonPreview, candidate)...)
	if want := "holds no merge " + candidate + " of two parents"; ran.exit != 1 || !strings.Contains(ran.errors, want) {
		test.Errorf("a proof of one parent exited %d, want 1 saying %q:\n%s", ran.exit, want, ran.errors)
	}
	if calls := readMaybeMissing(test, filepath.Join(fixture.replies, "calls")); len(calls) > 0 {
		test.Errorf("a proof of one parent ran %q", calls)
	}
}
