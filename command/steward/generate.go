package main

import (
	"slices"

	"github.com/system-inc/steward-go/report"
	"github.com/system-inc/steward-go/steward"
)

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

// generateSteps are the generators of cohere's that run where generate runs, in the order generate runs them. The
// rest are skippedGenerateSteps, declared after them.
var generateSteps = []generateStep{
	{
		name:        "SettingsSchema",
		description: "the settings schemas and their reference in schema/, from internal/settings/schema",
		generator:   &settingsSchemaGenerator,
	},
}

// generateCommand is cohere's generate: each generator a step of its own, every one run, every file a generator
// changes or no longer makes a Generated finding, and the run failing on any drift once every step has run, so a
// clean checkout that generate changes fails where it is run.
func generateCommand() *steward.Command {
	return generateCommandOf(append(slices.Clone(generateSteps), skippedGenerateSteps...))
}

// generateCommandOf is generate over the steps given, each run as generateCommand says.
func generateCommandOf(generators []generateStep) *steward.Command {
	steps := make([]steward.Step, len(generators))
	for index, declared := range generators {
		steps[index] = steward.Step{
			Name:        declared.name,
			Phase:       report.PhaseBuild,
			Description: declared.description,
			Run:         declared.run,
		}
	}
	return &steward.Command{Steps: steps}
}

// run runs the step's generator, or ends the step Skipped naming what it needs.
func (declared generateStep) run(stepContext *steward.Context) error {
	if declared.generator == nil {
		return steward.Skip(declared.skip)
	}
	return steward.RunGenerators(stepContext, []steward.Generator{*declared.generator})
}

// goRunGenerator is a generator that is a Go program of cohere's own, run with `go run` from the root, where it writes
// exactly the files owns names. Its program checks without writing under -check, which verify can run as its Check.
func goRunGenerator(name string, program string, owns []string) steward.Generator {
	return steward.Generator{
		Name:    name,
		Owns:    owns,
		InPlace: &steward.Tool{Name: "go", Arguments: []string{"run", program}},
		Check:   &steward.Tool{Name: "go", Arguments: []string{"run", program, "-check"}},
		Rerun:   "go run ./command/steward exec -- go run " + program,
	}
}
