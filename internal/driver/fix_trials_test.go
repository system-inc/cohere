package driver

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"
)

// The whole check forgives no more of an error than it can have seen with no fix in. A trial asks a file alone, which
// can have an error the whole check doesn't, and what is forgiven for that one is the trials' alone: taken off the
// whole check too, it would cover one like it that a fix leaves.
func TestTheWholeCheckForgivesOnlyWhatItSaw(test *testing.T) {
	test.Parallel()
	sought := errorInFile{pathKey: "/a.ts", signature: "TS1: no"}
	for name, row := range map[string]struct {
		times     int
		seen      int
		seenWhole int
		whole     int
		trials    int
	}{
		"both saw it":                           {times: 1, seen: 1, seenWhole: 1, whole: 1},
		"both saw it and a fix's":               {times: 1, seen: 2, seenWhole: 2, whole: 1},
		"only the trial saw it, beside a fix's": {times: 1, seen: 2, seenWhole: 1, trials: 1},
		"the trial saw one more of two":         {times: 2, seen: 3, seenWhole: 2, whole: 1, trials: 1},
		"the whole check saw one more":          {times: 1, seen: 1, seenWhole: 2, whole: 1},
	} {
		trials := &fixTrials{
			guard:    &typeGuard{before: map[tspath.PathKey]map[string]int{}},
			forgiven: map[errorInFile]int{},
		}
		trials.forgiveSeen(sought, row.times, row.seen, row.seenWhole)
		whole := trials.guard.before[sought.pathKey][sought.signature]
		if whole != row.whole || trials.forgiven[sought] != row.trials {
			test.Errorf("%s: the whole check forgives %d and the trials %d more, want %d and %d",
				name, whole, trials.forgiven[sought], row.whole, row.trials)
		}
	}
}
