package go_language

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// failureRecorder stands in for a test whose wait times out, keeping the failure's message rather than ending the
// test that holds it, so a test of the wait can read what a real failure would say.
type failureRecorder struct {
	testing.TB
	message string
}

// Fatalf keeps the message a real test would fail with. It returns rather than end the goroutine, since the wait it
// stands under returns right after.
func (recorder *failureRecorder) Fatalf(format string, arguments ...any) {
	recorder.message = fmt.Sprintf(format, arguments...)
}

// Helper marks the caller a helper of the test the recorder stands in for, as that test's own Helper would.
func (recorder *failureRecorder) Helper() {
	recorder.TB.Helper()
}

// A wait that times out says where every goroutine waits (#m7menqp): its failure carries each goroutine's stack, the
// stuck run's own among them, so a hang that comes once on a loaded box names the line it waited on.
func TestAWaitThatTimesOutShowsEveryGoroutinesStack(test *testing.T) {
	test.Parallel()
	recorder := &failureRecorder{TB: test}
	released := make(chan struct{})
	// The stuck run, ended once the wait has failed, so the test leaves no goroutine behind.
	defer close(released)
	withinWait(recorder, 10*time.Millisecond, "the stuck run", func() { waitForRelease(released) })
	if !strings.Contains(recorder.message, "the stuck run had not ended after 10ms") {
		test.Errorf("the failure says %q, want it to name the run and its bound", recorder.message)
	}
	if !strings.Contains(recorder.message, "goroutine ") || !strings.Contains(recorder.message, "waitForRelease") {
		test.Errorf("the failure holds no stack naming the stuck run's waitForRelease:\n%s", recorder.message)
	}
}

// waitForRelease blocks until released closes, a function of its own so the stuck run's stack names it.
//
//go:noinline
func waitForRelease(released <-chan struct{}) {
	<-released
}
