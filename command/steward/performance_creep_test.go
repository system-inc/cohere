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
		against := performanceCompared(countedAt(current, row.times),
			performanceBaseline{record: row.last, found: true})
		read, unusable := performanceCrept(against, performanceBaseline{record: row.oldest, found: row.handed})
		want := map[string]performanceSince(nil)
		for _, name := range row.crept {
			if want == nil {
				want = map[string]performanceSince{}
			}
			want[name] = performanceSince{Percent: row.percent, Commit: row.oldest.Commit}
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
	if read, unusable := performanceCrept(current, performanceBaseline{found: true,
		unread: "it names no commit"}); read.Note != current.Note || !strings.Contains(unusable, "it names no commit") {
		test.Errorf("an oldest that didn't read says %q, with the note %q", unusable, read.Note)
	}
}

// A row that takes 0.8% more with every landing reads level against the last each time, and says it crept from the
// first landing that passes its own bound since the oldest.
func TestARowCreepingUnderItsBoundIsSaidOnceItPassesIt(test *testing.T) {
	test.Parallel()
	current, last, oldest := creepRecords(test)
	times := 1.0
	for landing := 1; landing <= 8; landing++ {
		before := countedAt(last, times)
		times *= 1.008
		against := performanceCompared(countedAt(current, times), performanceBaseline{record: before, found: true})
		read, unusable := performanceCrept(against, performanceBaseline{record: oldest, found: true})
		for _, row := range performanceRows {
			if change := against.Compared[row.name]; performanceRowTimed(row.row(current.Checks)) && change != 0.8 {
				test.Fatalf("landing %d: %s changed %.1f%% against the last, want 0.8%%", landing, row.name, change)
			}
			_, isSaid := read.Since[row.name]
			want := row.name != "cold.root" && performanceRowTimed(row.row(current.Checks)) &&
				percentChanged(int64(times*1e12), 1e12) >= row.level
			if isSaid != want {
				test.Errorf("landing %d: %s says it crept %t, want %t, %.1f%% since the oldest:\n%s", landing, row.name,
					isSaid, want, 100*(times-1), read.Note)
			}
		}
		if unusable != "" {
			test.Errorf("landing %d: the oldest can't be used: %s", landing, unusable)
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
				isCrept && since != (performanceSince{Percent: 3.1, Commit: performanceOtherCommit}) ||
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
