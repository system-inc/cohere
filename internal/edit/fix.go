package edit

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/edit/write_root"
)

// DefaultMaximumPasses bounds convergence.
//
// A fix can expose a violation that was not visible before it landed, so one pass is not enough and
// a loop with no ceiling is not an option: two rules that undo each other would spin forever, on a
// tool whose entire premise is finishing in a quarter second. Ten is chosen to be far above what a
// healthy file needs and far below anything a person would wait through. A file that reaches the
// ceiling is reported rather than silently left half-fixed, because a file needing ten passes is
// telling you something about the rules rather than about the file.
const DefaultMaximumPasses = 10

// WriteAttemptLimit is how many times a file is fixed and formatted afresh because somebody saved it before the write.
// One save costs one more try. A file saved again under every one of them is being worked on, and is left to whoever
// that is and named, rather than raced for as long as they type.
const WriteAttemptLimit = 3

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

	// Deferred is whether the file's new text was worked out and left for WriteDeferred to write, since the caller
	// asked to see it first (FixAndTransformFileDeferring). Changed is then what the write will make true.
	Deferred bool

	// from is the text Text was made from, for a write or another try that comes later. Empty unless Changed.
	from string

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

// Propose is asked for the fixes that apply to a file's current text.
//
// The fix pass re-asks after every pass rather than reusing the first answer, and that is not an
// optimization to remove later. It is the correctness requirement. Offsets from the previous pass
// are measured against text that no longer exists, so reusing them is exactly the silent corruption
// this package exists to prevent. Re-running rules against the rewritten text is how every surviving
// proposal is guaranteed to be measured against the bytes it will be applied to.
type Propose func(fileName string, text string) ([]Proposal, error)

// FixText drives one file to a fixpoint in memory, without touching disk.
//
// The loop is: ask for proposals against the current text, resolve overlaps, apply back to front,
// parse the result, and keep it only if it parses. Repeat until a pass proposes nothing that lands
// or the budget runs out.
//
// Refusal is per pass and whole. When the rewritten text does not parse, the entire pass is
// discarded and the previous text stands, not the subset of fixes that were individually fine.
// Bisecting to find which fix broke it would be a nicer result and a worse guarantee: it means
// writing text assembled from a combination no rule proposed and nothing verified. The file is left
// alone and every proposal in the pass is reported as refused, so the reader learns which file and
// which rules to look at.
func FixText(fileName string, text string, propose Propose, maximumPasses int) (FileResult, error) {
	result, _, fixTextError := fixText(fileName, text, nil, propose, maximumPasses)
	return result, fixTextError
}

