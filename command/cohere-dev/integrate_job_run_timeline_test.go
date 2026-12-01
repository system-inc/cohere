package main

import (
	"testing"
	"time"
)

// The plain run's timeline counts its own package results alone: never a test's result, a shard's, or the -race run's
// after its marker, and says when the first and the last came after the script began (#ca09g8n).
func TestThePlainRunsTimelineReadsItsOwnPackageResults(test *testing.T) {
	test.Parallel()
	began := time.Date(2026, 11, 29, 7, 15, 0, 0, time.UTC)
	at := func(seconds float64) string {
		return began.Add(time.Duration(seconds * float64(time.Second))).Format(time.RFC3339Nano)
	}
	output := []byte(boxMarker + "abc on darwin/arm64\n" +
		`{"Time":"` + at(9.5) + `","Action":"pass","Package":"example.com/alpha","Test":"TestAlpha"}` + "\n" +
		`{"Time":"` + at(10.25) + `","Action":"pass","Package":"example.com/alpha"}` + "\n" +
		`{"Time":"` + at(31) + `","Action":"fail","Package":"example.com/beta"}` + "\n" +
		boxShardMarker + "1 of 1 github.com/system-inc/cohere/internal/go_language 4s TestOne\n" +
		`{"Time":"` + at(40) + `","Action":"pass","Package":"github.com/system-inc/cohere/internal/go_language"}` +
		"\n" + boxRaceMarker + "\n" +
		`{"Time":"` + at(50) + `","Action":"pass","Package":"example.com/alpha"}` + "\n")
	count, first, last, unread := plainTimeline(output, began)
	if unread != nil || count != 2 || first != 10250*time.Millisecond || last != 31*time.Second {
		test.Errorf("the timeline reads %d results from %s to %s (%v), want 2 from 10.25s to 31s", count, first, last,
			unread)
	}
	if count, _, _, unread := plainTimeline([]byte(boxMarker+"abc on darwin/arm64\n"), began); count != 0 ||
		unread != nil {
		test.Errorf("a run with no package result reads %d results (%v)", count, unread)
	}
}
