package main

import (
	"fmt"

	"github.com/system-inc/steward-go/source/steward"
)

// generateStepCoverage is the name of generate's last step, which says how many of its generators were checked.
const generateStepCoverage = "Coverage"

// generateCoverage is what generate's Coverage step reads once every generator's step has run: how many generators the
// run declares, how many of those are skipped, and whether a generator that ran changed a file it owns. Each project
// builds its generate afresh (cohereProject), so the tally is one run's.
type generateCoverage struct {
	// declared is how many generators the run declares, run and skipped.
	declared int
	// skipped is how many of them are skipped for what the box lacks.
	skipped int
	// drifted is whether a generator that ran wrote or removed a file it owns, set by that generator's step.
	drifted bool
}

// run is the Coverage step. With no generator skipped it passes. With any skipped the run checked only part of the
// generated files, so the step ends it NotNow, exit 75, counting them: the box lacks what they need, and one that holds
// it may pass. The library fails a run on its drift only when no step ended it otherwise, so after a drift the step
// ends Skipped with the same count instead, and the run fails, exit 1: NotNow never hides a red.
func (coverage *generateCoverage) run(_ *steward.Context) error {
	if coverage.skipped == 0 {
		return nil
	}
	checked := fmt.Sprintf("%d of %d generators checked, %d skipped for what this box lacks",
		coverage.declared-coverage.skipped, coverage.declared, coverage.skipped)
	if coverage.drifted {
		return steward.Skip(checked + "; the drift above fails the run")
	}
	return steward.NotNow(checked + ": not every generated file is checked")
}
