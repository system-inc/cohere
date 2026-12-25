// Package edit applies the repairs rules propose, and refuses the ones that would corrupt a file.
//
// This is the only component in cohere that writes to source. Everything else reads: the parser
// reads bytes, the checker reads the parse, a rule reads the tree and proposes. A proposal is
// inert until this package decides it lands, which is what lets a rule be written by anyone and
// still be safe: a rule cannot damage a file it has no way to write to.
//
// The gate this replaces ran oxlint in check mode even during `lint fix`, and its own comment said
// why: an unaudited fixer writing across every file is the widest blast radius in the tool. That
// was avoidance rather than a solution. The solution is four guards, each answering a way a fixer
// silently corrupts source rather than failing:
//
//   - Overlap. Two rules want the same bytes. One wins by a stated rule, or neither lands.
//   - Offsets. The first applied fix shifts every later one. Applying back to front means no
//     surviving fix is ever measured against text that moved under it.
//   - Refusal. The rewritten text is parsed before it is written, and discarded if it does not
//     parse. This is the guard that makes autofix safe at all.
//   - Atomicity. Temp file plus rename, so a reader sees the old file or the new one and never a
//     half-written one. Five agents work in this tree at once.
//
// The safety property the rest rests on: a fix here lands in a working tree, is read in review,
// and becomes a commit. A bad rewrite is visible before it ships. That is the reason refusal can
// be the only hard stop rather than one of many.
package edit

