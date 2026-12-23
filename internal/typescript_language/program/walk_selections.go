package program

import (
	"sync"

	"github.com/system-inc/cohere/internal/settings"
)

// walkSelections is a walk's rule selections, one for each distinct resolution its files have, made by the first
// worker to meet one and shared by the rest. Making one asks about every registered rule and decodes the options of
// each that applies, so a worker that made its own spent about 28ms of an unchanged api run on a few dozen answers
// every other worker was making too (#t6fjv4v).
type walkSelections struct {
	mutex        sync.Mutex
	byResolution map[*settings.ResolutionIdentity]*walkSelection
}

// walkSelection is one selection of a walk's, made once. A worker that asks while another makes it waits.
type walkSelection struct {
	once      sync.Once
	selection *ruleSelection
}

func newWalkSelections() *walkSelections {
	return &walkSelections{byResolution: map[*settings.ResolutionIdentity]*walkSelection{}}
}

// selectionOf is the walk's selection for the resolution identity names, which selectRules makes on the first ask. A
// resolution with no identity is unique, so its selection is made for the one file that has it. Nothing may write to
// what this returns: a worker takes a copy of its own (workerSelections).
func (selections *walkSelections) selectionOf(
	identity *settings.ResolutionIdentity,
	selectRules func() *ruleSelection,
) *ruleSelection {
	if identity == nil {
		return selectRules()
	}
	selections.mutex.Lock()
	made := selections.byResolution[identity]
	if made == nil {
		made = &walkSelection{}
		selections.byResolution[identity] = made
	}
	selections.mutex.Unlock()
	made.once.Do(func() {
		made.selection = selectRules()
		// Asked for here, since a selection keeps its classes once it is asked and no worker may write to this one.
		made.selection.classNames()
	})
	return made.selection
}
