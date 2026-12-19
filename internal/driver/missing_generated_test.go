package driver

import (
	"testing"
)

// A hold fails the verdict on its own, whatever else the run found, so no run passes while one is in force
// (#zhgt22a). TypeScript's holds come with a type error today, which fails the run too, so the hold's own term is
// held here alone.
func TestAHoldAloneFailsTheVerdict(test *testing.T) {
	test.Parallel()
	held := runSummary{Gaps: runGaps{Held: &heldGap{Files: 1}}}
	if !held.failed() {
		test.Error("a summary holding a file passed")
	}
	if (runSummary{}).failed() {
		test.Error("a summary with nothing held, found or missed failed")
	}
}
