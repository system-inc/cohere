package program

// suppressionTally is what one file's directives did, summed across the run.
//
// directives and withheld are one file's, for the findings cache, and add leaves them out: whether the file has
// a directive, names a rule in one or writes a range as a line comment, and which of its findings the directives
// withheld. parted is one file's too, for the walk to hold its findings once the cache has them as they were judged.
// So is onOneLine, what its comments for one line withheld, from the rules replayed as well.
type suppressionTally struct {
	directives bool
	withheld   []LintCacheWithheld
	parted     *PartedCode
	onOneLine  []SilencedFinding

	applied          int
	appliedNoReason  int
	unusedDirectives int

	// unusedForUnrunRule is the subset of unusedDirectives naming only rules this run did not run.
	//
	// Separated because the two mean opposite things to a reader. A directive that silenced nothing
	// while its rule ran is dead scaffolding worth deleting. A directive naming a rule cohere has
	// not ported yet silenced nothing because nothing looked, and deleting it would remove a
	// suppression the gate still needs. Reporting them as one number tells a reader to go delete
	// comments that are load-bearing today.
	unusedForUnrunRule int

	// dead is where each unused directive outside unusedForUnrunRule sits.
	dead []DeadSuppression

	// unrun is where each directive in unusedForUnrunRule sits.
	unrun []DeadSuppression
}

func (tally *suppressionTally) add(other suppressionTally) {
	tally.applied += other.applied
	tally.appliedNoReason += other.appliedNoReason
	tally.unusedDirectives += other.unusedDirectives
	tally.unusedForUnrunRule += other.unusedForUnrunRule
	tally.dead = append(tally.dead, other.dead...)
	tally.unrun = append(tally.unrun, other.unrun...)
}
