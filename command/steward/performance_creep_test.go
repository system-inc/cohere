//go:build unix

package main

import (
	"fmt"
	"maps"
	"strings"
	"testing"

	"github.com/system-inc/steward-go/source/steward"
)

// performanceOldestDay is the day the oldest record these tests hand was measured.
const performanceOldestDay = "2026-12-20"

// countedAt is record with every row's instructions and cycles made so many times as large.
func countedAt(record performanceFile, times float64) performanceFile {
	counted := copiedRecord(record)
	for _, row := range []*performanceRow{&counted.Checks.Cold.Root, &counted.Checks.Cold.Reference,
		&counted.Checks.Warm.Reference} {
		scaled := func(spread performanceSpread) *performanceSpread {
			by := func(count int64) int64 { return int64(float64(count) * times) }
			return &performanceSpread{Median: by(spread.Median), Minimum: by(spread.Minimum),
				Maximum: by(spread.Maximum)}
		}
		row.Instructions, row.Cycles = scaled(*row.Instructions), scaled(*row.Cycles)
	}
	return counted
}

// countsAt is what the rows of creepRecords count, times as large.
func countsAt(test *testing.T, name string, times float64) performanceCounts {
	test.Helper()
	current, _, _ := creepRecords(test)
	for _, row := range performanceRows {
		if row.name == name {
			return performanceCountsOf(row.row(countedAt(current, times).Checks))
		}
	}
	test.Fatalf("no row is named %s", name)
	return performanceCounts{}
}

// creepRecords are a landing's record, main's last and the oldest, all of the same work, each another binary.
func creepRecords(test *testing.T) (performanceFile, performanceFile, performanceFile) {
	test.Helper()
	current := previousPerformance(test, performanceFixtureCommit, performanceBox,
		performanceSpreadOf(9800, 9700, 9900), performanceSpreadOf(39200, 38800, 39600))
	current.Tools.Binary, current.Against = performanceFixtureBinary, performancePreviousCommit
	last := copiedRecord(current)
	last.Commit, last.Tools.Binary = performancePreviousCommit, performanceMainBinary
	oldest := copiedRecord(current)
	oldest.Commit, oldest.MeasuredAt = performanceOtherCommit, performanceOldestDay+"T08:00:00Z"
	oldest.Tools.Binary = strings.Repeat("0", 64)
	return current, last, oldest
}

