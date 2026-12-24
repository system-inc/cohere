package program

import (
	"context"
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// GaveUp is whether any checker of the graph has given up on a question (givenUpCodes), the type check's or a rule's.
//
// A checker raises the error once, for whoever asked first, and keeps the answer it made up: every later question about
// the type is answered by it with no word. So a file checked or judged after another is clean of an error it would have
// had alone, and that answer is true only beside the file that was told. No cache holds it: each file is kept under a
// key of its own, and mending the one that was told moves no other's (#yt7tswg).
//
// It asks the checkers nothing, so it can be asked at any time. Made of every checker the program has, it is asked once
// a walk or a check is over.
func (graph *Graph) GaveUp(callerContext context.Context) bool {
	return len(graph.givenUpErrors(callerContext)) > 0
}

// CheckerCrashedOn is the first file a checker of the graph panicked on ahead of the rules (FileCrash.InChecker), and
// empty when none did.
func (graph *Graph) CheckerCrashedOn() string {
	if crashes := graph.unheard.crashed(); len(crashes) > 0 {
		return crashes[0].FileName
	}
	return ""
}

// keepsNothing is whether some answer of a checker's can't be trusted, so no error or finding is kept for the next run:
// one gave up on a question, for the reason GaveUp gives, or panicked.
func (graph *Graph) keepsNothing(callerContext context.Context) bool {
	return graph.CheckerCrashedOn() != "" || graph.GaveUp(callerContext)
}

// GaveUpIn is the files a checker gave up on a question in, by name and sorted: where the error of each one is, which
// for a rule's question about a type of its own choosing is the file the rule was judging.
func (graph *Graph) GaveUpIn(callerContext context.Context) []string {
	var names []string
	for _, diagnostic := range graph.givenUpErrors(callerContext) {
		if diagnostic.File() != nil {
			names = append(names, diagnostic.File().FileName().AsString())
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// givenUpErrors is every error a checker of the graph raised as it gave up on a question, one of a `@ts-expect-error`
// among them, since the checker keeps the answer it made up all the same.
func (graph *Graph) givenUpErrors(callerContext context.Context) []*ast.Diagnostic {
	var errors []*ast.Diagnostic
	seen := map[*checker.Checker]bool{}
	for _, sourceFile := range graph.Program.GetSourceFiles() {
		owner, release := graph.Program.GetTypeCheckerForFile(callerContext, sourceFile)
		release()
		if !seen[owner] {
			seen[owner] = true
			errors = append(errors, givenUpOf(checker.DiagnosticsOfChecker(owner))...)
		}
	}
	return errors
}

// rememberTypesThatRanOut is a walk's crashes with each rule an earlier walk of the graph ended when its types ran out,
// and keeps this walk's for the next. The checker is silent the second time, so a later walk judges by the answer it
// made up and would read as whole: one after a round of fixes that landed nothing, or lint's own where the fix phase
// walked first. Walks of a graph run one after another, so nothing guards it.
func (graph *Graph) rememberTypesThatRanOut(crashes []RuleCrash) []RuleCrash {
	named := crashes
	for _, earlier := range graph.typesRanOut {
		if !slices.ContainsFunc(crashes, func(crash RuleCrash) bool {
			return crash.RuleName == earlier.RuleName && crash.FileName == earlier.FileName
		}) {
			named = append(named, earlier)
		}
	}
	graph.typesRanOut = slices.DeleteFunc(slices.Clone(named), func(crash RuleCrash) bool {
		return crash.Cause.Error() != rule.ErrorTypesRanOut.Error()
	})
	return named
}
