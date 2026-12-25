//go:build unix

package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// performanceRunLine is a run's line as the script says it: its mode, tree and round, its three times, its exit and
// what it checked, and its instructions and cycles.
var performanceRunLine = regexp.MustCompile(`(?m)^(` + regexp.QuoteMeta(performanceMarker) +
	`run \S+ \S+ \S+) (\d+) (\d+) (\d+) (\d+ \d+ \d+ \d+) (\d+) (\d+)$`)

// scaledRuns is said, what the stand-in Shackler says, with every run's times, instructions and cycles made so many
// times as large.
func scaledRuns(said string, times float64, instructions float64, cycles float64) string {
	scaled := func(field string, by float64) string {
		// Ignored: the pattern matched digits, which read as a number.
		number, _ := strconv.ParseFloat(field, 64)
		return fmt.Sprintf("%.0f", number*by)
	}
	return performanceRunLine.ReplaceAllStringFunc(said, func(line string) string {
		fields := performanceRunLine.FindStringSubmatch(line)
		return strings.Join([]string{fields[1], scaled(fields[2], times), scaled(fields[3], times),
			scaled(fields[4], times), fields[5], scaled(fields[6], instructions), scaled(fields[7], cycles)}, " ")
	})
}

// comparedRecord is the part of a record Loom reads a comparison from, by the names Loom reads.
type comparedRecord struct {
	Note       string             `json:"note"`
	Compared   map[string]float64 `json:"compared"`
	ComparedBy map[string]string  `json:"comparedBy"`
	Level      map[string]float64 `json:"level"`
	Doubted    map[string]float64 `json:"doubted"`
}

// The whole road, `steward measure` over the stand-in Shackler, read against main's record of the same landing. Every
// time up 30% with the counts level reads level, as the Mac's own state does, and is doubted, since work moved to a
// child process reads the same; the counts up 30% with the times level is cohere doing more, and reads slower; and more
// instructions in fewer cycles, or fewer in more, are judged by the cycles, as are the same instructions in more
// cycles. Loom reads compared, comparedBy, level and doubted by these names and shows nothing for any other, so they
// are held here as it spells them.
func TestALandingIsJudgedByItsInstructionsAndNeverItsSeconds(test *testing.T) {
	test.Parallel()
	baseline := previousPerformance(test, performancePreviousCommit, performanceBox,
		performanceSpreadOf(9800, 9700, 9900), performanceSpreadOf(39200, 38800, 39600))
	for _, row := range []struct {
		name                        string
		times, instructions, cycles float64
		change                      float64
		decided, said, seconds      string
	}{
		{"nothing changed", 1, 1, 1, 0, "Instructions", "+0.0% by instructions (level), ", "9.80 s, was 9.80 s"},
		{"every time up 30%", 1.3, 1, 1, 0, "Instructions", "+0.0% by instructions (level), ", "12.74 s, was 9.80 s"},
		{"every time up 20%", 1.2, 1, 1, 0, "Instructions", "+0.0% by instructions (level), ", "11.76 s, was 9.80 s"},
		{"every time up 10%", 1.1, 1, 1, 0, "Instructions", "+0.0% by instructions (level), ", "10.78 s, was 9.80 s"},
		{"every count up 30%", 1, 1.3, 1.3, 30, "Instructions", "+30.0% by instructions (slower), ",
			"9.80 s, was 9.80 s"},
		{"the same instructions in 20% more cycles", 1, 1, 1.2, 20, "Cycles", "+20.0% by cycles (slower), ",
			"9.80 s, was 9.80 s"},
		{"the same instructions in 4% more cycles", 1, 1, 1.04, 0, "Instructions", "+0.0% by instructions (level), ",
			"9.80 s, was 9.80 s"},
		// Work moved to a child process: its counts leave cohere's own, and its time stays.
		{"every time up 20% and every count down 10%", 1.2, 0.9, 0.9, -10, "Instructions",
			"-10.0% by instructions (faster), ", "11.76 s, was 9.80 s"},
		{"every time and count up 30%", 1.3, 1.3, 1.3, 30, "Instructions", "+30.0% by instructions (slower), ",
			"12.74 s, was 9.80 s"},
		{"more instructions in fewer cycles", 1, 1.2, 0.8, -20, "Cycles", "-20.0% by cycles (faster), ",
			"9.80 s, was 9.80 s"},
		{"fewer instructions in more cycles", 1, 0.8, 1.2, 20, "Cycles", "+20.0% by cycles (slower), ",
			"9.80 s, was 9.80 s"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newPerformanceFixture(test, true)
			writeFixtureFile(test, filepath.Join(fixture.replies, performanceBox+".run"),
				scaledRuns(shacklerSays([]int64{9900, 9700, 9800}), row.times, row.instructions, row.cycles))
			_, output, _, measureError := fixture.measuring(baselineSetting(test, baseline))
			if measureError != nil {
				test.Fatalf("the measurement failed (%v):\n%s", measureError, output)
			}
			record := comparedRecord{}
			at := strings.Index(output, "\n{\n")
			if at < 0 {
				test.Fatalf("the measurement printed no record:\n%s", output)
			}
			if decodeError := json.NewDecoder(strings.NewReader(output[at:])).Decode(&record); decodeError != nil {
				test.Fatalf("the record doesn't read: %v\n%s", decodeError, output)
			}
			change := map[string]float64{"cold.root": row.change, "cold.reference": row.change,
				"warm.reference": row.change}
			decided := map[string]string{"cold.root": row.decided, "cold.reference": row.decided,
				"warm.reference": row.decided}
			if !maps.Equal(record.Compared, change) || !maps.Equal(record.ComparedBy, decided) {
				test.Errorf("the record's compared reads %v by %v, want %v by %v:\n%s", record.Compared,
					record.ComparedBy, change, decided, record.Note)
			}
			// Each row says the bound that decided it: its own, or the cycles' when they did.
			level := map[string]float64{"cold.root": 1, "cold.reference": 1, "warm.reference": 1.5}
			if row.decided == "Cycles" {
				level = map[string]float64{"cold.root": 10, "cold.reference": 10, "warm.reference": 10}
			}
			if !maps.Equal(record.Level, level) {
				test.Errorf("the record's level reads %v, want %v", record.Level, level)
			}
			// Only a row that doesn't read slower is doubted, and only past 15%.
			doubted, sentence := map[string]float64{}, ""
			if rise := math.Round((row.times - 1) * 100); row.change <= 0 && rise > 15 {
				doubted = map[string]float64{"cold.root": rise, "cold.reference": rise, "warm.reference": rise}
				sentence = fmt.Sprintf(", doubted: its user plus system time rose %.1f%%, so its work may have moved "+
					"to a child process, which these counts leave out, or the Mac ran slower", rise)
			}
			if !maps.Equal(record.Doubted, doubted) || strings.Contains(output, `"doubted"`) != (len(doubted) > 0) {
				test.Errorf("the record's doubted reads %v, want %v, its key left out when empty", record.Doubted,
					doubted)
			}
			if said := strings.Count(record.Note, ", doubted: "); said != len(doubted) ||
				!strings.Contains(record.Note, row.seconds+sentence) {
				test.Errorf("the note doubts %d rows, want %d, the cold root's after its seconds as %q:\n%s", said,
					len(doubted), sentence, record.Note)
			}
			if strings.Count(record.Note, row.said) != 3 ||
				!strings.Contains(record.Note, "cold root "+row.said+row.seconds) {
				test.Errorf("the note doesn't say %q of each of 3 rows, and %q of the cold root:\n%s", row.said,
					row.seconds, record.Note)
			}
		})
	}
}

