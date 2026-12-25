package main

// performanceSince is how far a row had crept, in percent, since the record of main at Commit, when a landing last said
// so. IsNew marks the landing that says it: every landing after carries what was said, so none says it again until the
// row has crept another whole bound past it.
//
// From is what the row counted in that oldest record, and At what it counted when it was said. The oldest record goes
// as Loom lets old ones go, and the same creep read against each new one would be news every time, so what was said is
// held to the row's own counts and never to whichever record is the oldest now.
type performanceSince struct {
	Percent float64           `json:"percent"`
	Commit  string            `json:"commit"`
	From    performanceCounts `json:"from"`
	At      performanceCounts `json:"at"`
	IsNew   bool              `json:"isNew,omitempty"`
}

// performanceCounts is what a row's runs counted, by their medians.
type performanceCounts struct {
	Instructions int64 `json:"instructions"`
	Cycles       int64 `json:"cycles"`
}

// performanceCountsOf is what row counted. Its row is one performanceRowProblem let through, so it has both counts.
func performanceCountsOf(row performanceRow) performanceCounts {
	return performanceCounts{Instructions: row.Instructions.Median, Cycles: row.Cycles.Median}
}

// isOver is whether what was said of a row is over, now that it counts now: neither count is more than
// performanceCreepForgotten of its bound above what it was before the row crept. One that holds no counts, as a record
// from before they were kept does, says nothing of where the row was, so it is over too.
func (said performanceSince) isOver(now performanceCounts, instructionsBound float64, cyclesBound float64) bool {
	if said.From.Instructions <= 0 || said.From.Cycles <= 0 {
		return true
	}
	return percentChanged(now.Instructions, said.From.Instructions) < performanceCreepForgotten*instructionsBound &&
		percentChanged(now.Cycles, said.From.Cycles) < performanceCreepForgotten*cyclesBound
}

// isPassed is whether a row that counts now has crept another whole bound, level, past what was said, by decider, the
// count that decides it now.
func (said performanceSince) isPassed(now performanceCounts, decider performanceDecider, level float64) bool {
	if decider == performanceByCycles {
		return percentChanged(now.Cycles, said.At.Cycles) >= level
	}
	return percentChanged(now.Instructions, said.At.Instructions) >= level
}