// fixText is FixText, also returning the guard's tree of the text it settled on: the starting text's, or
// the last accepted pass's. Nil where the guard built none (a file the TypeScript parser does not own), and
// for a file whose passes ran out and were discarded.
//
// seed is a tree of text someone already parsed, or nil: the starting guard takes it rather than parsing where
// it is the tree the guard would build (seedFor), and every later guard parses as always.
//
// One tree is held at a time. Keeping the starting tree through every pass, for the rare file that runs out
// and reverts, held two whole trees and a third being built on a file with fixes, and a 2.8 MB bundle is a
// file with fixes (#xn1k1gz). The formatter parses a reverted file again, as it did before it was handed
// trees at all. Found by @system_cohere_lint_fix in review.
func fixText(
	fileName string,
	text string,
	seed *ast.SourceFile,
	propose Propose,
	maximumPasses int,
) (FileResult, *ast.SourceFile, error) {
	passBudget := maximumPasses
	if passBudget <= 0 {
		passBudget = DefaultMaximumPasses
	}

	result := FileResult{FileName: fileName, Text: text}

	// The starting text must parse, or nothing downstream means anything. A file that is already
	// broken is not this package's problem to report (the types phase does that, loudly), but it is
	// this package's problem not to make worse, and "the result parses" is a guarantee that says
	// nothing if the input did not.
	var parses bool
	var reason string
	var currentTree *ast.SourceFile
	if seedFor(fileName, text, seed) {
		parses, reason, currentTree = verdictOf(seed)
	} else {
		parses, reason, currentTree = parsesWithTree(fileName, text)
	}
	if !parses {
		return result, nil, fmt.Errorf("%s does not parse before any fix is applied (%s)", fileName, reason)
	}

	current := text

	// lastProposals holds the most recent pass's proposals so that a run which exhausts the budget
	// can name the rules still proposing at the ceiling rather than only the file they landed on.
	lastProposals := []Proposal{}

	for pass := 1; pass <= passBudget; pass++ {
		result.Passes = pass

		proposals, proposeError := propose(fileName, current)
		if proposeError != nil {
			return result, nil, fmt.Errorf("collecting fixes for %s on pass %d: %w", fileName, pass, proposeError)
		}
		lastProposals = proposals
		if len(proposals) == 0 {
			result.Converged = true
			break
		}

		// A proposal measured against other text is refused before anything else looks at it: its
		// offsets point into bytes the file no longer holds (#bxmcf34). Every one goes; if none is left,
		// the pass is spent and the next asks again, against the text in hand, which is the re-walk.
		// Refusing only the stale ones and applying the rest would be right too, but a walk's proposals
		// for one file are all measured against one read, so in practice it is all or none.
		measured := proposals[:0:0]
		for _, proposal := range proposals {
			if measuredOnOtherText(proposal, current) {
				result.ChangedDuringRun = true
				result.Rejected = append(
					result.Rejected,
					Rejection{Proposal: proposal, Reason: ReasonChangedSinceMeasured},
				)
				continue
			}
			measured = append(measured, proposal)
		}
		if len(measured) == 0 {
			continue
		}
		proposals = measured

		plan := resolveOverlaps(proposals)
		rewritten, plan := applyToText(current, plan)

		result.Rejected = append(result.Rejected, plan.Rejected...)

		if len(plan.Applied) == 0 {
			// Everything proposed was refused. Re-running would produce the same refusals forever,
			// so this is a fixpoint even though findings remain.
			result.Converged = true
			break
		}

		// Let go of the last pass's tree before building this one's. A pass refused below leaves the file
		// with no tree, and the formatter parses it, as it did before it was handed one.
		currentTree = nil
		parses, reason, rewrittenTree := parsesWithTree(fileName, rewritten)
		if !parses {
			for _, proposal := range plan.Applied {
				result.Rejected = append(result.Rejected, Rejection{
					Proposal:         proposal,
					Reason:           fmt.Sprintf("%s (%s)", ReasonParseFailure, reason),
					BreaksParseAlone: breaksParseAlone(fileName, current, proposal),
				})
			}
			// The pass is discarded whole and the loop stops. Trying again would re-collect the same
			// proposals against the same text and refuse them the same way.
			result.Converged = true
			break
		}

		current = rewritten
		currentTree = rewrittenTree
		result.Applied = append(result.Applied, plan.Applied...)
		result.Changed = true
	}

	if !result.Converged {
		// The budget ran out with work still landing, so the whole run is discarded and the file is
		// left as it was found.
		//
		// The earlier behavior kept the last pass that parsed, on the reasoning that it was a valid
		// file. Parsing is not the same property as being finished: a rule that does not silence its
		// own finding gets applied once per pass, and ten passes of a brace-wrapping fix produce
		// `{ { { { ... } } } }`, which parses cleanly and is nobody's code. Valid was carrying the
		// weight of acceptable.
		//
		// The failure directions are not symmetric, which is what decides it. Refusing costs a run
		// where autofix did nothing and said why. Writing costs a developer a file worse than they
		// left it, carrying a rejection line beside it that a hurried review passes over. And a
		// mangled file that parses survives review far more easily than an unfixed one does.
		result.Rejected = append(result.Rejected, Rejection{
			Proposal: Proposal{RuleName: "fix-passes"},
			Reason:   fmt.Sprintf("%s (%d passes)", ReasonPassesReached, passBudget),
		})
		result.UnconvergedRules = ruleNamesOf(lastProposals)
		result.Applied = nil
		result.Changed = false
		result.Text = text
		return result, nil, nil
	}

	result.Text = current
	return result, currentTree, nil
}

// breaksParseAlone reports whether one fix, applied by itself to the text its pass started from, already
// leaves a file that does not parse.
//
// Asked only of a pass the guard refused, to name the fix that broke it, and the text it builds is read and
// dropped. The refusal stays whole, as FixText's comment says: this diagnoses the pass and never writes a
// combination no rule proposed.
func breaksParseAlone(fileName string, text string, proposal Proposal) bool {
	alone, plan := applyToText(text, Plan{Applied: []Proposal{proposal}})
	if len(plan.Applied) == 0 {
		return false
	}
	parses, _ := Parses(fileName, alone)
	return !parses
}

