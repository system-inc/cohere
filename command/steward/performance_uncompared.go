package main

// performanceUncompared is why one row of a landing's record has no verdict, empty when nothing stops one: the reason,
// from a closed set, whose record it is of, the numbers it rests on, and the sentence the note says. Loom's comment is
// public and posts no words a job wrote, so it words its own from the reason and the numbers, by these names.
type performanceUncompared struct {
	Reason performanceUncomparedReason `json:"reason"`
	Side   performanceSide             `json:"side,omitempty"`
	// FreeBytes, LimitBytes, RaisedToBytes and PeakPercent are the tightest round's, of a Mac short of memory: what was
	// free, the limit it started under, what that was raised to if it was, and its peak in percent of the first limit.
	FreeBytes     int64 `json:"freeBytes,omitempty"`
	LimitBytes    int64 `json:"limitBytes,omitempty"`
	RaisedToBytes int64 `json:"raisedToBytes,omitempty"`
	PeakPercent   int   `json:"peakPercent,omitempty"`
	// CyclesPerSecond is how many cycles a row whose work is hidden took for each second of its CPU time.
	CyclesPerSecond int64 `json:"cyclesPerSecond,omitempty"`
	// This and Last are what each side checked, of rows that checked, found or judged too differently.
	This *performanceChecked `json:"this,omitempty"`
	Last *performanceChecked `json:"last,omitempty"`
	Said string              `json:"said"`
}

// performanceUncomparedReason is why a row has no verdict, spelled as Loom reads it. Loom shows "no verdict" and
// nothing more for one it doesn't know, so a new one is agreed with it first.
type performanceUncomparedReason string

const (
	// performanceShortOfMemory is a round, on Side, that reached its memory limit or had it raised
	// (performanceRowShort).
	performanceShortOfMemory performanceUncomparedReason = "ShortOfMemory"
	// performanceHiddenWork is counts, on Side, that miss most of the row's work (performanceRowHidden).
	performanceHiddenWork performanceUncomparedReason = "HiddenWork"
	// performanceNoMemorySaid is a row whose rounds, on Side, don't say what memory they had.
	performanceNoMemorySaid performanceUncomparedReason = "NoMemorySaid"
	// performanceNotCounted is a row with no instructions or cycles on Side, or not timed there at all.
	performanceNotCounted performanceUncomparedReason = "NotCounted"
	// performanceNoCheckedSaid is a row that doesn't say, on one side or both, what it checked.
	performanceNoCheckedSaid performanceUncomparedReason = "NoCheckedSaid"
	// performanceOtherChecked is sides that checked files or found things too differently, This and Last.
	performanceOtherChecked performanceUncomparedReason = "OtherChecked"
	// performanceFoundNothing is a row that finds nothing where the last one found something, Last.
	performanceFoundNothing performanceUncomparedReason = "FoundNothing"
	// performanceOtherJudged is a row of the TypeScript project whose sides judged other numbers of files afresh, This
	// and Last.
	performanceOtherJudged performanceUncomparedReason = "OtherJudged"
	// performanceOtherReference is a reference row of records that ran at two references, or a row of the TypeScript
	// project of records that ran over two of them.
	performanceOtherReference performanceUncomparedReason = "OtherReference"
)

// performanceSide is whose record a reason is of: the landing's own, main's last one, or both, as Loom reads it.
type performanceSide string

const (
	performanceThisSide  performanceSide = "This"
	performanceLastSide  performanceSide = "Last"
	performanceBothSides performanceSide = "Both"
)

// performanceSideNamed is what a sentence about side adds of whose record it is, nothing for the landing's own.
func performanceSideNamed(side performanceSide) string {
	if side == performanceLastSide {
		return " in main's record"
	}
	return ""
}

// performanceSideLacking is the side that lacks what a row needs, given whether each side has it, and how a sentence
// names where, both empty when neither lacks it.
func performanceSideLacking(isHere bool, isInLast bool) (performanceSide, string) {
	switch {
	case !isHere && !isInLast:
		return performanceBothSides, "here or in main's record"
	case !isHere:
		return performanceThisSide, "here"
	case !isInLast:
		return performanceLastSide, "in main's record"
	}
	return "", ""
}