// A row says it crept when it reads slower than the oldest record by its own bound, though level against the last or
// not compared with it, and never when the last already said so. The root never does, whose own files grow. An oldest
// that can't be used, whole or by a row, is said for the log and never in the note, and none handed, the last record
// itself and this very binary say nothing at all.
func TestARowThatCreptSinceTheOldestRecordSaysSo(test *testing.T) {
	test.Parallel()
	current, last, oldest := creepRecords(test)
	tag := measuredReference(test).Tag
	otherMac, sameCommit, sameBinary := copiedRecord(oldest), copiedRecord(oldest), copiedRecord(oldest)
	otherMac.Machine.Name = "Sun1"
	sameCommit.Commit, sameBinary.Tools.Binary = last.Commit, current.Tools.Binary
	unremembered, uncounted, otherLast := copiedRecord(oldest), copiedRecord(last), copiedRecord(last)
	unremembered.Checks.Cold.Reference.Memory = nil
	uncounted.Checks.Cold.Reference.Instructions = nil
	otherLast.Machine.Name = "Sun1"
	otherFound := foundAt(oldest, "cold.reference", 5)
	crept := func(name string, percent string) string {
		return fmt.Sprintf("; %s %s has crept up %s%% by instructions since 44444444 of %s", name, tag, percent,
			performanceOldestDay)
	}
	cold, both := []string{"cold.reference"}, []string{"cold.reference", "warm.reference"}
	for _, row := range []struct {
		name         string
		last, oldest performanceFile
		times        float64
		handed       bool
		percent      float64
		crept        []string
		note, unsaid string
		unusable     string
	}{
		{"1.2% since the oldest", countedAt(last, 1.012), oldest, 1.012, true, 1.2, cold, crept("cold", "1.2"),
			"warm " + tag + " has crept", ""},
		{"6% since the oldest", countedAt(last, 1.06), oldest, 1.06, true, 6, both, crept("warm", "6.0"), "", ""},
		{"the last couldn't be compared", uncounted, oldest, 1.012, true, 1.2, cold,
			crept("cold", "1.2"), "", ""},
		{"no last on this Mac", otherLast, oldest, 1.012, true, 1.2, cold, crept("cold", "1.2"), "", ""},
		{"other findings than the oldest", countedAt(last, 1.012), otherFound, 1.012, true, 1.2, cold,
			crept("cold", "1.2") + ", it finds 7 where main's found 5, so some of this may be the rules' own work",
			"", ""},
		{"0.9% since the oldest", last, oldest, 1.009, true, 0, nil, "", "crept", ""},
		{"faster than the oldest", countedAt(last, 0.9), oldest, 0.9, true, 0, nil, "", "crept", ""},
		{"the last already reads slower", last, oldest, 1.06, true, 0, nil, "", "crept", ""},
		{"no oldest", countedAt(last, 1.012), oldest, 1.012, false, 0, nil, "", "crept", ""},
		{"the oldest is the last", countedAt(last, 1.012), sameCommit, 1.012, true, 0, nil, "", "crept", ""},
		{"the oldest is this binary", countedAt(last, 1.012), sameBinary, 1.012, true, 0, nil, "", "crept", ""},
		{"the oldest is another Mac's", countedAt(last, 1.012), otherMac, 1.012, true, 0, nil, "", "crept",
			"another machine, so not compared"},
		{"the oldest says no memory for a row", countedAt(last, 1.06), unremembered, 1.06, true, 6,
			[]string{"warm.reference"}, crept("warm", "6.0"), "what memory it had", "cold " + tag + " doesn't say in " +
				"main's record what memory it had"},
	} {
		main := performanceBaseline{record: row.last, found: true}
		against := performanceCompared(countedAt(current, row.times), main)
		read, unusable := performanceCrept(against, main, performanceBaseline{record: row.oldest, found: row.handed})
		want := map[string]performanceSince(nil)
		for _, name := range row.crept {
			if want == nil {
				want = map[string]performanceSince{}
			}
			want[name] = performanceSince{Percent: row.percent, Commit: row.oldest.Commit,
				From: countsAt(test, name, 1), At: countsAt(test, name, row.times), IsNew: true}
		}
		if !maps.Equal(read.Since, want) || (read.Since == nil) != (want == nil) {
			test.Errorf("%s: since reads %v, want %v:\n%s", row.name, read.Since, want, read.Note)
		}
		if !strings.HasPrefix(read.Note, against.Note) || !strings.HasSuffix(read.Note, row.note) ||
			row.unsaid != "" && strings.Contains(read.Note[len(against.Note):], row.unsaid) ||
			strings.Contains(read.Note, "root has crept") {
			test.Errorf("%s: after the last's note, the note adds\n%q\nwant it to end %q and never say %q", row.name,
				strings.TrimPrefix(read.Note, against.Note), row.note, row.unsaid)
		}
		if row.unusable == "" && unusable != "" || !strings.HasSuffix(unusable, row.unusable) {
			test.Errorf("%s: the oldest can't be used for %q, want %q", row.name, unusable, row.unusable)
		}
	}
	// One that didn't read is said too, though it names no commit and no binary.
	if read, unusable := performanceCrept(current, performanceBaseline{}, performanceBaseline{found: true,
		unread: "it names no commit"}); read.Note != current.Note || !strings.Contains(unusable, "it names no commit") {
		test.Errorf("an oldest that didn't read says %q, with the note %q", unusable, read.Note)
	}
}

// A row that takes 0.4% more with every landing reads level against the last each time. It is said by the landing that
// first passes its bound since the oldest, and by each that has crept another whole bound past what was last said, and
// by none between, while every record after the first carries what was said to the next.
func TestACreepIsSaidOnceForEachBoundItPasses(test *testing.T) {
	test.Parallel()
	current, last, oldest := creepRecords(test)
	// What each landing's own row reads since the oldest, rounded: 0.4 0.8 1.2 1.6 2.0 2.4 2.8 3.2 3.7 4.1.
	news := map[string]map[int]float64{
		"cold.reference": {3: 1.2, 6: 2.4, 9: 3.7},
		"warm.reference": {4: 1.6, 8: 3.2},
	}
	times, carried := 1.0, map[string]performanceSince(nil)
	saidLast := map[string]float64{}
	for landing := 1; landing <= 10; landing++ {
		main := performanceBaseline{record: countedAt(last, times), found: true}
		main.record.Since = carried
		times *= 1.004
		against := performanceCompared(countedAt(current, times), main)
		read, unusable := performanceCrept(against, main, performanceBaseline{record: oldest, found: true})
		if unusable != "" || against.Compared["cold.reference"] != 0.4 {
			test.Fatalf("landing %d: the oldest can't be used (%s), or the row changed %.1f%% and not 0.4%%", landing,
				unusable, against.Compared["cold.reference"])
		}
		for name, landings := range news {
			percent, isNew := landings[landing]
			if isNew {
				saidLast[name] = percent
			}
			since, isHeld := read.Since[name]
			if isHeld != (saidLast[name] > 0) || since.IsNew != isNew || since.Percent != saidLast[name] ||
				isHeld && since.Commit != oldest.Commit {
				test.Errorf("landing %d: %s holds %+v (%t), want %v%% said, new %t", landing, name, since, isHeld,
					saidLast[name], isNew)
			}
			mode, _, _ := strings.Cut(name, ".")
			said := strings.Contains(read.Note, fmt.Sprintf("; %s %s has crept up %.1f%% ", mode,
				measuredReference(test).Tag, percent))
			if said != isNew || !isNew && strings.Contains(read.Note, "; "+mode+" "+measuredReference(test).Tag+
				" has crept") {
				test.Errorf("landing %d: the note says %s crept %t, want %t:\n%s", landing, name, said, isNew,
					read.Note)
			}
		}
		carried = read.Since
	}
}