// ruleNamesOf reduces proposals to the distinct rules behind them, in first-seen order.
//
// Order is deterministic rather than sorted so the rule that proposed first is named first, which
// is usually the one a reader wants. Distinct because a rule proposing forty fixes on the final
// pass is one broken rule, not forty.
func ruleNamesOf(proposals []Proposal) []string {
	seen := map[string]bool{}
	names := []string{}
	for _, proposal := range proposals {
		if seen[proposal.RuleName] {
			continue
		}
		seen[proposal.RuleName] = true
		names = append(names, proposal.RuleName)
	}
	return names
}

// FixFile drives a file to a fixpoint and writes it, atomically, only if something landed.
//
// Reading the file here rather than taking the text from the already-parsed program is deliberate.
// The program's copy was read when the graph was built, and in a tree where several agents edit at
// once that copy can be minutes stale. Applying offsets from a stale parse to a file that moved
// underneath is precisely the corruption shape this package exists to refuse. Re-reading costs one
// syscall and removes the whole class.
//
// A file with nothing to apply is not written at all. Rewriting identical bytes would update the
// modification time, which invalidates every downstream cache keyed on it and makes a run that
// changed nothing look like a run that changed everything.
func FixFile(root write_root.WriteRoot, fileName string, propose Propose, maximumPasses int) (FileResult, error) {
	return FixAndTransformFile(root, fileName, propose, nil, maximumPasses)
}

// Transform is a whole-text rewrite applied after fixes have converged: formatting, in practice.
//
// It is deliberately not a Propose. A proposal is a claim to some bytes, and the fix pass arbitrates
// between competing claims; a transform is the new value of all of them, and there is nothing to
// arbitrate. Feeding a whole-document rewrite through resolveOverlaps asks that machinery a question
// it was not built to answer, and both available answers are wrong: either a correctness fix loses
// to a whitespace change because the rule names sort that way, or the formatting is silently skipped
// wherever a fix touched. Neither is a tradeoff anyone would choose, and a priority field would only
// pick the wrong one on purpose.
//
// Order is fix-then-transform and it is not arbitrary. Fixes are semantic and change what the
// correct formatting is, so formatting first would leave every later fix mis-formatted and want a
// re-format, which is a loop. A total, idempotent transform running last converges in one shot
// regardless of what the fixes did.
//
// Identified by @system_cohere_format, which read this package and found the failure mode before
// anything was built against it.
//
// parsed is a tree of text that the fix pass's own guard already built, or nil. A transform that parses with
// typescript-go may take it rather than parse the same bytes again, which every formatted TypeScript file
// did: 0.18 GB a cold ahra run (#dk2502g). It is the guard's tree, parsed with the guard's script kind (JS
// for a .js file, where the formatter parses TSX), so a transform takes it only where it is the tree it
// would build, and a wrapper passes it through untouched.
type Transform func(fileName string, text string, parsed *ast.SourceFile) (string, error)

// ErrorSkipped is what a transform returns to decline a file rather than to fail on it.
//
// A transform that cannot handle a file type, or handles it incorrectly today, must be able to say
// so in a way the fix pass records rather than swallows. Returning the text unchanged would work and
// would be wrong: it is indistinguishable from "already correctly formatted", so a formatter with a
// known corruption bug on markdown would report the whole tree as clean.
//
// Wrap it to carry a reason, which is what reaches the coverage line:
//
//	if isMarkdown(fileName) {
//		return "", fmt.Errorf("%w: markdown doubles a standalone tilde", fix.ErrorSkipped)
//	}
var ErrorSkipped = errors.New("the transform skipped this file")

// skipReasonOf pulls a transform's own words out of a skip error, without the sentinel's text.
//
// The reason is what a reader acts on. "Skipped" alone tells them a number; "skipped: markdown
// doubles a standalone tilde" tells them which files and why, which is the difference between a
// count and a finding.
func skipReasonOf(transformError error) string {
	message := transformError.Error()
	prefix := ErrorSkipped.Error() + ": "
	if after, found := strings.CutPrefix(message, prefix); found {
		return after
	}
	if message == ErrorSkipped.Error() {
		return ""
	}
	return message
}

