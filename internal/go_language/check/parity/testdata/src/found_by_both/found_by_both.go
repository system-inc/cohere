// Package found_by_both holds cases marked found by both that both sides find, one under a `//line` directive naming
// another file, where a finding is placed and so the case must be.
package found_by_both

func shared() {}

// Found by both: a call to shared.
func called() {
	shared()
}

// Found by both: a call to shared, in the file the directive names.
//
//line elsewhere.go:20
func calledElsewhere() {
	shared()
}
