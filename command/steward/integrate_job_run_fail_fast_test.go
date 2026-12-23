//go:build unix

package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// A copied tree off its stamp before any test runs is refused there, naming the path and that a step before the tests
// wrote it, with the module sums' fix when it is go.work.sum, and no test runs (#1j7qd09): J-wxzwxgr's build wrote
// module sums its merge lacked into go.work.sum, and its tests ran 16 minutes to be refused for it after.
func TestATreeOffItsStampBeforeTheTestsRunsNoTest(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	tree := filepath.Join(fixture.home, integrateJobScratch, "tree")
	fixture.reply("build.grows", filepath.Join(tree, "go.work.sum"))
	ran := fixture.integrateJob(fixture.merged())
	for _, refused := range []string{
		"steward: the copied tree was off its stamp before any test ran, so no test ran and nothing integrates: ",
		"untracked go.work.sum",
		". A step before the tests wrote it: go wrote module sums the merge lacks",
	} {
		if ran.exit == 0 || !strings.Contains(ran.errors, refused) {
			test.Fatalf("the integrate job exited %d, want it refused saying %q:\n%s", ran.exit, refused, ran.errors)
		}
	}
	if calls := string(readMaybeMissing(test, filepath.Join(fixture.replies, "calls"))); strings.Contains(calls,
		"tests") {
		test.Errorf("the tests ran on a tree already off its stamp: the script was called for %q", calls)
	}
	if strings.Contains(ran.errors, integrateJobAccount+"copy after the tests") ||
		strings.Contains(ran.errors, integrateJobAccount+"copy unchanged after the tests") {
		test.Errorf("the job walked the tree after tests that never ran:\n%s", ran.errors)
	}
}

// A red integration pays nothing for a performance number (Kirk's ruling on #1j7qd09): the measurement runs last, so a
// test that fails ends the job before it, its report's Measure step Skipped, with no measure step started on its
// account and no measurement script run.
func TestARedIntegrationNeverMeasures(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	fixture.reply("tests.fails", "example.com/fixture/alpha")
	ran := fixture.integrateJob(fixture.merged())
	if ran.exit == 0 {
		test.Fatalf("the integrate job passed a failing test:\n%s", ran.errors)
	}
	if calls := string(readMaybeMissing(test, filepath.Join(fixture.replies, "calls"))); strings.Contains(calls,
		"measure") {
		test.Errorf("a red integration measured: the scripts ran %q", calls)
	}
	if strings.Contains(ran.errors, integrateJobAccount+"start measure") ||
		strings.Contains(ran.errors, integrateJobMarker+"step measure ") || !fixture.stepSkipped(ran, "Measure") {
		test.Errorf("a red integration's account starts a measure step, or its report runs one:\n%s", ran.errors)
	}
}

// A finding of the self-check ends the job before any test runs (#1j7qd09): J-424p486 spent 778 s in its tests, then
// refused in its checks in 17 s on one long line cohere on the tree found. The refusal names the finding, and the
// tests' script is never run.
func TestASelfCheckFindingEndsTheJobBeforeAnyTest(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	finding := `{"kind":"finding","path":"command/long.go","line":3,"column":121,"rule":"max-line-length",` +
		`"message":"a line over 120 columns"}`
	ran := fixture.integrateJob(fixture.merged(), "INTEGRATE_JOB_COHERE_FINDING="+finding)
	for _, refused := range []string{
		"steward: cohere on the tree being landed did not read 0, so nothing landed:\n",
		"  command/long.go:3:121 max-line-length a line over 120 columns\n",
		"verify step self-check refused in ",
	} {
		if ran.exit == 0 || !strings.Contains(ran.errors, refused) {
			test.Fatalf("the integrate job exited %d, want it refused saying %q:\n%s", ran.exit, refused, ran.errors)
		}
	}
	if calls := string(readMaybeMissing(test, filepath.Join(fixture.replies, "calls"))); strings.Contains(calls,
		"tests") {
		test.Errorf("the tests ran after the self-check refused: the script was called for %q", calls)
	}
	if !fixture.stepFailed(ran, "SelfCheck") || strings.Contains(ran.errors, integrateJobAccount+"start tests") {
		test.Errorf("the job's report doesn't end SelfCheck Failed, or it started its tests after:\n%s", ran.errors)
	}
}

// A green job runs the checks that read nothing the tests leave before them, go vet, the rule CPU budget, the unit
// isolation, cohere on the tree and the types for Linux, and the rest after them, the documentation and the Swift
// package's tests, each a step of its own around its tests step (#1j7qd09); the measurement is still last.
func TestAGreenJobRunsItsChecksAroundItsTests(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	ran := fixture.integrateJob(fixture.merged())
	if ran.exit != 0 {
		test.Fatalf("the integrate job exited %d:\n%s", ran.exit, ran.errors)
	}
	previous := -1
	for _, said := range []string{"start build", "start vet", "start rule-cpu", "start isolation", "start self-check",
		"start linux-types", "start tests", "start documentation", "start swift-tests", "start measure"} {
		place := strings.Index(ran.errors, integrateJobAccount+said)
		if place <= previous {
			test.Fatalf("the job's account doesn't say %q after what it ran before it, at %d after %d:\n%s", said,
				place, previous, ran.errors)
		}
		previous = place
	}
}