// FixAndTransformFile drives a file to a fixpoint, applies a whole-text transform, and writes the
// result: once, atomically, behind the same parse guard.
//
// One phase, one parse guard, one write. Two components that both wrote the same file in one run is
// precisely the failure this package exists to prevent, so formatting arrives here rather than
// writing on its own.
//
// The transform runs even when no fix landed, because a file can be correctly written and badly
// formatted. It is guarded exactly as a fix pass is: a transform that errors, or whose output does
// not parse, is discarded whole and the file is left alone.
//
// root is where the run may write. A file whose real path is outside it is fixed and formatted in memory
// as any other and never written: the result names its real path in NotWritten, and it is not an error,
// since nothing failed and the run goes on to say so as a gap (#td3zta2).
//
// A file somebody saves while it is being fixed keeps what they saved: the write is refused (WriteAtomically), and the
// file is read and fixed again from the text it holds now, up to WriteAttemptLimit tries, after which it is left as it
// is and named in LeftAsSaved (#8x4e32d).
func FixAndTransformFile(
	root write_root.WriteRoot,
	fileName string,
	propose Propose,
	transform Transform,
	maximumPasses int,
) (FileResult, error) {
	return FixAndTransformFileDeferring(root, fileName, propose, transform, maximumPasses, nil)
}

// FixAndTransformFileDeferring is FixAndTransformFile, except that a result deferred accepts is handed back unwritten,
// with Deferred set, for WriteDeferred to write once the caller has judged it. A nil deferred writes every result.
func FixAndTransformFileDeferring(
	root write_root.WriteRoot,
	fileName string,
	propose Propose,
	transform Transform,
	maximumPasses int,
	deferred func(FileResult) bool,
) (FileResult, error) {
	changedDuringRun := false
	for range WriteAttemptLimit {
		result, fixError := fixTransformAndWrite(root, fileName, propose, transform, maximumPasses, deferred)
		result.ChangedDuringRun = result.ChangedDuringRun || changedDuringRun
		var changed *ChangedFileError
		if !errors.As(fixError, &changed) {
			result.LeftAsSaved = changedDuringRun && fixError != nil
			return result, fixError
		}
		changedDuringRun = true
	}
	return leftAsSaved(fileName), nil
}

// leftAsSaved is the result of a file left as somebody saved it during the run. It holds nothing of the run's, so it
// claims no fix: what was computed for it was thrown away.
func leftAsSaved(fileName string) FileResult {
	return FileResult{FileName: fileName, Converged: true, ChangedDuringRun: true, LeftAsSaved: true}
}

// WriteDeferred writes a deferred result's text, only over the text it was made from. A file saved since then is left
// as it was saved and named, rather than fixed again as FixAndTransformFile does: fixes to that new text would be ones
// the caller never judged.
func WriteDeferred(root write_root.WriteRoot, result FileResult) (FileResult, error) {
	result.Deferred = false
	if !result.Changed {
		return result, nil
	}
	written, writeError := writeResult(root, result)
	var changed *ChangedFileError
	if errors.As(writeError, &changed) {
		return leftAsSaved(result.FileName), nil
	}
	return written, writeError
}

// WithoutFixes is result as it would be had no rule proposed anything: the text it was made from, transformed alone,
// and written nowhere. A deferred result stays deferred.
func (result FileResult) WithoutFixes(transform Transform, maximumPasses int) (FileResult, error) {
	none := func(string, string) ([]Proposal, error) { return nil, nil }
	plain, transformError := fixAndTransformText(result.FileName, result.from, nil, none, transform, maximumPasses)
	plain.ChangedDuringRun, plain.Deferred, plain.from = result.ChangedDuringRun, result.Deferred, result.from
	return plain, transformError
}

// fixTransformAndWrite is one try of FixAndTransformFile: the file read now, fixed, transformed, and written only over
// the text that was read. A file that changed in between is a *ChangedFileError, and nothing was written.
//
// propose is the same one on every try. What it answered first was for a text now gone, and it answers each later
// ask for the text it is handed, as it does for a later pass.
func fixTransformAndWrite(
	root write_root.WriteRoot,
	fileName string,
	propose Propose,
	transform Transform,
	maximumPasses int,
	deferred func(FileResult) bool,
) (FileResult, error) {
	text, readFileError := readFile(fileName)
	if readFileError != nil {
		return FileResult{FileName: fileName}, readFileError
	}
	result, fixError := fixAndTransformText(fileName, text, nil, propose, transform, maximumPasses)
	if fixError != nil {
		return result, fixError
	}

	// Changed alone is the right condition here, and it is deliberately not joined by Converged.
	//
	// A run that exhausted the pass budget has already cleared Changed and reverted Text upstream, in
	// FixText, so a non-converged file cannot reach this line with anything to write. Re-checking
	// Converged would be a second gate on a decision already made, and two gates on one property is
	// how they drift apart. Said here because reading this function alone makes the guard look
	// absent: two readers concluded exactly that from this line, and the guard is one branch above.
	if !result.Changed {
		return result, nil
	}
	result.from = text
	if deferred != nil && deferred(result) {
		result.Deferred = true
		return result, nil
	}
	return writeResult(root, result)
}

