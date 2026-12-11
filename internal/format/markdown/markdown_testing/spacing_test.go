package markdown_testing

import (
	"testing"

	"github.com/system-inc/cohere/internal/format/oracle_testing"
)

// TestCompareKeepingSpacingExcusesTheRunsAlone holds the spacing rule to its word (#jpejr6y): a case listed as
// keeping spacing passes when ours keeps the input's runs of spaces and tabs where the fork prints one space and
// matches the answer everywhere else, and fails when it prints the fork's spacing (stale), a run the input did not
// write, other text, or a difference outside its runs.
func TestCompareKeepingSpacingExcusesTheRunsAlone(test *testing.T) {
	test.Parallel()
	input := "# Probe\n\nOne.  Two\tthree.\n"
	forkOutput := "# Probe\n\nOne. Two three.\n"
	answer := oracle_testing.Answer{Output: &forkOutput}
	keepsSpacing := Departures{KeepsSpacing: true}
	if compareError := Compare(answer, input, input, keepsSpacing); compareError != nil {
		test.Errorf("a listed case keeping its spacing failed: %v", compareError)
	}
	if Compare(answer, input, input, Departures{}) == nil {
		test.Error("an unlisted case keeping its spacing passed")
	}
	if Compare(answer, input, forkOutput, keepsSpacing) == nil {
		test.Error("a listed case printing the fork's spacing passed, where it is stale")
	}
	if Compare(answer, input, "# Probe\n\nOne.   Two\tthree.\n", keepsSpacing) == nil {
		test.Error("a listed case printing a run the input did not write passed")
	}
	if Compare(answer, input, "# Probe\n\nOne.  Two\tthree!\n", keepsSpacing) == nil {
		test.Error("a listed case changing its text passed")
	}
	if Compare(answer, input, "Probe\n=====\n\nOne.  Two\tthree.\n", keepsSpacing) == nil {
		test.Error("a listed case differing from the fork outside its runs passed")
	}
	if compareError := ProseAsWritten("One  two\nthree\n", "One  two three\n"); compareError != nil {
		test.Errorf("a line break joined into a space failed: %v", compareError)
	}
	indented := "One\n    two\n"
	forkJoined := "One\ntwo\n"
	indentedAnswer := oracle_testing.Answer{Output: &forkJoined}
	if compareError := Compare(indentedAnswer, indented, indented, keepsSpacing); compareError != nil {
		test.Errorf("a listed case keeping a line's indentation failed: %v", compareError)
	}
	if Compare(indentedAnswer, indented, forkJoined, keepsSpacing) == nil {
		test.Error("a listed case printing the fork's indentation passed, where it is stale")
	}
}

// TestCompareKeepingSpacingAndMarkersTakesBoth: a case listed with both departures makes its runs one space on both
// sides first, and then differs from the fork's answer by markers alone.
func TestCompareKeepingSpacingAndMarkersTakesBoth(test *testing.T) {
	test.Parallel()
	input := "Some *text*  here\n"
	forkOutput := "Some _text_ here\n"
	answer := oracle_testing.Answer{Output: &forkOutput}
	both := Departures{KeepsMarkers: true, KeepsSpacing: true}
	if compareError := Compare(answer, input, input, both); compareError != nil {
		test.Errorf("a case keeping both its markers and its spacing failed: %v", compareError)
	}
	if Compare(answer, input, input, Departures{KeepsSpacing: true}) == nil {
		test.Error("a case keeping its markers passed listed only as keeping spacing")
	}
	if Compare(answer, input, input, Departures{KeepsMarkers: true}) == nil {
		test.Error("a case keeping its spacing passed listed only as keeping markers")
	}
}