// A row that reads level is said to wait longer or less only when its seconds moved further than a Mac moves them and
// its CPU time didn't. Each spread is a landing's own: the two that took a wait out of the warm run (#1840), that
// change the other way round, and the Mac's load that moved seconds the furthest.
func TestALevelRowThatWaitsSaysSo(test *testing.T) {
	test.Parallel()
	row := func(wall performanceSpread, cpu int64) performanceRow {
		return performanceRow{Wall: wall, User: performanceSpreadOf(cpu, cpu, cpu)}
	}
	shacklerBefore, shacklerAfter := row(performanceSpreadOf(1300, 1300, 1300), 5560),
		row(performanceSpreadOf(770, 760, 770), 5400)
	sunBefore, sunAfter := row(performanceSpreadOf(1200, 1200, 1200), 5180),
		row(performanceSpreadOf(720, 710, 730), 5010)
	for _, each := range []struct {
		name        string
		now, before performanceRow
		change      float64
		moved, cpu  float64
		isWaited    bool
	}{
		{"#1840 on Shackler", shacklerAfter, shacklerBefore, 0.2, -40.8, -2.9, true},
		{"#1840 on Sun1", sunAfter, sunBefore, 0.5, -40, -3.3, true},
		{"#1840 the other way round", sunBefore, sunAfter, -0.5, 66.7, 3.4, true},
		{"it reads slower", sunBefore, sunAfter, 1.5, 0, 0, false},
		{"it reads faster", sunAfter, sunBefore, -1.5, 0, 0, false},
		{"a loaded Mac", row(performanceSpreadOf(11110, 11000, 11200), 74000),
			row(performanceSpreadOf(5630, 5600, 5700), 50000), 0.1, 97.3, 48, false},
		{"seconds moved by as much as a Mac's do", row(performanceSpreadOf(9680, 9600, 9700), 52950),
			row(performanceSpreadOf(7920, 7900, 8000), 50000), 0.1, 22.2, 5.9, false},
		{"rounds that overlap", row(performanceSpreadOf(1800, 1190, 1900), 5000),
			row(performanceSpreadOf(1200, 1100, 1200), 5000), 0, 0, 0, false},
		{"CPU time a tenth more", row(performanceSpreadOf(1800, 1800, 1800), 5500),
			row(performanceSpreadOf(1200, 1200, 1200), 5000), 0, 50, 10, false},
		{"seconds just enough", row(performanceSpreadOf(1300, 1300, 1300), 5000),
			row(performanceSpreadOf(1000, 1000, 1000), 5000), 0, 30, 0, true},
	} {
		moved, cpu, isWaited := performanceRowWaited(each.now, each.before, each.change, performanceWarmLevelPercent)
		if moved != each.moved || cpu != each.cpu || isWaited != each.isWaited {
			test.Errorf("%s: its seconds moved %v%% and its CPU time %v%%, said %t, want %v%%, %v%% and %t", each.name,
				moved, cpu, isWaited, each.moved, each.cpu, each.isWaited)
		}
	}
}