// writeResult writes a changed result's text over the text it was made from. A file that changed in between is a
// *ChangedFileError, and nothing was written.
func writeResult(root write_root.WriteRoot, result FileResult) (FileResult, error) {
	writeAtomicallyError := WriteAtomically(root, result.FileName, result.from, result.Text)
	var outside *write_root.OutsideRootError
	if errors.As(writeAtomicallyError, &outside) {
		// Refused before anything was created, so the file holds what it held. Not a failure: the
		// fixes stand as findings, and the run names the file and where it really is.
		result.Changed = false
		result.NotWritten = outside.RealPath
		return result, nil
	}
	if writeAtomicallyError != nil {
		// The file on disk is untouched: the rename is the only step that changes it, and a failure
		// before it leaves the original intact. Report the fixes as not-applied rather than applied,
		// so the count matches what a reader would find in the tree.
		result.Changed = false
		return result, fmt.Errorf("writing %s: %w", result.FileName, writeAtomicallyError)
	}

	return result, nil
}

// CheckFile is FixAndTransformFile without the write: the file is read now, driven through the same
// fixpoint and transform, and left untouched, with what a run would write in FileResult.Text.
//
// It is `--no-fix`'s answer to "what would change". Every decision is the writing run's own, reached
// through the same function the writing run calls before it writes, so a file this reports as
// unchanged is a file `--fix` would leave alone, and the two cannot drift apart.
func CheckFile(fileName string, propose Propose, transform Transform, maximumPasses int) (FileResult, error) {
	return CheckFileSeeded(fileName, nil, propose, transform, maximumPasses)
}

// CheckFileSeeded is CheckFile given a tree of the file that someone already parsed, the program's, or nil.
// The file is still read now, and the tree is taken only if it is of exactly the bytes read and is the tree
// the guard would build (seedFor), so a tree of a stale copy, or of another script kind, is parsed past as if
// it were not there. Taken, it is the starting guard's tree and the transform's (#dk2502g).
func CheckFileSeeded(
	fileName string,
	seed *ast.SourceFile,
	propose Propose,
	transform Transform,
	maximumPasses int,
) (FileResult, error) {
	text, readFileError := readFile(fileName)
	if readFileError != nil {
		return FileResult{FileName: fileName}, readFileError
	}
	result, fixError := fixAndTransformText(fileName, text, seed, propose, transform, maximumPasses)
	if result.Changed {
		result.from = text
	}
	return result, fixError
}

// FixAndTransformText is FixAndTransformFile on text in hand, writing nothing: the fixpoint, then the
// transform behind the same parse guard, with the result in FileResult.Text.
//
// An editor formatting a buffer before it saves needs exactly what a run would write for that file,
// computed from text that is not on disk yet. Splitting the write off rather than copying the rest is
// what keeps the two answers the same answer.
//
// The transform's output is linted again whenever it changed the text, because a printer can write
// what a rule repairs. Breaking a one-line block-bodied arrow across lines is the case that found it:
// 51 arrows in 23 of www-phi-health's files met consistency-no-multiline-arrow-function, whose fix then
// waited for the next run, so one `--fix --format` left files its own `--no-fix` check flagged. When a
// fixer fires on the printed text, the fixes land and the result is formatted again, up to
// FormatFixRoundLimit rounds. A file still changing after that is left exactly as it was found and
// reported as not converged, naming the rules and the formatter, never written half-settled.
func FixAndTransformText(
	fileName string,
	text string,
	propose Propose,
	transform Transform,
	maximumPasses int,
) (FileResult, error) {
	return fixAndTransformText(fileName, text, nil, propose, transform, maximumPasses)
}

// CheckTextSeeded is CheckFileSeeded on text the caller already holds, read from nothing: the caller has shown
// the text is the file's, as the format speculation does when the program's copy still matches the file's
// stat (#q6dey77). The seed is taken under the same test as CheckFileSeeded's, against this text.
func CheckTextSeeded(fileName string, text string, seed *ast.SourceFile, propose Propose, transform Transform,
	maximumPasses int) (FileResult, error) {
	return fixAndTransformText(fileName, text, seed, propose, transform, maximumPasses)
}

