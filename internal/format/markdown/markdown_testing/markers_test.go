package markdown_testing

import (
	"testing"

	"github.com/system-inc/cohere/internal/format/oracle_testing"
)

// TestMarkersSwappedRefusesAnyOtherDifference holds the swap check to its word: markers traded byte for byte
// pass, and a length change, an escape, a marker that became another character, or a doubled marker fail.
func TestMarkersSwappedRefusesAnyOtherDifference(test *testing.T) {
	test.Parallel()
	for _, pair := range []struct{ fork, ours string }{
		{"_a_", "*a*"},
		{"**a**", "__a__"},
		{"_**a**_", "***a***"},
		{"a _b_ c", "a _b_ c"},
	} {
		if swappedError := MarkersSwapped(pair.fork, pair.ours); swappedError != nil {
			test.Errorf("%q beside %q: %v", pair.ours, pair.fork, swappedError)
		}
	}
	for _, pair := range []struct{ fork, ours string }{
		{"_a_", "*a**"},
		{"_a_", `\*a*`},
		{"_a_", "-a-"},
		{"_a_", "*a_b"},
	} {
		if MarkersSwapped(pair.fork, pair.ours) == nil {
			test.Errorf("%q beside %q passed as markers swapped", pair.ours, pair.fork)
		}
	}
}

// TestMarkersAsWrittenRefusesAChangedMarkerOrParse holds the input check to its word: the input's own markers on
// the same nesting pass, and a marker the input did not use, or markers that parse to other emphasis, fail.
func TestMarkersAsWrittenRefusesAChangedMarkerOrParse(test *testing.T) {
	test.Parallel()
	for _, pair := range []struct{ input, ours string }{
		{"*a*", "*a*"},
		{"__a__ and *b*", "__a__ and *b*"},
		{"\ufeffSome *text*\r\nacross", "\ufeffSome *text*\nacross"},
	} {
		if writtenError := MarkersAsWritten(pair.input, pair.ours); writtenError != nil {
			test.Errorf("%q from %q: %v", pair.ours, pair.input, writtenError)
		}
	}
	for _, pair := range []struct{ input, ours string }{
		// The fork's own choice, which this rule departs from.
		{"*a*", "_a_"},
		{"__a__", "**a**"},
		// The same markers parsed into other emphasis: `1**_2_**3` is text around emphasis, and the fork's
		// `1***2***3` is strong emphasis.
		{"1**_2_**3", "1***2***3"},
		// A marker that no longer opens anything.
		{"a *b* c", `a \*b\* c`},
	} {
		if MarkersAsWritten(pair.input, pair.ours) == nil {
			test.Errorf("%q from %q passed as written", pair.ours, pair.input)
		}
	}
}

// TestCompareHoldsTheListBothWays: an unlisted case must match the fork's answer, a listed one must differ from it
// by markers kept as written, and a listed one that matches it again is stale.
func TestCompareHoldsTheListBothWays(test *testing.T) {
	test.Parallel()
	forkOutput := "_a_"
	answer := oracle_testing.Answer{Output: &forkOutput}
	none, keepsMarkers := Departures{}, Departures{KeepsMarkers: true}
	if compareError := Compare(answer, "*a*", "_a_", none); compareError != nil {
		test.Errorf("an unlisted case matching the fork failed: %v", compareError)
	}
	if Compare(answer, "*a*", "*a*", none) == nil {
		test.Error("an unlisted case differing from the fork passed")
	}
	if compareError := Compare(answer, "*a*", "*a*", keepsMarkers); compareError != nil {
		test.Errorf("a listed case keeping its marker failed: %v", compareError)
	}
	if Compare(answer, "*a*", "_a_", keepsMarkers) == nil {
		test.Error("a listed case matching the fork again passed, where it is stale")
	}
	if Compare(answer, "_a_", "*a*", keepsMarkers) == nil {
		test.Error("a listed case printing a marker its input did not use passed")
	}
}
