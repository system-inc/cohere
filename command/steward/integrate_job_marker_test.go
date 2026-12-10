package main

import (
	"strings"
	"testing"
)

// The marker is Loom's grammar, not this package's own: Loom's finisher reads `integrate-job: ` or the old
// `land-job: ` (IntegrateJobMarkers.ts in loom), and refuses a log that mixes them. Every test here reads the constant,
// so this one holds its spelling, the one word both sides agreed on (#je6yfxt).
func TestTheMarkerIsTheWordLoomReads(test *testing.T) {
	test.Parallel()
	if integrateJobMarker != "integrate-job: " {
		test.Errorf("the integrate job's marker is %q, want the word Loom reads, %q", integrateJobMarker,
			"integrate-job: ")
	}
}

// The account's word is the job's own, never a marker Loom reads, `integrate-job: ` or `land-job: `, so no reader of
// the log takes an account line for a line of the finisher's (#tp6rjn3). Every test here reads the constant, so this
// one holds it apart from the markers.
func TestTheAccountsWordIsNoMarker(test *testing.T) {
	test.Parallel()
	for _, marker := range []string{integrateJobMarker, "land-job: "} {
		if strings.HasPrefix(integrateJobAccount, marker) || strings.HasPrefix(marker, integrateJobAccount) {
			test.Errorf("the account's word %q opens as the marker %q does", integrateJobAccount, marker)
		}
	}
}