// The note says a wait beside the row's verdict, which stays level, and the record names the row. One that waits for
// nothing leaves the key out.
func TestTheNoteSaysAWaitBesideTheVerdict(test *testing.T) {
	test.Parallel()
	current, last, _ := creepRecords(test)
	last.Checks.Warm.Reference.Wall = performanceSpreadOf(1200, 1200, 1200)
	for _, row := range []struct {
		name   string
		wall   int64
		waited map[string]float64
		said   string
	}{
		{"longer", 1800, map[string]float64{"warm.reference": 50},
			", and it waits longer for the same work: its seconds moved +50.0% and its user plus system time +0.0%"},
		{"less", 720, map[string]float64{"warm.reference": -40},
			", and it waits less for the same work: its seconds moved -40.0% and its user plus system time +0.0%"},
		{"as long", 1200, nil, ""},
	} {
		landing := copiedRecord(current)
		landing.Checks.Warm.Reference.Wall = performanceSpreadOf(row.wall, row.wall, row.wall)
		read := performanceCompared(landing, performanceBaseline{record: last, found: true})
		written, marshalError := json.Marshal(read)
		if marshalError != nil {
			test.Fatal(marshalError)
		}
		if !maps.Equal(read.Waited, row.waited) ||
			strings.Contains(string(written), `"waited"`) != (row.waited != nil) ||
			strings.Count(read.Note, "it waits") != len(row.waited) || !strings.Contains(read.Note, row.said) ||
			read.Compared["warm.reference"] != 0 || strings.Count(read.Note, "(level)") != 3 {
			test.Errorf("%s: waited reads %v, want %v, with the note saying %q beside a level row:\n%s", row.name,
				read.Waited, row.waited, row.said, read.Note)
		}
	}
}

// Cycles decide only past their own bound, 10%, with every round of them apart from main's, and only when instructions
// read level or moved apart in the opposite direction. Otherwise instructions decide, however far the cycles went. A
// row says the bound of the count that decided it, so one its cycles decided never reads level.
func TestCyclesDecideOnlyWhenInstructionsCant(test *testing.T) {
	test.Parallel()
	before := performanceSpreadOf(1000, 990, 1010)
	more, fewer := performanceSpreadOf(1050, 1040, 1060), performanceSpreadOf(950, 940, 960)
	moreOverlapping := performanceSpreadOf(1050, 1010, 1060)
	littleMore, littleFewer := performanceSpreadOf(1030, 1020, 1040), performanceSpreadOf(970, 960, 980)
	barelyMore, barelyFewer := performanceSpreadOf(1012, 1011, 1013), performanceSpreadOf(988, 987, 989)
	tenMore, tenFewer := performanceSpreadOf(1100, 1090, 1110), performanceSpreadOf(900, 890, 910)
	sixMore, nineFewer := performanceSpreadOf(1060, 1050, 1070), performanceSpreadOf(910, 900, 920)
	farMore, farFewer := performanceSpreadOf(1200, 1190, 1210), performanceSpreadOf(800, 790, 810)
	farMoreOverlapping, farFewerOverlapping := performanceSpreadOf(1200, 1010, 1210), performanceSpreadOf(800, 790, 990)
	// Each row's bound for its instructions, then for its cycles.
	cold := [2]float64{performanceColdLevelPercent, performanceCyclesPercent}
	warm := [2]float64{performanceWarmLevelPercent, performanceCyclesPercent}
	for _, row := range []struct {
		name                 string
		instructions, cycles performanceSpread
		bounds               [2]float64
		change               float64
		decider              performanceDecider
		level                float64
		word                 string
	}{
		{"5% more, in 20% fewer cycles", more, farFewer, cold, -20, performanceByCycles, 10, "faster"},
		{"5% fewer, in 20% more cycles", fewer, farMore, cold, 20, performanceByCycles, 10, "slower"},
		{"5% more, in 5% fewer cycles", more, fewer, cold, 5, performanceByInstructions, 1, "slower"},
		{"5% more, in 3% fewer cycles", more, littleFewer, cold, 5, performanceByInstructions, 1, "slower"},
		{"5% fewer, in 3% more cycles", fewer, littleMore, cold, -5, performanceByInstructions, 1, "faster"},
		{"5% more, in 20% fewer cycles that overlap main's", more, farFewerOverlapping, cold, 5,
			performanceByInstructions, 1, "slower"},
		{"5% more that overlap main's, in 20% fewer cycles", moreOverlapping, farFewer, cold, 5,
			performanceByInstructions, 1, "slower"},
		{"5% more, in 20% more cycles", more, farMore, cold, 5, performanceByInstructions, 1, "slower"},
		{"as many, in 5% more cycles", before, more, cold, 0, performanceByInstructions, 1, "level"},
		{"as many, in 10% more cycles", before, tenMore, cold, 0, performanceByInstructions, 1, "level"},
		{"as many, in 20% fewer cycles", before, farFewer, cold, -20, performanceByCycles, 10, "faster"},
		{"as many, in 20% more cycles that overlap main's", before, farMoreOverlapping, cold, 0,
			performanceByInstructions, 1, "level"},
		{"3% more, in 20% more cycles", littleMore, farMore, cold, 3, performanceByInstructions, 1, "slower"},
		{"1.2% more warm, in 20% more cycles", barelyMore, farMore, warm, 20, performanceByCycles, 10, "slower"},
		{"1.2% more warm, in 10% more cycles", barelyMore, tenMore, warm, 1.2, performanceByInstructions, 1.5, "level"},
		{"1.2% fewer warm, in as many cycles", barelyFewer, before, warm, -1.2, performanceByInstructions, 1.5,
			"level"},
		{"3% fewer warm, in as many cycles", littleFewer, before, warm, -3, performanceByInstructions, 1.5, "faster"},
		// A slowdown the instructions caught stays one, whatever cycles inside their spread did.
		{"6% more warm, in 9% fewer cycles", sixMore, nineFewer, warm, 6, performanceByInstructions, 1.5, "slower"},
		{"10% more warm, in 10% fewer cycles", tenMore, tenFewer, warm, 10, performanceByInstructions, 1.5, "slower"},
		{"10% more warm, in 20% fewer cycles", tenMore, farFewer, warm, -20, performanceByCycles, 10, "faster"},
	} {
		change, decider, level := performanceRowJudged(
			performanceRow{Instructions: &row.instructions, Cycles: &row.cycles},
			performanceRow{Instructions: &before, Cycles: &before}, row.bounds[0], row.bounds[1])
		if change != row.change || decider != row.decider || level != row.level {
			test.Errorf("%s: the row changed %+.1f%% by %s, level under %v%%, want %+.1f%% by %s, level under %v%%",
				row.name, change, decider, level, row.change, row.decider, row.level)
		}
		if word := performanceChangeNamed(change, level, false); word != row.word {
			test.Errorf("%s: the row reads %s, want %s", row.name, word, row.word)
		}
	}
}

