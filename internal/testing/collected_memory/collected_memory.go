// Package collected_memory tells a test whether memory it holds weakly was let go, so a test of what a run releases
// reads the collector the same way everywhere.
package collected_memory

import (
	"runtime"
	"time"
)

// longestWait is how long IsLetGo waits for what a test says is gone. Only something held waits all of it.
const longestWait = time.Minute

// longestPause is the most IsLetGoWithin waits between two collections.
const longestPause = 50 * time.Millisecond

// IsLetGo collects until gone reports true, a minute at most, and reports whether it did. gone reads the weak pointers
// a test made. A test that wants something held asks IsLetGoWithin, since what is held waits the whole limit.
func IsLetGo(gone func() bool) bool {
	return IsLetGoWithin(longestWait, gone)
}

// IsLetGoWithin is IsLetGo within limit. One collection can spare what nothing holds: a goroutine can have told its
// caller it is done and not have ended, and the collector takes what is left on its stack for a use. That passes once
// the goroutine runs again, which a busy machine can put off, so the limit is a time and not a number of collections,
// which over a small heap are all done in milliseconds. A released syntax tree outlived the first collection and went
// at the second in 1 of 13,197 graphs made side by side (#6z4x1aw). What something still holds outlives every one. It
// collects once at least, whatever the limit.
func IsLetGoWithin(limit time.Duration, gone func() bool) bool {
	started := time.Now()
	for pause := time.Millisecond; ; pause = min(2*pause, longestPause) {
		runtime.GC()
		if gone() {
			return true
		}
		if time.Since(started) > limit {
			return false
		}
		time.Sleep(pause)
	}
}
