package main

import "testing"

// The marker is Loom's grammar, not this package's own: Zach's finisher reads `integrate-job: ` or the old
// `land-job: ` (IntegrateJobMarkers.ts in loom), and refuses a log that mixes them. Every test here reads the constant,
// so this one holds its spelling, the one word both sides agreed on (#je6yfxt).
func TestTheMarkerIsTheWordZachReads(test *testing.T) {
	test.Parallel()
	if integrateJobMarker != "integrate-job: " {
		test.Errorf("the integrate job's marker is %q, want the word Zach reads, %q", integrateJobMarker,
			"integrate-job: ")
	}
}
