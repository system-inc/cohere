package program

import (
	"context"
	"slices"
	"sync/atomic"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/microsoft/TypeScript/tsc/shim/compiler"
)

// expectedErrors is the files of a program that expect an error, by `@ts-expect-error` or `@ts-ignore`, and in a walk
// that checks, its JavaScript, most of whose errors the compiler finds and doesn't say. In a project with no type error
// only such a file can hold a type the check gives up on.
//
// The checker that gave up on it says so once and answers with no word after. Every other checker would be giving up on
// the type for the first time when a rule asks: about the file, taken from another worker or read whole, or about one
// that imports it. That rule would be stopped for an error the project has answered for, and by which checker a file
// happened to fall to. So before a rule asks a checker anything, the checker checks these files too (#yt7tswg). What
// it finds in another's is reported by the owner, and is only told to it here.
//
// It comes after the checker's own first pass, never before: a file of its own that uses the type expects nothing, and
// has the error, unless a file before it in the program had it.
//
// Only a file whose check gave up need be checked again. Once one is known to have given up on nothing, every other
// checker passes it by, as nearly every file with such a comment is, whose error is an ordinary one. It is kept for
// each walk of the graph, since a file is checked in the first that reaches it.
type expectedErrors struct {
	graph *Graph
	files []expectedErrorFile
}

// expectedErrorFile is one file that expects an error.
type expectedErrorFile struct {
	sourceFile *ast.SourceFile
	// isWhole is whether its own check is over and gave up on nothing.
	isWhole atomic.Bool
	// isChecked is whether its own check is over, for the one worker that makes it.
	isChecked bool
}

// expectedErrorsOf is graph's, made on the first walk that reads types.
//
// Mutates: graph keeps them for its later walks
func expectedErrorsOf(graph *Graph) *expectedErrors {
	if graph.expected != nil {
		return graph.expected
	}
	graph.expected = &expectedErrors{graph: graph}
	for _, sourceFile := range graph.Program.GetSourceFiles() {
		isExpecting := len(sourceFile.CommentDirectives) > 0 ||
			graph.FusedCheck != nil && ast.IsPlainJSFile(sourceFile, graph.Program.Options().CheckJs)
		if !isExpecting || graph.Program.SkipTypeChecking(sourceFile, false) {
			continue
		}
		graph.expected.files = append(graph.expected.files, expectedErrorFile{sourceFile: sourceFile})
	}
	for index := range graph.expected.files {
		// A file the check replays was checked by a run that gave up on nothing, or that run would have kept nothing.
		file := &graph.expected.files[index]
		file.isWhole.Store(graph.FusedCheck.replays(file.sourceFile))
	}
	return graph.expected
}

// passes is what each worker checks first in a walk with no check of its own: the files that expect an error, each by
// the worker that walks on its checker.
func (expected *expectedErrors) passes(reading *fileReading, homeFiles []*ast.SourceFile) [][]checkPass {
	passes := make([][]checkPass, len(homeFiles))
	for index := range expected.files {
		sourceFile := expected.files[index].sourceFile
		if worker, isWalked := reading.readerOf[reading.ownerOf(sourceFile)]; isWalked {
			passes[worker] = append(passes[worker], checkPass{sourceFile, homeFiles[worker]})
		}
	}
	return passes
}

// during runs check, a file's own check on the checker that owns checkerFile, and notes whether it gave up on a type
// there. The checker's lock is taken and released before and after, so check may take it.
func (expected *expectedErrors) during(callerContext context.Context, pass checkPass, check func()) {
	for index := range expected.files {
		file := &expected.files[index]
		if file.sourceFile != pass.sourceFile || file.isChecked {
			continue
		}
		before, _ := expected.givenUp(callerContext, pass)
		check()
		after, isHere := expected.givenUp(callerContext, pass)
		file.isWhole.Store(after == before && !isHere)
		file.isChecked = true
		return
	}
	check()
}

// givenUp is how many errors say that a pass's checker gave up on a type, and whether one of them is in its file, as
// it is where an earlier walk had told the checker of it.
func (expected *expectedErrors) givenUp(callerContext context.Context, pass checkPass) (count int, isHere bool) {
	typeChecker, release := expected.graph.CheckerForFile(callerContext, pass.checkerFile)
	defer release()
	raised := givenUpOf(checker.DiagnosticsOfChecker(typeChecker))
	return len(raised), slices.ContainsFunc(raised, func(diagnostic *ast.Diagnostic) bool {
		return diagnostic.File() == pass.sourceFile
	})
}

// tell has a checker the caller holds, its own first pass over, check each file that expects an error and isn't known
// to be whole. It waits for no other's check, so one that is ahead does at most what they are doing.
func (expected *expectedErrors) tell(callerContext context.Context, typeChecker *checker.Checker) {
	for index := range expected.files {
		file := &expected.files[index]
		if !file.isWhole.Load() {
			compiler.ProgramGetSemanticDiagnosticsWithChecker(expected.graph.Program, callerContext, typeChecker,
				file.sourceFile)
		}
	}
}
