package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// wholeTreeOutside is what a reader's test may read outside the tree, by root and, but for its tool scripts and the
// three below, never by name (wholeTreeReadsOutside): its own temporary root, which the wrapper makes fresh for each
// run and removes after, and, for a reader that starts go, that go's root, its build cache, and in its module cache
// only the modules a judged go.sum pins. The build cache and the module cache's root are allowed whole as Go's own,
// content-addressed and versioned stores, so their listings are no input a key holds. What these allow is the test's
// own reads, the ones its log shows: a pin names what the test may read in the module cache, and can't limit what its
// go child reads there, which no log shows and the go.sum it judges pins by hash. For a reader that starts git or runs
// cc, it allows each script the job wrote for it, by name, and a stat of any name in a directory the job made for one,
// which is finding a tool on `PATH` walking each directory in turn (integrateJobRun.wholeTreeTools), and never the real
// tool beside its neighbors.
//
// Three more are allowed by name, since none is an input a key could miss (#a7n5308): the null device, which os/exec
// opens for a child's empty standard streams and which holds nothing; the reader's own keyed binary, which
// os.StartProcess logs as an open when a test starts itself again, and whose sha256 its key holds and its wrapper
// checks before it runs; and a stat, never an open, of a directory on the way from the file system's root down to the
// temporary root or the go root, which filepath.EvalSymlinks makes of each, and which says only that a directory or a
// link lies on the way to a root whose own allowance already resolves through it. In the module cache a stat, never an
// open, of a directory on the way down to a pinned version is allowed too (modulePins.onTheWayToPin), for the same
// reason.
//
// And one name is allowed above the temporary root: go.work, opened or stated in any directory strictly above it, which
// go's workspace lookup tries from a fixture under the root, and load's lister after it (#1sj7d01). Each is an absence,
// since the job refuses to run or replay any reader while a directory from its binaries folder up holds one
// (integrateJobRun.goWorkAboveReaders), so every run a key replays read none there too.
type wholeTreeOutside struct {
	temporary string
	// binary is the reader's keyed binary (keyedBinary), empty when it has none.
	binary string
	child  *wholeTreeGo
	// tools are the scripts the wrapper's `PATH` finds a reader's git and cc as, each by its whole path, none for a
	// reader that starts neither.
	tools []string
	// repository is the laid tree's repository, whose reads a reader that reads it may make as gitignore makes them
	// (wholeTreeRepository.read); nil for a reader that reads none, whose every read of it is refused.
	repository *wholeTreeRepository
	pins       modulePins
	// verdicts, verdictsPending and verdictsBinary are a reader's own folder of the job's verdict store, the pending
	// folder its wrapper hands it to write to, and its binary's sha256, which every file of its own in the store is
	// named by (verdictsVouched): each verdict it replays from there is one its test judged under the same inputs of
	// its key and the same content, so what it reads there moves no answer of the test's but how much is judged afresh
	// (#8036dsv). All empty for a reader that keeps none, whose every read there is refused as any other outside the
	// tree.
	verdicts        string
	verdictsPending string
	verdictsBinary  string
	// childReads is what the reader's go child reads in the tree (goChildReads), which its key holds by construction,
	// so its test's own reads of those files are vouched for too; nil for a reader that starts no go.
	childReads func(entryPath string) bool
}

// vouched is why outside's roots don't cover absolute, a path outside the tree, read by a stat when stat is set and
// else by an open, empty when they do.
func (outside wholeTreeOutside) vouched(absolute string, stat bool) string {
	if absolute == os.DevNull || (outside.binary != "" && resolvedPath(absolute) == resolvedPath(outside.binary)) {
		return ""
	}
	if outside.temporary != "" && withinDirectory(absolute, outside.temporary) {
		return ""
	}
	if why, isVerdicts := verdictsVouched(absolute, outside.verdicts, outside.verdictsPending,
		outside.verdictsBinary); isVerdicts {
		return why
	}
	if stat && outside.temporary != "" && onTheWayTo(absolute, outside.temporary) {
		return ""
	}
	// An absence the job's guard makes a fact before any reader runs or replays (integrateJobRun.goWorkAboveReaders):
	// go.work by that name alone, so a go.mod or any other file above the temporary root stays refused.
	if outside.temporary != "" && filepath.Base(absolute) == "go.work" &&
		onTheWayTo(filepath.Dir(absolute), outside.temporary) {
		return ""
	}
	if slices.ContainsFunc(outside.tools, func(tool string) bool {
		return resolvedPath(absolute) == resolvedPath(tool)
	}) {
		return ""
	}
	// A directory the job made holds its one script and nothing else, so a stat of any name there, LookPath asking
	// each `PATH` directory for git and cc in turn, says only that the name is or isn't that script.
	if stat && slices.ContainsFunc(outside.tools, func(tool string) bool {
		return resolvedPath(filepath.Dir(absolute)) == resolvedPath(filepath.Dir(tool))
	}) {
		return ""
	}
	if outside.child == nil {
		return "outside the tree"
	}
	if withinDirectory(absolute, outside.child.root) || slices.ContainsFunc(outside.child.buildCaches(),
		func(cache string) bool { return withinDirectory(absolute, cache) }) {
		return ""
	}
	if stat && onTheWayTo(absolute, outside.child.root) {
		return ""
	}
	if withinDirectory(absolute, outside.child.modules) {
		relative, relativeError := filepath.Rel(resolvedPath(outside.child.modules), resolvedPath(absolute))
		if relativeError != nil {
			return "in the module cache, at a path that doesn't read below it: " + relativeError.Error()
		}
		why := outside.pins.vouched(filepath.ToSlash(relative))
		if why != "" && stat && outside.pins.onTheWayToPin(filepath.ToSlash(relative)) {
			return ""
		}
		return why
	}
	return "outside the tree"
}

// withinDirectory reports whether absolute is directory or below it, each read by its real path, so a /tmp that is
// /private/tmp names one place.
func withinDirectory(absolute string, directory string) bool {
	relative, relativeError := filepath.Rel(resolvedPath(directory), resolvedPath(absolute))
	return relativeError == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

// onTheWayTo reports whether absolute is a directory strictly above directory, on its way down from the file system's
// root, each read by its real path: never directory itself, and never a path beside the way.
func onTheWayTo(absolute string, directory string) bool {
	relative, relativeError := filepath.Rel(resolvedPath(absolute), resolvedPath(directory))
	return relativeError == nil && relative != "." && relative != ".." &&
		!strings.HasPrefix(relative, ".."+string(filepath.Separator))
}
