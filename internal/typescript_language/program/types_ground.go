package program

// typesGround is what a run had done to one file's types before a walk asked its rules about the file.
//
// A checker answers from what it has worked out already, and it can report a circular type where it first met it
// (#7wgses4), so a rule may in principle be told one thing of a file the run has type-checked and another of one it
// hasn't. A run's kind doesn't say which a file was: a run whose check replays through types reuse checks only the
// files whose shape moved, and asks its rules about others beside them.
type typesGround int

const (
	// groundOfAnEarlierRun is an answer an earlier run saved, which holds nothing of its ground.
	groundOfAnEarlierRun typesGround = iota
	// groundUnchecked is a file no check had asked about.
	groundUnchecked
	// groundChecked is a file the run had checked, by its walk before any rule ran (FusedCheck) or before the walk.
	groundChecked
)

// serves is whether an answer given on ground may stand for one asked for on asked. An earlier run's always may, by
// the keys it was saved under, and this run's own only where the file is as it was.
func (ground typesGround) serves(asked typesGround) bool {
	return ground == groundOfAnEarlierRun || ground == asked
}