// FormatFixRoundLimit bounds how many times a file goes back through fix and format when the
// printer's output trips a fixer. The case that found it settles in two rounds, a fix and then a
// format the fix leaves nothing for; a third that still changes something means a rule and the
// printer are undoing each other.
const FormatFixRoundLimit = 3

// fixAndTransformText is FixAndTransformText with a seed for the starting guard (fixText).
func fixAndTransformText(fileName string, text string, seed *ast.SourceFile, propose Propose, transform Transform,
	maximumPasses int) (FileResult, error) {
	result, tree, fixTextError := fixText(fileName, text, seed, propose, maximumPasses)
	if fixTextError != nil || transform == nil {
		return result, fixTextError
	}
	if !result.Converged {
		// The fixes ran out of passes and were discarded, so the transform formats the text as found,
		// once, as it always has. Re-linting what it printed would only meet the same arguing rules.
		applyTransform(&result, fileName, transform, tree)
		return result, nil
	}

	for round := 1; ; round++ {
		changed, printedTree := applyTransform(&result, fileName, transform, tree)
		if !changed {
			return result, nil
		}
		tree = printedTree

		// Only a file the TypeScript parser reads has rules to ask. A markdown, css or json file the
		// printer changed has nothing to re-lint, and handing it to the TypeScript parser crashed the
		// run on the first `.md` a writing run formatted.
		if !TypeScriptParsable(fileName) {
			return result, nil
		}

		// The printer changed the text, so ask the rules about what it printed.
		proposals, proposeError := propose(fileName, result.Text)
		if proposeError != nil {
			return result, fmt.Errorf("collecting fixes for %s after formatting: %w", fileName, proposeError)
		}
		if len(proposals) == 0 {
			return result, nil
		}

		if round == FormatFixRoundLimit {
			// Still changing at the bound: two of them, a rule and the printer, are undoing each
			// other. Writing the last round would call a file settled that the next run rewrites.
			unsettled := Rejection{
				Proposal: Proposal{RuleName: transformRuleName},
				Reason:   fmt.Sprintf("%s (%d rounds)", ReasonFormatFixUnsettled, FormatFixRoundLimit),
			}
			return FileResult{
				FileName:         fileName,
				Text:             text,
				Passes:           result.Passes,
				Rejected:         append(result.Rejected, unsettled),
				UnconvergedRules: append(ruleNamesOf(proposals), transformRuleName),
			}, nil
		}

		// The proposals in hand were measured against exactly this text, so the next fixpoint starts
		// from them rather than linting the same text a second time.
		used := false
		startingWith := func(name string, current string) ([]Proposal, error) {
			if !used {
				used = true
				return proposals, nil
			}
			return propose(name, current)
		}
		next, nextTree, fixTextError := fixText(fileName, result.Text, nil, startingWith, maximumPasses)
		if fixTextError != nil {
			return result, fixTextError
		}
		result.Passes += next.Passes
		result.Rejected = append(result.Rejected, next.Rejected...)
		if !next.Converged {
			// The fix budget ran out on the printed text, which leaves the file as found, as FixText
			// does for a file that never reached formatting.
			return FileResult{
				FileName:         fileName,
				Text:             text,
				Passes:           result.Passes,
				Rejected:         result.Rejected,
				UnconvergedRules: next.UnconvergedRules,
			}, nil
		}
		if next.Changed {
			result.Text = next.Text
			result.Applied = append(result.Applied, next.Applied...)
			tree = nextTree
		}
	}
}

