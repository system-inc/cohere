package program

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"unicode/utf8"
)

// stepsPlacedSince is, for each path, the first step on the way to it that was put where it is at or after since, or
// "" when none was: a link pointed elsewhere, or a folder or file moved into place. A path is reached through every
// folder above it, and through whatever each link among them leads to, a link again included.
//
// A stat follows links and says only what is at the end, so it can't tell that a path led somewhere else a moment ago:
// the file it finds now may have been there, untouched, for a year. What a cache keeps under a path has to be of what
// the run found there, so a path with such a step says nothing of what the run read (#7khvvt6).
//
// Putting something in another's place moves two change times, which nothing in userland can set: its own, since it was
// made or renamed, and that of the folder holding it, which lost the other. Both are asked. A folder's own time moves
// with every file added to it, and a temporary directory or a home directory above the project gains one all the time,
// but the folder holding that one stays as it was. So a run is refused for nothing only when a folder gains something
// while the one holding it does too, as when git adds a worktree beside the one a run is in and writes in both.
//
// A file system mounted over a folder moves neither time and is never told, and nor is one whose server keeps no true
// change time.
//
// A step that can't be read is taken as placed, since nothing says it wasn't. Where a platform gives no change time
// (changeTimeAndInode), no step is ever told, and on Windows a link's times are its target's, so only a moved folder
// or file is.
//
// known is the folders the caller has statted already and found unchanged since, none of them a link, which are most of
// the steps when a run is recorded.
func stepsPlacedSince(paths []string, since int64, known map[string]struct{}) []string {
	placed := make([]string, len(paths))
	workers := min(runtime.NumCPU(), 8)
	share := (len(paths) + workers - 1) / workers
	var group sync.WaitGroup
	for first := 0; first < len(paths); first += share {
		group.Add(1)
		go func() {
			defer group.Done()
			// A walk of its own, since paths beside each other in a sorted list share their folders.
			walk := pathWalk{since: since, known: known, reached: map[string]pathStep{}}
			for index := first; index < min(first+share, len(paths)); index++ {
				placed[index] = walk.reach(paths[index]).placed
			}
		}()
	}
	group.Wait()
	return placed
}

// pathWalk goes to paths a step at a time, taking each step once.
type pathWalk struct {
	since int64
	known map[string]struct{}
	// reached is where each path taken so far leads, a path without links among its folders beside one as spelled.
	reached map[string]pathStep
}

// pathStep is where a path leads: the path of what is there, free of links, and its change time. placed is the step
// that was put there since, and then the rest says nothing.
type pathStep struct {
	path               string
	changedNanoseconds int64
	placed             string
}

// reach is where path leads, by way of the folder holding it.
func (walk *pathWalk) reach(path string) pathStep {
	if step, isTaken := walk.reached[path]; isTaken {
		return step
	}
	holding := filepath.Dir(path)
	if holding == path {
		step := pathStep{path: path}
		if information, statError := os.Lstat(path); statError == nil {
			step.changedNanoseconds, _ = changeTimeAndInode(path, information)
		} else {
			step.placed = path
		}
		walk.reached[path] = step
		return step
	}
	step := walk.enter(walk.reach(holding), filepath.Base(path))
	walk.reached[path] = step
	return step
}

// enter is where name leads in the folder holding is.
func (walk *pathWalk) enter(holding pathStep, name string) pathStep {
	if holding.placed != "" {
		return holding
	}
	path := filepath.Join(holding.path, name)
	if step, isTaken := walk.reached[path]; isTaken {
		return step
	}
	if _, isKnown := walk.known[path]; isKnown {
		// Its time is left at zero, which is before any clock: nothing was put in it since, either.
		return walk.take(path, pathStep{path: path})
	}
	information, statError := os.Lstat(path)
	if statError != nil {
		return walk.take(path, pathStep{placed: path})
	}
	changed, _ := changeTimeAndInode(path, information)
	if changed >= walk.since && holding.changedNanoseconds >= walk.since {
		return walk.take(path, pathStep{placed: path})
	}
	if information.Mode()&os.ModeSymlink == 0 {
		return walk.take(path, pathStep{path: path, changedNanoseconds: changed})
	}
	target, readLinkError := os.Readlink(path)
	if readLinkError != nil {
		return walk.take(path, pathStep{placed: path})
	}
	// Taken as placed until its target is reached, so links that lead round to each other end here.
	walk.take(path, pathStep{placed: path})
	return walk.take(path, walk.follow(holding, target))
}

// follow is where a link's target leads from the folder holding the link. That folder is where the link really is, as
// the system reads a target, so ".." in one leaves it for the folder above it and not for the one in the path a reader
// spelled.
func (walk *pathWalk) follow(holding pathStep, target string) pathStep {
	current := holding
	volume := filepath.VolumeName(target)
	if filepath.IsAbs(target) {
		current = walk.reach(volume + string(filepath.Separator))
	}
	for _, name := range strings.FieldsFunc(target[len(volume):], isPathSeparator) {
		if name == ".." {
			current = walk.reach(filepath.Dir(current.path))
		} else {
			current = walk.enter(current, name)
		}
		if current.placed != "" {
			return current
		}
	}
	return current
}

// take keeps step as where path leads.
func (walk *pathWalk) take(path string, step pathStep) pathStep {
	walk.reached[path] = step
	return step
}

// isPathSeparator is os.IsPathSeparator for a whole character, since the low byte of one beyond ASCII can be a
// separator's.
func isPathSeparator(character rune) bool {
	return character < utf8.RuneSelf && os.IsPathSeparator(uint8(character))
}
