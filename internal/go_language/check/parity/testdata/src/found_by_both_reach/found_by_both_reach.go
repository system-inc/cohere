// Package found_by_both_reach holds a case of each shape a marker that is no declaration's doc takes, each found by
// both on a line past the marker's own: a group of statements, a trailing comment on the specification it ends, a doc
// a blank line splits from its function, and one under a `//line` directive.
package found_by_both_reach

func shared() int { return 0 }

func statements() {
	// Found by both: the statements below, through the line before the next marker.
	shared()
	// Found by neither: nothing called.
	_ = 0
}

var (
	first = shared() +
		1 // Found by both: a trailing comment on the specification it ends, as an import's sits on its own.
	second = 1
)

// Found by both: a doc a blank line splits from its function.

func split() {
	shared()
}

//line moved.go:40
// Found by both: a split doc a line directive opens, which moves the marker with the function, since the directive
// is no part of it.

func movedSplit() {
	shared()
}
