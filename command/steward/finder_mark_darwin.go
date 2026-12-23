package main

import (
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// finderWriteLag is how far a folder's time may be from the birth of its folderNotes and be that birth's own write: ten
// times the most seen, 11 ms.
const finderWriteLag = 100 * time.Millisecond

// finderLastWrote reports whether the last write to the folder at directory, at written, was Finder's own: the birth of
// its folderNotes. Finder writes them into each folder it shows or sizes, on 2026-12-21 into 56 of 88 worktrees at once
// (#trdzxfh). In 162 of their folders the folder's time was within 11 ms of its notes' birth, and in the 9 others hours
// past it, since anything added to a folder or taken out moves its time.
func finderLastWrote(directory string, written time.Time) bool {
	information, statError := os.Lstat(filepath.Join(directory, folderNotes))
	if statError != nil {
		return false
	}
	status, held := information.Sys().(*syscall.Stat_t)
	if !held || status.Birthtimespec.Sec <= 0 {
		return false
	}
	gap := written.Sub(time.Unix(status.Birthtimespec.Unix()))
	return gap.Abs() <= finderWriteLag
}
