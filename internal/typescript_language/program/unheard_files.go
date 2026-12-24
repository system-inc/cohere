package program

import (
	"context"
	"fmt"
	"path"
	"sync"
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
// Such a file is often generated and large, so it is checked only where a file the project does hear of can see it,
// since no rule is stopped in any other. One checker checks it and the rest wait to hear whether it gave up on a type
// there. Only where it did does each check it for itself.
type unheardFiles struct {
	graph *Graph
	files []unheardFile
	// check has a checker work out one file's types.
	check func(callerContext context.Context, typeChecker *checker.Checker, sourceFile *ast.SourceFile)
	// mutex guards each file's crash, since every checker may check one that a checker gave up in.
	mutex sync.Mutex
}

// unheardFile is one such file.
type unheardFile struct {
	sourceFile *ast.SourceFile
	// claimed is set by the worker that checks it for the rest, and over is closed once that check is, from when
	// hasGivenUp says whether it gave up on a type, and isWorkedOut whether it went through and gave up on none.
	claimed     atomic.Bool
	over        chan struct{}
	hasGivenUp  bool
	isWorkedOut bool
	// crash is the first panic a checker raised on it, nil for none, written under unheardFiles' mutex.
	crash error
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
	graph.unheard.check = graph.unheard.workOut
	if graph.Program.Options().NoCheck.IsTrue() {
		return graph.unheard
	}
	for _, sourceFile := range graph.Program.GetSourceFiles() {
		// What the compiler checks and doesn't say is among the expected errors. A file an earlier run worked out holds
		// nothing to tell. One that run only had no error for may hold something, since the compiler skips it.
		if !isUnheard(graph, sourceFile) || !graph.Program.SkipTypeChecking(sourceFile, false) ||
			graph.Program.IsSourceFromProjectReference(sourceFile.PathKey()) ||
			graph.FusedCheck.isWorkedOut(sourceFile) {
			continue
		}
		graph.unheard.files = append(graph.unheard.files,
			unheardFile{sourceFile: sourceFile, over: make(chan struct{})})
	}
	return graph.unheard
}

// within is the files a walk of walked needs told, by their place: those that a file the project hears of can see
// (Graph.seenByHeard). Where the walk checks, a rule may read the whole project, so any file of the project's counts.
// Where it doesn't, as in an editor's save, only those of walked do.
func (unheard *unheardFiles) within(walked []*ast.SourceFile) ([]int, error) {
	if len(unheard.files) == 0 {
		return nil, nil
	}
	asking := walked
	if unheard.graph.FusedCheck != nil {
		asking = unheard.graph.ProjectFiles()
	}
	isSeen, seenError := unheard.graph.seenByHeard(asking)
	if seenError != nil {
		return nil, seenError
	}
	var indices []int
	for index := range unheard.files {
		if isSeen(unheard.files[index].sourceFile) {
			indices = append(indices, index)
		}
	}
	return indices, nil
}

// searchFor is the search for what a walk of walked needs told, not begun.
func (unheard *unheardFiles) searchFor(walked []*ast.SourceFile) *unheardSearch {
	return &unheardSearch{files: unheard, walked: walked}
}

// tell has a checker the caller holds check each of the files at indices no other has, and then each that a checker
// gave up on a type in. It waits only for a checker that is checking one, and that one waits for nothing.
//
// The compiler never checks such a file, so this is the first look anybody takes at it. A checker that panics on one
// doesn't end the process. No other is sent to it, and the walk names the file as crashed, so the run fails (crashed).
func (unheard *unheardFiles) tell(callerContext context.Context, typeChecker *checker.Checker, indices []int) {
	raised := unheard.graph.raisedErrorsOf(typeChecker)
	for _, index := range indices {
		file := &unheard.files[index]
		if !file.claimed.CompareAndSwap(false, true) {
			continue
		}
		isThrough := unheard.checkSafely(callerContext, typeChecker, file)
		// One that gave up on a type before may have been answered here with no word.
		raised.read(file.sourceFile)
		file.hasGivenUp = isThrough && raised.givenUp > 0
		file.isWorkedOut = isThrough && !file.hasGivenUp
		close(file.over)
	}
	for _, index := range indices {
		file := &unheard.files[index]
		<-file.over
		if file.hasGivenUp {
			unheard.checkSafely(callerContext, typeChecker, file)
		}
	}
}

// checkSafely is check, and whether it went through without a panic, which it keeps.
//
// Mutates: file it keeps the first panic
func (unheard *unheardFiles) checkSafely(
	callerContext context.Context,
	typeChecker *checker.Checker,
	file *unheardFile,
) (isThrough bool) {
	defer func() {
		if recovered := recover(); recovered != nil {
			isThrough = false
			unheard.mutex.Lock()
			defer unheard.mutex.Unlock()
			if file.crash == nil {
				file.crash = fmt.Errorf("%v", recovered)
			}
		}
	}()
	unheard.check(callerContext, typeChecker, file.sourceFile)
	return true
}

// crashed is each file a checker panicked on, in the program's order. Every walk of the graph says them, since each
// asks the checker that panicked.
func (unheard *unheardFiles) crashed() []FileCrash {
	if unheard == nil {
		return nil
	}
	unheard.mutex.Lock()
	defer unheard.mutex.Unlock()
	var crashes []FileCrash
	for index := range unheard.files {
		if file := &unheard.files[index]; file.crash != nil {
			crashes = append(crashes, FileCrash{
				FileName: file.sourceFile.FileName().AsString(), Cause: file.crash, InChecker: true,
			})
		}
	}
	return crashes
}

// workOut has typeChecker work out the types of sourceFile, which raises its errors and reports none.
func (unheard *unheardFiles) workOut(
	callerContext context.Context,
	typeChecker *checker.Checker,
	sourceFile *ast.SourceFile,
) {
	if path.Base(sourceFile.FileName().AsString()) == unheard.graph.CheckerCrashesOn {
		// Invariant: only a test names a file here, to see what a run says of a checker's own panic.
		panic("a checker crash a test asked for")
	}
	typeChecker.GetDiagnostics(callerContext, sourceFile)
}

// noteWorkedOut says of each of entries, by file name, that its file was worked out in a walk of this graph, where it
// was. Asked once the walk is over, or with none made.
//
// Mutates: entries those of files worked out here say so
func (unheard *unheardFiles) noteWorkedOut(entries map[string]TypesEntry) {
	if unheard == nil {
		return
	}
	for index := range unheard.files {
		name := unheard.files[index].sourceFile.FileName().AsString()
		if entry, isKept := entries[name]; isKept && unheard.files[index].isWorkedOut {
			entry.IsWorkedOut = true
			entries[name] = entry
		}
	}
}
