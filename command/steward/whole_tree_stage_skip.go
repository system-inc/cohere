package main

// wholeTreeSkip is a run of a keyed whole tree reader that wholeTreeStage.plan skipped, since its key matched a pass
// the replay store keeps: the reader's plain run, or its -race run when race is set, and why, as the line plan says of
// it puts it, who recorded the pass, its key and its record.
type wholeTreeSkip struct {
	directory string
	race      bool
	why       string
}
