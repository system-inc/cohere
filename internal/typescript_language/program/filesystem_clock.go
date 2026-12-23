package program

import (
	"fmt"
	"os"
	"time"
)

// clockTickLongest is how long FilesystemClock waits for the filesystem's time to move: past the 4 to 10ms tick
// Linux stamps with, short of a filesystem that stamps whole seconds, where a run goes unrecorded and what changed in
// that second unkept rather than wait.
const clockTickLongest = 25 * time.Millisecond

// FilesystemClock is the time now as directory's filesystem stamps it, on a tick of its own, or an error when no stamp
// can be taken in directory. There is no fallback to the process's clock, which lags a Linux stamp: what a caller can't
// place against a stamp it doesn't record.
//
// Two caches trust what a stat says of a file only when the file last changed before a clock taken ahead of reading
// it: the run cache, for the inputs of a run it records (RecordRunCache), and the content pack, for the bytes it keeps
// (ContentPack.noteRead). Both judge a file by its stamps, so the clock comes from the same source. Linux stamps a
// file from a coarse kernel clock that can lag the process's by a tick, so a directory a file was added to just after
// a process clock started carried a time from before it, and the run was recorded over the file and replayed the next
// time (#6cmmpm1, on Home). A change in the clock's own tick carries the clock's own time, so a file stamped at the
// clock is refused, not only one stamped after it.
//
// The clock is the first stamp later than one taken just before it, so everything written until then, a project's
// first `.cache` among it, is stamped before the clock rather than in its tick, where it would refuse a run's own
// record. On a filesystem with nanosecond stamps the second is later at once; on Linux the wait is at most a tick.
func FilesystemClock(directory string) (time.Time, error) {
	return nextTick(func() (time.Time, error) { return filesystemStamp(directory) }, time.Now)
}

// nextTick is the first of stamp's times later than its first, or the last one taken once clockTickLongest has passed
// by now. The deadline is read before a stamp and not after it: a busy machine can hold this process past the deadline
// between the two, and the stamp in hand would still be of the tick it began in, though the time has long since moved.
func nextTick(stamp func() (time.Time, error), now func() time.Time) (time.Time, error) {
	first, firstError := stamp()
	if firstError != nil {
		return time.Time{}, firstError
	}
	deadline := now().Add(clockTickLongest)
	for {
		isLast := now().After(deadline)
		next, nextError := stamp()
		if nextError != nil {
			return time.Time{}, nextError
		}
		if next.After(first) || isLast {
			return next, nil
		}
		time.Sleep(500 * time.Microsecond)
	}
}

// filesystemStamp is the time directory's filesystem gives a file created now, read from one created for the
// purpose and removed. A file of this run's own, rather than one every run shares, so another run writing at the
// same moment can't move this run's clock later than its start.
func filesystemStamp(directory string) (time.Time, error) {
	stamp, createError := os.CreateTemp(directory, ".clock-*")
	if createError != nil {
		return time.Time{}, fmt.Errorf("no file could be created in %s to read the filesystem's time from: %w",
			directory, createError)
	}
	information, statError := stamp.Stat()
	// Ignored: the stamp was read or it wasn't, and a file left behind is one empty file in the cache directory.
	_ = stamp.Close()
	// Ignored: as above, a stamp that stays is an empty file in the cache directory, which nothing reads.
	_ = os.Remove(stamp.Name())
	if statError != nil {
		return time.Time{}, fmt.Errorf(
			"the file created in %s to read the filesystem's time from could not be read: %w",
			directory,
			statError,
		)
	}
	return information.ModTime(), nil
}
