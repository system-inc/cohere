//go:build unix

package main

import (
	"encoding/json"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// roundsOfMemory is record with its cold reference row's two rounds given the memory of a run that may use limit
// gigabytes, half of what was free, and whose peaks reached so many percent of it.
func roundsOfMemory(record performanceFile, limit int64, percents ...int64) performanceFile {
	changed := copiedRecord(record)
	changed.Checks.Cold.Reference.Memory = nil
	for _, percent := range percents {
		changed.Checks.Cold.Reference.Memory = append(changed.Checks.Cold.Reference.Memory, performanceMemory{
			LimitBytes: limit << 30, AvailableBytes: 2 * limit << 30, PeakBytes: (limit << 30) * percent / 100})
	}
	return changed
}

// raisedMemory is record with the last of its cold reference row's rounds having its limit raised to raised gigabytes.
func raisedMemory(record performanceFile, raised int64) performanceFile {
	changed := copiedRecord(record)
	rounds := slices.Clone(changed.Checks.Cold.Reference.Memory)
	rounds[len(rounds)-1].RaisedToBytes = raised << 30
	changed.Checks.Cold.Reference.Memory = rounds
	return changed
}

// A row timed on a Mac short of memory, on either side, gets no verdict and says so with how much was free, though its
// instructions moved 12%, as Sun1's did (#0v38gvz), and the rows beside it are judged as ever. One round of two is
// enough. With room on both sides the same 12% is slower. Where no row is compared, a short row is said all the same.
func TestAMacShortOfMemoryIsNeverReadAsASlowerCohere(test *testing.T) {
	test.Parallel()
	reference := measuredReference(test)
	landed := previousPerformance(test, performancePreviousCommit, performanceBox,
		performanceSpreadOf(9800, 9700, 9900), performanceSpreadOf(39200, 38800, 39600))
	current := copiedRecord(landed)
	current.Commit, current.Tools.Binary = performanceFixtureCommit, performanceFixtureBinary
	counts := *current.Checks.Cold.Reference.Instructions
	dearer := performanceSpreadOf(counts.Median*112/100, counts.Minimum*112/100, counts.Maximum*112/100)
	current.Checks.Cold.Reference.Instructions = &dearer
	short := func(reached int, side performanceSide) performanceUncompared {
		where := map[performanceSide]string{performanceLastSide: " in main's record"}[side]
		return performanceUncompared{Reason: performanceShortOfMemory, Side: side, FreeBytes: 20 << 30,
			LimitBytes: 10 << 30, PeakPercent: reached,
			Said: "ran on a Mac short of memory" + where + ": 20.0 GB were free, so cohere held itself under 10.0 " +
				"GB, and it reached " + strconv.Itoa(reached) + "% of that, where Go's collector takes many more " +
				"instructions"}
	}
	// A raised limit is short whatever the peak, and the round it was raised in is the one said.
	raised := short(40, performanceThisSide)
	raised.RaisedToBytes = 16 << 30
	raised.Said = "ran on a Mac short of memory: 20.0 GB were free, so cohere held itself under 10.0 GB, and it " +
		"reached 40% of that, and went on in Go's own collector under 16.0 GB, which is more work"
	for _, row := range []struct {
		name              string
		current, previous performanceFile
		handed            bool
		// why is what uncompared says of the row, empty when it is compared.
		why performanceUncompared
	}{
		{"short here", roundsOfMemory(current, 10, 98, 98), landed, true, short(98, performanceThisSide)},
		{"short in one round here", roundsOfMemory(current, 10, 80, 96), landed, true, short(96, performanceThisSide)},
		{"short in main's record", current, roundsOfMemory(landed, 10, 99, 98), true,
			short(99, performanceLastSide)},
		{"short on both sides", roundsOfMemory(current, 10, 98, 97), roundsOfMemory(landed, 10, 99, 98), true,
			short(98, performanceThisSide)},
		{"at the least that is short", roundsOfMemory(current, 10, 95, 60), landed,
			true, short(95, performanceThisSide)},
		{"its limit raised here", raisedMemory(roundsOfMemory(current, 10, 98, 40), 16), landed, true, raised},
		{"near its limit with room", roundsOfMemory(current, 10, 94, 93), roundsOfMemory(landed, 10, 93, 94),
			true, performanceUncompared{}},
		{"room on both sides", current, landed, true, performanceUncompared{}},
		{"short here, with no baseline", roundsOfMemory(current, 10, 98, 98), landed,
			false, short(98, performanceThisSide)},
	} {
		read := performanceCompared(row.current, performanceBaseline{record: row.previous, found: row.handed})
		uncompared := map[string]performanceUncompared{}
		compared := map[string]float64{"cold.root": 0, "cold.reference": 12, "warm.reference": 0}
		if row.why.Reason != "" {
			uncompared["cold.reference"] = row.why
			delete(compared, "cold.reference")
		}
		if !row.handed {
			clear(compared)
		}
		if !maps.Equal(read.Uncompared, uncompared) || !maps.Equal(read.Compared, compared) {
			test.Errorf("%s: compared reads %v and uncompared %+v, want %v and %+v", row.name, read.Compared,
				read.Uncompared, compared, uncompared)
		}
		said := "cold " + reference.Tag + " " + row.why.Said
		if row.why.Reason == "" {
			said = "cold " + reference.Tag + " +12.0% by instructions (slower), "
		}
		if !strings.Contains(read.Note, said) || row.why.Reason != "" && strings.Contains(read.Note, "slower") {
			test.Errorf("%s: the note doesn't say %q alone:\n%s", row.name, said, read.Note)
		}
	}
}

// The whole road, `steward measure` over the stand-in Shackler whose cold runs at the root reached 98% of their limit:
// the record keeps every round's memory and says in uncompared why the row has no verdict, by the name Loom reads, and
// the log says how near its limit each row came.
func TestAMeasurementOnAMacShortOfMemorySaysSo(test *testing.T) {
	test.Parallel()
	reference := measuredReference(test)
	fixture := newPerformanceFixture(test, true)
	said := shacklerSays([]int64{9900, 9700, 9800})
	for _, round := range []string{"1", "2", "3"} {
		said = strings.Replace(said, "memory cold root "+round+" 17179869184 34359738368 - 8589934592\n",
			"memory cold root "+round+" 10737418240 21474836480 - 10522669875\n", 1)
	}
	writeFixtureFile(test, filepath.Join(fixture.replies, performanceBox+".run"), said)
	_, output, _, measureError := fixture.measuring(baselineSetting(test, previousPerformance(test,
		performancePreviousCommit, performanceBox, performanceSpreadOf(9800, 9700, 9900),
		performanceSpreadOf(39200, 38800, 39600))))
	if measureError != nil {
		test.Fatalf("the measurement failed (%v):\n%s", measureError, output)
	}
	record := struct {
		Compared   map[string]float64        `json:"compared"`
		Uncompared map[string]map[string]any `json:"uncompared"`
		Checks     struct {
			Cold struct {
				Root struct {
					Memory []map[string]int64 `json:"memory"`
				} `json:"root"`
			} `json:"cold"`
		} `json:"checks"`
	}{}
	at := strings.Index(output, "\n{\n")
	if at < 0 {
		test.Fatalf("the measurement printed no record:\n%s", output)
	}
	if decodeError := json.NewDecoder(strings.NewReader(output[at:])).Decode(&record); decodeError != nil {
		test.Fatalf("the record doesn't read: %v\n%s", decodeError, output)
	}
	// As Loom reads them: the reason and side it knows, and the numbers its sentence uses.
	want := map[string]any{"reason": "ShortOfMemory", "side": "This", "freeBytes": 21474836480.0,
		"limitBytes": 10737418240.0, "peakPercent": 98.0,
		"said": "ran on a Mac short of memory: 20.0 GB were free, so cohere held itself under 10.0 GB, and it " +
			"reached 98% of that, where Go's collector takes many more instructions"}
	if len(record.Uncompared) != 1 || !maps.Equal(record.Uncompared["cold.root"], want) || len(record.Compared) != 2 {
		test.Errorf("the record compares %v and says %v of the rest, want two rows and %v of the cold root",
			record.Compared, record.Uncompared, want)
	}
	rounds := record.Checks.Cold.Root.Memory
	if len(rounds) != 3 || !maps.Equal(rounds[2], map[string]int64{"limitBytes": 10737418240,
		"availableBytes": 21474836480, "peakBytes": 10522669875}) {
		test.Errorf("the record keeps the root's memory as %v, want three rounds of it", rounds)
	}
	if grown := "steward: more memory than main's last landing: cold root holds 9.8 GB where main's last held " +
		"8.0 GB, 22.5% more\n"; !strings.Contains(output, grown) {
		test.Errorf("the log doesn't say %q:\n%s", grown, output)
	}
	if log := "steward: Shackler, the most of its memory limit each row reached: cold root 98% with 20.0 GB free, " +
		"cold " + reference.Tag + " 50% with 32.0 GB free, warm " + reference.Tag +
		" 50% with 32.0 GB free\n"; !strings.Contains(output, log) {
		test.Errorf("the log doesn't say %q:\n%s", log, output)
	}
}

// The log says each row whose peak is more than 10% over main's last at the same tree, whether or not it was short of
// memory, so a change that makes cohere hold much more can't hide behind a Mac short of it. Against another reference,
// another Mac or no baseline there is nothing to say it by.
func TestTheLogSaysARowThatHoldsMuchMoreMemory(test *testing.T) {
	test.Parallel()
	reference := measuredReference(test)
	landed := roundsOfMemory(previousPerformance(test, performancePreviousCommit, performanceBox,
		performanceSpreadOf(9800, 9700, 9900), performanceSpreadOf(39200, 38800, 39600)), 10, 80, 70)
	otherMac, otherReference := copiedRecord(landed), copiedRecord(landed)
	otherMac.Machine.Name = "Sun1"
	otherReference.Reference = &performanceReferenceRecord{Tag: reference.Tag, Commit: performanceOtherCommit}
	const grown = " holds 9.8 GB where main's last held 8.0 GB, 22.5% more"
	for _, row := range []struct {
		name              string
		current, previous performanceFile
		handed            bool
		want              string
	}{
		{"short, holding more", roundsOfMemory(landed, 10, 60, 98), landed, true, "cold " + reference.Tag + grown},
		{"with room, holding more", roundsOfMemory(landed, 14, 70, 70), landed, true, "cold " + reference.Tag + grown},
		{"10% more", roundsOfMemory(landed, 11, 80, 60), landed, true, ""},
		{"holding less", roundsOfMemory(landed, 10, 40, 40), landed, true, ""},
		{"another reference", roundsOfMemory(landed, 10, 98, 98), otherReference, true, ""},
		{"another Mac", roundsOfMemory(landed, 10, 98, 98), otherMac, true, ""},
		{"no baseline", roundsOfMemory(landed, 10, 98, 98), landed, false, ""},
	} {
		if said := performanceMemoryGrown(row.current, performanceBaseline{record: row.previous,
			found: row.handed}); said != row.want {
			test.Errorf("%s: the log says %q, want %q", row.name, said, row.want)
		}
	}
}
