package main

import (
	"path/filepath"
	"strings"
)

// wholeTreeOutside is what a reader's test may read outside the tree, by root and never by name
// (wholeTreeReadsOutside): its own temporary root, which the wrapper makes fresh for each run and removes after, and,
// for a reader that starts go, that go's root, its build cache, and in its module cache only the modules a judged
// go.sum pins.
type wholeTreeOutside struct {
	temporary string
	child     *wholeTreeGo
	pins      modulePins
}

// vouched is why outside's roots don't cover absolute, a path outside the tree, empty when they do.
func (outside wholeTreeOutside) vouched(absolute string) string {
	if outside.temporary != "" && withinDirectory(absolute, outside.temporary) {
		return ""
	}
	if outside.child == nil {
		return "outside the tree"
	}
	if withinDirectory(absolute, outside.child.root) || withinDirectory(absolute, outside.child.cache) {
		return ""
	}
	if withinDirectory(absolute, outside.child.modules) {
		relative, relativeError := filepath.Rel(resolvedPath(outside.child.modules), resolvedPath(absolute))
		if relativeError != nil {
			return "in the module cache, at a path that doesn't read below it: " + relativeError.Error()
		}
		return outside.pins.vouched(filepath.ToSlash(relative))
	}
	return "outside the tree"
}

// withinDirectory reports whether absolute is directory or below it, each read by its real path, so a /tmp that is
// /private/tmp names one place.
func withinDirectory(absolute string, directory string) bool {
	relative, relativeError := filepath.Rel(resolvedPath(directory), resolvedPath(absolute))
	return relativeError == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}