// A day's landings on one Mac read level with each other: of the 50 that set the bounds (performanceColdLevelPercent),
// the medians of the four furthest apart in instructions or in cycles, of each row at the reference, each read against
// every other of its own Mac's. Each stands as a range of one point, so no overlap of rounds is what keeps it level.
func TestADaysLandingsReadLevel(test *testing.T) {
	test.Parallel()
	compared := 0
	for _, day := range []struct {
		row, box string
		// Each landing's instructions, then its cycles.
		landings [][2]int64
	}{
		{"cold.reference", "Shackler", [][2]int64{{353563991119, 165874875950}, {356043836574, 168911555807},
			{354051316005, 163887457874}, {355350340505, 175275523726}}},
		{"cold.reference", "Sun1", [][2]int64{{354625754584, 149201549582}, {355790810266, 150244536340},
			{354644104875, 148662728165}, {355405310745, 150688376675}}},
		{"warm.reference", "Shackler", [][2]int64{{33069413051, 17526193649}, {33414753742, 17681566030},
			{33146266228, 16948971602}, {33108390713, 17765186877}}},
		{"warm.reference", "Sun1", [][2]int64{{32826964730, 16208368607}, {33101157927, 16327253932},
			{32963019053, 16054658340}, {33056894757, 16346965910}}},
	} {
		level, cycles := 0.0, 0.0
		for _, row := range performanceRows {
			if row.name == day.row {
				level, cycles = row.level, row.cycles
			}
		}
		counted := func(landing [2]int64) performanceRow {
			instructions, cycles := spreadOf(landing[:1]), spreadOf(landing[1:])
			return performanceRow{Instructions: &instructions, Cycles: &cycles}
		}
		for _, now := range day.landings {
			for _, before := range day.landings {
				compared++
				change, decider, bound := performanceRowJudged(counted(now), counted(before), level, cycles)
				if word := performanceChangeNamed(change, bound, false); word != "level" {
					test.Errorf("%s on %s: %v reads %s than %v, %+.1f%% by %s, want level", day.row, day.box, now, word,
						before, change, decider)
				}
			}
		}
	}
	if compared != 64 {
		test.Errorf("%d pairs were compared, want 64: each of four landings with each, of two rows on two Macs",
			compared)
	}
}

// A row is doubted when it reads level or faster and its user plus system time rose by more than 15%, with every round
// apart from main's: not at 15%, not while the ranges overlap, not when it fell, and not when the row reads slower.
func TestARowThatDoesntReadSlowerIsDoubtedWhenItsCpuTimeRose(test *testing.T) {
	test.Parallel()
	took := func(user performanceSpread, system performanceSpread) performanceRow {
		return performanceRow{User: user, System: system}
	}
	before := took(performanceSpreadOf(9000, 8900, 9100), performanceSpreadOf(1000, 950, 1050))
	for _, row := range []struct {
		name    string
		now     performanceRow
		change  float64
		rise    float64
		doubted bool
	}{
		{"up 18.2%", took(performanceSpreadOf(10620, 10600, 10650), performanceSpreadOf(1200, 1190, 1210)), 0.4, 18.2,
			true},
		{"up in system time alone", took(performanceSpreadOf(9000, 8900, 9100), performanceSpreadOf(2600, 2500, 2700)),
			-0.9, 16, true},
		{"up 15%", took(performanceSpreadOf(10400, 10300, 10500), performanceSpreadOf(1100, 1090, 1110)), 0, 15, false},
		{"up 18.2% with ranges that overlap", took(performanceSpreadOf(10620, 9000, 10650),
			performanceSpreadOf(1200, 1100, 1210)), 0, 0, false},
		{"down 20%", took(performanceSpreadOf(7200, 7100, 7300), performanceSpreadOf(800, 790, 810)), 0, 0, false},
		{"up 18.2% in a row that reads slower", took(performanceSpreadOf(10620, 10600, 10650),
			performanceSpreadOf(1200, 1190, 1210)), 1, 0, false},
		{"up 18.2% in a row that reads faster", took(performanceSpreadOf(10620, 10600, 10650),
			performanceSpreadOf(1200, 1190, 1210)), -1, 18.2, true},
	} {
		if rise, doubted := performanceRowDoubted(row.now, before, row.change,
			performanceColdLevelPercent); rise != row.rise ||
			doubted != row.doubted {
			test.Errorf("%s: the row rose %v%%, doubted %t, want %v%%, doubted %t", row.name, rise, doubted, row.rise,
				row.doubted)
		}
	}
}

