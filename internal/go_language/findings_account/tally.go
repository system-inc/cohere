package findings_account

import (
	"maps"
	"slices"
)

// Tally is what one rule's analyzer reported on one package in one run of it, each count by file. It's kept apart from
// the findings it counts and never travels with them, so a hand-off that loses some leaves the count whole.
type Tally struct {
	// Made are the findings the rule made, and Taken the host's it reported as its own in a build that took them.
	Made  map[string]int
	Taken map[string]int

	// Replaced are, of Made, those dropped for the host's findings in the same function bodies.
	Replaced map[string]int
}

// Files are every file the tally counts a finding made or taken in, sorted.
func (tally Tally) Files() []string {
	files := slices.AppendSeq(slices.Collect(maps.Keys(tally.Made)), maps.Keys(tally.Taken))
	slices.Sort(files)
	return slices.Compact(files)
}
