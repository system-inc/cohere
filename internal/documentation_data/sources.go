package documentation_data

import (
	"os"
	"path/filepath"

	"github.com/system-inc/cohere/internal/bench_results"
	"github.com/system-inc/cohere/internal/documentation_data/paths"
	"github.com/system-inc/cohere/internal/go_language"
	"github.com/system-inc/cohere/internal/go_language/rules"
	"github.com/system-inc/cohere/internal/release/changelog"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/settings/library_sets"
	"github.com/system-inc/cohere/internal/settings/settings_chain"
	// Links cohere's TypeScript rules, which register themselves in the catalog this reads.
	_ "github.com/system-inc/cohere/internal/typescript_language/every_rule"
	"github.com/system-inc/cohere/internal/typescript_language/registry"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// SourceInputs gathers every input but the binary's help from the module at root: the live registry
// and sets, the files beside them, and the committed examples. The generator adds the help, and
// replaces the examples when it recaptures.
func SourceInputs(root string) (Inputs, error) {
	names := registry.Names()
	setNames, setNamesError := settings_chain.SetNames()
	if setNamesError != nil {
		return Inputs{}, setNamesError
	}
	ranked, rankedError := rankedRules(names)
	if rankedError != nil {
		return Inputs{}, rankedError
	}
	inputs := Inputs{
		Registrations: rule.Registered(),
		SetNames:      setNames,
		LoadSet: func(
			name string,
		) (*settings.Configuration, error) {
			return settings.LoadFor(name, "", "", names)
		},
		SetContents:   settings_chain.SourceContents,
		GeneratedSets: library_sets.Libraries,
		Rankings:      library_sets.Rankings,
		RankedRules:   ranked,
		RetiredRules:  settings.RetiredTypeScriptRules(),
		GoRules:       rules.All(),
		GoFixingRules: go_language.FixingRules(),
	}
	var readError error
	if inputs.SwiftVerdicts, readError = os.ReadFile(
		filepath.Join(root, "internal", "documentation_data", "SwiftPortVerdicts.json"),
	); readError != nil {
		return inputs, readError
	}
	// A record that isn't there is refused rather than started afresh, which would forget every rule that left.
	ruleRecord, readError := os.ReadFile(filepath.Join(root, filepath.FromSlash(paths.RuleRecordPath)))
	if readError != nil {
		return inputs, readError
	}
	inputs.RuleRecord = readRuleRecord(ruleRecord)
	if inputs.SwiftRules, readError = os.ReadFile(
		filepath.Join(root, "swift_language", "Rules.json"),
	); readError != nil {
		return inputs, readError
	}
	if inputs.Changelog, readError = os.ReadFile(filepath.Join(root, "CHANGELOG.md")); readError != nil {
		return inputs, readError
	}
	if entriesError := changelog.RequireEntries(root); entriesError != nil {
		return inputs, entriesError
	}
	if inputs.Benchmarks, readError = bench_results.Read(
		filepath.Join(root, bench_results.Directory),
	); readError != nil {
		return inputs, readError
	}
	var readCommittedExamplesError error
	inputs.Examples, readCommittedExamplesError = ReadCommittedExamples(root)
	return inputs, readCommittedExamplesError
}

// rankedRules are the rules whose options a ranking row decided in each library set, by the set's `extends` name, as
// the library sets' generator decides them, its consumer chains written into a scratch directory removed after.
func rankedRules(names []string) (map[string][]string, error) {
	scratch, temporaryDirectoryError := os.MkdirTemp("", "cohere-documentation-library-sets-")
	if temporaryDirectoryError != nil {
		return nil, temporaryDirectoryError
	}
	_, reports, buildError := library_sets.Build(scratch, names)
	// Build removes the one file it writes there, so the directory is empty.
	if removeError := os.Remove(scratch); removeError != nil && buildError == nil {
		buildError = removeError
	}
	if buildError != nil {
		return nil, buildError
	}
	ranked := make(map[string][]string, len(reports))
	for _, report := range reports {
		ranked[library_sets.Library{SetFile: report.SetFile}.SetName()] = report.Ranked
	}
	return ranked, nil
}
