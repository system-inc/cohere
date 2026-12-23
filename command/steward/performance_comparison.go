package main

import (
	"fmt"
	"math"
	"strings"

	"github.com/system-inc/steward-go/source/steward"
)

// How a landing's record is read against main's last one (#rc690m8). A Mac's own state, warm or busy, moves every time
// taken on it: Sun1's wall time moved 8% with nothing changed in cohere. The instructions a run retires barely move
// with it, so a row is judged by them, and its seconds are said beside the judgment and never decide it.
//
// Neither count holds the go commands cohere starts, which its user and system times do, so a row that reads level or
// faster while those rose is doubted (performanceRowDoubted). A landing that makes cohere wait longer, on a lock, a
// disk or a core left idle, takes longer and still reads level, a limit we accept, since only its seconds could say so
// and a Mac moves those too much to judge by.
//
// Work that was in a child process in both records rose in neither, so nothing doubts it, though the counts miss it all
// the same. A row whose cycles are too few for its CPU time is therefore never compared (performanceRowHidden), and the
// note always says so.

// performanceBaselineOnlySchema is the schema of the records from before rows were counted. One read as a baseline
// still vouches for its binary (baselineBinary), and has no counts to compare by.
const performanceBaselineOnlySchema = 4

// The change in a row's instructions, in percent, under which it reads level. performanceColdLevelPercent is the cold
// rows', about three times the 0.3% that instructions spread over 48 runs of one tree on Shackler.
//
// performanceWarmLevelPercent is the warm row's, a run of a tenth of their work. It comes from 12 timed warm runs on
// one busy Mac, four sessions of three, of one binary over the reference, each session filling stores of its own: their
// medians were 33.0, 33.2, 33.5 and 34.1 billion, 3.4% apart. It is a limit on what we can see, not on what we'll
// accept: a warm run slowed by less is slower, and this can't tell it from the spread. The first landings on each Mac
// should tighten it.
const (
	performanceColdLevelPercent = 1.0
	performanceWarmLevelPercent = 5.0
)

// The change in a row's cycles, in percent, past which they can decide it (performanceRowJudged): the same instructions
// taking more cycles each, as a worse use of memory does, or more of them finishing in fewer. The first landings on
// each Mac should tighten both.
//
// performanceColdCyclesPercent is the cold rows'. How far their medians spread is unmeasured: all there is are four
// single cold runs at the reference on one busy Mac, 3.8% apart.
//
// performanceWarmCyclesPercent is the warm row's. The four sessions on one busy Mac that set its level had medians of
// 13.6, 14.4, 14.9 and 15.0 billion cycles, 9.8% apart and their ranges often clear of each other, so a bound of 5%
// called one binary slower or faster than itself.
const (
	performanceColdCyclesPercent = 5.0
	performanceWarmCyclesPercent = 15.0
)

// performanceDoubtPercent is the rise in user plus system time, in percent, past which a row that doesn't read slower
// is doubted. It is above what a warm Mac does to CPU time, and not measured finely.
const performanceDoubtPercent = 15.0

// performanceLeastCyclesPerSecond is how many cycles a row takes for each second of its user and system time, at the
// least, when the work is cohere's own: the counts are one process's and the times its children's too, so work in a
// child brings it down.
//
// On an Apple M5, cohere's own runs took 2.65 to 2.83 billion, and 0.94 to 1.03 billion held to its slow cores, which
// is honest work too. A program run by a shell took 0.05 billion. This is about half the slowest honest run, since the
// Macs that land are other chips whose slow cores may be slower, and ten times the shell's.
//
// So it sees only work that is nearly all in a child, and is blind to the rest: a row on fast cores, at about 2.7
// billion, falls under it once more than about four fifths of its CPU time is elsewhere, and with less than that moved
// this shows nothing. Each landing's log says every row's rate (performanceRatesSaid), which shows what the landing
// Macs take.
const performanceLeastCyclesPerSecond = 500_000_000

