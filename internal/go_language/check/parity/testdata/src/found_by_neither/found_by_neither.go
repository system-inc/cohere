// Package found_by_neither holds a call both sides find, so the comparison has findings, beside a case marked found by
// both that neither finds, which proves nothing.
package found_by_neither

func shared() {}

func calls() {
	shared()
}

// Found by both: no call at all, so both sides find nothing here and agree.
func uncalled() {}
