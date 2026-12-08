package load

// headerJudgement is what judgeHeaders judged of a batch: the copy it wrote and how many Go files it wrote truncated,
// how many of those both sides held (requireHeldAsCopied), both sides it read, the copy's rerooted, the paths of the
// batch's files that passed, and those of them in a directory no reader read (readByNoReader).
type headerJudgement struct {
	treeCopy        *truncatedCopy
	copiedTruncated int
	heldTruncated   int
	truncated       *treeSide
	whole           *treeSide
	passed          []string
	unread          []string
}