// The cold rows read level under 1% and the warm one under 1.5%, in the note, in the record's level, and where a doubt
// asks whether a row reads slower. A baseline's own level is never read: one without it, as a record from before it,
// compares as one that holds another.
func TestEachRowReadsLevelUnderItsOwnBound(test *testing.T) {
	test.Parallel()
	reference := measuredReference(test)
	bare := previousPerformance(test, performancePreviousCommit, performanceBox,
		performanceSpreadOf(9800, 9700, 9900), performanceSpreadOf(39200, 38800, 39600))
	if bare.Level != nil {
		test.Fatalf("the baseline holds a level, %v, where it stands for a record without one", bare.Level)
	}
	bounded := copiedRecord(bare)
	bounded.Level = map[string]float64{"cold.root": 40, "warm.reference": 0.1}
	for _, row := range []struct {
		name          string
		times, counts float64
		change        float64
		cold, warm    string
		doubted       map[string]float64
	}{
		{"1.2% more", 1, 1.012, 1.2, "slower", "level", nil},
		{"1.2% fewer", 1, 0.988, -1.2, "faster", "level", nil},
		{"6% more", 1, 1.06, 6, "slower", "slower", nil},
		{"1.2% more in 20% more time", 1.2, 1.012, 1.2, "slower", "level", map[string]float64{"warm.reference": 20}},
	} {
		said := strings.ReplaceAll(scaledRuns(shacklerSays([]int64{9900, 9700, 9800}), row.times, row.counts,
			row.counts), "COMMIT", performanceFixtureCommit)
		measurement, problem := readPerformance(performanceBox, []byte(said), performanceFixtureCommit, reference.Tag,
			nil)
		if problem != "" {
			test.Fatal(problem)
		}
		current := performanceFileOf(measurement, performanceFixtureCommit, "", reference, time.Unix(0, 0))
		for held, baseline := range map[string]performanceFile{"no level": bare, "another level": bounded} {
			read := performanceCompared(current, performanceBaseline{record: baseline, found: true})
			for name, word := range map[string]string{"cold root": row.cold, "cold " + reference.Tag: row.cold,
				"warm " + reference.Tag: row.warm} {
				if want := fmt.Sprintf("%s %+.1f%% by instructions (%s), ", name, row.change,
					word); !strings.Contains(read.Note, want) {
					test.Errorf("%s, against a baseline with %s: the note doesn't say %q:\n%s", row.name, held, want,
						read.Note)
				}
			}
			level := map[string]float64{"cold.root": 1, "cold.reference": 1, "warm.reference": 1.5}
			if !maps.Equal(read.Level, level) {
				test.Errorf("%s, against a baseline with %s: level reads %v, want %v", row.name, held, read.Level,
					level)
			}
			if !maps.Equal(read.Doubted, row.doubted) {
				test.Errorf("%s, against a baseline with %s: doubted reads %v, want %v", row.name, held, read.Doubted,
					row.doubted)
			}
		}
	}
}

// foundAt is record with its row name finding so many things in the same files.
func foundAt(record performanceFile, name string, findings int) performanceFile {
	found := copiedRecord(record)
	row := map[string]*performanceRow{"cold.root": &found.Checks.Cold.Root,
		"cold.reference": &found.Checks.Cold.Reference, "warm.reference": &found.Checks.Warm.Reference}[name]
	row.Checked = &performanceChecked{Files: row.Checked.Files, Findings: findings}
	return found
}

