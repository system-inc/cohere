//go:build unix

package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// A laid tree off its stamp before any test runs is refused there, naming the path and that a step before the tests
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
		"cohere-dev: the laid tree was off its stamp before any test ran, so no test ran and nothing integrates: ",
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
	if strings.Contains(ran.errors, integrateJobMarker+"laid tree after tests") {
		test.Errorf("the job walked the tree after tests that never ran:\n%s", ran.errors)
	}
}

// A red integration pays nothing for a performance number (Kirk's ruling on #1j7qd09): the measurement runs last, so a
// test that fails ends the job before it, with no measure step on its account and no measurement script run.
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
	if strings.Contains(ran.errors, integrateJobMarker+"step measure ") {
		test.Errorf("a red integration's account says a measure step:\n%s", ran.errors)
	}
}
