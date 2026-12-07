package main

import "github.com/system-inc/steward-go/steward"

// generateStep is one of cohere's generators as generate declares it: a step of its own, so explain names every
// generator and a run says which it regenerated and which it skipped. A generator that runs where generate runs has
// a steward.Generator. One that needs what a clean checkout doesn't hold says what in skip, and its step ends
// Skipped with those words, never silently left out.
type generateStep struct {
	// name is the step's name, in PascalCase as every step's is.
	name string
	// description is what explain says the step makes.
	description string
	// generator is the generator the step runs, nil when it is skipped.
	generator *steward.Generator
	// skip says what the generator needs that generate doesn't have, when it isn't run, as the step's reason, such as
	// "needs node with Tailwind's installed modules".
	skip string
}

// run runs the step's generator, or ends the step Skipped naming what it needs.
func (declared generateStep) run(stepContext *steward.Context) error {
	if declared.generator == nil {
		return steward.Skip(declared.skip)
	}
	return steward.RunGenerators(stepContext, []steward.Generator{*declared.generator})
}
