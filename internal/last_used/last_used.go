// Package last_used marks a kept file used, by its modification time, for whoever trims the folder it is kept in.
//
// A trim that makes room removes the files with the oldest modification time first, as Go's build cache does and as
// Loom's runner does with the caches it keeps for a job. A file only ever read keeps the time it was written, so it
// reads as the least used of all however many runs take it. Whoever takes a kept file marks it here once it has used
// it.
//
// It imports the standard library alone, so a command that keeps files links nothing more to mark them.
package last_used

import (
	"os"
	"time"
)

// markInterval is how old a file's modification time is before a use sets it to now, as Go's build cache has it
// (mtimeInterval in cmd/go/internal/cache). Setting it on every use would write to the disk on every read, and a trim
// needs only to tell a file used today from one used last week.
const markInterval = time.Hour

// Mark sets the modification time of the file at path to now, when it is markInterval old or more. A file that can't
// be marked, one that isn't there or one another account owns, is left as it is and nothing is said: at worst a trim
// takes it sooner and it is made again, and it is never read wrong.
func Mark(path string, now time.Time) {
	information, statError := os.Stat(path)
	if statError != nil || now.Sub(information.ModTime()) < markInterval {
		return
	}
	// Ignored: an unmarked file is trimmed sooner and made again, never read wrong.
	_ = os.Chtimes(path, now, now)
}
