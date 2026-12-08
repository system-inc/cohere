package main

import (
	"path/filepath"
	"strings"
)

// pathResolutions is one proof's memo of each path's real one (resolvedPath), so a reader's log, which names a line
// for every file its test touched, resolves each distinct path once rather than on every read and every comparison.
// A whole-tree reader's log can run to tens of megabytes, and resolving afresh each time costs an lstat for every
// part of every path on every comparison, minutes of a proof spent resolving the same few thousand paths.
// Every comparison a read's proof makes (wholeTreeOutside.vouched, wholeTreeRepository.read, treeRelative) asks
// through it, the fixed directories it compares against among them, so those resolve once too.
//
// It lives for one reading of one finished log, never longer: within that the file system under the paths it
// resolves holds still, so a remembered answer is the answer a fresh resolution would give, while a memo outliving
// the proof could answer stale for a path removed after a run, which resolvedPath resolves only as far up as exists.
// Each path is remembered whole, by its spelling, never as a resolved parent joined to a child, which would answer
// wrong where the child is itself a link. A nil pathResolutions remembers nothing and resolves each path afresh, as a
// caller outside a proof's reading of a log does.
type pathResolutions struct {
	// resolve is how a path is resolved the first time it is asked: resolvedPath, or a test's counting one.
	resolve func(path string) string
	known   map[string]string
}

// newPathResolutions is an empty memo that resolves each path it hasn't seen by resolve.
func newPathResolutions(resolve func(path string) string) *pathResolutions {
	return &pathResolutions{resolve: resolve, known: map[string]string{}}
}

// resolved is path with its links resolved (resolvedPath), by paths' memo when there is one.
func (paths *pathResolutions) resolved(path string) string {
	if paths == nil {
		return resolvedPath(path)
	}
	if real, isKnown := paths.known[path]; isKnown {
		return real
	}
	real := paths.resolve(path)
	paths.known[path] = real
	return real
}

// within reports whether absolute is directory or below it, each read by its real path, so a /tmp that is
// /private/tmp names one place.
func (paths *pathResolutions) within(absolute string, directory string) bool {
	relative, relativeError := filepath.Rel(paths.resolved(directory), paths.resolved(absolute))
	return relativeError == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

// onTheWayTo reports whether absolute is a directory strictly above directory, on its way down from the file system's
// root, each read by its real path: never directory itself, and never a path beside the way.
func (paths *pathResolutions) onTheWayTo(absolute string, directory string) bool {
	relative, relativeError := filepath.Rel(paths.resolved(absolute), paths.resolved(directory))
	return relativeError == nil && relative != "." && relative != ".." &&
		!strings.HasPrefix(relative, ".."+string(filepath.Separator))
}