// performanceDecider is the count that decided a row's comparison, as a record's comparedBy names it, which Loom reads
// as it is spelled here.
type performanceDecider string

const (
	performanceByInstructions performanceDecider = "Instructions"
	performanceByCycles       performanceDecider = "Cycles"
)

// performanceCompared is current read against baseline, main's last landed record: current with its note, one line, its
// compared, each compared row's percent change by performanceRows' name for it, its comparedBy, the count that decided
// each, its level, the percent under which each reads level, and its doubted, how far the user plus system time rose of
// each row doubted. Each map is nil when it would hold no row, and none is read of a baseline.
//
// The record is awareness, never a gate on speed (Kirk, Nov 21: "It's ok if we need to add cool shit and slow down
// total time, we are just aware of the change"), so a change reads as a plain fact, and nothing refuses or holds a
// landing for it.
func performanceCompared(current performanceFile, baseline performanceBaseline) performanceFile {
	read := current
	read.Compared, read.ComparedBy, read.Level, read.Doubted = nil, nil, nil, nil
	if unusable := performanceBaselineUnusable(current, baseline); unusable != "" {
		// Said though nothing is compared, so a Mac whose rows are never counted right can't go unnoticed.
		read.Note = unusable + performanceHiddenRows(current)
		return read
	}
	previous := baseline.record
	against := "against " + shortCommit(previous.Commit)
	// The same binary as main's ran: this landing changed nothing cohere compiles, so every difference is the box's own
	// drift between two measurements of one program, which the note says rather than calling it slower.
	sameBinary := current.Tools.Binary != "" && current.Tools.Binary == previous.Tools.Binary
	if sameBinary {
		against += ", the same binary (sha256 " + current.Tools.Binary[:12] + "), so no change to cohere and any " +
			"difference is the box's"
	}
	// Another Go or another build is a change to cohere's speed like any other, so it is said and compared.
	if build, before := buildNamed(current.Tools), buildNamed(previous.Tools); build != before {
		against += ", built as " + build + " where main's was " + before
	}
	rows := []string{}
	compared, comparedBy := map[string]float64{}, map[string]performanceDecider{}
	levels, doubted := map[string]float64{}, map[string]float64{}
	for _, row := range performanceRows {
		now, before := row.row(current.Checks), row.row(previous.Checks)
		name := row.mode + " " + performanceTreeNamed(row.tree, referenceTagOf(current))
		seconds := fmt.Sprintf("%.2f s, was %.2f s", float64(now.Wall.Median)/1000, float64(before.Wall.Median)/1000)
		problem := performanceRowUnlike(row.tree, now, before)
		// Another reference is another tree under the rows timed there alone: the root's ends before any of them runs.
		if row.tree == performanceReferenceTree && referenceNamed(current) != referenceNamed(previous) {
			problem = "ran at " + referenceNamed(current) + ", and main's at " + referenceNamed(previous)
		}
		// First among what stops a comparison, so no other reason keeps it from being said.
		if hidden := performanceRowHidden(before, " in main's record"); hidden != "" {
			problem = hidden
		}
		if hidden := performanceRowHidden(now, ""); hidden != "" {
			problem = hidden
		}
		if problem != "" {
			rows = append(rows, name+" "+problem+", so not compared, "+seconds)
			continue
		}
		change, decider, level := performanceRowJudged(now, before, row.level, row.cycles)
		compared[row.name], comparedBy[row.name], levels[row.name] = change, decider, level
		said := fmt.Sprintf("%s %+.1f%% by %s (%s), %s", name, change, strings.ToLower(string(decider)),
			performanceChangeNamed(change, level, sameBinary), seconds)
		if findings := performanceFindingsMoved(now, before); findings != "" {
			said += ", " + findings
		}
		if rise, isDoubted := performanceRowDoubted(now, before, change, level); isDoubted {
			doubted[row.name] = rise
			said += fmt.Sprintf(", doubted: its user plus system time rose %.1f%%, so its work may have moved to a "+
				"child process, which these counts leave out, or the Mac ran slower", rise)
		}
		rows = append(rows, said)
	}
	read.Note = against + ": " + strings.Join(rows, "; ")
	if len(compared) > 0 {
		read.Compared, read.ComparedBy, read.Level = compared, comparedBy, levels
	}
	if len(doubted) > 0 {
		read.Doubted = doubted
	}
	return read
}

