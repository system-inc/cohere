//go:build !unix

package main

import "time"

// verifyKeptFile proves nothing here, where a stat's fields aren't read: every entry holds the zero stat, so the
// checkout writes every file, correct and slow. The machines the house develops and runs jobs on are Unix.
func verifyKeptFile(string, keptBlob, []byte, func(path string), func() time.Time) (keptStat, bool) {
	return keptStat{}, false
}

// verifyKeptLink proves nothing here, as verifyKeptFile proves nothing.
func verifyKeptLink(string, keptBlob) (keptStat, bool) {
	return keptStat{}, false
}
