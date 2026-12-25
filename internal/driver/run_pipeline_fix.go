package driver

import (
	"context"
	"fmt"

	"github.com/system-inc/cohere/internal/typescript_language/registry"
)

// fix is phase 2, the only one that writes: it fixes and formats, reports what it did, and leaves the program as the
// phases after it have to read it.
//
// Mutates: invocation what the phase wrote, held and left is kept on it
func (pipeline *runPipeline) fix(
	invocation *cohereInvocation,
	backgroundContext context.Context,
	options *runOptions,
	location projectLocation,
	formatter fileFormatter,
	formatterError error,
	early *earlyFormat,
) error {
	// Under `--no-fix` everything below runs exactly as it does for a writing run, scope and
	// formatter included, and only the write is withheld: see applyProposedFixes. It used to skip
	// the phase, and a tree with an unformatted file printed `lint: 0 findings` over it on every
	// clean run, with `fix skipped (--no-fix)` the only word on the phase that would have seen it.
	//
	// Built before the scope rather than after it, so a formatter that cannot load its bundles stops
	// the run here with a reason rather than degrading into the nil that means nobody asked for one,
	// and so the scope can know whether there is anything to format at all.
	//
	// `--format-all` asks for formatting by naming its scope, so it turns the formatter on. Alone it
	// used to configure none: `cohere --format-all` formatted nothing, and `cohere --no-fix
	// --format-all` checked nothing, each printing a clean run.
	//
	// A run formats by default, since one call type-checks, lints, fixes and formats, unless --no-format
	// leaves it out or the run is --explain, which explains the rules on one file and writes nothing.
	if formatterError != nil {
		return formatterError
	}
	fixing := &fixPhase{}
	invocation.summary.Gaps.FormattingNotChecked = formatter == nil
	if formatter == nil && options.noFormat {
		fixing.formatLeftOut = "formatting left out (--no-format)"
	}

	switch {
	case early != nil:
		fixing.record = early.record
	case formatter != nil && invocation.cacheOff:
		fixing.record = formatRecordOff(invocation, "the cache is off (--no-cache)")
	case formatter != nil:
		// The record lives with the repository the run writes, because saving it prunes every entry
		// outside the universe it was saved with: a run inside a library keeping the project's record would
		// drop all of the project's entries.
		fixing.record = loadFormatRecord(invocation, pipeline.repositoryRoot)
	}

	// The scope is drawn on the main goroutine, but not always before the walk. A bare run's default scope is the early
	// pass's, which is ready only once that pass has enumerated the whole format universe, and on a cold run
	// that came 36 to 51ms after the graph, with the walk waiting on it at 6 to 9 busy cores (#g3046x5). The
	// walk needs neither the scope nor that enumeration, so with an early pass the fix phase draws the scope
	// after its walk, through formatPlan. Every other scope is drawn here, as it always was.
	if early == nil {
		fixing.drawScope(invocation, options, location, pipeline, formatter, early)
	}

	// The submodules this repository declares are formatted as its own files are (#s1jv8bs): on a run that
	// writes nothing each file formatting would rewrite is a finding here, so a library's drift fails the
	// project's check. Only on a whole-tree run with a formatter, since a run that named paths has said which
	// files it is about. A run that writes nothing starts it here, beside the fix phase, and joins it below;
	// one that writes runs it once the fix phase has written (see startNestedCheck).
	fixing.nestedPass = formatter != nil && pipeline.writeScope.Everything
	if !options.mutate && fixing.nestedPass {
		fixing.nestedCheck = startNestedCheck(invocation, formatter, pipeline.repositoryRoot, options.formatAll, nil)
	}

	// `--format-only` asks no rule for a fix: no program files to walk, no rules to walk them with, so the
	// fix phase's candidates are the format scope's and nothing else.
	fixing.fixFiles = pipeline.projectFiles
	fixing.fixRules = registry.All()
	if options.formatOnly {
		fixing.fixFiles, fixing.fixRules = nil, nil
	}
	// Held, as `--format-only` holds them, while an input the program was told to load is missing. See
	// above.
	fixing.fixesHeld = !options.formatOnly && len(pipeline.missingInputs) > 0
	if fixing.fixesHeld {
		fixing.fixFiles, fixing.fixRules = nil, nil
		invocation.summary.Gaps.Held = &heldGap{
			Files: len(pipeline.projectFiles),
			By:    heldBy(pipeline.missingInputs, location.Root),
		}
	}

	applyProposedFixesError := fixing.settle(invocation, backgroundContext, options, location, pipeline, formatter,
		early)
	if applyProposedFixesError != nil {
		// The bail condition here is a failure to produce valid output, never a finding. A fixer
		// that cannot write a parseable file means the edit was malformed and everything after it
		// is meaningless, so the pipeline stops and says which phases never ran.
		fixing.outcome.reportStopped(invocation, pipeline.writeScope, location.Root, options.mutate)
		pipeline.report.record(phaseFix, outcomeRan, fixing.fixDuration, "")
		pipeline.report.markRemainingNotReachedFor(phaseFix, applyProposedFixesError.Error(), options.unusedRequest)
		writeRunEnd(invocation, pipeline.report, invocation.streams.output)
		return fmt.Errorf("fix: %w", applyProposedFixesError)
	}
	fixing.report(invocation, options, location, pipeline, formatter)

	return fixing.rebuild(invocation, options, pipeline)
}
