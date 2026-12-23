package edit

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// claimedSpan is a range an admitted proposal writes, and the rule it is for.
type claimedSpan struct {
	start    int
	end      int
	ruleName string
}

// spanOf is the range fix writes, claimed for ruleName.
func spanOf(fix rule.Fix, ruleName string) claimedSpan {
	return claimedSpan{start: fix.Range.Pos(), end: fix.Range.End(), ruleName: ruleName}
}

// before orders two spans by where they start, then by where they end.
func (span claimedSpan) before(other claimedSpan) bool {
	if span.start != other.start {
		return span.start < other.start
	}
	return span.end < other.end
}

// collidesWith is whether next, which starts no earlier than span, can't land beside it. One that starts where span
// ends is adjacent rather than overlapping, and adjacent edits compose safely, except an insertion: at the end of a
// span, or at the point of another insertion, the order the two were meant in is unknown.
func (span claimedSpan) collidesWith(next claimedSpan) bool {
	return next.start < span.end || next.start == span.end && next.start == next.end
}