// What was last said is carried on by every landing that can't read the row or has nothing new, whichever record is the
// oldest by then, and said again once the row has crept a whole bound more, exactly. It is forgotten by a row that came
// back to under half its bound above where it crept from, for another Mac's, and when it holds no counts.
func TestWhatWasSaidOfACreepIsCarriedOnUntilItIsOver(test *testing.T) {
	test.Parallel()
	current, last, oldest := creepRecords(test)
	otherOldest, otherLast, unremembered := copiedRecord(oldest), copiedRecord(last), copiedRecord(oldest)
	otherOldest.Commit, otherLast.Machine.Name = strings.Repeat("5", 40), "Sun1"
	unremembered.Checks.Cold.Reference.Memory = nil
	said := performanceSince{Percent: 1.2, Commit: oldest.Commit, From: countsAt(test, "cold.reference", 1),
		At: countsAt(test, "cold.reference", 1.012)}
	// A creep the landing at times says for the first time, or again, percent since an oldest that counted from.
	news := func(percent float64, commit string, from float64, times float64) *performanceSince {
		return &performanceSince{Percent: percent, Commit: commit, From: countsAt(test, "cold.reference", from),
			At: countsAt(test, "cold.reference", times), IsNew: true}
	}
	// The next oldest record, once Loom let the first go: one of the days the row was creeping.
	laterOldest := countedAt(otherOldest, 1.002)
	uncounted := said
	uncounted.From, uncounted.At = performanceCounts{}, performanceCounts{}
	for _, row := range []struct {
		name         string
		last, oldest performanceFile
		times        float64
		handed       bool
		held         performanceSince
		want         *performanceSince
	}{
		{"nothing new", last, oldest, 1.015, true, said, &said},
		{"another whole bound", last, oldest, 1.022, true, said, news(2.2, oldest.Commit, 1, 1.022)},
		{"just under another bound", last, oldest, 1.021, true, said, &said},
		{"back under the bound, over half of it", last, oldest, 1.006, true, said, &said},
		{"back under half the bound", last, oldest, 1.004, true, said, nil},
		{"no oldest handed", last, oldest, 1.022, false, said, &said},
		{"the row can't be read", last, unremembered, 1.022, true, said, &said},
		{"the same creep since a later oldest", last, laterOldest, 1.0125, true, said, &said},
		{"the same creep, under its bound since a later oldest", last, laterOldest, 1.011, true, said, &said},
		{"another whole bound since a later oldest", last, laterOldest, 1.0225, true, said,
			news(2, otherOldest.Commit, 1.002, 1.0225)},
		{"back under half the bound, with a later oldest", last, laterOldest, 1.004, true, said, nil},
		{"said with no counts", last, laterOldest, 1.0125, true, uncounted, news(1, otherOldest.Commit, 1.002, 1.0125)},
		{"said with no counts, of a row that isn't creeping", last, oldest, 1.004, true, uncounted, nil},
		{"another Mac's last", otherLast, oldest, 1.015, true, said, news(1.5, oldest.Commit, 1, 1.015)},
	} {
		// Main's last is as large as this landing, so it is level with it, and marked new, as the landing that said it.
		main := performanceBaseline{record: countedAt(row.last, row.times), found: true}
		row.held.IsNew = true
		held := map[string]performanceSince{"cold.reference": row.held}
		main.record.Since = held
		against := performanceCompared(countedAt(current, row.times), main)
		read, _ := performanceCrept(against, main, performanceBaseline{record: row.oldest, found: row.handed})
		since, isHeld := read.Since["cold.reference"]
		if isHeld != (row.want != nil) || isHeld && since != *row.want {
			test.Errorf("%s: since holds %+v (%t), want %+v", row.name, since, isHeld, row.want)
		}
		isNew := row.want != nil && row.want.IsNew
		if strings.Contains(read.Note, "cold "+measuredReference(test).Tag+" has crept") != isNew {
			test.Errorf("%s: the note should say the creep %t:\n%s", row.name, isNew, read.Note)
		}
		if !held["cold.reference"].IsNew {
			test.Errorf("%s: main's own record was changed", row.name)
		}
	}
}

