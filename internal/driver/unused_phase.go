package driver

import (
	"context"
	"fmt"
	"time"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/unused_exports"
)

// runUnusedPhase is phase 5, the unused report: a report, run only when asked for, and never a reason to fail a build.
// deep is `--unused-deep`, all `--unused-all`, and referencedExports what the runtimes' programs refer to
// (runtimePrograms.referencedExports), which the report counts as referenced.
//
// Mutates: report the unused phase's outcome is recorded here
func runUnusedPhase(
	invocation *cohereInvocation,
	callerContext context.Context,
	report *pipelineReport,
	graph *program.Graph,
	projectFiles []*ast.SourceFile,
	runUnused bool,
	runTypes bool,
	deep bool,
	all bool,
	referencedExports map[string]map[string]bool,
) error {
	if !runUnused {
		// The dash is escaped, not changed: documentation/contract/Contract.md fixes this detail's spelling for both
		// languages.
		report.record(phaseUnused, outcomeSkipped, 0, "not requested \u2014 this is a report, ask for it with --unused")
	} else {
		unusedStart := time.Now()

		// The honest statement about what the findings are worth. The reference analysis is keyed on
		// symbol identity, so unresolved symbols read as "nothing references this" and a broken build
		// produces a longer report rather than an error. Saying so beside the findings is the whole
		// difference between a report a reader can calibrate and one that quietly misleads.
		//
		// It is a warning rather than a refusal because the reachability half needs no types at all
		// and is fully trustworthy either way, so refusing to run would withhold good findings over a
		// caveat that only applies to the other half.
		if !runTypes {
			fmt.Fprintf(invocation.streams.output,
				"\nunused: types did not run, so the reference half of this report is UNRELIABLE: "+
					"unresolved symbols look exactly like unreferenced ones. The unreachable half "+
					"below needs no types and is unaffected.\n",
			)
		}

		unusedResult, runError := unused_exports.Run(callerContext, graph, projectFiles, deep, referencedExports)
		if runError != nil {
			return fmt.Errorf("running the unused report: %w", runError)
		}
		unusedDuration := time.Since(unusedStart)

		if writeError := unused_exports.Write(invocation.streams.output, unusedResult, all); writeError != nil {
			return writeError
		}

		// Deliberately not added to `findings`. The exit code is the gate's verdict, and this phase
		// is not part of the gate: an export held for an external consumer is unused and correct, so
		// failing a build over it would make the report something people route around rather than
		// read.
		report.record(phaseUnused, outcomeRan, unusedDuration, "")
	}
	return nil
}
