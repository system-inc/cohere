package driver

import (
	"context"
	"fmt"
	"time"

	"github.com/system-inc/cohere/internal/command_line/streams"
)

// checkTypes is phase 3: it reports the type errors of the program and of each runtime's. isOver says that one of them
// stopped the run before lint.
//
// Mutates: invocation what the check found is counted on its summary
func (pipeline *runPipeline) checkTypes(
	invocation *cohereInvocation,
	backgroundContext context.Context,
	options *runOptions,
	location projectLocation,
	runtimeLintRules *runtimeLintRequest,
) (ending runEnd, isOver bool, problem error) {
	typesStart := time.Now()
	// The project's own check was done in the fix phase's walk, which the check here assembles. See
	// program.FusedCheck.
	guard := pipeline.guard
	pipeline.guard = nil
	check := guard.checkOr(pipeline.graph, func() *typeCheck {
		return startTypeCheck(backgroundContext, pipeline.graph, invocation.baseCaches())
	})
	typesSettings, typesSettingsError := typesPhaseSettings(pipeline.graph, location, pipeline.lintConfiguration)
	if typesSettingsError != nil {
		return runEnd{}, true, typesSettingsError
	}
	// Each runtime's program is built here, after the fix phase and any rebuild, so it checks the bytes the fixes
	// left, and the files a runtime holds are its to report, and the files it loads its to lint. See
	// checkRuntimes.
	checkedRuntimes, runtimesError := checkRuntimes(invocation, backgroundContext, location, pipeline.graph, check,
		typesSettings, pipeline.projectFiles, pipeline.lintScope, options.singleThreaded, pipeline.runCacheInputs,
		runtimeLintRules, options.runUnused)
	if runtimesError != nil {
		return runEnd{}, true, runtimesError
	}
	pipeline.runtimeChecks = checkedRuntimes
	typeChecked, typeDiagnostics := finishScopedTypeCheck(invocation, backgroundContext, check, pipeline.graph,
		location,
		typesSettings, pipeline.projectFiles, pipeline.lintScope.importedAmong(pipeline.graph.ImportedFiles()),
		pipeline.runtimeChecks.held)
	// The check's own time plus what finishing it took, rather than the wait here. The checking the fix phase's
	// walk did is the walk's (program.FusedCheck), so the phase line can add up to more than the run, and says by
	// how much.
	finishing := check.finished
	if typesStart.After(finishing) {
		finishing = typesStart
	}
	typesDuration := check.elapsed + time.Since(finishing)

	// One finding per type error, however many programs found it, each naming the runtimes that did.
	typeFindings := mergeTypeFindings(typeFindingsOf(pipeline.graph, typeDiagnostics), pipeline.runtimeChecks.checks)
	printTypeFindings(invocation, pipeline.missingInputs, typeFindings, pipeline.typeErrorFiles)
	pipeline.findings += len(typeFindings) + reportUnparsed(invocation, invocation.streams.output,
		pipeline.typeErrorFiles)
	invocation.summary.TypeErrors += len(typeFindings)

	// Counted among the files reported on: the check covers the whole program whatever the scope.
	replayedClause := ""
	if check.replayed > 0 {
		if inScope := check.reuse.ReplayedAmong(typeChecked); inScope > 0 {
			invocation.summary.Cache.TypesReplayed += inScope
			replayedClause = fmt.Sprintf("; %d of %d files' semantic diagnostics replayed from cache",
				inScope, len(typeChecked))
		}
	}
	printInvocation(invocation, accountOutput(invocation, invocation.streams.output),
		"types: %d diagnostics over %d files in %s%s\n",
		len(typeFindings), len(typeChecked), round(typesDuration), replayedClause,
	)
	printRuntimeTypeLines(invocation, pipeline.runtimeChecks.checks)
	// The types phase's line is out before the lint phase's wait.
	streams.Show(invocation.streams.output)
	pipeline.report.record(phaseTypes, outcomeRan, typesDuration, "")

	// Types gate lint. Rule findings against code whose semantics are wrong are noise the reader
	// has to re-read after fixing the real problem, so one type error alone at the top beats one
	// type error buried under a hundred style findings in a file that does not compile.
	//
	// Bailing here is only honest because the phase line says lint did not run. Without it, a
	// bailed run and a clean lint print the same absence of findings.
	//
	// Only source diagnostics stop it. One about the compiler options, `baseUrl` removed in TypeScript
	// 7 say, is still counted in the verdict above, but it does not make the semantics wrong; where it
	// does, the source fails to type-check and that stops lint. See program.IsOptionsDiagnostic.
	sourceDiagnostics := sourceTypeFindings(typeFindings)
	if sourceDiagnostics > 0 && options.runLint {
		// Under a hold the type check fails on what did not load, so lint's findings are held too, and the
		// run says so beside the files it holds (#zhgt22a).
		if held := invocation.summary.Gaps.Held; held != nil {
			held.Lint = true
		}
		// The type check counted the files in scope, its own types-only and lint-excluded ones out of it.
		invocation.summary.Gaps.Held.countInScope(invocation.summary.FilesInScope)
		pipeline.report.markRemainingNotReachedFor(
			phaseTypes,
			fmt.Sprintf("%d type diagnostics; lint findings against wrong semantics are noise", sourceDiagnostics),
			options.unusedRequest,
		)
		// Lint will not report, but the fix phase walked the same rules, and its skips are the ones lint
		// would have named. A skip the types phase covers is a gap here, since that phase stopped the run.
		if pipeline.reusableWalk != nil {
			invocation.summary.Skips = rulesSkippingEveryFile(
				sumRuleNotes(pipeline.reusableWalk.Notes),
				pipeline.reusableWalk.Coverage.RulesOffered,
			)
			declineRunCacheOnPatternTimeouts(invocation, patternTimeoutsIn(pipeline.reusableWalk.Notes))
			nameCacheCrashes(invocation, invocation.streams.output, pipeline.reusableWalk.Coverage)
		}
		if invocation.adamicReadinessRequested {
			invocation.summary.Adamic = notMeasured("types bailed")
		}
		writeDuplicatesNotRun(invocation, options.duplicatesRequested,
			fmt.Sprintf("types bailed with %d type diagnostics", sourceDiagnostics))
		sayNothingIsKept(invocation, backgroundContext, pipeline.report, pipeline.graph, location.Root)
		writeRunEnd(invocation, pipeline.report, invocation.streams.output)
		return runEnd{exitCode: 1}, true, nil
	}
	return runEnd{}, false, nil
}
