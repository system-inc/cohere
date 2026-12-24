package program

import (
	"context"
	"sync/atomic"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
)

// unheardFiles is the files whose type errors the project asks not to hear, by `@ts-nocheck` or by leaving its
// JavaScript unchecked (isUnheard), for what they do to the files that import them.
//
// The compiler checks none of them, so a type in one that the checker gives up on is given up on for whoever asks
// first. Where that was a rule judging a file that imports it, the rule was stopped on a file tsc passes, for a type in
// code its author may not have written. So before any rule asks a checker anything, the checker is asked for these
// too, and the run names the file the type is in (#yt7tswg).
//
// Such a file is often generated and large, so one checker checks it and the rest wait to hear whether it gave up on a
// type there. Only where it did does each check it for itself.
type unheardFiles struct {
	graph *Graph
	files []unheardFile
}

// unheardFile is one such file.
type unheardFile struct {
	sourceFile *ast.SourceFile
	// claimed is set by the worker that checks it for the rest, and over is closed once that check is, from when
	// isWhole says whether it gave up on nothing.
	claimed atomic.Bool
	over    chan struct{}
	isWhole bool
}

// unheardFilesOf is graph's, made on the first walk that reads types. Under `noCheck` it is empty: every file is one
// then, and no rule is stopped in any.
//
// Mutates: graph keeps them for its later walks
func unheardFilesOf(graph *Graph) *unheardFiles {
	if graph.unheard != nil {
		return graph.unheard
	}
	graph.unheard = &unheardFiles{graph: graph}
	if graph.Program.Options().NoCheck.IsTrue() {
		return graph.unheard
	}
	for _, sourceFile := range graph.Program.GetSourceFiles() {
		// What an earlier run answered in full is replayed, and what the compiler checks and doesn't say is among the
		// expected errors.
		if !isUnheard(graph, sourceFile) || !graph.Program.SkipTypeChecking(sourceFile, false) ||
			graph.Program.IsSourceFromProjectReference(sourceFile.PathKey()) || graph.FusedCheck.replays(sourceFile) {
			continue
		}
		graph.unheard.files = append(graph.unheard.files,
			unheardFile{sourceFile: sourceFile, over: make(chan struct{})})
	}
	return graph.unheard
}

// within is the files a walk of walked needs told, by their place: every one where the walk checks, and otherwise, as
// in an editor's save, those that walked reach by an import and those that are no module, which any file may use.
func (unheard *unheardFiles) within(walked []*ast.SourceFile) ([]int, error) {
	if len(unheard.files) == 0 {
		return nil, nil
	}
	var reach map[string]bool
	if unheard.graph.FusedCheck == nil {
		names := make([]string, 0, len(walked))
		for _, sourceFile := range walked {
			names = append(names, sourceFile.FileName().AsString())
		}
		reached, reachError := unheard.graph.ImportReach(names)
		if reachError != nil {
			return nil, reachError
		}
		reach = reached
	}
	var indices []int
	for index := range unheard.files {
		sourceFile := unheard.files[index].sourceFile
		if reach == nil || reach[sourceFile.FileName().AsString()] || !ast.IsExternalModule(sourceFile) {
			indices = append(indices, index)
		}
	}
	return indices, nil
}

// tell has a checker the caller holds check each of the files at indices no other has, and then each that a checker
// gave up on a type in. It waits only for a checker that is checking one, and that one waits for nothing.
func (unheard *unheardFiles) tell(callerContext context.Context, typeChecker *checker.Checker, indices []int) {
	givenUp := func() int { return len(givenUpOf(checker.DiagnosticsOfChecker(typeChecker))) }
	for _, index := range indices {
		file := &unheard.files[index]
		if !file.claimed.CompareAndSwap(false, true) {
			continue
		}
		typeChecker.GetDiagnostics(callerContext, file.sourceFile)
		// One that gave up on a type before may have been answered here with no word.
		file.isWhole = givenUp() == 0
		close(file.over)
	}
	for _, index := range indices {
		file := &unheard.files[index]
		<-file.over
		if !file.isWhole {
			typeChecker.GetDiagnostics(callerContext, file.sourceFile)
		}
	}
}
