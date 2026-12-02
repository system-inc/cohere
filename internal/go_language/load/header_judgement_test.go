package load

// headerJudgement is what judgeHeaders judged of a batch: the copy it laid and how many Go files it laid truncated,
// both sides it read, the copy's rerooted, and the paths of the batch's files that passed.
type headerJudgement struct {
	laid          *laidCopy
	laidTruncated int
	truncated     *treeSide
	whole         *treeSide
	passed        []string
}