// applyTransform runs the transform once over result.Text and records what happened, reporting
// whether it changed the text, and the guard's tree of the text it printed. A skip, a failure, a result
// that does not parse, and text already in the transform's shape all leave the text as it was and report
// false.
//
// tree is the guard's tree of result.Text, or nil, and is offered to the transform only while it is still
// that text's.
//
// Mutates: result the caller's file result is where this records the transform's outcome, its text, and its
// skip or refusal
func applyTransform(
	result *FileResult,
	fileName string,
	transform Transform,
	tree *ast.SourceFile,
) (bool, *ast.SourceFile) {
	offeredTree := tree
	if offeredTree != nil && offeredTree.Text() != result.Text {
		offeredTree = nil
	}
	transformed, transformError := transform(fileName, result.Text, offeredTree)
	switch {
	case errors.Is(transformError, ErrorSkipped):
		// The transform declined this file on purpose: a file type it does not handle, or one it
		// handles incorrectly today. Recorded rather than treated as a failure, because the two
		// mean different things to a reader: a failure says the formatter broke, a skip says it
		// chose not to look, and a run where a formatter skipped four hundred files must not read
		// as a run where four hundred files were already correctly formatted.
		result.TransformSkipped = true
		result.TransformSkipReason = skipReasonOf(transformError)
		return false, nil

	case transformError != nil:
		// A transform that failed says nothing about the fixes, which already converged and
		// already passed the guard. They are kept and the transform is reported as refused, so a
		// formatter that is broken today does not also block every correctness fix in the tree.
		result.Rejected = append(result.Rejected, Rejection{
			Proposal: Proposal{RuleName: transformRuleName},
			Reason:   fmt.Sprintf("%s (%s)", ReasonTransformFailed, transformError),
		})
		return false, nil

	case transformed == result.Text:
		// Already in the shape the transform wants. Not an error and not a change.
		return false, nil
	}

	// The guard applies to the transform exactly as it applies to a fix pass. A whole-text
	// rewrite has a wider blast radius than any single fix, so it earns the check more, not
	// less.
	parses, reason, printedTree := parsesWithTree(fileName, transformed)
	if !parses {
		result.Rejected = append(result.Rejected, Rejection{
			Proposal: Proposal{RuleName: transformRuleName},
			Reason:   fmt.Sprintf("%s (%s)", ReasonParseFailure, reason),
		})
		return false, nil
	}
	result.Text = transformed
	result.Transformed = true
	result.Changed = true
	return true, printedTree
}

// RefusedFile is one file whose rewrite did not parse, so the fix pass wrote nothing to it.
//
// The count alone ("1 refused (1 the rewritten file does not parse)") named neither the file nor the rule,
// even under --verbose, so a broken fix could not be traced to its rule (#v1ah2qq).
type RefusedFile struct {
	FileName string

	// Reason is the refusal with the parser's own message.
	Reason string

	// Breaking names the rules whose fix, applied alone, already does not parse: the defect. Empty when
	// only the pass's fixes together broke it, and then Rules is where to look.
	Breaking []string

	// Rules names every rule with a fix in the refused pass, or "format" when the whole-text transform's
	// output did not parse.
	Rules []string
}

// NotWrittenFile is one file a run that writes left as it was, since its real path, every symbolic link
// resolved, is outside the run's root (#td3zta2).
type NotWrittenFile struct {
	// FileName is the file as the run reached it, and RealPath where it really is.
	FileName string
	RealPath string
}

// NotTransformedFile is one file the whole-text transform left as it was without having shaped it.
type NotTransformedFile struct {
	FileName string

	// Reason is the transform's own words for a skip, or the failure it reported.
	Reason string

	// Outcome is whether the transform declined the file or broke on it.
	Outcome NotTransformedOutcome
}

// NotTransformedOutcome is how the whole-text transform came to leave a file as it was.
type NotTransformedOutcome string

const (
	// NotTransformedSkipped is a transform that declined the file on purpose.
	NotTransformedSkipped NotTransformedOutcome = "Skipped"
	// NotTransformedFailed is a transform that broke rather than declined.
	NotTransformedFailed NotTransformedOutcome = "Failed"
)

// ChangedFile is one file a run rewrote, or under `--no-fix` would rewrite, and what rewrote it.
type ChangedFile struct {
	FileName string

	// Changers names the fixing rules whose repairs landed, distinct and in the order they first
	// landed, followed by "format" when the whole-text transform changed the result.
	Changers []string

	// FixesByRule counts the repairs that landed, by rule, so a reader of `prefer-const ×2` learns how
	// much each rule changed and not only that it did. The transform is not in it; it is in Changers.
	FixesByRule map[string]int
}

