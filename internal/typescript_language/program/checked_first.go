package program

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/microsoft/TypeScript/tsc/shim/compiler"
)

// checkedFirst has a file type-checked on the checker whose answers rules are about to read, before any of them asks.
//
// TypeScript works out a call's types from the call around it. Asked first about an inner call, it settles that one
// alone, which can choose another overload, and it keeps the answer for whoever asks later. So a rule could be told
// `any` of a value the project's check has a type for, or a type where the check has `any`, by whether a check had
// come first: none had under `--lint`, where the file's types replayed, or on a checker that took the file from
// another's group (#ff74s5n). The compiler checks a file from the top, so a rule that asks after it reads the check's
// own answers.
//
// The check is for that checker alone. The run's type errors are the types phase's, captured before any rule ran
// (FusedCheck), and none found here is among them. A file its checker has checked already is not checked again.
type checkedFirst struct {
	callerContext context.Context
	graph         *Graph
	// checked is how many times a file was handed to a checker that may not have checked it.
	checked atomic.Int64

	// doubted is each file whose errors the run replayed as none and whose check here had one (settle).
	mutex   sync.Mutex
	doubted map[*ast.SourceFile]bool
}

func newCheckedFirst(callerContext context.Context, graph *Graph) *checkedFirst {
	return &checkedFirst{callerContext: callerContext, graph: graph, doubted: map[*ast.SourceFile]bool{}}
}

// CheckFirst checks sourceFile on typeChecker, which the caller holds, before it asks rules about the file outside a
// walk, as a walk does (checkedFirst).
func (graph *Graph) CheckFirst(
	callerContext context.Context,
	typeChecker *checker.Checker,
	sourceFile *ast.SourceFile,
) {
	newCheckedFirst(callerContext, graph).before(typeChecker, sourceFile)
}

// before checks sourceFile on typeChecker, which the caller holds, and says whether the checker gave up on a type for
// the first time as it did (givenUpCodes). It says so once, here, where no rule is asking, and answers `any` with no
// word after, so whoever called stops the rules that would read it.
func (first *checkedFirst) before(typeChecker *checker.Checker, sourceFile *ast.SourceFile) (hasGivenUp bool) {
	// A declaration file writes every type out, so there is no call in it to settle.
	if first == nil || sourceFile.IsDeclarationFile {
		return false
	}
	isReplayed := first.graph.replaysAsClean(sourceFile)
	if first.graph.groundOf(sourceFile) != groundChecked || first.ownerOf(sourceFile) != typeChecker {
		first.checked.Add(1)
	}
	raised := first.graph.raisedErrorsOf(typeChecker)
	raised.read(sourceFile)
	givenUpBefore := raised.givenUp
	errors := typeChecker.GetDiagnostics(first.callerContext, sourceFile)
	raised.read(sourceFile)
	if isReplayed && len(errors) > 0 && len(first.reported(typeChecker, sourceFile)) > 0 {
		first.mutex.Lock()
		first.doubted[sourceFile] = true
		first.mutex.Unlock()
	}
	return raised.givenUp > givenUpBefore && !isUnheard(first.graph, sourceFile)
}

// reported is the errors of sourceFile the types phase would report from typeChecker, less those the file expects.
func (first *checkedFirst) reported(typeChecker *checker.Checker, sourceFile *ast.SourceFile) []*ast.Diagnostic {
	return compiler.FilterAndSortDiagnostics(compiler.ProgramGetSemanticDiagnosticsWithChecker(
		first.graph.Program, first.callerContext, typeChecker, sourceFile))
}

func (first *checkedFirst) ownerOf(sourceFile *ast.SourceFile) *checker.Checker {
	owner, release := first.graph.Program.GetTypeCheckerForFile(first.callerContext, sourceFile)
	release()
	return owner
}

// settle is each doubted file that has a type error the run said it hasn't, as a crash of cohere's, once the walk is
// over. A doubt alone proves nothing: a rule's question about another file can raise an error in this one before its
// check (#hd4yar8), and whether a checker reaches the end of a type rests on what it saw before. So the project is
// checked again, in order, on a checker nobody has asked anything, as tsc does on one thread. What that finds is an
// error the saved types were hiding, so they are thrown away with it, and the next run checks every file.
func (first *checkedFirst) settle() ([]FileCrash, error) {
	if len(first.doubted) == 0 {
		return nil, nil
	}
	single, singleError := onOneChecker(first.callerContext, first.graph.Program, first.graph.Configuration)
	if singleError != nil {
		return nil, fmt.Errorf("a file's saved types and a check of it disagree, and the project can't be checked "+
			"in order to settle it: %w", singleError)
	}
	var crashes []FileCrash
	for _, sourceFile := range single.GetSourceFiles() {
		errors := single.GetSemanticDiagnostics(first.callerContext, sourceFile)
		if len(errors) == 0 || !first.doubted[sourceFile] {
			continue
		}
		crashes = append(crashes, FileCrash{
			FileName: sourceFile.FileName().AsString(),
			Cause:    fmt.Errorf("TS%d: %s", errors[0].Code(), errors[0].String()),
			IsHidden: true,
		})
	}
	if len(crashes) > 0 {
		first.graph.typesReplayed.discard()
	}
	return crashes, nil
}
