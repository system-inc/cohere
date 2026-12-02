// Package adjudicated_found_by_neither is a differences fixture recording a finding the port alone makes, beside a
// case marked found by both that neither side finds.
package adjudicated_found_by_neither

func gained() {}

// The port alone finds a call to gained.
func calls() {
	gained() // port finds: call to gained
}

// Found by both: no call at all, so both sides find nothing here and agree.
func uncalled() {}
