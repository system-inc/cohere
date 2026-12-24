package main

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
)

// A row that takes a little longer with every landing never reads slower, since each change stays under what one
// comparison can see. So the reference's rows, whose tree never changes, are also read against the oldest record of
// main's that can be compared, and the note says how far they crept since (#d1rkkcb).

// performanceCreepRows are the rows read for a creep, by performanceRows' names. The root's is left out: its own files
// grow with nearly every landing, so in time it always reads slower.
var performanceCreepRows = []string{"cold.reference", "warm.reference"}

// performanceCreepForgotten is the share of a row's bound that what is left of a creep falls under before the record
// forgets it, so a row that comes back is said again if it creeps again, and one that only wavers at its bound isn't.
const performanceCreepForgotten = 0.5

// performanceSince is how far a row had crept, in percent, since the record of main at Commit, when a landing last said
// so. IsNew marks the landing that says it: every landing after carries what was said, so none says it again until the
// row has crept another whole bound past it.
type performanceSince struct {
	Percent float64 `json:"percent"`
	Commit  string  `json:"commit"`
	IsNew   bool    `json:"isNew,omitempty"`
}

// performanceCrept is record, read against last, main's last (performanceCompared), and naming that one's commit in its
// against, with what crept since oldest: a row of performanceCreepRows that reads slower than oldest's by its own
// bound, and that didn't read slower than the last or couldn't be compared with it, since a row that did has said so.
// The note says each one's percent, the count that decided it, and oldest's commit and day, once: again only when it
// has crept another whole bound past what was last said, which last's record holds and this one carries on, whether or
// not this landing could read the row. A row that comes back under performanceCreepForgotten of its bound is forgotten,
// as is what was said since another oldest. Since is nil when nothing was said and none crept.
//
// It also returns why oldest, or a row of it, can't be used, for the log alone, empty when all of it can. Nothing is
// said when no oldest was handed, when it is the last record itself, or when it measured this very binary, whose
// difference is the box's.
func performanceCrept(
	record performanceFile,
	last performanceBaseline,
	oldest performanceBaseline,
) (performanceFile, string) {
	read := record
	read.Since = performanceSaidBefore(record, last)
	first := oldest.record
	if !oldest.found || record.Checks == nil || oldest.unread == "" && (first.Commit == record.Against ||
		record.Tools.Binary != "" && record.Tools.Binary == first.Tools.Binary) {
		return read, ""
	}
	if unusable := performanceBaselineUnusable(record, oldest); unusable != "" {
		return read, unusable
	}
	unusable := []string{}
	for _, row := range performanceRows {
		if !slices.Contains(performanceCreepRows, row.name) {
			continue
		}
		name := row.mode + " " + performanceTreeNamed(row.tree, referenceTagOf(record))
		now, before := row.row(record.Checks), row.row(first.Checks)
		if problem := performanceRowProblem(row.tree, now, before, record, first); problem.Reason != "" {
			unusable = append(unusable, name+" "+problem.Said)
			continue
		}
		change, decider, level := performanceRowJudged(now, before, row.level, row.cycles)
		said, wasSaid := read.Since[row.name]
		if wasSaid && (said.Commit != first.Commit || change < performanceCreepForgotten*row.level) {
			delete(read.Since, row.name)
			said, wasSaid = performanceSince{}, false
		}
		against, isCompared := record.Compared[row.name]
		// Held in tenths, as a change is rounded, since 1.2 and 1 more don't add to the 2.2 a change reads.
		if change < level || isCompared && against >= record.Level[row.name] ||
			wasSaid && math.Round(10*change) < math.Round(10*(said.Percent+level)) {
			continue
		}
		if read.Since == nil {
			read.Since = map[string]performanceSince{}
		}
		read.Since[row.name] = performanceSince{Percent: change, Commit: first.Commit, IsNew: true}
		day, _, _ := strings.Cut(first.MeasuredAt, "T")
		read.Note += fmt.Sprintf("; %s has crept up %.1f%% by %s since %s of %s", name, change,
			strings.ToLower(string(decider)), shortCommit(first.Commit), day)
		if checked := performanceCheckedMoved(now, before); checked != "" {
			read.Note += ", " + checked
		}
	}
	if len(read.Since) == 0 {
		read.Since = nil
	}
	return read, strings.Join(unusable, "; ")
}

// performanceSaidBefore is what last's record holds of the rows that crept, none of it new, for record to carry on: nil
// when it holds none, didn't read, or is another machine's, whose rows crept on their own.
func performanceSaidBefore(record performanceFile, last performanceBaseline) map[string]performanceSince {
	if !last.found || last.unread != "" || machineNamed(last.record.Machine) != machineNamed(record.Machine) {
		return nil
	}
	said := maps.Clone(last.record.Since)
	for name, since := range said {
		since.IsNew = false
		said[name] = since
	}
	return said
}
