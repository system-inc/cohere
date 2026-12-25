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
// disk or a core left idle, takes longer and still reads level, since only its seconds could say so and a Mac moves
// those too much to judge by. So a row whose seconds moved further than a Mac moves them is said to wait longer or less
// (performanceRowWaited), beside its verdict and never in place of it.
//
// Work that was in a child process in both records rose in neither, so nothing doubts it, though the counts miss it all
// the same. A row whose cycles are too few for its CPU time is therefore never compared (performanceRowHidden), and the
// note always says so.

// performanceBaselineOnlySchema is the schema of the records from before rows were counted. One read as a baseline
// still vouches for its binary (baselineBinary), and has no counts to compare by.
const performanceBaselineOnlySchema = 4

// The change in a row's instructions, in percent, under which it reads level. Both come from the 50 landings of Dec 23
// after the compiler's profile was trained, 27 on one Mac and 23 on the other. Each was another cohere, so a spread
// here holds what those changes did as well as what the Mac did. Left out are the cold rows of a Mac short of memory,
// which are never compared, and one warm row whose store hadn't settled (performanceStoreSettleLine).
//
// performanceColdLevelPercent is the cold rows'. At the reference, whose tree never changes, they lay at most 0.7%
// apart over the day.
//
// performanceWarmLevelPercent is the warm row's, a run of a tenth of their work. It lay 0.8% apart on one Mac and 1.0%
// on the other. It is a limit on what we can see, not on what we'll accept: a warm run slowed by less is slower, and
// this can't tell it from the spread.
const (
	performanceColdLevelPercent = 1.0
	performanceWarmLevelPercent = 1.5
)

// performanceCyclesPercent is the change in a row's cycles, in percent, past which they can decide it
// (performanceRowJudged): the same instructions taking more cycles each, as a worse use of memory does, or more of them
// finishing in fewer. They move with the Mac far more than instructions do: over those same landings the cold row at
// the reference lay 6.9% apart on one Mac, and the warm row 4.8%, with their instructions level. A bound of 5% called
// one landing faster and none was.
const performanceCyclesPercent = 10.0

// performanceDoubtPercent is the rise in user plus system time, in percent, past which a row that doesn't read slower
// is doubted. It is above what a warm Mac does to CPU time, and not measured finely.
const performanceDoubtPercent = 15.0

// The change in a row's seconds, in percent, from which it is said to wait longer or less, and the change in its user
// plus system time under which that is said (performanceRowWaited). Both come from the 522 pairs of one Mac's landings,
// one after the other, of the 60 hours to Dec 25: 189 read level with every round of their seconds apart.
//
// Of those whose CPU time moved by under 10%, the landing that took a wait out of every warm run moved its seconds by
// 40.0% on one Mac and 40.8% on the other, and no other moved by more than 22.2%. A loaded Mac moves seconds further,
// by 97% once, and its CPU time with them: by 48% there, and by more than a quarter wherever they moved by 30%.
const (
	performanceWaitedPercent    = 30.0
	performanceWaitedCpuPercent = 10.0
)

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

// performanceFilesMovedPercent is how much a tree's file count moves, in percent, before its row is compared with
// nothing. The root's moves by a few files with most landings, and work goes about with files, so under 1% it moves the
// row less than a verdict takes (performanceColdLevelPercent). Left uncompared, those landings hid a Mac whose root row
// had risen 6% for two and a half hours (#0v38gvz).
const performanceFilesMovedPercent = 1.0

// performanceDecider is the count that decided a row's comparison, as a record's comparedBy names it, which Loom reads
// as it is spelled here.
type performanceDecider string

const (
	performanceByInstructions performanceDecider = "Instructions"
	performanceByCycles       performanceDecider = "Cycles"
)

