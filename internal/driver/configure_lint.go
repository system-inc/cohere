package driver

import (
	"fmt"
	"path/filepath"

	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/registry"
)

// optionsBase is where a rule's path options are anchored: the lint config's own directory for a
// relative path, and the project root this run discovered for an absent one.
//
// Built at both places a graph receives its options, so the graph rebuilt after fixing anchors the
// same way the first one did. A rebuilt graph that decoded with no base would refuse a relative root
// the first graph accepted, and fail the run halfway through for a reason the config never changed.
// configureLint loads the lint config and hands it to the graph, which is what fixing and linting
// both need before either runs: which rules apply to which files, with their options. One function
// because the gate and the editor's save (stdin.go) must configure rules the same way, or a save would
// write what the gate does not.
//
// ahead, when not nil, is the same config already read beside the graph build (lintConfigAhead), and its
// load and settings check are taken from it rather than done again here.
//
// Mutates: graph the caller's graph is what fixes and lints, so it is handed the config, options and rules here
func configureLint(
	invocation *cohereInvocation,
	graph *program.Graph,
	location projectLocation,
	ahead *lintConfigAhead,
) (*settings.Configuration, error) {
	// A config that cannot be read is a hard failure and never a permissive default. Linting
	// everything with nothing configured produces output indistinguishable from a clean run, and
	// that exact confusion is what this tool exists to make impossible.
	var lintConfiguration *settings.Configuration
	var loadError error
	if ahead != nil {
		<-ahead.done
		lintConfiguration, loadError = ahead.configuration, ahead.loadError
	} else {
		lintConfiguration, loadError = loadLintConfiguration(graph, location)
	}
	if loadError != nil {
		return nil, fmt.Errorf("loading the lint config: %w", loadError)
	}
	// Before the workers and the Base folders are looked for, so a rule a nested repository turns on for its files
	// counts as on somewhere.
	nested, attachNestedConfigurationsError := attachNestedConfigurations(
		graph,
		location,
		lintConfiguration,
		invocation.listing(),
		invocation.nestedSettingsAhead,
	)
	if attachNestedConfigurationsError != nil {
		return nil, attachNestedConfigurationsError
	}
	if invocation.afterSettings != nil {
		invocation.afterSettings()
	}
	// With every file it extends: a base edited alone changes what runs.
	declareSettingsInputs(invocation, lintConfiguration, location.LintConfigFileName)
	declareNestedLintConfigInputs(invocation, lintConfiguration, nested)
	// A wrangler config that can't be read fails the run as an unreadable lint config does: read as "no workers", every
	// file it runs on workerd would go unjudged without a word.
	if attachWorkersError := attachWorkers(graph, lintConfiguration, location.Root); attachWorkersError != nil {
		return nil, fmt.Errorf("finding which files run on workerd: %w", attachWorkersError)
	}
	attachBaseFolders(graph, lintConfiguration)
	// The project's own file, which discovery may not have read: a run naming a directory, a tsconfig or a
	// path discovers nothing. A file the command line named is cohere-swift's to read wherever it sits
	// (see configuration.CheckSwiftBlockHasAReader), and a missing one is zero config, with no block.
	if !location.LintConfigFileNameGiven && isRegularFile(location.LintConfigFileName) {
		if checkSwiftBlockHasAReaderError := settings_file.CheckSwiftBlockHasAReader(
			location.LintConfigFileName,
			func() (bool, error) { return searchSwiftProject(invocation, filepath.Dir(location.LintConfigFileName)) },
		); checkSwiftBlockHasAReaderError != nil {
			return nil, fmt.Errorf("loading the lint config: %w", checkSwiftBlockHasAReaderError)
		}
	}
	// Validated against the whole program rather than against a narrowed scope. The question
	// this check asks is whether a config override reaches any file at all, which is a property
	// of the tree and not of one run: scoping to a single file legitimately leaves `modules/**`
	// matching nothing, and failing there would make every scoped run report a broken config.
	//
	// Measured while building the scope: `--lint OneFile.ts` refused to run, naming three
	// overrides as vacuous, because the validator was handed the one file in scope.
	//
	// Each configuration is validated over the files it governs (attachNestedConfigurations), so an override in the
	// run's file that reaches only a nested repository's files is refused, naming where it belongs.
	if validateSelectorsError := lintConfiguration.ValidateSelectorsGoverning(
		nested.rootFiles,
		nested.governed,
	); validateSelectorsError != nil {
		return nil, fmt.Errorf("validating the lint config: %w", validateSelectorsError)
	}
	base := optionsBase(directoryNoter(invocation), lintConfiguration, location.Root)
	if ahead != nil {
		if ahead.settingsError != nil {
			return nil, fmt.Errorf("validating the lint config: %w", ahead.settingsError)
		}
		graph.RuleOptions = ahead.options
		// The options made ahead were made before the program was built, so from a base with no workers and no Base
		// folders in it; with either found they are made again from the base that holds them.
		if len(base.Workers) > 0 || base.BaseWorkersFolder != "" {
			graph.RuleOptions = registry.OptionsAt(base)
		}
	} else {
		if checkSettingsError := registry.CheckSettings(base); checkSettingsError != nil {
			return nil, fmt.Errorf("validating the lint config: %w", checkSettingsError)
		}
		graph.RuleOptions = registry.OptionsAt(base)
	}
	if checkNestedConfigurationsError := checkNestedConfigurations(
		invocation,
		graph,
		location,
		lintConfiguration,
		nested,
	); checkNestedConfigurationsError != nil {
		return nil, checkNestedConfigurationsError
	}
	graph.LintConfiguration = lintConfiguration
	graph.RegisteredRuleNames = directiveRuleNames()
	graph.RegisteredGuards = registry.Guards()
	graph.RuleAliases = registry.Aliases()
	graph.Readiness = requestedReadiness(invocation)
	return lintConfiguration, nil
}
