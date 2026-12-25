package program

import (
	"cmp"
	"context"
	"fmt"
	"time"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/compiler"
)

// checkInOrder makes the graph every later walk is judged on: this one's program over the same trees, on one checker,
// which checks every file in the program's order as tsc does on one thread.
//
// It makes none for a run that checks no types (ReportsTypes) where that check gives up on a type the project should
// hear of. A rule asked on such a checker is answered `any` for the type with no word, so the run would pass and nobody
// be told. There the rule stays stopped. A run that checks types says the error itself. Of one it says nothing of, in a
// file the settings ignore, it names the file (GaveUpIn), as it does on a machine of one core.
func (graph *Graph) checkInOrder(callerContext context.Context) error {
	started := time.Now()
	defer func() { graph.orderedFor += time.Since(started) }()
	graph.isTriedInOrder = true
	single, singleError := onOneChecker(callerContext, graph.Program, graph.Configuration)
	if singleError != nil {
		return fmt.Errorf("a rule was stopped when its types ran out, and the project can't be checked in order to "+
			"ask it again: %w", singleError)
	}
	ordered := graph.overOneChecker(single)
	expected, expectedError := expectedErrorsOf(ordered)
	if expectedError != nil {
		return expectedError
	}
	isAnsweredFor := graph.unreportedTypeErrorFiles()
	for _, sourceFile := range single.GetSourceFiles() {
		expected.during(callerContext, checkPass{sourceFile, sourceFile}, func() {
			ordered.FusedCheck.checkFile(callerContext, ordered, sourceFile, sourceFile)
		})
		if !isAnsweredFor[sourceFile] {
			continue
		}
		for _, diagnostic := range ordered.FusedCheck.checked[sourceFile] {
			if givenUpCodes[diagnostic.Code()] {
				return nil
			}
		}
	}
	graph.inOrder = ordered
	return nil
}

// unreportedTypeErrorFiles is each file whose type errors a run that checks types would say, for a run that checks
// none, and nothing for one that does.
func (graph *Graph) unreportedTypeErrorFiles() map[*ast.SourceFile]bool {
	files := map[*ast.SourceFile]bool{}
	if graph.ReportsTypes {
		return files
	}
	for _, sourceFile := range graph.CheckedFiles() {
		if graph.LintConfiguration != nil {
			if resolved := graph.LintConfiguration.Resolve(sourceFile.FileName().AsString()); resolved.Ignored &&
				!resolved.TypesOnly {
				continue
			}
		}
		files[sourceFile] = true
	}
	return files
}

// overOneChecker is the graph as Build made it, over single, a program of the same trees with one checker.
func (graph *Graph) overOneChecker(single *compiler.Program) *Graph {
	return &Graph{
		Program:               single,
		Configuration:         graph.Configuration,
		ConfigurationFileName: graph.ConfigurationFileName,
		Anchor:                graph.Anchor,
		namedRoots:            graph.namedRoots,
		emptyProject:          graph.emptyProject,
		projectFiles:          graph.projectFiles,
		importedFiles:         graph.importedFiles,
		YieldedFiles:          graph.YieldedFiles,
		contentPack:           graph.contentPack,
		readIdentities:        graph.readIdentities,
		byteOrderMarks:        graph.byteOrderMarks,
		overlaidMarks:         graph.overlaidMarks,
		configurationReads:    graph.configurationReads,
		CheckerCrashesOn:      graph.CheckerCrashesOn,
		FusedCheck:            NewFusedCheck(),
		isInOrder:             true,
	}
}

// judgeAs hands the graph what lint walks from under, which a caller may change between two walks. It keeps nothing for
// the next run: no findings cache, no kept parts and no fingerprints.
func (graph *Graph) judgeAs(from *Graph) {
	graph.LintConfiguration = from.LintConfiguration
	graph.RuleOptions = from.RuleOptions
	graph.NestedRuleOptions = from.NestedRuleOptions
	graph.RegisteredRuleNames = from.RegisteredRuleNames
	graph.RegisteredGuards = from.RegisteredGuards
	graph.RuleAliases = from.RuleAliases
	graph.CollectTimings = from.CollectTimings
	graph.DirectiveVerdictsElsewhere = from.DirectiveVerdictsElsewhere
	graph.Readiness = from.Readiness
	graph.Shapes = from.Shapes
	// What it answers was read once from the same files, so the answer is shared and not read again.
	graph.RuleSettingsFrom = cmp.Or(from.RuleSettingsFrom, from)
}
