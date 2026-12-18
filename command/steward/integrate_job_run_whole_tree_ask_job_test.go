//go:build unix

package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/testing/executable_testing"
	"github.com/system-inc/steward-go/source/report"
)

// The integrate job's half of the runner's whole-tree ask (#stewverb, #s1f8sm3), as a whole job runs it: on the
// go-test verb road the job asks root for its keyed whole tree readers before any test, and off it runs its own stage.

// wholeTreeRunnerStandIn stands in for loom-job-runner's whole-tree word (loom-node's whole-tree client). It records
// each call, its arguments' count and the descriptor LOOM_GO_TEST_FD names, in WHOLE_TREE_CALLS, and its word in the
// fixture's calls beside the scripts' kinds, so a test reads which came first. It refuses, as the client does, when
// that descriptor isn't open. Then it answers as root forwards steward whole-tree: WHOLE_TREE_ANSWER's file on its
// standard output, the file beside it ending `.errors` on its standard error, and the exit the one ending `.exit`
// holds, 0 without one. Any other word is refused, as a runner without the word refuses it.
const wholeTreeRunnerStandIn = `#!/bin/sh
[ "$1" = whole-tree ] || { echo "loom-job-runner: no such word $1" >&2; exit 1; }
shift
echo "whole-tree $# fd=${LOOM_GO_TEST_FD:-unset}" >> "$WHOLE_TREE_CALLS"
echo whole-tree >> "$INTEGRATE_JOB_REPLIES/calls"
if ! { true >&"$LOOM_GO_TEST_FD"; } 2>/dev/null; then
  echo "loom-job-runner: whole-tree: the verb's end at ${LOOM_GO_TEST_FD:-unset} isn't open" >&2
  exit 1
fi
cat "$WHOLE_TREE_ANSWER"
[ ! -e "$WHOLE_TREE_ANSWER.errors" ] || cat "$WHOLE_TREE_ANSWER.errors" >&2
exit "$(cat "$WHOLE_TREE_ANSWER.exit" 2>/dev/null || echo 0)"
`

// wholeTreeAskReader is the keyed whole tree reader with no gate the ask's fixtures add, and wholeTreeAskReaderPath
// its import path in the fixture's module.
const (
	wholeTreeAskReader     = "internal/testing/guard"
	wholeTreeAskReaderPath = "example.com/fixture/" + wholeTreeAskReader
)

