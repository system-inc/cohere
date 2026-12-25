package edit

import "slices"

// FileResult is what the fix pass did to one file.
//
// Passes and Applied are separate numbers on purpose. A file fixed in one pass and a file fixed in
// six have the same diff and very different meanings: the second says two rules are arguing, or a
// rule proposes one repair at a time where it could propose all of them.
type FileResult struct {
	FileName string

	// Text is the file's contents after fixing. Equal to the original when nothing landed.
	Text string

	// Changed is whether anything actually landed. A file whose every proposal was refused is
	// unchanged, and that is different from a file that had nothing proposed.
	Changed bool

	// Passes is how many times the fix pass re-ran rules against this file, counting the pass that
	// found nothing left to do.
	Passes int

	// Applied is every fix that landed, across every pass.
	Applied []Proposal

	// Rejected is every proposal that did not, with a reason. Refusals are reported rather than
	// dropped: a fixer that silently declines half its work looks identical to one with less to do.
	Rejected []Rejection

	// Converged is whether the file reached a pass with nothing left to apply. False means the pass
	// budget ran out, and the file is left exactly as it was found: a fixpoint the fix pass did not
	// reach is not a result it may write.
	Converged bool

	// UnconvergedRules names the rules still proposing on the pass that exhausted the budget.
	//
	// The file is the symptom and the rule is the defect. A rule proposing a fix that does not
	// silence its own finding will be re-proposed every pass until the ceiling, so naming the file
	// alone sends a reader to look at code that is not wrong. Empty whenever Converged is true.
	UnconvergedRules []string

	// Transformed is whether the whole-text transform changed anything after the fixes converged.
	//
	// Reported separately from Changed because a formatter that silently did nothing and a file that
	// needed no formatting produce identical output otherwise, which is the same ambiguity the
	// coverage line exists to destroy.
	Transformed bool

	// TransformSkipped is whether the transform declined this file on purpose.
	//
	// A skip and a file that needed no formatting produce identical output otherwise, and they mean
	// opposite things: one says the formatter never looked, the other says it looked and approved.
	// Collapsing them is how a formatter with a known corruption bug on one file type comes to read
	// as a formatter that had nothing to do.
	TransformSkipped bool

	// TransformSkipReason is why, in the transform's own words. Empty when it did not say.
	TransformSkipReason string

	// TransformHolds is what in the file a skip was for, where it was for that (HeldError).
	TransformHolds []TransformHold

	// ChangedDuringRun is whether a proposal arrived measured against text other than the file's when the
	// fix pass read it: the file changed between the walk and the fix (#bxmcf34). Those proposals were
	// refused and the fixes asked for again against the text in hand, so what was written is right for
	// the bytes it was written over, but the walk's findings for the file, and any fix only the walk could
	// make, describe bytes that are gone.
	//
	// Set as well when the file changed between that read and the write, and was fixed again from what it held then.
	ChangedDuringRun bool

	// LeftAsSaved is whether a run that writes left the file as somebody saved it during the run: it changed again
	// before each of WriteAttemptLimit writes, or what it holds now could not be fixed, as a file saved half typed
	// does not parse (#8x4e32d). Changed is false: nothing of the run's reached the disk, so the file still needs what
	// the run would have done.
	LeftAsSaved bool

	// NotWritten is the file's real path when a run that writes left it as it was because that path,
	// every symbolic link resolved, is outside the run's root (#td3zta2). The fixes and the format were
	// computed and checked as for any file, and Changed is false, since nothing reached the disk. Empty
	// for every other file, and on a run that writes nothing, which never asks.
	NotWritten string

	// Failed is set when the fix pass could not process the file at all: unreadable, unwritable, or
	// already unparseable before anything was applied.
	//
	// Distinct from Changed being false, which is a file the fix pass looked at and correctly left
	// alone. A zero-value FileResult is indistinguishable from a clean file, so a caller that
	// recorded a failure without setting this would report the failure as a success.
	Failed bool
}

// Then is what a file came to over two rounds of fixes, result's and then later's over what it wrote. What landed adds
// up, and what didn't is later's, since every rule was asked again. A round that couldn't write the file landed
// nothing.
func (result FileResult) Then(later FileResult) FileResult {
	joined := later
	joined.Changed = result.Changed || later.Changed
	joined.Passes = result.Passes + later.Passes
	if result.Changed {
		joined.Applied = slices.Concat(result.Applied, later.Applied)
	}
	joined.Transformed = result.Transformed || later.Transformed
	joined.ChangedDuringRun = result.ChangedDuringRun || later.ChangedDuringRun
	return joined
}
