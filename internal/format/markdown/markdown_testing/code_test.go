package markdown_testing

import (
	"testing"

	"github.com/system-inc/cohere/internal/format/oracle_testing"
)

// TestCompareKeepingCodeExcusesTheCodeAlone holds the code rule to its word (#jpejr6y): a case listed as keeping
// code passes when ours holds the input's code where the fork's answer holds its own and matches the answer
// everywhere else, and fails when its code is the fork's (stale), when it holds code the input did not write, when
// it differs from the answer outside the code, or when its code nodes are not the input's.
func TestCompareKeepingCodeExcusesTheCodeAlone(test *testing.T) {
	test.Parallel()
	input := "# Probe\n\n```ts\nconst   value=1\n```\n"
	forkOutput := "# Probe\n\n```ts\nconst value = 1;\n```\n"
	answer := oracle_testing.Answer{Output: &forkOutput}
	keepsCode := Departures{KeepsCode: true}
	if compareError := Compare(answer, input, input, keepsCode); compareError != nil {
		test.Errorf("a listed case keeping its code failed: %v", compareError)
	}
	if Compare(answer, input, input, Departures{}) == nil {
		test.Error("an unlisted case keeping its code passed")
	}
	if Compare(answer, input, forkOutput, keepsCode) == nil {
		test.Error("a listed case printing the fork's code passed, where it is stale")
	}
	if Compare(answer, input, "# Probe\n\n```ts\nconst value=1\n```\n", keepsCode) == nil {
		test.Error("a listed case printing code the input did not write passed")
	}
	if Compare(answer, input, "Probe\n=====\n\n```ts\nconst   value=1\n```\n", keepsCode) == nil {
		test.Error("a listed case differing from the fork outside its code passed")
	}
	if Compare(answer, input, "# Probe\n\n```js\nconst   value=1\n```\n", keepsCode) == nil {
		test.Error("a listed case changing its code's language passed")
	}
	if Compare(answer, input, "# Probe\n\n    const   value=1\n\n```ts\n```\n", keepsCode) == nil {
		test.Error("a listed case holding other code nodes than the input passed")
	}
}

// TestCompareKeepingCodeAndMarkersTakesBoth: a case listed with both departures puts our code in the fork's
// answer first, and then differs from it by markers alone.
func TestCompareKeepingCodeAndMarkersTakesBoth(test *testing.T) {
	test.Parallel()
	input := "Some *text*\n\n```json\n{\"a\":1}\n```\n"
	forkOutput := "Some _text_\n\n```json\n{ \"a\": 1 }\n```\n"
	answer := oracle_testing.Answer{Output: &forkOutput}
	both := Departures{KeepsMarkers: true, KeepsCode: true}
	if compareError := Compare(answer, input, input, both); compareError != nil {
		test.Errorf("a case keeping both its markers and its code failed: %v", compareError)
	}
	if Compare(answer, input, input, Departures{KeepsCode: true}) == nil {
		test.Error("a case keeping its markers passed listed only as keeping code")
	}
	if Compare(answer, input, input, Departures{KeepsMarkers: true}) == nil {
		test.Error("a case keeping its code passed listed only as keeping markers")
	}
}