// wholeTreeAskFixture is an integrate job's fixture whose candidate adds a test package at wholeTreeAskReader, its
// merge in the history, and the environment that hands the job the runner's go-test verb: the verb's end a file of
// the test's own at 3, its tree the merge, its runner wholeTreeRunnerStandIn, answering answer with exit.
func wholeTreeAskFixture(test *testing.T, answer string, exit int) (*integrateJobFixture, string, []string) {
	test.Helper()
	fixture := newIntegrateJobFixture(test)
	worktree := fixture.worktree("a")
	writeFixtureFile(test, filepath.Join(worktree, filepath.FromSlash(wholeTreeAskReader), "reader_test.go"),
		"package guard\n\nimport \"testing\"\n\nfunc TestReads(test *testing.T) {}\n")
	fixture.git(worktree, "add", ".")
	fixture.git(worktree, "commit", "-q", "-m", fixtureSubject("a whole tree reader"))
	merge := fixture.merged()
	runner := filepath.Join(test.TempDir(), "loom-job-runner")
	if writeError := executable_testing.WriteFile(runner, []byte(wholeTreeRunnerStandIn), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	fixture.reply("whole-tree-answer", answer)
	fixture.reply("whole-tree-answer.exit", strconv.Itoa(exit))
	end, openError := os.OpenFile(filepath.Join(test.TempDir(), "end"), os.O_CREATE|os.O_WRONLY, 0o600)
	if openError != nil {
		test.Fatal(openError)
	}
	// Ignored: the job wrote nothing to it, and the test reads nothing of it.
	test.Cleanup(func() { _ = end.Close() })
	fixture.handed = []*os.File{end}
	return fixture, merge, []string{goTestFileVariable + "=3", goTestTreeVariable + "=" + merge,
		goTestRunnerVariable + "=" + runner, "WHOLE_TREE_CALLS=" + filepath.Join(fixture.replies, "whole-tree-calls"),
		"WHOLE_TREE_ANSWER=" + filepath.Join(fixture.replies, "whole-tree-answer")}
}

// wholeTreeAskProof runs fixture's job as a proof of merge in environment, at the merge, as a pool Mac runs one.
func wholeTreeAskProof(fixture *integrateJobFixture, merge string, environment []string) integrateJobRan {
	fixture.test.Helper()
	return fixture.runJob([]string{"--task", fixtureTask}, append(
		fixture.judging(report.RunReasonPreview, merge),
		append(environment, integrateJobCommitVariable+"="+merge)...,
	)...)
}

// Under the verb the job asks root for its keyed whole tree readers in place of its own stage (#s1f8sm3): the runner
// is called with its word alone and the verb's end at 3, after the build and before the tests' script, the reader
// leaves the tests' packages, no whole tree job runs in the script, and root's lines are said with the ask's part of
// the step. Before, the same job refused, the reader in the recorded runs.
func TestUnderTheVerbTheJobAsksTheRunnerForTheWholeTreeInPlaceOfItsOwnStage(test *testing.T) {
	test.Parallel()
	fixture, merge, environment := wholeTreeAskFixture(test,
		"binaries /work/whole-tree-binaries\npassed "+wholeTreeAskReader+"\nunkeyed internal/other: it has no key\n",
		0)
	ran := wholeTreeAskProof(fixture, merge, environment)
	if ran.exit != 0 {
		test.Fatalf("a proof whose reader root passed exited %d:\n%s", ran.exit, ran.errors)
	}
	if calls := string(readMaybeMissing(test, filepath.Join(fixture.replies, "whole-tree-calls"))); calls !=
		"whole-tree 0 fd=3\n" {
		test.Errorf("the runner was called %q, want its word alone, once, with the verb's end at 3", calls)
	}
	if calls := string(readMaybeMissing(test, filepath.Join(fixture.replies, "calls"))); calls !=
		"build\nwhole-tree\ntests\n" {
		test.Errorf("the scripts and the ask ran %q, want the build, the ask, then the tests", calls)
	}
	tested := fixture.arguments("tests")
	if len(tested) == 0 || strings.Contains(strings.Join(tested, "\n"), wholeTreeAskReaderPath) {
		test.Errorf("the tests were handed %q, want them without the reader root judged", tested)
	}
	if script := string(readMaybeMissing(test, filepath.Join(fixture.replies, "tests.script"))); !strings.Contains(
		script, "\n"+macBoxWholeTreeLine+"\n") {
		test.Errorf("the tests' script runs a whole tree job of its own, its line not %q", macBoxWholeTreeLine)
	}
	for _, said := range []string{integrateJobAccount + "whole tree from root: passed " + wholeTreeAskReader + "\n",
		integrateJobAccount + "whole tree from root: unkeyed internal/other: it has no key\n",
		integrateJobMarker + "step box whole-tree "} {
		if !strings.Contains(ran.errors, said) {
			test.Errorf("the job's log doesn't say %q:\n%s", said, ran.errors)
		}
	}
}

// A red line in root's answer is red for the verify before any test runs (#s1f8sm3): the tests step refuses, naming
// the red and its failures, and the report's failures name the reader's package, its part plain, and its failing test,
// as they named the job's own whole tree job's.
func TestARedLineFromTheRunnersWholeTreeIsRedAndNamedInFailures(test *testing.T) {
	test.Parallel()
	fixture, merge, environment := wholeTreeAskFixture(test, "binaries /work/whole-tree-binaries\n"+
		"red "+wholeTreeAskReader+": its test failed\n"+
		"  "+wholeTreeAskReaderPath+" TestReads\n"+
		"    reader_test.go:5: planted: it fails\n", 1)
	ran := wholeTreeAskProof(fixture, merge, environment)
	if ran.exit == 0 || !strings.Contains(ran.errors, "steward: verify step tests refused") {
		test.Fatalf("a proof whose reader root held red exited %d:\n%s", ran.exit, ran.errors)
	}
	if script := readMaybeMissing(test, filepath.Join(fixture.replies, "tests.script")); len(script) != 0 {
		test.Errorf("the tests' script ran after root's red")
	}
	for _, said := range []string{"red " + wholeTreeAskReader + ": its test failed",
		"root's steward whole-tree ended with exit 1", "reader_test.go:5: planted: it fails"} {
		if !strings.Contains(ran.errors, said) {
			test.Errorf("the refusal doesn't say %q:\n%s", said, ran.errors)
		}
	}
	line := ""
	for each := range strings.SplitSeq(ran.errors, "\n") {
		if report, isReport := strings.CutPrefix(each, integrateJobMarker+"report "); isReport {
			line = report
		}
	}
	if line == "" {
		test.Fatalf("the job said no report:\n%s", ran.errors)
	}
	report, contents := readSchemaSevenLine(test, line)
	if len(report.Failures) != 1 || report.Failures[0].Package != wholeTreeAskReader ||
		report.Failures[0].Part != "plain" || strings.Join(report.Failures[0].Tests, " ") != "TestReads" {
		test.Errorf("the report's failures read %+v, want %s in plain, failing TestReads:\n%s", report.Failures,
			wholeTreeAskReader, contents)
	}
}

// Off the verb road nothing changes (#s1f8sm3): the job keys its own whole tree readers, its phase saying so, and
// never asks the runner, though one stands where the verb would find it.
func TestOffTheVerbTheJobRunsItsOwnWholeTreeStageAndNeverAsks(test *testing.T) {
	test.Parallel()
	fixture, merge, environment := wholeTreeAskFixture(test, "binaries /work/whole-tree-binaries\n", 0)
	fixture.handed = nil
	ran := wholeTreeAskProof(fixture, merge, environment[2:])
	if calls := readMaybeMissing(test, filepath.Join(fixture.replies, "whole-tree-calls")); len(calls) != 0 {
		test.Errorf("a job with no verb asked the runner %q", calls)
	}
	if !strings.Contains(ran.errors, integrateJobAccount+"tests whole tree keys ") ||
		strings.Contains(ran.errors, "whole tree ask") {
		test.Errorf("a job with no verb didn't key its own whole tree readers:\n%s", ran.errors)
	}
}

// On the ask road the job keeps and sweeps nothing of its own store (#s1f8sm3): root keeps the passes in the job
// account's, so a verdict file past its age in this account's store is still there after a green integration, where
// a sweep with no reader built would take it.
func TestOnTheAskRoadTheJobKeepsAndSweepsNothingOfItsOwnStore(test *testing.T) {
	test.Parallel()
	fixture, merge, environment := wholeTreeAskFixture(test,
		"binaries /work/whole-tree-binaries\npassed "+wholeTreeAskReader+"\n", 0)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	kept := filepath.Join(test.TempDir(), "kept")
	old := filepath.Join(kept, verdictStoreName, "0123456789abcdef", strings.Repeat("ab", 32)+"-0.verdicts")
	writeFixtureFile(test, old, "a verdict\n")
	past := time.Now().Add(-30 * 24 * time.Hour)
	if timesError := os.Chtimes(old, past, past); timesError != nil {
		test.Fatal(timesError)
	}
	ran := fixture.integrateJob(merge, append(environment, keptSettings(kept)...)...)
	if ran.exit != 0 || ran.integrated == "" {
		test.Fatalf("the integrate job exited %d, its last line %q:\n%s", ran.exit, ran.lastLine, ran.errors)
	}
	if _, statError := os.Stat(old); errors.Is(statError, fs.ErrNotExist) {
		test.Errorf("the job swept its own verdict store on the ask road:\n%s", ran.errors)
	}
	// Ignored: a folder that can't be read holds no record the job kept, which is what this asks.
	if records, _ := os.ReadDir(filepath.Join(kept, "steps", wholeTreeStep)); len(records) != 0 {
		test.Errorf("the job kept %d whole tree records of its own on the ask road", len(records))
	}
}