// performanceBaselineUnusable is why no row of current is compared with baseline, as the note says it, empty when each
// may be. With no baseline it says none was handed, and when the baseline didn't read, it names why. One from before
// rows were counted says so, and one of another shape is its own line, since another schema may name its numbers
// otherwise and so read as none. A baseline that measured nothing, a skipped record, has nothing to compare, one taken
// on a box that wasn't quiet holds its load's numbers as much as cohere's, and one from another machine is a line of
// its own.
func performanceBaselineUnusable(current performanceFile, baseline performanceBaseline) string {
	previous := baseline.record
	switch {
	case !baseline.found:
		return "no baseline was handed (" + steward.VariablePreviousBaseline + " and " + performanceBaselineVariable +
			" unset), so nothing is compared"
	case baseline.unread != "":
		return "the baseline record didn't read (" + baseline.unread + "), so nothing is compared"
	case current.Checks == nil:
		return "nothing measured, so nothing is compared"
	}
	against := shortCommit(previous.Commit)
	if previous.Schema == performanceBaselineOnlySchema {
		return fmt.Sprintf("main's record at %s is schema %d, which counts no instructions, so nothing is compared",
			against, previous.Schema)
	}
	if previous.Schema != current.Schema ||
		(previous.Checks != nil && previous.Checks.Rounds != current.Checks.Rounds) {
		shape := fmt.Sprintf("schema %d", previous.Schema)
		if previous.Checks != nil {
			shape += fmt.Sprintf(", rounds %d/%d/%d", previous.Checks.Rounds.Cold, previous.Checks.Rounds.Reference,
				previous.Checks.Rounds.Warm)
		}
		return fmt.Sprintf("main's at %s was measured in another shape (%s), so not compared", against, shape)
	}
	if previous.Checks == nil {
		skipped := ""
		if previous.Skipped != "" {
			skipped = " (" + previous.Skipped + ")"
		}
		return fmt.Sprintf("main's record at %s measured nothing%s, so nothing is compared", against, skipped)
	}
	if busy := performanceBusy(previous.Machine); busy != "" {
		return fmt.Sprintf("main's record at %s was measured on a box its record doesn't show as quiet (%s), so "+
			"nothing is compared", against, busy)
	}
	if machine, before := machineNamed(current.Machine), machineNamed(previous.Machine); machine != before {
		return fmt.Sprintf("measured on %s, and main's at %s on %s: another machine, so not compared", machine,
			against, before)
	}
	return ""
}

// performanceRowUnlike is why a row timed at tree is never compared with the same row of main's record, empty when it
// may be. Each must have checked the same files, since a run that checked less does less, and each must have been
// counted: a row with no instructions is never judged by its seconds in their place.
//
// At the root each must have found the same too. The reference's tree never changes, so what is found there moves only
// with cohere's own rules, and a landing that changes a rule is one whose speed we most want to see: its rows are
// compared all the same, and the note says both counts (performanceFindingsMoved). A run there that finds nothing where
// main's found something is no such landing, but one whose rules look not to have run, so it isn't compared.
func performanceRowUnlike(tree string, now performanceRow, before performanceRow) string {
	nowCounted := now.Instructions != nil && now.Cycles != nil
	beforeCounted := before.Instructions != nil && before.Cycles != nil
	switch {
	case now.Checked == nil || before.Checked == nil:
		return "doesn't say in both records what it checked"
	case now.Checked.Files != before.Checked.Files,
		tree != performanceReferenceTree && *now.Checked != *before.Checked:
		return fmt.Sprintf("checked %d files and %d findings, and main's %d and %d", now.Checked.Files,
			now.Checked.Findings, before.Checked.Files, before.Checked.Findings)
	case now.Checked.Findings == 0 && before.Checked.Findings > 0:
		return fmt.Sprintf("finds nothing where main's found %d, which looks like rules that didn't run",
			before.Checked.Findings)
	case !nowCounted && !beforeCounted:
		return "counted no instructions here or in main's record"
	case !nowCounted:
		return "counted no instructions here"
	case !beforeCounted:
		return "counted no instructions in main's record"
	case before.Instructions.Median <= 0 || before.Cycles.Median <= 0:
		return "counts no work in main's record"
	}
	return ""
}

