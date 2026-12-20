package markdown

import (
	"testing"

	"github.com/system-inc/cohere/internal/format/markdown/markdown_testing"
	"github.com/system-inc/cohere/internal/format/oracle_testing"
	"github.com/system-inc/cohere/internal/testing/format_testing"
)

// delimiterSweep is the slice of TestExhaustiveDelimitersMatchOracle's sweep that is recorded: every string of up
// to three of `a`, `*`, `_`, space and `.`, bare, inside emphasis and strong, and between two words, 775 inputs.
// The escapes word.js adds to delimiter runs depend on which side of a run is flanking, and three characters
// already put a run at the start, the end and the middle of a word. The whole sweep went to five characters,
// some 19,500 inputs against the live oracle, an opt-in run; its answers would have been many times the size a
// committed file may be.
func delimiterSweep() []string {
	alphabet := []string{"a", "*", "_", " ", "."}
	var inputs []string
	var extend func(prefix string, length int)
	extend = func(prefix string, length int) {
		if prefix != "" {
			inputs = append(inputs, prefix, "*"+prefix+"*", "**"+prefix+"**", "_"+prefix+"_", "x "+prefix+" y")
		}
		if length == 3 {
			return
		}
		for _, letter := range alphabet {
			extend(prefix+letter, length+1)
		}
	}
	extend("", 0)
	return inputs
}

// delimiterKeptCount and delimiterKeptRows are the sweep's inputs whose answers are kept (#1mcvp3r): the first
// delimiterKeptCount, and past them the ones named. Of 56 mutants planted in the printer, six were caught here,
// by 140 of the 775 inputs, and four of them by TestFormatFixturesMatchOracle too. The first 48 hold the first
// catch of one and the clean cases, inputs 52, 57 and 62 the first catches of three more, input 206, `***_*`,
// the first to catch a `_` that starts the text of an emphasis left unescaped, and input 711, `*._.*`, the only
// one but 712 to catch a `_` between punctuation, flanking on both sides, left unescaped. Nothing else in the
// package catches those last two.
var (
	delimiterKeptCount = 48
	delimiterKeptRows  = []int{52, 57, 62, 206, 711}
)

// delimiterSweepKeepingSpacing are the kept inputs holding a run of spaces in prose, which the fork prints as one
// space and ours keeps as written (#jpejr6y) (see markdown_testing.Compare).
var delimiterSweepKeepingSpacing = map[string]bool{
	"x aa  y": true,
}

// delimiterSweepKeepingMarkers are the kept inputs whose emphasis or strong markers the fork rewrites and ours
// keeps as written (#ztfxyw0): each differs from the fork's answer by markers alone, and keeps the input's (see
// markdown_testing.Compare).
var delimiterSweepKeepingMarkers = map[string]bool{
	"*a*":     true,
	"*aa*":    true,
	"*aaa*":   true,
	"*aa**":   true,
	"*aa_*":   true,
	"*aa.*":   true,
	"*a**":    true,
	"*a***":   true,
	"**a* **": true,
	"**a*.**": true,
	"***_*":   true,
	"*._.*":   true,
}

// TestDelimiterSweepMatchesOracle formats the kept inputs of the sweep's slice and compares each with the
// embedded Prettier's recorded answer, under the default options as the sweep ran. An input the oracle refuses
// was skipped by the sweep, and is here.
func TestDelimiterSweepMatchesOracle(test *testing.T) {
	test.Parallel()
	sweep := delimiterSweep()
	if len(sweep) != 775 {
		test.Fatalf("the sweep's slice holds %d inputs, not the 775 that were recorded", len(sweep))
	}
	inputs := sweep[:delimiterKeptCount:delimiterKeptCount]
	for _, row := range delimiterKeptRows {
		inputs = append(inputs, sweep[row])
	}
	// The oracle's answers, recorded (see oracle_testing), so no JavaScript runs here.
	formatter := oracle_testing.Open(test, test.Name()).Formatter(format_testing.StandardForPrinterTests())
	failures := 0
	for _, input := range inputs {
		expected := formatter.Format("fixture.md", input)
		if expected.Refused() {
			continue
		}
		actual, formatError := Format(input, format_testing.StandardForPrinterTests(), nil)
		if formatError != nil {
			failures++
			if failures <= 20 {
				test.Errorf("%q: %v", input, formatError)
			}
			continue
		}
		departures := markdown_testing.Departures{
			KeepsMarkers: delimiterSweepKeepingMarkers[input],
			KeepsSpacing: delimiterSweepKeepingSpacing[input],
		}
		compareError := markdown_testing.Compare(expected, input, actual, departures)
		if compareError != nil {
			failures++
			if failures <= 20 {
				test.Errorf("%q: %v", input, compareError)
			}
		}
	}
	if failures > 0 {
		test.Errorf("%d of %d inputs differ", failures, len(inputs))
	}
}