// Summarize folds per-file results into a run summary.
func Summarize(results []FileResult) Summary {
	summary := Summary{
		RefusalsByReason:     map[string]int{},
		FilesByPasses:        map[int]int{},
		TransformSkipReasons: map[string]int{},
	}

	unconvergedRuleSeen := map[string]bool{}

	for _, result := range results {
		summary.FilesConsidered++
		if result.Changed {
			summary.FilesChanged++
			changers := ruleNamesOf(result.Applied)
			if result.Transformed {
				changers = append(changers, transformRuleName)
			}
			fixesByRule := map[string]int{}
			for _, proposal := range result.Applied {
				fixesByRule[proposal.RuleName]++
			}
			summary.ChangedFiles = append(
				summary.ChangedFiles,
				ChangedFile{FileName: result.FileName, Changers: changers, FixesByRule: fixesByRule},
			)
		}
		if result.Transformed {
			summary.FilesTransformed++
		}
		if result.TransformSkipped {
			summary.FilesTransformSkipped++
			summary.TransformSkipReasons[result.TransformSkipReason]++
			summary.NotTransformed = append(
				summary.NotTransformed,
				NotTransformedFile{
					FileName: result.FileName,
					Reason:   result.TransformSkipReason,
					Outcome:  NotTransformedSkipped,
				},
			)
		}
		summary.FixesApplied += len(result.Applied)
		summary.FixesRefused += len(result.Rejected)
		summary.FilesByPasses[result.Passes]++

		if result.ChangedDuringRun {
			summary.ChangedDuringRun = append(summary.ChangedDuringRun, result.FileName)
		}
		if result.LeftAsSaved {
			summary.LeftAsSaved = append(summary.LeftAsSaved, result.FileName)
		}
		if result.NotWritten != "" {
			summary.NotWritten = append(
				summary.NotWritten,
				NotWrittenFile{FileName: result.FileName, RealPath: result.NotWritten},
			)
		}
		if result.Failed {
			summary.FilesFailed = append(summary.FilesFailed, result.FileName)
		} else if !result.Converged {
			// Only a file that actually entered the loop can be said to have not converged.
			summary.FilesNotConverged = append(summary.FilesNotConverged, result.FileName)
			for _, ruleName := range result.UnconvergedRules {
				if !unconvergedRuleSeen[ruleName] {
					unconvergedRuleSeen[ruleName] = true
					summary.UnconvergedRules = append(summary.UnconvergedRules, ruleName)
				}
			}
		}

		var refused *RefusedFile
		for _, rejection := range result.Rejected {
			reason := reasonKey(rejection.Reason)
			summary.RefusalsByReason[reason]++
			if reason == ReasonParseFailure {
				if refused == nil {
					summary.FilesRefused = append(
						summary.FilesRefused,
						RefusedFile{FileName: result.FileName, Reason: rejection.Reason},
					)
					refused = &summary.FilesRefused[len(summary.FilesRefused)-1]
				}
				if !slices.Contains(refused.Rules, rejection.Proposal.RuleName) {
					refused.Rules = append(refused.Rules, rejection.Proposal.RuleName)
				}
				if rejection.BreaksParseAlone && !slices.Contains(refused.Breaking, rejection.Proposal.RuleName) {
					refused.Breaking = append(refused.Breaking, rejection.Proposal.RuleName)
				}
			}
			if rejection.Proposal.RuleName == transformRuleName {
				summary.NotTransformed = append(
					summary.NotTransformed,
					NotTransformedFile{
						FileName: result.FileName,
						Reason:   rejection.Reason,
						Outcome:  NotTransformedFailed,
					},
				)
			}
		}
	}
	sort.SliceStable(summary.NotTransformed, func(first, second int) bool {
		return summary.NotTransformed[first].FileName < summary.NotTransformed[second].FileName
	})

	sort.Strings(summary.FilesNotConverged)
	sort.Slice(summary.FilesRefused, func(first, second int) bool {
		return summary.FilesRefused[first].FileName < summary.FilesRefused[second].FileName
	})
	sort.Strings(summary.FilesFailed)
	sort.Strings(summary.ChangedDuringRun)
	sort.Strings(summary.LeftAsSaved)
	sort.Slice(summary.NotWritten, func(first, second int) bool {
		return summary.NotWritten[first].FileName < summary.NotWritten[second].FileName
	})
	sort.Slice(summary.ChangedFiles, func(first, second int) bool {
		return summary.ChangedFiles[first].FileName < summary.ChangedFiles[second].FileName
	})
	return summary
}

// reasonKey collapses a reason that carries detail down to its category.
//
// A parse failure reason embeds the compiler's message so a reader can act on it, which makes every
// one of them a distinct string and would turn a tally into a list of four hundred singletons.
func reasonKey(reason string) string {
	for _, known := range []string{
		ReasonParseFailure,
		ReasonOverlap,
		ReasonInvalidRange,
		ReasonNoProgress,
		ReasonPassesReached,
		ReasonChangedSinceMeasured,
		ReasonFormatFixUnsettled,
		ReasonTransformFailed,
	} {
		if len(reason) >= len(known) && reason[:len(known)] == known {
			return known
		}
	}
	return reason
}
