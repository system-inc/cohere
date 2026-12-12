package main

import (
	"strconv"
	"strings"
)

// boxStep is one step of the tests' run, as the report's test parts read it (testPartsOfSteps): its name, `tests` the
// plain job, `sharded:<package>` a sharded package's, `beside` the stage's wall when the jobs ran at once, and in the
// -race half (race) `race`, `race-runs` or `race-sharded:<package>`; its seconds; and whether it ran beside others.
// The script says each in a line (boxStepMarker, readBoxSteps); the library's road reads them from its go tests
// (libraryBoxSteps).
type boxStep struct {
	name    string
	seconds float64
	race    bool
	beside  bool
}

// readBoxSteps is every step output, the tests' script's, said it ended (boxStepMarker), in order, those after
// boxRaceMarker the -race half's. A step line that names no step, or whose seconds don't read as a count of them, is
// passed over.
func readBoxSteps(output []byte) []boxStep {
	steps := []boxStep{}
	race := false
	for line := range strings.SplitSeq(string(output), "\n") {
		if line == boxRaceMarker {
			race = true
			continue
		}
		step, isStep := strings.CutPrefix(line, boxStepMarker)
		if !isStep {
			continue
		}
		fields := strings.Fields(step)
		if len(fields) < 2 {
			continue
		}
		seconds, parseError := strconv.ParseFloat(fields[1], 64)
		if parseError != nil || seconds < 0 {
			continue
		}
		steps = append(steps, boxStep{name: fields[0], seconds: seconds, race: race,
			beside: len(fields) >= 3 && fields[2] == boxStepBeside})
	}
	return steps
}