// What can't be compared is left out of compared and comparedBy, and the note says why: another Mac, by its name, its
// cpu or its cores, and a schema 4 baseline, whose rows count nothing, leave out every row; other files checked, other
// findings at the root, none at the reference where main's had some, and no instructions on either side, whose seconds
// never stand in for them, leave out their own; and another reference leaves out the reference's rows, naming both
// commits, while the root's row is compared. Another Go is compared, and the note names both. So is a row at the
// reference that finds another number of things there, which only cohere's own rules can move, and the note says both
// counts.
func TestWhatCantBeComparedSaysWhy(test *testing.T) {
	test.Parallel()
	reference := measuredReference(test)
	current := previousPerformance(test, performanceFixtureCommit, performanceBox,
		performanceSpreadOf(9800, 9700, 9900), performanceSpreadOf(39200, 38800, 39600))
	current.Tools.Binary = performanceFixtureBinary
	changed := func(change func(record *performanceFile)) performanceFile {
		record := copiedRecord(current)
		record.Commit, record.Tools.Binary = performancePreviousCommit, performanceMainBinary
		change(&record)
		return record
	}
	unchanged := changed(func(*performanceFile) { /* main's record of the same landing. */ })
	uncounted := copiedRecord(current)
	uncounted.Checks.Cold.Root.Instructions, uncounted.Checks.Cold.Root.Cycles = nil, nil
	mainUncounted := changed(func(record *performanceFile) {
		record.Checks.Cold.Root.Instructions, record.Checks.Cold.Root.Cycles = nil, nil
	})
	built := performanceBuild + ", darwin/arm64, on a cache the box kept with "
	all := []string{"cold.reference", "cold.root", "warm.reference"}
	for _, row := range []struct {
		name              string
		current, previous performanceFile
		compared          []string
		note              string
	}{
		{"another Mac", current, changed(func(record *performanceFile) { record.Machine.Name = "Sun1" }), nil,
			"measured on Shackler (Apple M2 Max, 12 cores), and main's at 11111111 on Sun1 (Apple M2 Max, 12 cores): " +
				"another machine, so not compared"},
		{"another cpu", current, changed(func(record *performanceFile) { record.Machine.Cpu = "Apple M3 Max" }), nil,
			"measured on Shackler (Apple M2 Max, 12 cores), and main's at 11111111 on Shackler (Apple M3 Max, 12 " +
				"cores): another machine, so not compared"},
		{"other cores", current, changed(func(record *performanceFile) { record.Machine.Cores = 16 }), nil,
			"measured on Shackler (Apple M2 Max, 12 cores), and main's at 11111111 on Shackler (Apple M2 Max, 16 " +
				"cores): another machine, so not compared"},
		{"a schema 4 baseline", current, changed(func(record *performanceFile) { record.Schema = 4 }), nil,
			"main's record at 11111111 is schema 4, which counts no instructions, so nothing is compared"},
		{"other files checked", current, changed(func(record *performanceFile) {
			record.Checks.Cold.Root.Checked = &performanceChecked{Files: 118}
		}), []string{"cold.reference", "warm.reference"}, "against 11111111: cold root checked 120 files and 0 " +
			"findings, and main's 118 and 0, so not compared, 9.80 s, was 9.80 s; cold "},
		{"under 1% more files at the root", current, changed(func(record *performanceFile) {
			record.Checks.Cold.Root.Checked = &performanceChecked{Files: 119}
		}), all, "against 11111111: cold root +0.0% by instructions (level), 9.80 s, was 9.80 s, it checks 120 files " +
			"where main's checked 119, so some of this may be the files' own work; cold "},
		{"no memory said in main's", current, changed(func(record *performanceFile) {
			record.Checks.Cold.Root.Memory = nil
		}), []string{"cold.reference", "warm.reference"}, "against 11111111: cold root doesn't say in main's record " +
			"what memory it had, so not compared, 9.80 s, was 9.80 s; cold "},
		{"other findings at the root", foundAt(current, "cold.root", 3), foundAt(unchanged, "cold.root", 2),
			[]string{"cold.reference", "warm.reference"}, "against 11111111: cold root checked 120 files and 3 " +
				"findings, and main's 120 and 2, so not compared, 9.80 s, was 9.80 s; cold "},
		{"other findings at the reference", current,
			foundAt(foundAt(unchanged, "cold.reference", 5), "warm.reference", 9), all, "against 11111111: cold " +
				"root +0.0% by instructions (level), 9.80 s, was 9.80 s; cold " + reference.Tag + " +0.0% by " +
				"instructions (level), 4.10 s, was 4.10 s, it finds 7 where main's found 5, so some of this may be " +
				"the rules' own work; warm " + reference.Tag + " +0.0% by instructions (level), 0.80 s, was 0.80 s, " +
				"it finds 7 where main's found 9, so some of this may be the rules' own work"},
		{"findings at the reference from none", current, foundAt(unchanged, "cold.reference", 0), all,
			"against 11111111: cold root +0.0% by instructions (level), 9.80 s, was 9.80 s; cold " + reference.Tag +
				" +0.0% by instructions (level), 4.10 s, was 4.10 s, it finds 7 where main's found 0, so some of " +
				"this may be the rules' own work; warm "},
		{"no findings at the reference where main's had some", foundAt(current, "warm.reference", 0), unchanged,
			[]string{"cold.root", "cold.reference"}, "against 11111111: cold root +0.0% by instructions (level), " +
				"9.80 s, was 9.80 s; cold " + reference.Tag + " +0.0% by instructions (level), 4.10 s, was 4.10 s; " +
				"warm " + reference.Tag + " finds nothing where main's found 7, which looks like rules that didn't " +
				"run, so not compared, 0.80 s, was 0.80 s"},
		{"fewer files at the reference", current, changed(func(record *performanceFile) {
			record.Checks.Cold.Reference.Checked = &performanceChecked{Files: 96, Findings: 7}
		}), []string{"cold.root", "warm.reference"}, "against 11111111: cold root +0.0% by instructions (level), " +
			"9.80 s, was 9.80 s; cold " + reference.Tag + " checked 95 files and 7 findings, and main's 96 and 7, so " +
			"not compared, 4.10 s, was 4.10 s; warm "},
		{"no instructions here", uncounted, unchanged, []string{"cold.reference", "warm.reference"}, "against " +
			"11111111: cold root counted no instructions here, so not compared, 9.80 s, was 9.80 s; cold "},
		{"no instructions in main's", current, mainUncounted, []string{"cold.reference", "warm.reference"},
			"against 11111111: cold root counted no instructions in main's record, so not compared, 9.80 s, was " +
				"9.80 s; cold "},
		{"no instructions on either side", uncounted, mainUncounted, []string{"cold.reference", "warm.reference"},
			"against 11111111: cold root counted no instructions here or in main's record, so not compared, 9.80 s, " +
				"was 9.80 s; cold "},
		{"another reference", current, changed(func(record *performanceFile) {
			record.Reference = &performanceReferenceRecord{Tag: reference.Tag, Commit: performanceOtherCommit}
		}), []string{"cold.root"}, "against 11111111: cold root +0.0% by instructions (level), 9.80 s, " +
			"was 9.80 s; cold " + reference.Tag + " ran at " + reference.Tag + " at " +
			shortCommit(reference.Commit) + ", and main's at " + reference.Tag + " at 44444444, so not compared, " +
			"4.10 s, was 4.10 s; warm " + reference.Tag + " ran at " + reference.Tag + " at "},
		{"another Go", current, changed(func(record *performanceFile) { record.Tools.Go = "go1.27.0" }), all,
			"against 11111111, built as " + built + "go1.27.1 where main's was " + built + "go1.27.0: cold root " +
				"+0.0% by instructions (level), 9.80 s, was 9.80 s; cold "},
		{"the same work", current, unchanged, all, "against 11111111: cold root +0.0% by instructions (level), "},
	} {
		// The baseline is read back from its bytes, as Loom hands it.
		_, setting, _ := strings.Cut(baselineSetting(test, row.previous), "=")
		read := performanceCompared(row.current, readPerformanceBaseline(setting))
		want, wantBy := map[string]float64(nil), map[string]performanceDecider(nil)
		for _, name := range row.compared {
			if want == nil {
				want, wantBy = map[string]float64{}, map[string]performanceDecider{}
			}
			want[name], wantBy[name] = 0, performanceByInstructions
		}
		// Every row compared says its bound, and no other.
		bounds := map[string]float64{"cold.root": 1, "cold.reference": 1, "warm.reference": 1.5}
		maps.DeleteFunc(bounds, func(name string, _ float64) bool { return !slices.Contains(row.compared, name) })
		if !maps.Equal(read.Level, bounds) || (read.Level == nil) != (want == nil) {
			test.Errorf("%s: level reads %v, want %v", row.name, read.Level, bounds)
		}
		if !maps.Equal(read.Compared, want) || !maps.Equal(read.ComparedBy, wantBy) ||
			(want == nil) != (read.Compared == nil) || read.Doubted != nil {
			test.Errorf("%s: compared reads %v by %v, doubting %v, want %v by %v and no doubt", row.name, read.Compared,
				read.ComparedBy, read.Doubted, want, wantBy)
		}
		if !strings.HasPrefix(read.Note, row.note) {
			test.Errorf("%s: the note reads\n%s\nwant it to open\n%s", row.name, read.Note, row.note)
		}
		// Beside a row that is compared, each that isn't says why, in the note's words, and no other row does.
		for _, name := range all {
			why, isLeftOut := read.Uncompared[name]
			if isLeftOut != (want != nil && !slices.Contains(row.compared, name)) ||
				isLeftOut && (why.Reason == "" || !strings.Contains(read.Note, " "+why.Said+", so not compared")) {
				test.Errorf("%s: uncompared says %+v of %s (%t):\n%s", row.name, why, name, isLeftOut, read.Note)
			}
		}
	}
}