// performanceCompared is current read against baseline, main's last landed record: current with its note, one line, its
// compared, each compared row's percent change by performanceRows' name for it, its comparedBy, the count that decided
// each, its level, the percent under which each reads level, its doubted, how far the user plus system time rose of
// each row doubted, its waited, how far the seconds moved of each row that waits longer or less for the same work, and
// its uncompared, why each row that isn't compared isn't (performanceUncompared). Each map is nil
// when it would hold no row, and none is read of a baseline. Where nothing at all is compared the note says why once,
// and uncompared holds only the rows whose own counts can't be judged.
//
// The record is awareness, never a gate on speed: a feature may cost some time, as long as the change says how much. So
// a change reads as a plain fact, and nothing refuses or holds a landing for it.
func performanceCompared(current performanceFile, baseline performanceBaseline) performanceFile {
	read := current
	read.Compared, read.ComparedBy, read.Level = nil, nil, nil
	read.Doubted, read.Waited, read.Uncompared = nil, nil, nil
	if unusable := performanceBaselineUnusable(current, baseline); unusable != "" {
		// Said though nothing is compared, so a Mac whose rows are never counted right can't go unnoticed.
		read.Note, read.Uncompared = performanceUnjudgedRows(unusable, current)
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
	levels, doubted, waited := map[string]float64{}, map[string]float64{}, map[string]float64{}
	uncompared := map[string]performanceUncompared{}
	for _, row := range performanceRows {
		now, before := row.row(current.Checks), row.row(previous.Checks)
		// The log says why this landing timed no TypeScript, and with none in main's record either there is no change.
		if !performanceRowTimed(now) && !performanceRowTimed(before) {
			continue
		}
		name := row.mode + " " + performanceTreeNamed(row.tree, referenceTagOf(current))
		seconds := performanceSecondsSaid(now, before)
		if problem := performanceRowProblem(row.tree, now, before, current, previous); problem.Reason != "" {
			uncompared[row.name] = problem
			rows = append(rows, name+" "+problem.Said+", so not compared, "+seconds)
			continue
		}
		change, decider, level := performanceRowJudged(now, before, row.level, row.cycles)
		compared[row.name], comparedBy[row.name], levels[row.name] = change, decider, level
		said := fmt.Sprintf("%s %+.1f%% by %s (%s), %s", name, change, strings.ToLower(string(decider)),
			performanceChangeNamed(change, level, sameBinary), seconds)
		if checked := performanceCheckedMoved(now, before); checked != "" {
			said += ", " + checked
		}
		if rise, isDoubted := performanceRowDoubted(now, before, change, level); isDoubted {
			doubted[row.name] = rise
			said += fmt.Sprintf(", doubted: its user plus system time rose %.1f%%, so its work may have moved to a "+
				"child process, which these counts leave out, or the Mac ran slower", rise)
		}
		if moved, cpu, isWaited := performanceRowWaited(now, before, change, level); isWaited {
			waited[row.name] = moved
			waits := "longer"
			if moved < 0 {
				waits = "less"
			}
			said += fmt.Sprintf(", and it waits %s for the same work: its seconds moved %+.1f%% and its user plus "+
				"system time %+.1f%%", waits, moved, cpu)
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
	if len(waited) > 0 {
		read.Waited = waited
	}
	if len(uncompared) > 0 {
		read.Uncompared = uncompared
	}
	return read
}

// performanceRowProblem is why the row timed at tree, now in current and before in previous, isn't compared, empty when
// it may be. That a row's own counts can't be judged comes first among what stops a comparison, so no other reason
// keeps it from being said.
func performanceRowProblem(
	tree string,
	now performanceRow,
	before performanceRow,
	current performanceFile,
	previous performanceFile,
) performanceUncompared {
	if unjudged := performanceRowUnjudged(now, performanceThisSide); unjudged.Reason != "" {
		return unjudged
	}
	if unjudged := performanceRowUnjudged(before, performanceLastSide); unjudged.Reason != "" {
		return unjudged
	}
	// Another tree under the rows timed there alone: the root's ends before any of them runs.
	if other := performanceOtherTree(tree, current, previous); other != "" {
		return performanceUncompared{Reason: performanceOtherReference, Said: other}
	}
	return performanceRowUnlike(tree, now, before)
}

// performanceRowTimed is whether row was timed at all: the TypeScript project's rows aren't in a record from before
// them, nor in one whose project couldn't be timed.
func performanceRowTimed(row performanceRow) bool {
	return row.Wall.Median > 0
}

// performanceSecondsSaid is what the note says of a row's seconds, now and in main's record, leaving out a side that
// didn't time it.
func performanceSecondsSaid(now performanceRow, before performanceRow) string {
	took, was := fmt.Sprintf("%.2f s", float64(now.Wall.Median)/1000),
		fmt.Sprintf("was %.2f s", float64(before.Wall.Median)/1000)
	switch {
	case !performanceRowTimed(before):
		return took
	case !performanceRowTimed(now):
		return was
	}
	return took + ", " + was
}

// performanceOtherTree is how the tree a row ran at differs between two records, as the note says it, empty when it is
// one tree: the reference at another commit, or the TypeScript project of another digest, or timed in other rounds.
// The root is each landing's own and is held to its files instead (performanceRowUnlike).
func performanceOtherTree(tree string, current performanceFile, previous performanceFile) string {
	switch tree {
	case performanceReferenceTree:
		if now, before := referenceNamed(current), referenceNamed(previous); now != before {
			return "ran at " + now + ", and main's at " + before
		}
	case performanceTypeScriptTree:
		now, before := current.Checks.TypeScript, previous.Checks.TypeScript
		if now == nil || before == nil {
			return ""
		}
		if now.Tree != before.Tree {
			return fmt.Sprintf("ran over the project %s, and main's over %s", shortCommit(now.Tree.Digest),
				shortCommit(before.Tree.Digest))
		}
		if now.Rounds != before.Rounds {
			return fmt.Sprintf("took rounds of %d/%d/%d, and main's of %d/%d/%d", now.Rounds.Cold, now.Rounds.Edit,
				now.Rounds.TypeEdit, before.Rounds.Cold, before.Rounds.Edit, before.Rounds.TypeEdit)
		}
	}
	return ""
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
		return "no baseline was handed (" + steward.VariablePreviousBaseline + " unset), so nothing is compared"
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
// counted, and said what memory it had: a row with no instructions is never judged by its seconds in their place, and
// one whose memory is unknown may have run short.
//
// At the root, whose files most landings change, the count may move by under performanceFilesMovedPercent, and the note
// says both counts (performanceCheckedMoved), but each must have found the same. The reference's tree never changes, so
// what is found there moves only with cohere's own rules, and a landing that changes a rule is one whose speed we most
// want to see: its rows are compared all the same, and the note says both counts. A run there that finds nothing where
// main's found something is no such landing, but one whose rules look not to have run, so it isn't compared. So it is
// at the TypeScript project, whose findings are planted.
//
// A row there that judged another number of files than main's took other answers from its cache, so it did other work:
// it isn't compared, and the note says both counts, since an edit that judges more is a change people feel whatever the
// rest of the run took.
func performanceRowUnlike(tree string, now performanceRow, before performanceRow) performanceUncompared {
	uncounted, uncountedWhere := performanceSideLacking(now.Instructions != nil && now.Cycles != nil,
		before.Instructions != nil && before.Cycles != nil)
	_, isKnown := performanceRowTightest(now)
	_, isLastKnown := performanceRowTightest(before)
	unsaid, unsaidWhere := performanceSideLacking(isKnown, isLastKnown)
	untimed, untimedWhere := performanceSideLacking(performanceRowTimed(now), performanceRowTimed(before))
	switch {
	case untimed != "":
		return performanceUncompared{Reason: performanceNotCounted, Side: untimed, Said: "wasn't timed " + untimedWhere}
	case now.Checked == nil || before.Checked == nil:
		return performanceUncompared{Reason: performanceNoCheckedSaid,
			Said: "doesn't say in both records what it checked"}
	case performanceFilesMoved(tree, now.Checked.Files, before.Checked.Files),
		tree == "root" && now.Checked.Findings != before.Checked.Findings:
		return performanceUncompared{Reason: performanceOtherChecked, This: now.Checked, Last: before.Checked,
			Said: fmt.Sprintf("checked %d files and %d findings, and main's %d and %d", now.Checked.Files,
				now.Checked.Findings, before.Checked.Files, before.Checked.Findings)}
	case now.Checked.Findings == 0 && before.Checked.Findings > 0:
		return performanceUncompared{Reason: performanceFoundNothing, Last: before.Checked,
			Said: fmt.Sprintf("finds nothing where main's found %d, which looks like rules that didn't run",
				before.Checked.Findings)}
	case now.Checked.Judged != nil && before.Checked.Judged != nil && *now.Checked.Judged != *before.Checked.Judged:
		return performanceUncompared{Reason: performanceOtherJudged, This: now.Checked, Last: before.Checked,
			Said: fmt.Sprintf("judged %d files afresh where main's judged %d, so its cache answered otherwise",
				*now.Checked.Judged, *before.Checked.Judged)}
	case uncounted != "":
		return performanceUncompared{Reason: performanceNotCounted, Side: uncounted,
			Said: "counted no instructions " + uncountedWhere}
	case before.Instructions.Median <= 0 || before.Cycles.Median <= 0:
		return performanceUncompared{Reason: performanceNotCounted, Side: performanceLastSide,
			Said: "counts no work in main's record"}
	case unsaid != "":
		return performanceUncompared{Reason: performanceNoMemorySaid, Side: unsaid,
			Said: "doesn't say " + unsaidWhere + " what memory it had"}
	}
	return performanceUncompared{}
}

// performanceFilesMoved is whether a row's count of files at tree moved too far to compare, from before to now: at all
// at a tree that never changes, the reference and the TypeScript project, and by performanceFilesMovedPercent or more
// at the root.
func performanceFilesMoved(tree string, now int, before int) bool {
	if tree != "root" || before <= 0 {
		return now != before
	}
	return 100*math.Abs(float64(now-before))/float64(before) >= performanceFilesMovedPercent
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
		if !performanceRowTimed(row.row(record.Checks)) {
			continue
		}
		rate := "unknown"
		if perSecond, known := performanceRowRate(row.row(record.Checks)); known {
			rate = fmt.Sprintf("%.2f", perSecond/1e9)
		}
		said = append(said, row.mode+" "+performanceTreeNamed(row.tree, referenceTagOf(record))+" "+rate)
	}
	return "billions of cycles for each second of CPU time: " + strings.Join(said, ", ")
}

// performanceRowHidden is why row's counts, of side's record, can't stand for its work, empty when they can: it took
// fewer cycles for each second of its CPU time than performanceLeastCyclesPerSecond, so most of that time was in
// processes the counts leave out. A row whose rate isn't known is never read as hidden.
func performanceRowHidden(row performanceRow, side performanceSide) performanceUncompared {
	perSecond, known := performanceRowRate(row)
	if !known || perSecond >= performanceLeastCyclesPerSecond {
		return performanceUncompared{}
	}
	return performanceUncompared{Reason: performanceHiddenWork, Side: side, CyclesPerSecond: int64(perSecond),
		Said: fmt.Sprintf("took %.2f billion cycles for each second of its CPU time%s, where cohere's own work takes "+
			"at least %.2f: most of its CPU time was in processes these counts leave out", perSecond/1e9,
			performanceSideNamed(side), float64(performanceLeastCyclesPerSecond)/1e9)}
}

// performanceRowUnjudged is why row's own counts, of side's record, can't be judged against any other, empty when they
// can: they miss its work (performanceRowHidden), or its Mac was short of memory (performanceRowShort).
func performanceRowUnjudged(row performanceRow, side performanceSide) performanceUncompared {
	if hidden := performanceRowHidden(row, side); hidden.Reason != "" {
		return hidden
	}
	return performanceRowShort(row, side)
}

// performanceUnjudgedRows is the note and the uncompared of a record compared with nothing, for the reason unusable:
// that reason, and after it each row of current whose own counts can't be judged (performanceRowUnjudged), nil when
// there is none.
func performanceUnjudgedRows(
	unusable string,
	current performanceFile,
) (string, map[string]performanceUncompared) {
	if current.Checks == nil {
		return unusable, nil
	}
	note, uncompared := unusable, map[string]performanceUncompared(nil)
	for _, row := range performanceRows {
		unjudged := performanceRowUnjudged(row.row(current.Checks), performanceThisSide)
		if unjudged.Reason == "" {
			continue
		}
		if uncompared == nil {
			uncompared = map[string]performanceUncompared{}
		}
		uncompared[row.name] = unjudged
		note += "; " + row.mode + " " + performanceTreeNamed(row.tree, referenceTagOf(current)) + " " + unjudged.Said
	}
	return note, uncompared
}

// performanceCheckedMoved is what the note says of a compared row that checked or found another number than main's,
// empty when both are the same: more files are more work, and finding more or fewer is work of the rules' own, neither
// of which the counts can part from the rest.
func performanceCheckedMoved(now performanceRow, before performanceRow) string {
	if now.Checked.Files != before.Checked.Files {
		return fmt.Sprintf("it checks %d files where main's checked %d, so some of this may be the files' own work",
			now.Checked.Files, before.Checked.Files)
	}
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
	took, tookBefore := performanceCpuTime(now), performanceCpuTime(before)
	if change >= level || tookBefore.Median <= 0 || performanceMoved(took, tookBefore) <= 0 {
		return 0, false
	}
	rise := percentChanged(took.Median, tookBefore.Median)
	return rise, rise > performanceDoubtPercent
}

// performanceCpuTime is row's user plus system time, each end of its range the two times' own added.
func performanceCpuTime(row performanceRow) performanceSpread {
	return performanceSpread{Median: row.User.Median + row.System.Median,
		Minimum: row.User.Minimum + row.System.Minimum, Maximum: row.User.Maximum + row.System.Maximum}
}

// performanceRowWaited is how far now's seconds moved from before's and how far its user plus system time did, in
// percent, and whether a row judged to have changed by change, level under level, is said to wait longer or less: it
// reads level, and every round of its seconds is apart from before's, by performanceWaitedPercent or more, while its
// CPU time moved by under performanceWaitedCpuPercent. A Mac under load moves both.
func performanceRowWaited(
	now performanceRow,
	before performanceRow,
	change float64,
	level float64,
) (float64, float64, bool) {
	took, tookBefore := performanceCpuTime(now), performanceCpuTime(before)
	if math.Abs(change) >= level || before.Wall.Median <= 0 || tookBefore.Median <= 0 ||
		performanceMoved(now.Wall, before.Wall) == 0 {
		return 0, 0, false
	}
	moved, cpu := percentChanged(now.Wall.Median, before.Wall.Median), percentChanged(took.Median, tookBefore.Median)
	return moved, cpu, math.Abs(moved) >= performanceWaitedPercent && math.Abs(cpu) < performanceWaitedCpuPercent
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
