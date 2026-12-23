package edit

import (
	"errors"
	"fmt"

	"github.com/system-inc/cohere/internal/edit/write_root"
)

// SettledFile is a file fixed and formatted in memory and not written yet, with the text that was read, so it is later
// written only over that text. Settling apart from writing lets a run settle many files side by side while every one of
// them still holds what the run found, whatever the others will become.
type SettledFile struct {
	// Result is what the file comes to, Text included. Nothing of it is on disk.
	Result FileResult
	// read is the text the file held as it was settled.
	read string
	// propose, transform and maximumPasses are what settled it, for Write to settle it again when somebody saved it.
	propose       Propose
	transform     Transform
	maximumPasses int
}

// SettleFile reads a file now, fixes it to a fixpoint and transforms it, and writes nothing. The error is the file's
// own, as FixAndTransformFile's is, and Result then says as much as was reached.
func SettleFile(fileName string, propose Propose, transform Transform, maximumPasses int) (SettledFile, error) {
	settled := SettledFile{propose: propose, transform: transform, maximumPasses: maximumPasses}
	text, readFileError := readFile(fileName)
	if readFileError != nil {
		settled.Result = FileResult{FileName: fileName}
		return settled, readFileError
	}
	settled.read = text
	result, fixError := fixAndTransformText(fileName, text, nil, propose, transform, maximumPasses)
	settled.Result = result
	return settled, fixError
}

// Write writes the settled file and returns what came of it. A file somebody saved since it was read keeps what they
// saved, and is settled again from the text it holds now, up to WriteAttemptLimit tries in all (FixAndTransformFile).
//
// propose is the same one on every try. What it answered first was for a text now gone, and it answers each later
// ask for the text it is handed, as it does for a later pass.
func (settled SettledFile) Write(root write_root.WriteRoot) (FileResult, error) {
	current := settled
	changedDuringRun := false
	for attempt := 1; ; attempt++ {
		result, writeError := current.writeOnce(root)
		result.ChangedDuringRun = result.ChangedDuringRun || changedDuringRun
		var changed *ChangedFileError
		if !errors.As(writeError, &changed) {
			result.LeftAsSaved = changedDuringRun && writeError != nil
			return result, writeError
		}
		changedDuringRun = true
		if attempt == WriteAttemptLimit {
			break
		}
		again, settleError := SettleFile(result.FileName, settled.propose, settled.transform, settled.maximumPasses)
		if settleError != nil {
			again.Result.ChangedDuringRun = true
			again.Result.LeftAsSaved = true
			return again.Result, settleError
		}
		current = again
	}
	return leftAsSaved(settled.Result.FileName), nil
}

// WriteJudged writes the settled file only over the text that was read. A file saved since then is left as it was saved
// and named, rather than settled again as Write does: fixes to that new text would be ones the caller never judged.
func (settled SettledFile) WriteJudged(root write_root.WriteRoot) (FileResult, error) {
	result, writeError := settled.writeOnce(root)
	var changed *ChangedFileError
	if errors.As(writeError, &changed) {
		return leftAsSaved(result.FileName), nil
	}
	return result, writeError
}

// WithoutFixes is the settled file as it would be had no rule proposed anything: the text that was read, transformed
// alone. Nothing of it is on disk either.
func (settled SettledFile) WithoutFixes() (SettledFile, error) {
	return settled.With(func(string, string) ([]Proposal, error) { return nil, nil })
}

// With is the settled file as it would be had propose been asked for its fixes: the same text that was read, settled
// afresh, whatever the file on disk holds by now. Nothing of it is on disk either.
func (settled SettledFile) With(propose Propose) (SettledFile, error) {
	again := settled
	again.propose = propose
	result, settleError := fixAndTransformText(
		settled.Result.FileName,
		settled.read,
		nil,
		propose,
		settled.transform,
		settled.maximumPasses,
	)
	again.Result = result
	return again, settleError
}

// leftAsSaved is the result of a file left as somebody saved it during the run. It holds nothing of the run's, so it
// claims no fix: what was computed for it was thrown away.
func leftAsSaved(fileName string) FileResult {
	return FileResult{FileName: fileName, Converged: true, ChangedDuringRun: true, LeftAsSaved: true}
}

// writeOnce is one try of Write: written only over the text that was read. A file that changed in between is a
// *ChangedFileError, and nothing was written.
func (settled SettledFile) writeOnce(root write_root.WriteRoot) (FileResult, error) {
	result := settled.Result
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

	writeAtomicallyError := WriteAtomically(root, result.FileName, settled.read, result.Text)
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
