package program

import "github.com/system-inc/cohere/internal/settings"

// workerSelections is the selections one worker has met, each a copy of the walk's: the rules, their options and
// their classes are the walk's, only read, and the worker's slots and fingerprints are its own.
type workerSelections struct {
	walk         *walkSelections
	byResolution map[*settings.ResolutionIdentity]*ruleSelection
}

func newWorkerSelections(walk *walkSelections) *workerSelections {
	return &workerSelections{walk: walk, byResolution: map[*settings.ResolutionIdentity]*ruleSelection{}}
}

// selectionOf is this worker's copy of the walk's selection for the resolution identity names (walkSelections).
func (selections *workerSelections) selectionOf(
	identity *settings.ResolutionIdentity,
	selectRules func() *ruleSelection,
) *ruleSelection {
	if selection, met := selections.byResolution[identity]; met {
		return selection
	}
	selection := *selections.walk.selectionOf(identity, selectRules)
	if identity != nil {
		selections.byResolution[identity] = &selection
	}
	return &selection
}