// performanceRowRate is how many cycles row took for each second of its user and system time, by their medians, and
// whether that is known: a row with no cycles, or no CPU time to divide them by, says nothing of where its work was.
func performanceRowRate(row performanceRow) (float64, bool) {
	milliseconds := row.User.Median + row.System.Median
	if row.Cycles == nil || row.Cycles.Median <= 0 || milliseconds <= 0 {
		return 0, false
	}
	return float64(row.Cycles.Median) * 1000 / float64(milliseconds), true
}

// performanceRatesSaid is what the log says of a measured record on every landing, each row's rate (performanceRowRate)
// in billions, hidden or not, so performanceLeastCyclesPerSecond can be set by what landings take. It is the log's and
// not the note's, which the landing's message and its record carry.
func performanceRatesSaid(record performanceFile) string {
	said := make([]string, 0, len(performanceRows))
	for _, row := range performanceRows {
		rate := "unknown"
		if perSecond, known := performanceRowRate(row.row(record.Checks)); known {
			rate = fmt.Sprintf("%.2f", perSecond/1e9)
		}
		said = append(said, row.mode+" "+performanceTreeNamed(row.tree, referenceTagOf(record))+" "+rate)
	}
	return "billions of cycles for each second of CPU time: " + strings.Join(said, ", ")
}

// performanceRowHidden is why row's counts can't stand for its work, where naming the record it is of when it isn't the
// landing's, empty when they can: it took fewer cycles for each second of its CPU time than
// performanceLeastCyclesPerSecond, so most of that time was in processes the counts leave out. A row whose rate isn't
// known is never read as hidden.
func performanceRowHidden(row performanceRow, where string) string {
	perSecond, known := performanceRowRate(row)
	if !known || perSecond >= performanceLeastCyclesPerSecond {
		return ""
	}
	return fmt.Sprintf("took %.2f billion cycles for each second of its CPU time%s, where cohere's own work takes at "+
		"least %.2f: most of its CPU time was in processes these counts leave out", perSecond/1e9, where,
		float64(performanceLeastCyclesPerSecond)/1e9)
}

// performanceHiddenRows is what the note says of each row of current whose work its counts miss (performanceRowHidden),
// each after a semicolon, for a note that compares nothing, and empty when there is none.
func performanceHiddenRows(current performanceFile) string {
	if current.Checks == nil {
		return ""
	}
	said := ""
	for _, row := range performanceRows {
		if hidden := performanceRowHidden(row.row(current.Checks), ""); hidden != "" {
			said += "; " + row.mode + " " + performanceTreeNamed(row.tree, referenceTagOf(current)) + " " + hidden
		}
	}
	return said
}

// performanceFindingsMoved is what the note says of a compared row that found another number of things than main's,
// empty when it found as many: finding more or fewer is work of the rules' own, which the counts can't part from the
// rest.
func performanceFindingsMoved(now performanceRow, before performanceRow) string {
	if now.Checked.Findings == before.Checked.Findings {
		return ""
	}
	return fmt.Sprintf("it finds %d where main's found %d, so some of this may be the rules' own work",
		now.Checked.Findings, before.Checked.Findings)
}

