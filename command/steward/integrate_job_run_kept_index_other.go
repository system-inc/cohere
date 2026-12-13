//go:build !unix

package main

import (
	"os"
	"time"
)

// verifyKeptFile proves nothing here, where a stat's fields aren't read: every entry holds the zero stat, so the
// checkout writes every file, correct and slow. The machines the house develops and runs jobs on are Unix.
func verifyKeptFile(*os.Root, string, keptBlob, []byte, func(path string), func() time.Time) (keptStat, bool) {
	return keptStat{}, false
}

// confirmKeptFile proves nothing here, as verifyKeptFile proves nothing, so the stamp after the checkout reads every
// file it wrote as differing, and a kept tree is copied afresh.
func confirmKeptFile(
	*os.Root,
	string,
	keptBlob,
	[]byte,
	func(path string),
	func(path string),
	func() time.Time,
	bool,
) bool {
	return false
}

// keptChangedAt reads nothing here, so the stamp after the checkout has no change time to wait on.
func keptChangedAt(string) (time.Time, bool) {
	return time.Time{}, false
}

// verifyKeptLink proves nothing here, as verifyKeptFile proves nothing.
func verifyKeptLink(string, keptBlob) (keptStat, bool) {
	return keptStat{}, false
}