import (
	"cmp"
	"crypto/sha256"
	"slices"
	"sort"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// Proposal is one finding's whole repair, carrying the rule that proposed it.
//
// A Fix on its own does not say which rule wanted it, and every decision this package makes needs
// to name a rule: an overlap report that says "two fixes collided at byte 400" tells a reader
// nothing they can act on, while one that names both rules tells them which pair to look at.
type Proposal struct {
	RuleName string

	// Fixes is every edit of the repair, and they land together or none does (#q9r5b28). Half a repair is code
	// nobody proposed: `import { type User, type Post }` takes `type` after `import` and out of the braces, and with
	// only the first edit landed it reads `import type { type User, type Post }`, which doesn't compile. A half that
	// does compile would say something else and nothing would show it.
	//
	// They may be in any order and may touch: an insertion where the repair's own removal ends lands after it. Two that
	// overlap can't both be written, so such a repair is refused whole.
	Fixes []rule.Fix

	// MeasuredOn is the digest of the text the fixes' offsets were measured against, which a byte order mark is no part
	// of (rule.ByteOrderMark), or the zero digest when the proposer measured it against exactly the text it was handed,
	// which Propose's contract asks of every proposer. A proposal carried from somewhere else, the fix phase's walk
	// above all, carries the digest of what the walk read, and the fix pass refuses it against any other text
	// (#bxmcf34): a file that changed between the walk and the write, under another agent or an editor's save, would
	// otherwise take offsets into bytes that are no longer there, and a stale fix that still parses is written as wrong
	// code.
	MeasuredOn Digest

	// AskedOnce is whether the rule can't be asked again about the text a pass leaves: it needs the type checker, say,
	// and no program holds that text. Where two repairs want the same bytes this one lands, since the other's rule is
	// asked again on the next pass and this one's would wait for another round, over a new program (#etfvdq9).
	AskedOnce bool
}

// Digest is the sha256 of a text a proposal was measured against. The zero Digest is no claim.
type Digest [sha256.Size]byte

// DigestOf is text's Digest.
func DigestOf(text string) Digest {
	return sha256.Sum256([]byte(text))
}

// measuredOnOtherText is whether proposal says it was measured against a text other than the one a file of contents
// holds, which is what follows its byte order mark.
func measuredOnOtherText(proposal Proposal, contents string) bool {
	text, _ := rule.CutByteOrderMark(contents)
	return proposal.MeasuredOn != Digest{} && proposal.MeasuredOn != DigestOf(text)
}

// Rejection is a proposal that did not land, and why.
//
// Refusals are reported rather than dropped. A fixer that silently declines half its work looks
// exactly like one that had less to do, and this project's history is a list of times that
// ambiguity cost days.
type Rejection struct {
	Proposal Proposal
	Reason   string

	// ConflictsWith names the rule whose fix won the bytes, when the reason is an overlap. Empty
	// otherwise.
	//
	// It can equal the losing proposal's own RuleName: two findings of one rule compete for bytes exactly as two
	// rules' do, and a repair whose own edits overlap conflicts with itself.
	ConflictsWith string

	// BreaksParseAlone is set on a parse failure's refusal when this fix, applied by itself to the text
	// its pass started from, already does not parse. It names the fix that broke the file. When no fix of
	// a refused pass breaks it alone, the pass's fixes broke it together, and none is marked.
	BreaksParseAlone bool
}

// Reasons a proposal is rejected. Stated as constants because they are read by tests and printed
// in reports, and a reason that drifts between the two stops being checkable.
const (
	// ReasonOverlap says "another fix" rather than "another rule" because resolveOverlaps looks at the spans already
	// claimed and at whether a rule can be asked again (Proposal.AskedOnce), and never at which rule proposed them. Two
	// findings of one rule can collide, so the winner can be the same rule as the loser, and saying "another rule"
	// would send a reader hunting for a second rule that does not exist. ConflictsWith carries the
	// accurate answer either way.
	//
	// It stays a bare constant rather than naming the winner inline, and the reason is not that a
	// longer string would break the tally: reasonKey prefix-matches, so `ReasonOverlap + " from X"`
	// would collapse correctly. ReasonParseFailure is the precedent for when detail belongs in the
	// string, and its comment says why: the compiler's message is actionable and has nowhere else
	// to live. An overlap has no such payload. ConflictsWith is already a structured field holding
	// the identity, so assembling it into the prose would duplicate a field into a string that a
	// prefix-matcher then strips back off. Detail belongs in the reason only when no field carries it.
	ReasonOverlap       = "overlaps another fix"
	ReasonInvalidRange  = "range is outside the file or inverted"
	ReasonParseFailure  = "the rewritten file does not parse"
	ReasonNoProgress    = "the fix replaces text with itself"
	ReasonPassesReached = "the pass budget was exhausted before the file converged"

	// ReasonChangedSinceMeasured is a proposal whose offsets were measured against text the file no longer
	// holds (Proposal.MeasuredOn). It never lands: the next pass asks for proposals against the text in
	// hand, and the file is named as changed during the run.
	ReasonChangedSinceMeasured = "the file changed after its fixes were measured"

	// ReasonTransformFailed is the whole-text transform erroring rather than producing bad output.
	// Distinct from a parse failure: one means the formatter broke, the other means it produced
	// something that is not a program.
	ReasonTransformFailed = "the whole-text transform failed"

	// ReasonFormatFixUnsettled is a file whose formatted text kept tripping a fixer, and whose fixed
	// text kept changing under the formatter, through every round FixAndTransformText allows: a rule
	// and the printer undoing each other. The file is left as it was found.
	ReasonFormatFixUnsettled = "fix and format did not settle"
)

// transformRuleName is what a transform's refusals are attributed to.
//
// A transform has no rule behind it, and an empty name in a refusal reads as a bug in the reporting
// rather than as a fact about the run.
const transformRuleName = "format"

// Plan is a resolved set of edits: what will be applied to a file, and what was refused.
//
// Applied is ordered by position ascending, which is the order a reader expects even though the
// edits are performed back to front.
type Plan struct {
	Applied  []Proposal
	Rejected []Rejection
}

// inOrder is fixes ordered by where they start, then by where they end, and as given where both agree. The caller's
// slice is left as it was.
func inOrder(fixes []rule.Fix) []rule.Fix {
	before := func(left rule.Fix, right rule.Fix) int {
		return cmp.Or(
			cmp.Compare(left.Range.Pos(), right.Range.Pos()),
			cmp.Compare(left.Range.End(), right.Range.End()),
		)
	}
	if slices.IsSortedFunc(fixes, before) {
		return fixes
	}
	ordered := slices.Clone(fixes)
	slices.SortStableFunc(ordered, before)
	return ordered
}

// resolveOverlaps decides which proposals may be applied together.
//
// The rule is deterministic and stated rather than emergent: take the proposals whose rule can be asked only once first
// (Proposal.AskedOnce), then sort by where each proposal's first edit starts, then by where it ends, then by rule name,
// and keep a proposal only if none of its edits collides with one already kept (claimedSpan.collidesWith). Everything
// else is refused with the winner named. A proposal is kept or refused whole, so when one of its edits loses, the
// others give up their bytes too and the next pass asks for it again.
//
// A rule that can be asked again loses nothing by waiting, since the next pass asks it about the text the other left.
// One asked only once loses the round, and every such file would cost a new program. By position alone the rule that
// organizes a file's imports, whose edit is the whole section, takes the bytes of every typed repair inside it.
//
// Past that, determinism is the whole requirement. Two rules fighting over the same bytes is a real
// disagreement about what the code should say, and no ordering resolves it correctly. But an
// ordering that varies run to run turns one disagreement into a file that changes shape depending
// on map iteration order, which is far worse than picking the earlier one and saying so. The
// refusal is reported, so a pair of rules that fight constantly shows up as a number rather than
// as a mystery.
//
// A pure insertion (an empty range) is a real edit at a point and is treated as occupying no
// bytes, so two proposals' insertions at the same point do not both land: the second is refused rather than
// silently interleaved with the first, because the order they would apply in is exactly the
// ambiguity this function exists to remove. Within one proposal there is no such doubt, since the rule wrote them in
// order.
func resolveOverlaps(proposals []Proposal) Plan {
	ordered := make([]Proposal, 0, len(proposals))
	for _, proposal := range proposals {
		if len(proposal.Fixes) == 0 {
			continue
		}
		proposal.Fixes = inOrder(proposal.Fixes)
		ordered = append(ordered, proposal)
	}
	slices.SortStableFunc(ordered, func(left Proposal, right Proposal) int {
		if left.AskedOnce != right.AskedOnce {
			if left.AskedOnce {
				return -1
			}
			return 1
		}
		return byPosition(left, right)
	})

	plan := Plan{}
	// claimed is every span the kept proposals write, in order. No two collide but those of one proposal that touch,
	// so an edit can collide with one of them only if it does with the one before it or the one after.
	var claimed []claimedSpan
	// markOwner is the rule whose kept proposal changes the file's byte order mark. The mark is outside every span, so
	// it is a claim of its own.
	markOwner := ""
	for _, proposal := range ordered {
		changesMark := slices.ContainsFunc(proposal.Fixes, editsMark)
		if changesMark && markOwner != "" {
			plan.Rejected = append(plan.Rejected, Rejection{
				Proposal:      proposal,
				Reason:        ReasonOverlap,
				ConflictsWith: markOwner,
			})
			continue
		}
		if winner, collides := collisionOf(proposal, claimed); collides {
			plan.Rejected = append(plan.Rejected, Rejection{
				Proposal:      proposal,
				Reason:        ReasonOverlap,
				ConflictsWith: winner,
			})
			continue
		}
		plan.Applied = append(plan.Applied, proposal)
		if changesMark {
			markOwner = proposal.RuleName
		}
		for _, fix := range proposal.Fixes {
			if editsMark(fix) {
				continue
			}
			span := spanOf(fix, proposal.RuleName)
			claimed = slices.Insert(claimed, placeAmong(claimed, span), span)
		}
	}
	slices.SortStableFunc(plan.Applied, byPosition)
	return plan
}

// editsMark is whether fix changes the file's byte order mark, and so none of its text.
func editsMark(fix rule.Fix) bool {
	return fix.ByteOrderMark != rule.ByteOrderMarkKept
}

// byPosition orders two proposals, each with its edits in order, by where the first edit starts, then by where it ends,
// then by rule name.
func byPosition(left Proposal, right Proposal) int {
	return cmp.Or(
		cmp.Compare(left.Fixes[0].Range.Pos(), right.Fixes[0].Range.Pos()),
		cmp.Compare(left.Fixes[0].Range.End(), right.Fixes[0].Range.End()),
		cmp.Compare(left.RuleName, right.RuleName),
	)
}

// placeAmong is where span belongs in claimed, which is in order: after every span not after it.
func placeAmong(claimed []claimedSpan, span claimedSpan) int {
	return sort.Search(len(claimed), func(index int) bool { return span.before(claimed[index]) })
}

// collisionOf is the rule whose claimed span one of proposal's edits collides with, or proposal's own when two of its
// edits overlap. proposal's edits and claimed are both in order.
func collisionOf(proposal Proposal, claimed []claimedSpan) (string, bool) {
	for index, fix := range proposal.Fixes {
		if editsMark(fix) {
			continue
		}
		if index > 0 && fix.Range.Pos() < proposal.Fixes[index-1].Range.End() {
			return proposal.RuleName, true
		}
		span := spanOf(fix, proposal.RuleName)
		place := placeAmong(claimed, span)
		if place > 0 && claimed[place-1].collidesWith(span) {
			return claimed[place-1].ruleName, true
		}
		if place < len(claimed) && span.collidesWith(claimed[place]) {
			return claimed[place].ruleName, true
		}
	}
	return "", false
}

// applyToText performs a resolved plan against a file's contents: its text, as applyToBody does, and the byte order
// mark it may open with, which no offset counts.
func applyToText(contents string, plan Plan) (string, Plan) {
	text, isMarked := rule.CutByteOrderMark(contents)
	rewritten, isMarked, validated := applyToBody(text, isMarked, plan)
	if isMarked {
		rewritten = rule.ByteOrderMarkText + rewritten
	}
	return rewritten, validated
}

// applyToBody performs a resolved plan against source text, back to front, and says whether the file has a byte order
// mark after it. isMarked is whether it had one before.
//
// Back to front is the whole trick, and it is worth stating why rather than trusting the reader to
// reconstruct it. Every fix carries offsets measured against the text as the rule saw it. Applying
// the earliest fix first changes the length of everything after it, so every later fix is then
// pointing at text that moved, by a delta that depends on all the edits before it. Applying from
// the end means each edit only ever disturbs bytes that no remaining fix refers to, so no offset
// is ever recomputed and there is no arithmetic to get wrong. This is exactly where an off-by-one
// corrupts a file quietly instead of failing loudly.
//
// Ranges are validated against the text here rather than trusted, because a rule computes them
// against the AST it was handed and a caller can hand this function text from a different pass. A proposal with one
// edit out of range is refused whole.
func applyToBody(text string, isMarked bool, plan Plan) (string, bool, Plan) {
	validated := Plan{Rejected: plan.Rejected}

	var edits []rule.Fix
	for _, proposal := range plan.Applied {
		if slices.ContainsFunc(proposal.Fixes, func(fix rule.Fix) bool {
			return fix.Range.Pos() < 0 || fix.Range.End() < fix.Range.Pos() || fix.Range.End() > len(text)
		}) {
			validated.Rejected = append(validated.Rejected, Rejection{
				Proposal: proposal,
				Reason:   ReasonInvalidRange,
			})
			continue
		}
		// An edit that replaces text with itself is not an error, but counting a proposal of nothing else as
		// applied would make a run that changed nothing report as a run that changed something, and
		// would keep a convergence loop spinning forever on a rule that proposes it every pass.
		if !slices.ContainsFunc(proposal.Fixes, func(fix rule.Fix) bool {
			if editsMark(fix) {
				return isMarked != (fix.ByteOrderMark == rule.ByteOrderMarkInserted)
			}
			return text[fix.Range.Pos():fix.Range.End()] != fix.Text
		}) {
			validated.Rejected = append(validated.Rejected, Rejection{
				Proposal: proposal,
				Reason:   ReasonNoProgress,
			})
			continue
		}
		validated.Applied = append(validated.Applied, proposal)
		edits = append(edits, proposal.Fixes...)
	}

	rewritten := text
	staysMarked := isMarked
	for _, fix := range slices.Backward(inOrder(edits)) {
		if editsMark(fix) {
			staysMarked = fix.ByteOrderMark == rule.ByteOrderMarkInserted
			continue
		}
		rewritten = rewritten[:fix.Range.Pos()] + fix.Text + rewritten[fix.Range.End():]
	}

	return rewritten, staysMarked, validated
}

// Resolve turns a set of proposals into a plan without applying it.
//
// Exposed so a caller can see what would land: `--no-fix` reporting, and the tests that prove the
// overlap rule picks who it says it picks.
func Resolve(proposals []Proposal) Plan {
	return resolveOverlaps(proposals)
}

// Apply is text with proposals applied as one pass of the fix phase applies them: overlaps resolved by Resolve's rule,
// then every admitted proposal written back to front. The plan says which landed and which were refused, and why.
// For a caller that needs the text a set of repairs makes without writing it, as the check of a repair under another
// program does. text is a program's copy of the file, which holds no byte order mark, so one it opens with is its own,
// as a file with two leaves it.
func Apply(text string, proposals []Proposal) (string, Plan) {
	rewritten, isMarked, plan := applyToBody(text, false, resolveOverlaps(proposals))
	if isMarked {
		rewritten = rule.ByteOrderMarkText + rewritten
	}
	return rewritten, plan
}

// ProposalsFrom collects the fixes out of a set of diagnostics.
//
// Suggestions are deliberately not collected. The split is intent rather than confidence: a fix
// preserves what the code means and may be applied unattended, while a suggestion changes it and
// needs a human to agree. Removing an await on a non-promise is a fix; filling in a missing switch
// case is a suggestion. A fixer that quietly applied suggestions would be changing behavior
// without anyone choosing it.
//
// Each diagnostic with a fix is one proposal of all its fixes, so a repair written as several edits lands whole or
// waits for the next pass (Proposal.Fixes).
func ProposalsFrom(diagnostics []rule.Diagnostic) []Proposal {
	proposals := []Proposal{}
	for _, diagnostic := range diagnostics {
		if len(diagnostic.Fixes) > 0 {
			proposals = append(proposals, Proposal{RuleName: diagnostic.RuleName, Fixes: diagnostic.Fixes})
		}
	}
	return proposals
}