// performanceRowJudged is a row's percent change from before to now, the count that decided it and the percent under
// which it reads level: the row's bound for that count, instructionsBound or cyclesBound, both rows having passed
// performanceRowUnlike. Instructions decide, unless the cycles moved past their bound with every round apart from
// before's and the instructions can't say it: they read level, or they moved apart in the opposite direction, since
// more instructions can finish sooner, and fewer later. So a row its cycles decided never reads level.
func performanceRowJudged(
	now performanceRow,
	before performanceRow,
	instructionsBound float64,
	cyclesBound float64,
) (float64, performanceDecider, float64) {
	instructions := percentChanged(now.Instructions.Median, before.Instructions.Median)
	cycles := percentChanged(now.Cycles.Median, before.Cycles.Median)
	cyclesMoved := performanceMoved(*now.Cycles, *before.Cycles)
	opposed := performanceMoved(*now.Instructions, *before.Instructions)*cyclesMoved < 0
	level := math.Abs(instructions) < instructionsBound
	if cyclesMoved != 0 && math.Abs(cycles) > cyclesBound && (level || opposed) {
		return cycles, performanceByCycles, cyclesBound
	}
	return instructions, performanceByInstructions, instructionsBound
}

// performanceRowDoubted is how much more user plus system time now took than before, in percent, and whether that
// doubts a row judged to have changed by change, level under level: it reads level or faster, and its CPU time rose by
// more than performanceDoubtPercent with the ranges apart. The counts are cohere's own process's and the times are its
// children's too, so either work moved to a child, a go command among them, which reads faster since the counts lose
// it, or the Mac took longer over the work, and nothing here says which. A row that reads slower already says what a
// rise would. Each range is its user time's and its system time's added, which is never narrower than the rounds' own
// sums, so ranges apart here are apart in truth.
func performanceRowDoubted(
	now performanceRow,
	before performanceRow,
	change float64,
	level float64,
) (float64, bool) {
	total := func(row performanceRow) performanceSpread {
		return performanceSpread{Median: row.User.Median + row.System.Median,
			Minimum: row.User.Minimum + row.System.Minimum, Maximum: row.User.Maximum + row.System.Maximum}
	}
	took, tookBefore := total(now), total(before)
	if change >= level || tookBefore.Median <= 0 || performanceMoved(took, tookBefore) <= 0 {
		return 0, false
	}
	rise := percentChanged(took.Median, tookBefore.Median)
	return rise, rise > performanceDoubtPercent
}

// performanceMoved is 1 when every round of now took more than every round of before, -1 when every one took less, and
// 0 while their ranges overlap.
func performanceMoved(now performanceSpread, before performanceSpread) int {
	switch {
	case now.Minimum > before.Maximum:
		return 1
	case now.Maximum < before.Minimum:
		return -1
	}
	return 0
}

// percentChanged is how much more now is than before, which is over 0, in percent to one decimal.
func percentChanged(now int64, before int64) float64 {
	change := 100 * (float64(now)/float64(before) - 1)
	if rounded := math.Round(change*10) / 10; rounded != 0 {
		return rounded
	}
	// A change that rounds to nothing from below rounds to a negative zero, which JSON and the note would write -0.
	return 0
}

// performanceChangeNamed is change in a word: level under level percent either way, and otherwise slower or
// faster, or, between two measurements of one binary, sameBinary, drifted up or drifted down, the box's own spread and
// never cohere's speed.
func performanceChangeNamed(change float64, level float64, sameBinary bool) string {
	switch {
	case math.Abs(change) < level:
		return "level"
	case change > 0 && sameBinary:
		return "drifted up"
	case sameBinary:
		return "drifted down"
	case change > 0:
		return "slower"
	}
	return "faster"
}

// referenceTagOf is what the note names record's reference row by: the tag the record names, which every record
// holding checks names (performanceFileOf), and the reference's folder in one that names none.
func referenceTagOf(record performanceFile) string {
	if record.Reference == nil {
		return performanceReferenceTree
	}
	return record.Reference.Tag
}

// referenceNamed is the reference record's row ran at as the note names it, its tag and commit, or that it names none.
func referenceNamed(record performanceFile) string {
	if record.Reference == nil {
		return "no reference it names"
	}
	return record.Reference.Tag + " at " + shortCommit(record.Reference.Commit)
}
