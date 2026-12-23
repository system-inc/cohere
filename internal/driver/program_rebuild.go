package driver

import (
	"fmt"
	"time"

	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// programRebuild is how a run makes its program again once its files changed.
type programRebuild struct {
	invocation *cohereInvocation
	// build is the project's program with overlay's texts in place of the disk's.
	build func(overlay map[string]string) (*program.Graph, time.Duration, error)
	// everything is whether the whole project is in scope.
	everything bool
	// guardOf is the guard of the fixes over a program.
	guardOf func(graph *program.Graph) *typeGuard
}

// after is the program over what was written since over was read: the one over's guard checked when that is what the
// disk holds, or one built now. writtenSince is how many files were written that the guard never judged, and changed
// how many were written in all, for the reader. landed is whether a fix was among them (standOn).
//
// The program before is retired, so its check, of text just replaced, records nothing, and let go before another is
// built, so the two are never in memory together.
func (rebuild programRebuild) after(
	over fixedProgram,
	writtenSince int,
	changed int,
	landed bool,
) (fixedProgram, error) {
	over.graph.Retire()
	letGoOf(rebuild.invocation, over.graph, "walked")
	graph, took, buildError := over.guard.graphOr(writtenSince, rebuild.build)
	if buildError != nil {
		return fixedProgram{}, buildError
	}
	carryCaches(rebuild.invocation.baseCaches(), over.graph, graph)
	// The scope survives the rebuild. Taking every project file here turned a run scoped to one named path, or to what
	// changed, into a whole-tree run the moment a fixer landed: the graph line said `1 in scope` and the types and lint
	// lines then reported every file in the program, with nothing saying the scope had been dropped.
	files, lost := rescopeAfterRebuild(graph.ProjectFiles(), over.files, rebuild.everything)
	for _, fileName := range lost {
		fmt.Fprintf(
			accountOutput(rebuild.invocation, rebuild.invocation.streams.errors),
			"note: %s was in scope and is not in the rebuilt program, so it is not checked\n",
			fileName,
		)
	}
	showWarning(rebuild.invocation)
	// The notes are --verbose's, so the footer says the gap they name.
	if len(lost) > 0 && rebuild.invocation.summary.Gaps.Unread == "" {
		rebuild.invocation.summary.Gaps.Unread = fmt.Sprintf(
			"%d file%s in scope not in the rebuilt program",
			len(lost),
			plural(len(lost)),
		)
	}
	fmt.Fprintf(accountOutput(rebuild.invocation, rebuild.invocation.streams.output), "graph rebuilt in %s: %s\n",
		round(took), rebuiltFor(changed))
	guard := rebuild.guardOf(graph)
	guard.standOn(over.guard, landed)
	return fixedProgram{graph: graph, files: files, guard: guard}, nil
}

// next is the program for the round after over's, which wrote written files, a fix among them or not: over's own when
// nothing was written and nothing let go of it, and after's otherwise.
func (rebuild programRebuild) next(over fixedProgram, written int, landed bool) (fixedProgram, error) {
	if written == 0 && !over.graph.IsLetGo() {
		guard := rebuild.guardOf(over.graph)
		guard.standOn(over.guard, landed)
		return fixedProgram{graph: over.graph, files: over.files, guard: guard}, nil
	}
	return rebuild.after(over, 0, written, landed)
}
