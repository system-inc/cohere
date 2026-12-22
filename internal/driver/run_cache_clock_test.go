package driver

import (
	"strings"
	"testing"
)

// A run whose clock can't be a filesystem stamp is never recorded, and says why. Its clock would be the process's,
// which lags a Linux stamp, the clock that let a run be recorded over a file added just after it began (#6cmmpm1).
// The run after it, with a stamp, is the one that records, so the one after that replays.
func TestARunWhoseClockIsNoStampIsNeverRecorded(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	run := func(environment ...string) string {
		test.Helper()
		output, _ := fixture.runAs(inProcessRun{}, fixture.root, environment,
			verboseArguments([]string{"--no-format"})...)
		return output
	}
	unstamped := run("COHERE_TEST_NO_CLOCK_STAMP=1")
	if isRunCacheReplay(unstamped) {
		test.Fatalf("the first run of a fresh fixture replayed, so nothing below is about recording:\n%s", unstamped)
	}
	next := run()
	if isRunCacheReplay(next) {
		test.Fatalf("a run whose clock was no filesystem stamp was recorded, and the next run replayed it:\n%s", next)
	}
	if said := unstamped + next; !strings.Contains(said, "its clock is no filesystem stamp") {
		test.Errorf("the run that went unrecorded for its clock never said why:\n%s\n---\n%s", unstamped, next)
	}
	if replayed := run(); !isRunCacheReplay(replayed) {
		test.Errorf("the run after a stamped one did not replay, so the refusal above may be any miss:\n%s", replayed)
	}
}
