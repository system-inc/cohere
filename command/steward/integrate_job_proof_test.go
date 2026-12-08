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

// A proof judges the merge it is handed, so it takes no --merge and no --message, and its merge is a whole sha: each
// is refused at the option parse, in words, exiting 2, before anything is copied or run.
func TestAProofRefusesAMergeAMessageOrAShortSha(test *testing.T) {
	test.Parallel()
	for _, row := range []struct{ name, flag, value, want string }{
		{"a merge", "--merge", "", "verify --proof judges the merge it is handed and lands nothing, so it takes no " +
			"--merge"},
		{"a message", "--message", "a module proved", "verify --proof judges the merge it is handed and lands " +
			"nothing, so it takes no --message"},
		{"a short sha", "", "", "verify --proof, or STEWARD_EVENT=Proof, needs the test merge's whole sha"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			merge := fixture.merged()
			arguments := []string{"--proof", merge, "--task", fixtureTask}
			switch row.flag {
			case "":
				arguments[1] = shortCommit(merge)
			default:
				value := row.value
				if value == "" {
					value = merge
				}
				arguments = append(arguments, row.flag, value)
			}
			ran := fixture.runJob(arguments)
			if ran.exit != 2 || !strings.Contains(ran.errors, row.want) {
				test.Fatalf("a proof handed %q exited %d, want 2 saying %q:\n%s", arguments, ran.exit, row.want,
					ran.errors)
			}
			if _, statError := os.Stat(filepath.Join(fixture.home, integrateJobScratch)); statError == nil {
				test.Errorf("a proof handed %q made its scratch before it refused", arguments)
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
	ran := fixture.runJob([]string{"--proof", merge, "--task", fixtureTask}, integrateJobCommitVariable+"="+candidate)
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

// The contract's Proof, `STEWARD_EVENT=Proof` with the test merge as STEWARD_CANDIDATE and the task as STEWARD_TASK,
// runs as --proof does, with no flag beside it: it proves the merge, says `proved <tree>` and measures nothing, its
// report's Measure step Skipped.
func TestAProofEventProvesItsCandidate(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	merge := fixture.merged()
	candidate := fixture.git(fixture.worktree("a"), "rev-parse", "HEAD")
	ran := fixture.runJob(nil, integrateJobCommitVariable+"="+candidate,
		steward.VariableEvent+"="+string(report.RunEventProof), steward.VariableCandidate+"="+merge,
		steward.VariableTask+"="+fixtureTask)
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
	ran := fixture.runJob([]string{"--proof", candidate, "--task", fixtureTask})
	if want := "holds no merge " + candidate + " of two parents"; ran.exit != 1 || !strings.Contains(ran.errors, want) {
		test.Errorf("a proof of one parent exited %d, want 1 saying %q:\n%s", ran.exit, want, ran.errors)
	}
	if calls := readMaybeMissing(test, filepath.Join(fixture.replies, "calls")); len(calls) > 0 {
		test.Errorf("a proof of one parent ran %q", calls)
	}
}
