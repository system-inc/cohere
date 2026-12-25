package driver

import (
	"context"
	"fmt"
	"time"

	"github.com/system-inc/cohere/internal/command_line/streams"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/registry"
)

// lint is phase 4: it reports what the rules found, from the fix phase's walk where that still holds.
//
// Mutates: invocation what the walk found is counted on its summary
func (pipeline *runPipeline) lint(
	invocation *cohereInvocation,
	backgroundContext context.Context,
	options *runOptions,
	location projectLocation,
	runtimeLintRules *runtimeLintRequest,
) error {
	rules := registry.All()

	// The config was loaded above, before the fix phase, because fixing needs to know which rules
	// apply to which files. Only the timing switch is per-phase.
	pipeline.graph.CollectTimings = options.showTiming

	lintStart := time.Now()

	// Reuse the fix phase's walk when it is still valid, rather than walking the same graph with
	// the same rules a second time.
	//
	// Two walks over one graph was the largest single cost in a default run: measured on a large
	// project, roughly 0.9s fixed plus 1.1s per walk, and the fix phase's own comment described its
	// walk as cheap on the assumption that a reporting walk had already happened. It had not.
	// Fix is phase 2 and this runs after phase 3, so the fix walk was the first and this was the
	// repeat.
	//
	// Validity is decided at the fix phase, not here, because only it knows whether a file was
	// rewritten. See where reusableWalk is set.
	//
	// A run with --timing still walks here, because per-rule timings are collected during the
	// walk and the fix phase ran before CollectTimings was set. Reusing that walk would print an
	// empty timing table, which is a report that looks like a measurement.
	var result program.Result
	reusedWalk := pipeline.reusableWalk != nil && !options.showTiming
	// The files no runtime lints are the base program's: every file in scope when the project names none.
	baseFiles, runtimeFiles, runtimesLint := baseLintFiles(pipeline.projectFiles, pipeline.runtimeChecks.linted)
	if reusedWalk {
		// The fix phase walked every file in scope, and what it says of the runtimes' files is theirs to say.
		result = program.ResultForFiles(
			*pipeline.reusableWalk,
			func(fileName string) bool { return !runtimesLint[fileName] },
		)
		pipeline.reusableWalk = nil
	} else {
		// Named paths that reached no program file are refused with the reason rather than with
		// the walk's bare "the file set is empty", which could not say that the file was left out
		// by the tsconfig or ignored by git. See explainNamedPathsOutsideProgram.
		if len(pipeline.projectFiles) == 0 && !pipeline.lintScope.Everything && len(options.paths) > 0 {
			return namedPathsOutsideProgramError(location, options.paths)
		}
		// A config that matched no file leaves lint nothing to ask, as the fix phase does for no file in scope,
		// and the walk refuses an empty set; the run reads as the project with no file of its language it is.
		// Every file in scope may be a runtime's to lint, and then the base program walks nothing; baseFiles is
		// empty whenever projectFiles is.
		if !pipeline.graph.EmptyProject() && len(baseFiles) > 0 {
			walked, walkError := pipeline.graph.Walk(backgroundContext, baseFiles, rules)
			if walkError != nil {
				return fmt.Errorf("running rules: %w", walkError)
			}
			result = walked
			reportForeignCheckers(invocation, pipeline.graph, walked, len(baseFiles))
			reportTestCheckers(invocation, pipeline.graph)
		}
	}
	// One finding per lint finding, however many programs made it, each naming the runtimes that did.
	// The rules that read other files judge the files runtimes lint here, in the project's own program, whose
	// view of the project is whole; a runtime's holds only what its roots load (lintBaseShare).
	var baseShare *runtimeLint
	if !pipeline.graph.EmptyProject() {
		var shareReuse *program.FindingsReuse
		if len(runtimeFiles) > 0 {
			shareReuse = attachBaseShareFindingsCache(invocation, pipeline.graph, location)
		}
		walkedShare, shareError := lintBaseShare(backgroundContext, pipeline.graph, runtimeFiles, runtimeLintRules,
			shareReuse)
		if shareError != nil {
			return shareError
		}
		baseShare = walkedShare
	}
	merged := mergeLint(result, baseShare, pipeline.runtimeChecks.lints)
	noteRuntimeUnreadImports(invocation, merged.lints)
	lintCounts := lintFileCountsOf(merged, pipeline.projectFiles, pipeline.lintConfiguration)
	result = merged.result
	lintDuration := time.Since(lintStart)

	// How the walk was paid for, rather than a duration that would read as this phase's cost.
	//
	// A reused walk timed here measures the pointer copy, so it prints as `in 0s`: a coverage line
	// stating that 212 rules visited 2 million nodes for free. The counts are real and the
	// duration is the lie, which is the harder kind to spot because everything around it checks
	// out. Naming the phase that did the walking keeps the line checkable.
	lintWalkCost := fmt.Sprintf("in %s", round(lintDuration))
	if reusedWalk {
		lintWalkCost = "walked by the fix phase (" + pipeline.walkStands + ", so its findings still hold)"
	}

	pipeline.findings += len(result.Diagnostics) - lintWarningCount(result.Diagnostics, pipeline.lintConfiguration)
	if invocation.adamicReadinessRequested {
		invocation.summary.Adamic = readinessOf(pipeline.graph, result, options.runTypes, pipeline.typeErrorFiles,
			merged.lints)
	}

	// The findings, the lint line, and the coverage block, which prints unconditionally. See
	// writeLintReport.
	writeLintReport(invocation, invocation.streams.output, lintReport{
		Result:            result,
		Rules:             rules,
		LintConfiguration: pipeline.lintConfiguration,
		WalkCost:          lintWalkCost,
		Details:           options.showCoverage,
		TrustsWithdrawn:   pipeline.graph.WithdrawnTrusts(rules),
		NestedOffs:        nestedOffsOf(pipeline.graph, pipeline.lintConfiguration),
		FindingRuntimes:   merged.runtimes,
		RuntimeLints:      merged.lints,
		BaseShareLint:     merged.baseShare,
		Counts:            lintCounts,
		RepairsHeld:       pipeline.repairsHeld,
	})
	// The lint phase's line and its coverage are out before whatever runs next, the unused report among it.
	streams.Show(invocation.streams.output)

	// Every phase ran and a file still went unchecked. The phase line cannot express that, so the
	// closing warning names it rather than letting a run that lost a file to a panic end on a clean
	// bill of health. The Swift renderer says the same sentence for the same fact.
	switch {
	case len(result.Coverage.FilesCrashed) > 0:
		pipeline.report.incompleteBeyondPhases = namedGapsSentence
	case len(rulesThatCrashed(result.Coverage)) > 0:
		pipeline.report.incompleteBeyondPhases = namedRuleGapsSentence
		invocation.summary.Gaps.Unread = missingVerdicts(len(rulesThatCrashed(result.Coverage)))
	}

	if options.showTiming {
		printTimings(invocation.streams.output, result.Timings, lintDuration)
	}

	if options.explainFile != "" {
		if explainError := explainAfterRun(invocation, backgroundContext, pipeline.graph, pipeline.projectFiles,
			location,
			options.explainFile, rules, pipeline.lintConfiguration); explainError != nil {
			return explainError
		}
	}

	if reusedWalk {
		// Zero elapsed on purpose: the walk's cost belongs to the phase that performed it, and
		// recording it here too would bill one walk to two rows.
		pipeline.report.record(phaseLint, outcomeReused, 0, "the fix phase's walk ("+pipeline.walkStands+")")
	} else {
		pipeline.report.record(phaseLint, outcomeRan, lintDuration, "")
	}
	return nil
}
