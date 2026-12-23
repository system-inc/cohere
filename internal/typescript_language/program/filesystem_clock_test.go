package program

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// The clock is a filesystem stamp on a tick of its own: later than a stamp the filesystem gave just
// before it, so whatever a run wrote while preparing is stamped before the clock, never in its tick, where the
// record would refuse the run's own writes (#6cmmpm1). It leaves no file behind, and with no directory to stamp in
// it is an error, never the process's clock.
func TestTheFilesystemClockIsAStampOnATickOfItsOwn(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	before, filesystemStampError := filesystemStamp(directory)
	if filesystemStampError != nil {
		test.Fatalf("no stamp could be taken in a fresh temporary directory, so nothing below is about one: %v",
			filesystemStampError)
	}
	clock, filesystemClockError := FilesystemClock(directory)
	if filesystemClockError != nil {
		test.Fatalf("no clock in a directory a stamp was just taken in: %v", filesystemClockError)
	}
	if !clock.After(before) {
		test.Errorf("the clock %s is not later than the stamp taken before it, %s", clock, before)
	}
	written := filepath.Join(directory, "written-after")
	if writeError := os.WriteFile(written, nil, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	information, statError := os.Stat(written)
	if statError != nil {
		test.Fatal(statError)
	}
	if information.ModTime().Before(clock) {
		test.Errorf("a file written after the clock is stamped %s, before the clock %s", information.ModTime(), clock)
	}
	entries, readDirectoryError := os.ReadDir(directory)
	if readDirectoryError != nil {
		test.Fatal(readDirectoryError)
	}
	if len(entries) != 1 {
		test.Errorf("the clock left files behind: %d entries where only written-after belongs", len(entries))
	}
	if missing, missingError := FilesystemClock(filepath.Join(directory, "absent")); missingError == nil {
		test.Errorf("with no directory to stamp in, the clock is %s rather than an error", missing)
	}
}

// A process held past the deadline just after it took a stamp takes one more: the one in hand is of the tick the clock
// began in, which is what a whole suite on a busy box did to a run's own first `.cache` (#t9k50t2). A filesystem that
// stamps whole seconds ends the wait at the deadline all the same, with the tick it began in.
func TestAClockHeldUpAfterAStampStillTicks(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		tick, stall time.Duration
		ticks       bool
	}{
		"held up between a stamp and the deadline": {4 * time.Millisecond, 2 * clockTickLongest, true},
		"never held up":                          {4 * time.Millisecond, 0, true},
		"a filesystem that stamps whole seconds": {time.Second, 0, false},
	} {
		began := time.Unix(1_000_000_000, 0)
		current, stamps := began, 0
		clock, clockError := nextTick(func() (time.Time, error) {
			stamped := current.Truncate(row.tick)
			stamps++
			current = current.Add(time.Millisecond)
			if stamps == 2 {
				current = current.Add(row.stall)
			}
			return stamped, nil
		}, func() time.Time { return current })
		if clockError != nil || clock.After(began) != row.ticks {
			test.Errorf("%s: the clock is %s after it began (%v), on %d stamps", name, clock.Sub(began), clockError,
				stamps)
		}
		if waited := current.Sub(began); waited > 3*clockTickLongest {
			test.Errorf("%s: the clock waited %s, past its deadline", name, waited)
		}
	}
}
