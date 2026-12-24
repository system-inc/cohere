package driver

import (
	"path/filepath"
	"time"

	"github.com/system-inc/cohere/internal/command_line/streams"
)

// report says what the fix phase wrote, or would have, keeps the format record, and formats or checks the nested
// repositories.
//
// Mutates: pipeline the findings are counted and the phase's row recorded
//
// Mutates: invocation the summary is given the phase's counts, and a run that wrote is not recorded
func (fixing *fixPhase) report(
	invocation *cohereInvocation,
	options *runOptions,
	location projectLocation,
	pipeline *runPipeline,
	formatter fileFormatter,
) {
	fixing.fixSummary = fixing.outcome.report(invocation, pipeline.writeScope, options.mutate)
	// True of the tree and actionable, so a replay keeps it, but it says which run produced it.
	printProvenance(invocation, accountOutput(invocation, invocation.streams.output), "%v\n", fixing.fixSummary)
	for _, refusal := range fixing.fixSummary.Refusals() {
		printProvenance(invocation, accountOutput(invocation, invocation.streams.output), "%s\n", "  "+refusal)
	}
	sayFindingsReplayedByFixing(invocation, fixing.outcome.walk)
	// The files the fix phase rewrote, above the findings, and those it would have and did not.
	recordFixedFiles(invocation, fixing.fixSummary, location.Root, options.mutate)
	pipeline.findings += reportLeftAsSaved(invocation, invocation.streams.output, fixing.fixSummary.LeftAsSaved)
	pipeline.findings += pipeline.guard.reportHeld(invocation.streams.output, fixing.outcome.held,
		pipeline.lintConfiguration, options.runLint)
	// The fix phase's line is out before the format record's write.
	streams.Show(invocation.streams.output)

	// The files a run that writes changed: the fix phase's, and the nested repositories' it formats once the fix
	// phase is done, inside the run's root as the fix phase writes.
	fixing.filesChanged = fixing.fixSummary.FilesChanged
	// writtenSince is those graph, the program of the last round of fixes, doesn't have.
	fixing.writtenSince = fixing.outcome.writtenLast
	if options.mutate && fixing.nestedPass {
		nestedStart := time.Now()
		nestedFindings, nestedWritten := takeNestedCheck(
			invocation,
			<-startNestedCheck(invocation, formatter, pipeline.repositoryRoot, options.formatAll, &fixing.writeRoot),
			location.Root,
			nil,
		)
		pipeline.findings += nestedFindings
		fixing.fixDuration += time.Since(nestedStart)
		fixing.filesChanged += nestedWritten
		fixing.writtenSince += nestedWritten
		streams.Show(invocation.streams.output)
	}

	saveFormatRecord(invocation, fixing.record, fixing.recordUniverse)

	// A run that rewrote files must not be replayed. The run cache stats inputs when it records, which
	// is after the rewrite, so the manifest would match the fixed tree and the next run would replay
	// "files rewritten" over a tree it never touched.
	if options.mutate && fixing.filesChanged > 0 {
		declineRunCache(invocation, "the fix phase rewrote files")
	}

	// The scope is stated on every run rather than inferred from a file count. Named paths, the whole
	// tree, and what is not on record as formatted are three different answers to "what was
	// formatted", and a reader cannot tell which one they got from a number alone. It describes the run
	// that drew the scope, record included, so a replay says which run that was.
	printProvenance(
		invocation,
		accountOutput(invocation, invocation.streams.output),
		"format scope: %s\n",
		fixing.scope.Description,
	)
	// And its scope before the nested repositories' wait.
	streams.Show(invocation.streams.output)

	// A run whose verdict is formatting alone counts every file it could not read: an empty scope from
	// a failed walk, or a file the formatter declined because it does not parse, or broke on, would
	// otherwise read as a clean tree. Other runs say the ones the formatter broke on (reportFormatFailures), and
	// those that do not parse once the types phase has said which it reports (reportUnparsed).
	if options.formatOnly {
		pipeline.findings += reportFormatOnly(invocation, invocation.streams.output, fixing.fixSummary, fixing.scope,
			fixing.recordUniverse,
			formatter)
	} else {
		pipeline.findings += reportFormatFailures(invocation, invocation.streams.output, fixing.fixSummary, formatter)
	}
	// Each format-ignore directive without a reason, or over a node the formatter prints the same, is a finding on
	// every run that formats, a run that writes included: it removed the second kind, and the first has no fix.
	pipeline.findings += invocation.formatIgnores.report(invocation, invocation.streams.output)
	if options.mutate {
		pipeline.report.record(phaseFix, outcomeRan, fixing.fixDuration, "")
	} else {
		// Each file a writing run would change is a finding, and the count joins the verdict: a
		// `--no-fix` run over a tree `--fix` would rewrite is not clean.
		printWouldChange(invocation, invocation.streams.output, fixing.fixSummary.ChangedFiles,
			fixing.outcome.lineEndings)
		pipeline.findings += len(fixing.fixSummary.ChangedFiles)
		invocation.summary.WouldChange += len(fixing.fixSummary.ChangedFiles)
		invocation.summary.WouldChangeConsidered += fixing.fixSummary.FilesConsidered

		// The nested check started beside the fix phase. What it adds to the phase is only the wait
		// past the fix phase's own end.
		if fixing.nestedCheck != nil {
			waitStart := time.Now()
			answer := <-fixing.nestedCheck
			fixing.fixDuration += time.Since(waitStart)
			reported := make(map[string]bool, len(fixing.fixSummary.ChangedFiles))
			for _, file := range fixing.fixSummary.ChangedFiles {
				reported[filepath.Clean(file.FileName)] = true
			}
			nestedFindings, _ := takeNestedCheck(invocation, answer, location.Root, reported)
			pipeline.findings += nestedFindings
		}
		pipeline.report.recordChecked(phaseFix, fixing.fixDuration, len(fixing.fixSummary.ChangedFiles))
	}
	switch {
	case options.formatOnly:
		pipeline.report.narrow(phaseFix, "formatting only, no fixes proposed")
	case fixing.fixesHeld && generatedMissing(pipeline.missingInputs):
		pipeline.report.narrow(phaseFix, "formatting only, fixes held while a generated file is missing")
	case fixing.fixesHeld:
		pipeline.report.narrow(phaseFix, "formatting only, fixes held while an input did not load")
	case fixing.formatLeftOut != "":
		pipeline.report.narrow(phaseFix, fixing.formatLeftOut)
	}
}