// A row whose cycles are too few for its CPU time did its work in a process the counts leave out, so it is never
// compared, in either record or in both, where nothing rose to doubt it, and the note says so with its number, whatever
// else keeps the row or the whole record from being compared. At the least a row may take, it is compared. A row with
// no cycles, as an older record's, or no CPU time, is never read as hidden.
func TestARowWhoseWorkIsHiddenIsNeverCompared(test *testing.T) {
	test.Parallel()
	reference := measuredReference(test)
	current := previousPerformance(test, performanceFixtureCommit, performanceBox,
		performanceSpreadOf(9800, 9700, 9900), performanceSpreadOf(39200, 38800, 39600))
	current.Tools.Binary = performanceFixtureBinary
	landed := copiedRecord(current)
	landed.Commit, landed.Tools.Binary = performancePreviousCommit, performanceMainBinary
	// The warm row takes 3,280 ms of CPU, so this many cycles are so many for each second of it.
	warm := func(record performanceFile, perSecond int64) performanceFile {
		changed := copiedRecord(record)
		cycles := perSecond * 3280 / 1000
		changed.Checks.Warm.Reference.Cycles = &performanceSpread{Median: cycles, Minimum: cycles, Maximum: cycles}
		return changed
	}
	uncounted, unspent := copiedRecord(current), copiedRecord(current)
	uncounted.Checks.Warm.Reference.Instructions, uncounted.Checks.Warm.Reference.Cycles = nil, nil
	unspent.Checks.Warm.Reference.User, unspent.Checks.Warm.Reference.System = performanceSpread{}, performanceSpread{}
	otherMac := copiedRecord(landed)
	otherMac.Machine.Name = "Sun1"
	const least = performanceLeastCyclesPerSecond
	hidden := func(perSecond string, where string) string {
		return "warm " + reference.Tag + " took " + perSecond + " billion cycles for each second of its CPU time" +
			where + ", where cohere's own work takes at least 0.50: most of its CPU time was in processes these " +
			"counts leave out"
	}
	for _, row := range []struct {
		name              string
		current, previous performanceFile
		handed, compared  bool
		// said is what the note ends with, and unsaid what it never says.
		said, unsaid string
	}{
		{"hidden here", warm(current, 50_000_000), landed, true, false,
			hidden("0.05", "") + ", so not compared, 0.80 s, was 0.80 s", ""},
		{"hidden in main's record", current, warm(landed, 50_000_000), true, false,
			hidden("0.05", " in main's record") + ", so not compared, 0.80 s, was 0.80 s", ""},
		{"hidden in both, so nothing rose", warm(current, 50_000_000), warm(landed, 50_000_000), true, false,
			hidden("0.05", "") + ", so not compared, 0.80 s, was 0.80 s", "doubted"},
		{"just under the least", warm(current, least-10_000_000), warm(landed, least-10_000_000), true, false,
			hidden("0.49", "") + ", so not compared, 0.80 s, was 0.80 s", ""},
		{"at the least", warm(current, least), warm(landed, least), true, true,
			"warm " + reference.Tag + " +0.0% by instructions (level), 0.80 s, was 0.80 s", "leave out"},
		{"no cycles", uncounted, landed, true, false,
			"warm " + reference.Tag + " counted no instructions here, so not compared, 0.80 s, was 0.80 s",
			"leave out"},
		{"no CPU time", unspent, landed, true, true,
			"warm " + reference.Tag + " +0.0% by instructions (level), 0.80 s, was 0.80 s", "leave out"},
		{"hidden, against another Mac's record", warm(current, 50_000_000), otherMac, true, false,
			"another machine, so not compared; " + hidden("0.05", ""), ""},
		{"hidden, with no baseline", warm(current, 50_000_000), landed, false, false,
			"so nothing is compared; " + hidden("0.05", ""), ""},
	} {
		read := performanceCompared(row.current, performanceBaseline{record: row.previous, found: row.handed})
		if _, compared := read.Compared["warm.reference"]; compared != row.compared {
			test.Errorf("%s: the warm row is compared %t, want %t:\n%s", row.name, compared, row.compared, read.Note)
		}
		if !strings.HasSuffix(read.Note, row.said) {
			test.Errorf("%s: the note reads\n%s\nwant it to end\n%s", row.name, read.Note, row.said)
		}
		if row.unsaid != "" && strings.Contains(read.Note, row.unsaid) {
			test.Errorf("%s: the note says %q:\n%s", row.name, row.unsaid, read.Note)
		}
	}
}

