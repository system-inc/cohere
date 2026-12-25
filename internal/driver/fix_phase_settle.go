package driver

import (
	"context"
	"fmt"
	"time"

	"github.com/system-inc/cohere/internal/command_line/streams"
	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// settle proposes and applies the fixes, round by round until a walk finds nothing more to fix, and formats. The error
// is a fix that left no valid text, and fixing.outcome says how far it got.
//
// Mutates: pipeline the program, its files and the guard are the last round's
//
// Mutates: invocation the crashes of the fixes, and what the phase held, are kept on it
func (fixing *fixPhase) settle(
	invocation *cohereInvocation,
	backgroundContext context.Context,
	options *runOptions,
	location projectLocation,
	pipeline *runPipeline,
	formatter fileFormatter,
	early *earlyFormat,
) error {
	fixing.writeRoot = fixWriteRoot(invocation, location.Root, options.mutate)
	fixing.fixStart = time.Now()
	fixing.formatting = newFormatClock()
	if early != nil {
		fixing.formatting = early.formatting
	}
	formatPlan := func() (edit.Transform, []string) {
		fixing.drawScope(invocation, options, location, pipeline, formatter, early)
		judged := fixing.record.observe(
			invocation.formatIgnores.judging(savedDuringFormat(invocation, formatTransform(formatter)), formatter),
			optionsFingerprintOf(formatter),
			invocation.formatIgnores,
		)
		return fixing.formatting.timing(scopedTransform(judged, fixing.scope)), fixing.scope.formatCandidates()
	}
	// The files the runtimes will lint and type-check, where the repairs they may judge otherwise are asked of
	// them, read only when the fix walk proposes one. See runtimeFixHoldBeforeFix.
	runtimeHoldOver := func(over *program.Graph) func() (runtimeFixHold, error) {
		return func() (runtimeFixHold, error) {
			return runtimeFixHoldBeforeFix(invocation, location, over, pipeline.lintConfiguration, options.runTypes ||
				options.runLint)
		}
	}
	// The program over the fixes, checked before any is written. See typeGuard.
	rebuild := func(overlay map[string]string) (*program.Graph, time.Duration, error) {
		return rebuildGraph(invocation, location.ConfigurationFileName, location.Root, options.singleThreaded,
			pipeline.lintConfiguration, pipeline.yield, overlay, pipeline.runCacheInputs)
	}
	guardOf := func(over *program.Graph) *typeGuard {
		return newTypeGuard(invocation, backgroundContext, location, over, rebuild)
	}
	fixing.rebuilding = programRebuild{
		invocation: invocation, location: location, build: rebuild, everything: pipeline.lintScope.Everything,
		guardOf: guardOf,
	}

	var applyProposedFixesError error
	fixing.outcome, fixing.fixed, applyProposedFixesError = settleFixes(
		fixedProgram{graph: pipeline.graph, files: pipeline.projectFiles, guard: guardOf(pipeline.graph)},
		options.mutate,
		func(over fixedProgram, round int) (fixOutcome, error) {
			files, plan, speculated := fixing.fixFiles, formatPlan, early
			if round > 1 {
				// The first round formatted every candidate, so a later one formats only what it fixes.
				transform, _ := formatPlan()
				files, speculated = over.toWalk(), nil
				plan = func() (edit.Transform, []string) { return transform, nil }
			}
			return applyProposedFixes(
				invocation,
				backgroundContext, over.graph, files, fixing.fixRules,
				plan,
				pipeline.writeScope,
				pipeline.repositoryRoot, fixing.writeRoot,
				options.maximumFixPasses,
				options.mutate,
				speculated,
				runtimeHoldOver(over.graph),
				over.guard,
				pipeline.restated,
			)
		},
		func(over fixedProgram, written int) (fixedProgram, error) {
			next, rebuildError := fixing.rebuilding.next(over, written)
			if rebuildError != nil {
				return next, rebuildError
			}
			if options.runTypes && !next.guard.stands() {
				fuseTypeCheck(invocation, next.graph)
			}
			// The run's own hold on the program before goes with it, and with it that program's files.
			pipeline.graph, pipeline.projectFiles, fixing.fixFiles = next.graph, next.files, nil
			return next, nil
		},
	)
	pipeline.graph, pipeline.projectFiles, pipeline.guard = fixing.fixed.graph, fixing.fixed.files, fixing.fixed.guard
	invocation.fixCrashes = fixing.outcome.crashes
	// Lint names its own, which are these where it reuses this walk. A run that only fixes has no other to name.
	nameStoppedRules(invocation, invocation.streams.output, fixing.outcome.walk.Coverage)
	fixing.fixDuration = time.Since(fixing.fixStart)
	pipeline.repairsHeld = heldRepairsOf(fixing.outcome.held)
	// What the fix phase held; the lint phase, when it runs, counts the findings it says it beside instead.
	invocation.summary.RepairsHeld = len(fixing.outcome.held)
	// With no formatter the transform only declines each file, which is not formatting.
	if formatter != nil {
		invocation.summary.Formatting = fixing.formatting.Total()
	}
	return applyProposedFixesError
}

// rebuild gives the phases after the fix phase a program of what it left, and keeps its walk where that still holds.
//
// Mutates: pipeline the program, its files and the guard are of the text now on disk, and the walk is lint's to reuse
//
// Mutates: invocation a program that can't be built ends the run, which is said on its streams
func (fixing *fixPhase) rebuild(invocation *cohereInvocation, options *runOptions, pipeline *runPipeline) error {
	// Files were rewritten, so the graph built from the old bytes no longer describes the tree.
	// Every phase after this must read the new text or it reports findings against source that no
	// longer exists, which is the same stale-read corruption the fix pass refuses internally,
	// one level up. The guard lets go of that graph too, on a run where it then held every fix.
	walkedGraph := pipeline.graph
	if (options.mutate && fixing.writtenSince > 0 || pipeline.graph.IsLetGo()) &&
		(options.runTypes || options.runLint || options.runUnused || options.duplicatesRequested) {
		rebuilt, rebuildGraphError := fixing.rebuilding.after(fixing.fixed,
			fixing.writtenSince-fixing.outcome.writtenLast, fixing.filesChanged)
		if rebuildGraphError != nil {
			pipeline.report.markRemainingNotReachedFor(
				phaseFix,
				fmt.Sprintf("the graph could not be rebuilt after fixing: %v", rebuildGraphError),
				options.unusedRequest,
			)
			writeRunEnd(invocation, pipeline.report, invocation.streams.output)
			return fmt.Errorf("rebuilding the type graph after fixing: %w", rebuildGraphError)
		}
		// The rebuilt graph is checked in the types phase below, before any rule asks it anything.
		pipeline.graph, pipeline.projectFiles, pipeline.guard = rebuilt.graph, rebuilt.files, rebuilt.guard
		// The rebuild's line is out before the types phase's wait.
		streams.Show(invocation.streams.output)
	}

	// The fix phase's walk is reusable by lint only when nothing was rewritten after it: a run that fixes goes
	// round until a walk finds nothing more to fix, so that walk is usually of what the run leaves.
	//
	// The condition is the same one the rebuild above turns on, and deliberately so: if any file
	// changed, the graph those diagnostics came from has been replaced and they describe bytes
	// that no longer exist. That is the stale-read the rebuild exists to prevent, and reusing the
	// walk across it would reintroduce it one level up while looking like an optimisation.
	//
	// When nothing changed, the graph is provably the same object the walk ran against, so the
	// result is exactly what a second walk would produce. Measured on a large project: a run costs
	// about 0.9s fixed plus 1.1s per walk, so this removes roughly a third of a default run.
	//
	// With no program file in scope the fix phase did not walk at all, and its empty result is not a
	// walk to reuse: lint walks for itself and refuses the empty set, as it always has. The same holds
	// when fixes were held, since the walk then had no file and no rule.
	//
	// A checked run wrote nothing whatever its count, so its walk is always the graph's own.
	if (!options.mutate || fixing.writtenSince == 0) && pipeline.graph == walkedGraph &&
		len(pipeline.projectFiles) > 0 && !fixing.fixesHeld {
		walk := fixing.outcome.walk
		pipeline.reusableWalk = &walk
		if fixing.filesChanged > 0 {
			pipeline.walkStands = "nothing was rewritten after it"
		}
	}
	if !options.runTypes {
		// No phase reads it then, and it can hold a program of its own.
		pipeline.guard = nil
	}
	return nil
}
