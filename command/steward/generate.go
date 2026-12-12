package main

import (
	"slices"

	"github.com/system-inc/steward-go/source/report"
	"github.com/system-inc/steward-go/source/steward"
)

// generateSteps are the generators of cohere's that run where generate runs, in the order generate runs them. The
// rest are skippedGenerateSteps, declared after them.
var generateSteps = []generateStep{
	{
		name:        "SettingsSchema",
		description: "the settings reference and the configuration type in schema/, from internal/settings/schema",
		generator:   &settingsSchemaGenerator,
	},
	{
		name: "Documentation",
		description: "the website's data in documentation/generated and the rule names, from " +
			"internal/documentation_data; " + documentationExamplesNote,
		generator: &documentationDataGenerator,
		note:      documentationExamplesNote,
	},
	{
		name:        "Notices",
		description: "NOTICE and THIRD_PARTY_NOTICES.md, from the build graph's modules and internal/release/notices",
		generator:   &noticesGenerator,
	},
	{
		name:        "PolicySwift",
		description: "the Swift sources that compile cohere's policy files into cohere-swift, from policy.SwiftFiles",
		generator:   &policySwiftGenerator,
	},
	{
		name:        "StdVersion",
		description: "std_version's table of the standard library's symbols, from the toolchain's $GOROOT/api",
		generator:   &stdVersionGenerator,
	},
	{
		name:        "TypeScriptShims",
		description: "the shims of TypeScript's Go internals in libraries/typescript_shim, from libraries/typescript_go",
		generator:   &typeScriptShimsGenerator,
	},
	{
		name:        "UnicodeProperties",
		description: "the Unicode property tables in modules/unicode_properties, from its vendored Unicode data",
		generator:   &unicodePropertiesGenerator,
	},
}

// generateCommand is cohere's generate: each generator a step of its own, run in the order declared, every file a
// generator changes or no longer makes a Generated finding, and the run failing on any drift once every step has run,
// so a clean checkout that generate changes fails where it is run. Drift fails no step, so every generator runs past
// another's drift. A generator that fails fails its step, and the library then skips every step after it, so those
// generators wait for the next run. The last step, Coverage, ends a run that skipped any generator NotNow, exit 75,
// counting them (generate_coverage.go), and leaves a drift to fail the run.
func generateCommand() *steward.Command {
	return generateCommandOf(append(slices.Clone(generateSteps), skippedGenerateSteps...))
}

// generateCommandOf is generate over the steps given, each run as generateCommand says, and its Coverage step after
// them.
func generateCommandOf(generators []generateStep) *steward.Command {
	coverage := &generateCoverage{declared: len(generators)}
	steps := make([]steward.Step, 0, len(generators)+1)
	for _, declared := range generators {
		if declared.generator == nil {
			coverage.skipped++
		}
		steps = append(steps, steward.Step{
			Name:        declared.name,
			Phase:       report.PhaseBuild,
			Description: declared.description,
			Run: func(stepContext *steward.Context) error {
				changed, runError := declared.run(stepContext)
				coverage.drifted = coverage.drifted || changed
				return runError
			},
		})
	}
	steps = append(steps, steward.Step{
		Name:  generateStepCoverage,
		Phase: report.PhaseBuild,
		Description: "how many of the generators were checked: a run that skipped any ends NotNow, exit 75, since " +
			"not every generated file was checked, and a drift still fails it, exit 1",
		Run: coverage.run,
	})
	return &steward.Command{Steps: steps}
}

// goRunGenerator is a generator that is a Go program of cohere's own, run with `go run` from the root, where it writes
// exactly the files owns names. Its program judges without writing under -check, which is the generator's Check.
func goRunGenerator(name string, program string, owns []string) steward.Generator {
	return steward.Generator{
		Name:    name,
		Owns:    owns,
		InPlace: &steward.Tool{Name: "go", Arguments: []string{"run", program}},
		Check:   &steward.Tool{Name: "go", Arguments: []string{"run", program, "-check"}},
		Rerun:   "go run ./command/steward exec -- go run " + program,
	}
}
