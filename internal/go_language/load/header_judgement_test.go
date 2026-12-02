package load

// headerJudgement is what judgeHeaders judged of a batch: the copy it laid and how many Go files it laid truncated,
// both sides it read, the copy's rerooted, the paths of the batch's files that passed, and those of them in a directory
// no reader read (readByNoReader).
type headerJudgement struct {
	laid          *laidCopy
	laidTruncated int
	truncated     *treeSide
	whole         *treeSide
	passed        []string
	unread        []string
}
