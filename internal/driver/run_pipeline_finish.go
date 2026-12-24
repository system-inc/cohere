package driver

import (
	"context"
)

// finish runs the reports nothing waits for, settles what the summary says and prints the run's end. The exit is 1 for
// a finding, and for anything that kept a file from being judged.
//
// Mutates: invocation the summary is settled and printed
func (pipeline *runPipeline) finish(
	invocation *cohereInvocation,
	backgroundContext context.Context,
	options *runOptions,
	location projectLocation,
) (runEnd, error) {
	// Phase 5: unused. A report, run only when asked for, and never a reason to fail a build.
	if unusedError := runUnusedPhase(invocation, backgroundContext, pipeline.report, pipeline.graph,
		pipeline.projectFiles, options.runUnused, options.runTypes,
		options.unusedDeep, options.unusedAll, pipeline.runtimeChecks.referencedExports); unusedError != nil {
		return runEnd{}, unusedError
	}
	writeTypeScriptDuplicates(
		invocation,
		backgroundContext,
		options.duplicatesRequested,
		pipeline.graph,
		pipeline.projectFiles,
		pipeline.lintConfiguration,
		location,
	)
	settleNothingChecked(invocation, pipeline.graph, pipeline.projectFiles, pipeline.lintConfiguration, location,
		options.runTypes, options.runLint)
	if options.runLint {
		nameTypesThatRanOut(invocation, backgroundContext, pipeline.graph, pipeline.runtimeChecks.lints, location.Root)
	}
	sayNothingIsKept(invocation, backgroundContext, pipeline.report, pipeline.graph, location.Root)

	// The phase line prints on every run, success included. A run that checked nothing must not be
	// able to print like a run that checked everything and found it clean, and a phase summary that
	// only appeared on failure would reintroduce exactly that ambiguity for the successful case.
	writeRunEnd(invocation, pipeline.report, invocation.streams.output)

	// A crash fails the run as a finding does, though it is not one: see runCrash. So does a rule stopped when its
	// types ran out, whose verdict is as missing (#yrws4jw), a generated file the program asks for that does not
	// exist, even with no type error after it, since what it declares was never checked (#wxsqavy), and a run that
	// kept every file it had out of its checks (#08cv2mp).
	if pipeline.findings > 0 || invocation.summary.Gaps.CrashedFiles > 0 || invocation.summary.Gaps.RuleCrashes > 0 ||
		len(invocation.summary.Gaps.RulesStopped) > 0 ||
		len(invocation.summary.Gaps.MissingGenerated) > 0 || invocation.summary.Gaps.nothingChecked() {
		return runEnd{exitCode: 1}, nil
	}
	return runEnd{}, nil
}
