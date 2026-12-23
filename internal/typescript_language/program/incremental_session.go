package program

import (
	"context"
	"os"
	"path/filepath"
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/incremental"
	"github.com/system-inc/cohere/internal/cache_directory"
)

// IncrementalSession is one warm-capable pass over a graph: check, then persist what the next
// run needs to know which files it can skip.
//
// It exists as a type rather than as two methods on Graph because of the single most expensive
// thing to get wrong here. The build info must be emitted from the incremental program that
// performed the checking, that one and not another. That program's snapshot records which files it
// checked, and the emit writes those records; a build info emitted from a freshly-wrapped program
// has an empty snapshot, so it marks every file as "unchanged but never checked", which on load
// means "check it".
//
// Measured, because the difference does not look like anything from the call site:
//
//	emitted from a fresh wrapper     warm semantic pass 712ms, nothing skipped
//	emitted from the checker         warm semantic pass   4ms
//
// The first version of this file had two independent methods and produced the 712ms. It was
// correct, it was slower than not caching at all, and every test passed. Holding the program
// across both calls is what makes the type worth its weight.
//
// The risk, stated where the code is rather than in a task nobody will read: a cache that
// fails to invalidate reports zero findings forever, and that is indistinguishable from a
// clean tree on every measurement except a planted violation. "Cold equals warm" does not test
// it, because a permanently-stale cache passes that too. The test that matters is
// warm-after-a-change, in incremental_test.go.
type IncrementalSession struct {
	graph   *Graph
	program *incremental.Program
	// buildInformationFile is where the build info is read from and written to, in cohere's cache directory. Never the
	// config's own build-info path, which is in the project: beside the tsconfig, or under its outDir.
	buildInformationFile string
}

// Diagnostics returns the same findings AllDiagnostics returns, re-checking only the files
// whose contents changed since the last Write.
//
// The skip is not a replay of stored diagnostics. The build info stores content hashes; on
// load, upstream seeds a "no diagnostics" entry for every file whose hash still matches, and
// the checker visits only the files missing from that map.
//
// The program is still built either way. A build info can skip checking the graph, never
// constructing it, so the caller has already paid the graph phase before calling this.
func (session *IncrementalSession) Diagnostics(callerContext context.Context) []*ast.Diagnostic {
	return session.DiagnosticParts(callerContext).All()
}

// DiagnosticParts is Diagnostics with its parts kept apart. See TypeDiagnosticParts.
func (session *IncrementalSession) DiagnosticParts(callerContext context.Context) TypeDiagnosticParts {
	// Syntactic first, and bail on failure, for the same reason AllDiagnostics does: a file
	// that does not parse produces cascading nonsense from the later phases.
	session.graph.requireUnaskedCheckers()
	syntactic := session.graph.Program.GetSyntacticDiagnostics(callerContext, nil)
	if len(syntactic) > 0 {
		return TypeDiagnosticParts{
			Syntactic: syntactic,
			Global:    session.graph.Program.GetGlobalDiagnostics(callerContext),
		}
	}
	parts := TypeDiagnosticParts{
		Bind:     session.graph.Program.GetBindDiagnostics(callerContext, nil),
		Semantic: session.program.GetSemanticDiagnostics(callerContext, nil),
	}
	// Read after the check, where tsc reads none for an incremental program: working out an edited file's signature
	// can be the first thing to resolve a type, and the error it raises then belongs to no file and is not raised
	// again when the file is checked. Left out, a real error would go missing on a warm run.
	for _, diagnostic := range session.graph.Program.GetGlobalDiagnostics(callerContext) {
		if !slices.ContainsFunc(parts.Semantic, func(told *ast.Diagnostic) bool {
			return told.File() == nil && ast.EqualDiagnostics(told, diagnostic)
		}) {
			parts.Global = append(parts.Global, diagnostic)
		}
	}
	return parts
}

// Write persists what the next run needs to tell changed files from unchanged ones.
//
// It costs about 146ms on ahra warm, and the cost is CPU rather than disk. Measured by
// instrumenting inside upstream's emitBuildInfo:
//
//	snapshotToBuildInfo   104ms   walking the snapshot
//	json.Marshal            9ms   3.5 MB of JSON
//	the write itself       0.4ms
//
// Writing 3.5 MB on this machine is 0.5ms, ten trials. So "the cache rewrites an unchanged file
// every run" is true and is not worth fixing: skipping the write when the bytes match was built,
// measured, and reverted, because reading the old file to compare costs more than the write it
// avoids (blocked A/B, six runs each: 362ms median unchanged against 371ms with the skip).
//
// Upstream's own already-up-to-date check cannot fire for us and that is not a bug to fix here:
// buildInfoEmitPending is initialized true for any incremental config with no in-memory
// predecessor (programtosnapshot.go:69) and set true again unconditionally after semantic
// diagnostics (program.go:319). Both are correct for the watch process it was written for. cohere
// is one-shot, so a fresh snapshot every run means the flag is structurally always true.
//
// The remaining cost lives in rebuilding state a resident process would still hold -- the 204ms
// parse in NewIncrementalSession and the 104ms snapshot walk here are the same expense paid at
// both ends. Neither is reachable without deciding whether cohere stays one-shot. See #hfv0ae3.
//
// Call it after Diagnostics, on the same session. Calling it before, or on a different
// session, produces a build info that records nothing as checked and a warm run that skips
// nothing, which costs more than not caching at all.
//
// It writes the build info and nothing else, and only into the cache directory: no JavaScript or
// declarations whatever the config says of noEmit, and nothing at the config's own build-info path. A
// checker that wrote into the tree it judges would dirty the checkout and fail any build that traces its
// writes. See incremental.EmitBuildInformation.
//
// Returns any diagnostics from the write itself. A failed write must not pass silently: the
// next run would be cold while this one reported success, and the symptom is a saving that
// never appears rather than an error anyone can see.
func (session *IncrementalSession) Write(callerContext context.Context) []*ast.Diagnostic {
	result := incremental.EmitBuildInformation(callerContext, session.program, session.writeBuildInformation)
	if result == nil {
		return nil
	}
	return result.Diagnostics
}

// writeBuildInformation puts text at the session's build-info file, through a temporary renamed into place, so a run
// stopped part way leaves the last whole build info or none, never a file cut short. A process killed between the
// two leaves its temporary, named for the build info with a suffix, in the cache folder; nothing reads one, so it
// costs only space, and deleting the cache folder takes it with the rest.
func (session *IncrementalSession) writeBuildInformation(text string) error {
	directory := filepath.Dir(session.buildInformationFile)
	if createDirectoryError := cache_directory.Make(directory); createDirectoryError != nil {
		return createDirectoryError
	}
	temporary, temporaryFileError := os.CreateTemp(directory, filepath.Base(session.buildInformationFile)+".*")
	if temporaryFileError != nil {
		return temporaryFileError
	}
	// A temporary is never read as the build info, so removing one on a failure below is tidying, and a removal
	// that fails leaves only space behind and the failure that matters already in hand.
	if _, writeError := temporary.WriteString(text); writeError != nil {
		// Ignored: the write's error is the one to report.
		temporary.Close()
		// Ignored: a temporary is never read, as above.
		os.Remove(temporary.Name())
		return writeError
	}
	if closeError := temporary.Close(); closeError != nil {
		// Ignored: a temporary is never read, as above.
		os.Remove(temporary.Name())
		return closeError
	}
	if renameError := os.Rename(temporary.Name(), session.buildInformationFile); renameError != nil {
		// Ignored: a temporary is never read, as above.
		os.Remove(temporary.Name())
		return renameError
	}
	return nil
}
