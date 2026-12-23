package program

import (
	"sync"
	"sync/atomic"
	"testing"

	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// Sixteen workers that meet one resolution at once make its selection once, and each keeps its own slots and
// fingerprints: a slot reports into its worker's file, so one that reached the walk's selection would put a finding of
// one worker's file in another's (#t6fjv4v).
func TestWorkersShareASelectionAndKeepTheirOwnSlots(test *testing.T) {
	test.Parallel()
	entry, entryError := rule.EntryOf(
		rule.Registration[rule.NoOptions]{Rule: rule.Rule[rule.NoOptions]{Name: "runs"}},
	)
	if entryError != nil {
		test.Fatal(entryError)
	}
	graph := &Graph{}
	identity := &settings.ResolutionIdentity{}
	walk := newWalkSelections()
	var made atomic.Int32
	selectRules := func() *ruleSelection {
		made.Add(1)
		return &ruleSelection{applicable: []rule.Entry{entry}}
	}

	const workers = 16
	selections := make([]*ruleSelection, workers)
	var wait sync.WaitGroup
	for worker := range workers {
		wait.Go(func() {
			dispatcher := newFileDispatcher(graph, nil, nil)
			own := newWorkerSelections(walk)
			selection := own.selectionOf(identity, selectRules)
			dispatcher.slotsFor(selection)
			graph.programFingerprints(selection, newProgramFingerprintMemo(false))
			if own.selectionOf(identity, selectRules) != selection {
				test.Errorf("worker %d was handed a second copy of a selection it had met", worker)
			}
			selections[worker] = selection
		})
	}
	wait.Wait()

	if made.Load() != 1 {
		test.Errorf("%d workers made one resolution's selection %d times, want once", workers, made.Load())
	}
	shared := walk.byResolution[identity].selection
	if shared.slots != nil || shared.programFingerprints != nil {
		test.Error("a worker wrote its slots or its fingerprints into the walk's selection")
	}
	seen := map[*ruleSlot]bool{}
	for worker, selection := range selections {
		if selection.classes == nil || selection.classes != shared.classes {
			test.Errorf("worker %d does not read the walk's classes", worker)
		}
		if seen[selection.slots[0]] {
			test.Errorf("worker %d reports through another worker's slot", worker)
		}
		seen[selection.slots[0]] = true
	}
}

// A resolution with no identity is one file's alone, so its selection is made for each file that asks and never handed
// to another.
func TestAResolutionWithNoIdentitySharesNoSelection(test *testing.T) {
	test.Parallel()
	own := newWorkerSelections(newWalkSelections())
	selectRules := func() *ruleSelection { return &ruleSelection{} }
	first, second := own.selectionOf(nil, selectRules), own.selectionOf(nil, selectRules)
	if first == second {
		test.Error("two resolutions with no identity share a selection")
	}
	if len(own.byResolution) != 0 || len(own.walk.byResolution) != 0 {
		test.Error("a resolution with no identity was kept")
	}
}