// The log says every row's rate, far above the least a row may take or under it, each row's own, and says one with no
// cycles or no CPU time is unknown, never zero.
func TestEveryRowsRateIsSaid(test *testing.T) {
	test.Parallel()
	reference := measuredReference(test)
	record := previousPerformance(test, performanceFixtureCommit, performanceBox,
		performanceSpreadOf(9800, 9700, 9900), performanceSpreadOf(39200, 38800, 39600))
	said := func(cold string, coldReference string, warm string) string {
		return "billions of cycles for each second of CPU time: cold root " + cold + ", cold " + reference.Tag + " " +
			coldReference + ", warm " + reference.Tag + " " + warm
	}
	if rates, want := performanceRatesSaid(record), said("2.93", "2.93", "2.93"); rates != want {
		test.Errorf("the rates read\n%s\nwant\n%s", rates, want)
	}
	changed := copiedRecord(record)
	// 3,280 ms of CPU at 50 million cycles for each second of it.
	changed.Checks.Warm.Reference.Cycles = &performanceSpread{Median: 164_000_000, Minimum: 164_000_000,
		Maximum: 164_000_000}
	changed.Checks.Cold.Root.Cycles = nil
	changed.Checks.Cold.Reference.User, changed.Checks.Cold.Reference.System = performanceSpread{}, performanceSpread{}
	if rates, want := performanceRatesSaid(changed), said("unknown", "unknown", "0.05"); rates != want {
		test.Errorf("the rates read\n%s\nwant\n%s", rates, want)
	}
}

// A schema 4 record, from before rows were counted, still vouches for its binary on its own box, and never on another.
func TestABaselineFromBeforeTheCountsVouchesForItsBinary(test *testing.T) {
	test.Parallel()
	previous := previousPerformance(test, performancePreviousCommit, performanceBox,
		performanceSpreadOf(9850, 9600, 10000), performanceSpreadOf(39000, 38000, 40000))
	previous.Schema = 4
	_, setting, _ := strings.Cut(baselineSetting(test, previous), "=")
	for box, want := range map[string]string{performanceBox: performanceMainBinary, "Sun1": ""} {
		if binary := baselineBinary(box, readPerformanceBaseline(setting)); binary != want {
			test.Errorf("on %s a schema 4 baseline of %s's vouches for %q, want %q", box, performanceBox, binary, want)
		}
	}
}

// A change under its row's bound either way is level, one at the bound is said, and a change that rounds to nothing is
// never a negative zero, which JSON would write as -0.
func TestAChangeUnderItsBoundIsLevel(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		now, before int64
		level       float64
		change      float64
		word        string
	}{
		{311_000_000_000, 311_000_000_000, 1, 0, "level"},
		{99_960, 100_000, 1, 0, "level"},
		{100_900, 100_000, 1, 0.9, "level"},
		{99_100, 100_000, 1, -0.9, "level"},
		{101_000, 100_000, 1, 1, "slower"},
		{99_000, 100_000, 1, -1, "faster"},
		{104_900, 100_000, 5, 4.9, "level"},
		{95_100, 100_000, 5, -4.9, "level"},
		{105_000, 100_000, 5, 5, "slower"},
		{95_000, 100_000, 5, -5, "faster"},
	} {
		change := percentChanged(row.now, row.before)
		if change != row.change || (change == 0 && math.Signbit(change)) {
			test.Errorf("%d from %d changed %v%%, want %v%%", row.now, row.before, change, row.change)
		}
		if word := performanceChangeNamed(change, row.level, false); word != row.word {
			test.Errorf("a change of %v%% reads %s under a bound of %v%%, want %s", change, word, row.level, row.word)
		}
	}
}

// A record that measured nothing, its box busy, carries neither compared nor comparedBy, whatever baseline it was
// handed, while the same measurement on a quiet box carries both.
// Not parallel: landMeasurement writes the package-wide streams.
func TestARecordIsComparedOnlyWithNumbers(test *testing.T) {
	quiet := strings.ReplaceAll(shacklerSays([]int64{9900, 9700, 9800}), "COMMIT", performanceFixtureCommit)
	busy := strings.Replace(quiet, performanceMarker+"load before ", performanceMarker+
		"settle gave up after 182 s, busy 8.00 of 12\n"+performanceMarker+"load before ", 1)
	baseline := performanceBaseline{found: true, record: previousPerformance(test, performancePreviousCommit,
		performanceBox, performanceSpreadOf(9850, 9600, 10000), performanceSpreadOf(39000, 38000, 40000))}
	for name, row := range map[string]struct {
		said     string
		compared bool
	}{"a quiet box": {quiet, true}, "a box that wasn't quiet": {busy, false}} {
		var record performanceFile
		var code int
		said := capturedErrors(func() {
			record, _, code = landMeasurement(performanceBox, performanceFixtureCommit, performanceFixtureParent,
				baseline, performanceBaseline{}, performanceTaken{output: []byte(row.said), started: time.Now(),
					reference: measuredReference(test)})
		})
		contents, renderError := renderPerformance(record)
		if renderError != nil {
			test.Fatal(renderError)
		}
		if code != 0 || strings.Contains(string(contents), `"compared":`) != row.compared ||
			strings.Contains(string(contents), `"comparedBy":`) != row.compared {
			test.Errorf("%s: the landing exited %d with a record that should be compared %t:\n%s\n%s", name, code,
				row.compared, contents, said)
		}
	}
}
