package main

import (
	"fmt"
	"slices"
	"strings"
)

// A row that takes a little longer with every landing never reads slower, since each change stays under what one
// comparison can see. So the reference's rows, whose tree never changes, are also read against the oldest record of
// main's that can be compared, and the note says how far they crept since (#d1rkkcb).

// performanceCreepRows are the rows read for a creep, by performanceRows' names. The root's is left out: its own files
// grow with nearly every landing, so in time it always reads slower.
var performanceCreepRows = []string{"cold.reference", "warm.reference"}

// performanceSince is how far a row crept, in percent, since the record of main at Commit.
type performanceSince struct {
	Percent float64 `json:"percent"`
	Commit  string  `json:"commit"`
}

// performanceCrept is record, read against main's last (performanceCompared) and naming that one's commit in its
// against, with what crept since oldest: a row of performanceCreepRows that reads slower than oldest's by its own
// bound, and that didn't read slower than the last or couldn't be compared with it, since a row that did has said so.
// The note says each one's percent, the count that decided it, and oldest's commit and day, and since holds it, nil
// when none crept.
//
// It also returns why oldest, or a row of it, can't be used, for the log alone, empty when all of it can. Nothing is
// said when no oldest was handed, when it is the last record itself, or when it measured this very binary, whose
// difference is the box's.
func performanceCrept(record performanceFile, oldest performanceBaseline) (performanceFile, string) {
	read := record
	read.Since = nil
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
		last, isCompared := record.Compared[row.name]
		if change < level || isCompared && last >= record.Level[row.name] {
			continue
		}
		if read.Since == nil {
			read.Since = map[string]performanceSince{}
		}
		read.Since[row.name] = performanceSince{Percent: change, Commit: first.Commit}
		day, _, _ := strings.Cut(first.MeasuredAt, "T")
		read.Note += fmt.Sprintf("; %s has crept up %.1f%% by %s since %s of %s", name, change,
			strings.ToLower(string(decider)), shortCommit(first.Commit), day)
		if checked := performanceCheckedMoved(now, before); checked != "" {
			read.Note += ", " + checked
		}
	}
	return read, strings.Join(unusable, "; ")
}
