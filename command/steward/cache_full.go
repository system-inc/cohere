package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// A run that starts while the Go build cache is full of recent work says so, and that a box can take it (#btdacmh).
//
// The trim spares what any build used in the last cacheTrimSpare, so when that alone nearly fills the cap, the only
// thing that keeps the disk from filling is fewer builds here. Nobody starting one can see that. So a trim that leaves
// the cache nearly full writes its size down (cacheFullNote), and each run that starts soon after says it in one line.
// It never refuses: whoever starts the run knows whether it has to run on this machine.

// cacheFullNote is the file in the pool's directory holding the size in bytes a trim left the cache at, there while
// that was nearly the whole cap.
const cacheFullNote = "gocache.full"

// cacheFullEighthsOfCap is how full a trim leaves the cache, in eighths of the cap, before a run says so: 56 GB at the
// default cap, halfway from the size a trim aims for (cacheTargetQuartersOfCap) to the cap itself.
const cacheFullEighthsOfCap = 7

// cacheFullLifetime is how long a note is believed: three looks at the cache, so one left behind when looks stop, as
// under a quiet window, soon says nothing.
const cacheFullLifetime = 3 * cacheTrimInterval

// noteCacheAfterTrim writes the size a trim left the cache at into the note when it is nearly all of capBytes, and
// takes the note away when it isn't.
func noteCacheAfterTrim(directory string, left int64, capBytes int64) {
	if clearCacheFullNote(directory, left, capBytes) {
		return
	}
	// Written beside it and renamed into place, so a run never reads half a number.
	temporary := filepath.Join(directory, "."+cacheFullNote)
	if os.WriteFile(temporary, []byte(strconv.FormatInt(left, 10)+"\n"), 0o644) == nil {
		// Ignored: a note that isn't there says nothing, and the trim's own line holds the size.
		_ = os.Rename(temporary, filepath.Join(directory, cacheFullNote))
	}
}

// clearCacheFullNote takes the note away when size is under cacheFullEighthsOfCap of capBytes, and reports whether it
// is. A look that finds the cache under its cap calls it alone: the size it reads says the cache is no longer nearly
// full, but not, when it is, how much of it is recent, which only a trim learns.
func clearCacheFullNote(directory string, size int64, capBytes int64) bool {
	if size >= capBytes/8*cacheFullEighthsOfCap {
		return false
	}
	// Ignored: most looks find no note, and one that can't be removed stops being believed in cacheFullLifetime.
	_ = os.Remove(filepath.Join(directory, cacheFullNote))
	return true
}

// cacheFullSaid is what a run starting now says of a cache a trim left nearly full, or nothing: when there is no note,
// when it is older than cacheFullLifetime or doesn't read, and for a commit gate, which runs on this machine whatever
// the cache holds.
func cacheFullSaid(directory string, commitGate bool, now time.Time) string {
	if commitGate {
		return ""
	}
	path := filepath.Join(directory, cacheFullNote)
	information, statError := os.Stat(path)
	if statError != nil || now.Sub(information.ModTime()) > cacheFullLifetime {
		return ""
	}
	contents, readError := os.ReadFile(path)
	if readError != nil {
		return ""
	}
	left, parseError := strconv.ParseInt(strings.TrimSpace(string(contents)), 10, 64)
	if parseError != nil {
		return ""
	}
	return fmt.Sprintf("this machine's Go cache holds %s of work from the last two hours, which no trim can take, so "+
		"each build here leaves the disk less room; unless this has to run here, a Loom box can run it: "+
		"ahra loom job '<command>' --kind proof --task <id> --title \"<what it proves>\" --at cohere@<commit>",
		gigabytes(left))
}