// A creep its cycles decided is said once too, by the cycles it had then: the row's instructions never moved.
func TestACreepOfCyclesIsSaidOnce(test *testing.T) {
	test.Parallel()
	from := performanceCounts{Instructions: 1000, Cycles: 1000}
	said := performanceSince{From: from, At: performanceCounts{Instructions: 1000, Cycles: 1120}}
	for _, row := range []struct {
		name             string
		now              performanceCounts
		decider          performanceDecider
		isOver, isPassed bool
	}{
		{"as many again", said.At, performanceByCycles, false, false},
		{"a tenth more cycles", performanceCounts{Instructions: 1000, Cycles: 1232}, performanceByCycles, false, true},
		{"its instructions crept since", performanceCounts{Instructions: 1010, Cycles: 1120}, performanceByInstructions,
			false, true},
		{"back where it was", from, performanceByInstructions, true, false},
	} {
		level := performanceColdLevelPercent
		if row.decider == performanceByCycles {
			level = performanceCyclesPercent
		}
		isOver := said.isOver(row.now, performanceColdLevelPercent, performanceCyclesPercent)
		if isPassed := said.isPassed(row.now, row.decider, level); isOver != row.isOver || isPassed != row.isPassed {
			test.Errorf("%s: over %t and passed %t, want %t and %t", row.name, isOver, isPassed, row.isOver,
				row.isPassed)
		}
	}
}

// An integrate job reads the oldest record from performanceOldestVariable: its landing's message and its record say
// what crept, and an oldest that doesn't read is the log's to say, and never the message's.
func TestAnIntegrateJobSaysWhatCreptSinceTheOldestRecord(test *testing.T) {
	test.Parallel()
	_, last, oldest := creepRecords(test)
	tag := measuredReference(test).Tag
	for _, row := range []struct {
		name, setting, said, logged string
		crept                       bool
	}{
		{name: "an oldest", said: "; cold " + tag + " has crept up 3.1% by instructions since 44444444 of " +
			performanceOldestDay, crept: true},
		{name: "an oldest that doesn't read", setting: "e30=",
			logged: "steward: no creep is read against the oldest record: the baseline record didn't read (it names " +
				"no commit), so nothing is compared\n"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
			setting := performanceOldestVariable + "=" + row.setting
			if row.setting == "" {
				setting = performanceOldestVariable + "=" + strings.TrimPrefix(baselineSetting(test,
					fixture.besideItsReference(countedAt(oldest, 0.97))), steward.VariablePreviousBaseline+"=")
			}
			ran := fixture.integrateJob(fixture.merged(), integrateJobBoxVariable+"="+performanceBox,
				baselineSetting(test, fixture.besideItsReference(last)), setting)
			if ran.exit != 0 {
				test.Fatalf("the integrate job exited %d:\n%s", ran.exit, ran.errors)
			}
			said := readLanding(test, ran.output)
			if said.record == nil {
				test.Fatalf("the landing's lines carry no record:\n%s", ran.output)
			}
			if since, isCrept := said.record.Since["cold.reference"]; isCrept != row.crept ||
				isCrept && (since.Percent != 3.1 || since.Commit != performanceOtherCommit || !since.IsNew ||
					since.At.Instructions <= since.From.Instructions) ||
				strings.Contains(said.written, `"since"`) != row.crept {
				test.Errorf("the record's since reads %v, want one %t:\n%s", said.record.Since, row.crept, said.written)
			}
			if !strings.Contains(said.message, row.said) || !strings.Contains(ran.errors, row.logged) ||
				(row.logged == "") == strings.Contains(ran.errors, "no creep is read") ||
				strings.Contains(said.message, "no creep is read") {
				test.Errorf("the message should say %q and the log alone %q; the message says\n%s\nand the log\n%s",
					row.said, row.logged, said.message, ran.errors)
			}
		})
	}
}
