package driver

import (
	"fmt"
	"path/filepath"
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// FixRoundLimit is how many rounds of a run that writes may land a fix before it stops and names what is still
// changing. A rule that needs types is asked once a round, over a program built from what the round before wrote, so a
// chain of fixes that each uncover the next takes a round each: nine is the longest measured (#hy3sfzk). Past the
// limit two rules are undoing each other, or a chain is longer than any seen, and either is worth a name.
const FixRoundLimit = 16

// settleFixes goes over the project until a round lands no fix, and joins what the rounds did (#etfvdq9).
//
// One round isn't enough because a rule that needs types is asked only of a program, and no program holds what a fix
// just wrote. What such a rule would say of it, where one fix uncovers another or two rules wanted the same lines, used
// to wait for the next `--fix`, so a person who fixed everything and pushed met a red gate.
//
// What a fix uncovers is nearly always in the file it changed, so a round after one that landed a fix walks only the
// files that one wrote. Once such a round lands nothing, the whole scope is walked again, for what a fix uncovered in a
// file it didn't touch, and only a whole round that lands nothing is the end. On a project of 2,660 files with a chain
// of six, walking everything each time was 15 of the 27 seconds the rounds added.
//
// apply is one round over a program, walked first, and again is the program after it: over the files the round wrote,
// and landed for whether a fix was among them. The guard has built and checked that program already where its fixes all
// landed. The walk of the last round is the lint phase's to reuse. A run that writes nothing has one round, since there
// is no program over text it never wrote.
//
// A round that only formats is the last: the printer changes no type, and the rules that need none were asked about
// what it printed.
func settleFixes(
	walked fixedProgram,
	write bool,
	apply func(over fixedProgram, round int) (fixOutcome, error),
	again func(over fixedProgram, written int, landed bool) (fixedProgram, error),
) (fixOutcome, fixedProgram, error) {
	var joined fixOutcome
	over := walked
	landings := 0
	for round := 1; ; round++ {
		done, applyError := apply(over, round)
		if applyError != nil {
			return joined, over, applyError
		}
		joined = joined.then(done, over.justWritten)
		landed := slices.ContainsFunc(done.results, landedAFix)
		if !write || !landed && over.justWritten == nil {
			return joined, over, nil
		}
		if landed {
			landings++
		}
		if landings == FixRoundLimit && landed {
			joined.unsettled = edit.Summarize(done.results).ChangedFiles
			return joined, over, nil
		}
		next, againError := again(over, joined.writtenLast, landed)
		if againError != nil {
			return joined, over, fmt.Errorf("rebuilding the type graph for round %d: %w", round+1, againError)
		}
		// A program nobody has checked is walked whole, since its walk is what checks it (fuseTypeCheck).
		if landed && next.guard.stands() {
			next.justWritten = filesWritten(next.files, done.results)
		}
		over = next
	}
}

// filesWritten is each of files that results changed, or nil when they changed none of them. A file with several names
// is among them under the one its result has, which is all a round needs to fix it under each (typeGuard.linkNames).
func filesWritten(files []*ast.SourceFile, results []edit.FileResult) []*ast.SourceFile {
	written := map[string]bool{}
	for _, result := range results {
		if result.Changed {
			written[result.FileName] = true
		}
	}
	var among []*ast.SourceFile
	for _, sourceFile := range files {
		if written[filepath.Clean(sourceFile.FileName().AsString())] {
			among = append(among, sourceFile)
		}
	}
	return among
}

// landedAFix is whether a rule's fix is in what result wrote.
func landedAFix(result edit.FileResult) bool {
	return result.Changed && len(result.Applied) > 0
}

// fuseTypeCheck has graph's walk type-check the files each worker's checkers report before any rule of its runs, so
// what a rule asks a checker can never reach the verdict (program.FusedCheck).
//
// Mutates: graph its walk makes the check
func fuseTypeCheck(invocation *cohereInvocation, graph *program.Graph) {
	var reuse *program.TypeDiagnosticsReuse
	if caches := invocation.baseCaches(); caches != nil {
		reuse = caches.types
	}
	graph.FusedCheck = program.NewFusedCheckReusing(graph, reuse)
}
