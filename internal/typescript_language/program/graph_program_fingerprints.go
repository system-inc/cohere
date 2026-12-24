package program

import (
	"context"
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// programFingerprintsMade is the graph's program fingerprints, made as they are asked for. One set serves every walk of
// the graph, since what a fingerprint reads, the program, its shapes and the project's root, is set before the first
// and never again.
func (graph *Graph) programFingerprintsMade() *programFingerprintMemo {
	graph.programFingerprintsOnce.Do(func() {
		graph.programFingerprintMemo = newProgramFingerprintMemo(graph.Workers() > 1)
	})
	return graph.programFingerprintMemo
}

// BeginProgramFingerprints starts computing the program fingerprints a walk of files with rules will ask for and
// returns at once, so they are made beside what the caller still does before the walk. Called once the graph has
// everything a walk reads, its FindingsReuse and Shapes among them. It does nothing for a run that keeps no findings,
// whose walk asks for none, and for a single-threaded one.
//
// files are those the run will walk and no more, so the walk asks for each fingerprint begun and none is left reading
// once the run is over. LetGo waits for them all, since a run may let go of a graph it never walked.
//
// Every file is bound first. A fingerprint may read a file no shape was made from, a package's say, and the compiler
// writes to a file's nodes as it binds it.
func (graph *Graph) BeginProgramFingerprints(files []*ast.SourceFile, rules []rule.Entry) {
	memo := graph.programFingerprintsMade()
	if graph.FindingsReuse == nil || graph.CollectTimings || !memo.isSideBySide {
		return
	}
	// The caller goes on with its own list while this one is read.
	walked := slices.Clone(files)
	graph.fingerprintsBegun.Go(func() {
		graph.Program.GetBindDiagnostics(context.Background(), nil)
		selections := newWorkerSelections(newWalkSelections())
		begun := map[*ruleSelection]bool{}
		// The walk counts these for the run's coverage. Here they are only what rulesFor asks for.
		scopedOff, unconfigured := map[string]int{}, map[string]int{}
		for _, sourceFile := range walked {
			selection, _ := graph.rulesFor(sourceFile.FileName().AsString(), rules, selections, scopedOff, unconfigured)
			// Options that don't decode fail the run, which the walk says.
			if selection == nil || selection.decodeError != nil || begun[selection] {
				continue
			}
			begun[selection] = true
			graph.beginProgramFingerprints(selection, memo)
		}
	})
}

// beginProgramFingerprints starts every one of the selection's derived rules' fingerprints that isn't started, each on
// a goroutine of its own. A single-threaded run starts none, and computes each as it is asked for.
func (graph *Graph) beginProgramFingerprints(selection *ruleSelection, memo *programFingerprintMemo) {
	if !memo.isSideBySide {
		return
	}
	for _, subject := range selection.classNames().derivedRules {
		memo.begin(
			graph,
			boundIn(selection.options, subject),
			selection.optionsKeys[subject.Name],
			selection.optionsRegistry,
		)
	}
}
