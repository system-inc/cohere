package driver

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"

	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/detected_sets"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/registry"
	"github.com/system-inc/cohere/internal/typescript_language/tailwind_entry_point"
)

// Zero config applies the detected sets (Kirk, 2026-10-04, #bfxz13m): a project with no Cohere.ts,
// or one whose chain names no `cohere:` set, gets every set we pick, each where the program shows it
// fits, and the run's first line names each set and its evidence so nothing is applied silently.

// loadLintConfiguration loads the configuration a run lints with: the project's own chain when it names its
// sets, or the sets detected from graph when it does not.
//
// A `--lint-configuration` that names a missing file is still an error, as it always was: the person asked for
// that file. Only the default file's absence means zero config.
func loadLintConfiguration(graph *program.Graph, location projectLocation) (*settings.Configuration, error) {
	return loadLintConfigurationOver(graph.ProjectFiles(), graph, location, false)
}

// loadLintConfigurationOver is loadLintConfiguration with the sets detected from files alone: the program's, or
// a nested repository's, whose sets are what its own files show (attachNestedConfigurations).
//
// nested is whether the settings are a nested repository's, whose `cohere` pin a release does not meet is kept on the
// configuration and said on the footer (nestedPinsOf), never refused: the run's own file is the one whose pin decides
// whether this binary may run (#r1wsj43, S6).
func loadLintConfigurationOver(
	files []*ast.SourceFile,
	graph *program.Graph,
	location projectLocation,
	nested bool,
) (*settings.Configuration, error) {
	if !usesDetectedSets(location) {
		if nested {
			return loadNamedNestedConfiguration(location)
		}
		return loadOwnLintConfiguration(location)
	}
	ownSettings, ownSettingsOfError := settings.OwnSettingsOf(
		location.LintConfigFileName,
		location.Root,
		location.EnclosingRoot,
	)
	if ownSettingsOfError != nil {
		return nil, ownSettingsOfError
	}
	// Against the run's working directory, never the process's: the settings file is absolute once the project is
	// located, and a relative one resolves where the run was asked to stand.
	settingsDirectory := absoluteFrom(location.WorkingDirectory, filepath.Dir(location.LintConfigFileName))
	detection := detected_sets.Detect(
		files,
		location.Root,
		graph.Program.Host().FS(),
		ownSettings,
		settingsDirectory,
	)
	// Settings for rules the detected sets do not apply would be read by nothing, which is the silent drop
	// reading them exists to end (#gj5nm6e). The run says so instead, with the way out.
	if detection.TailwindEntryPoint == "" && tailwind_entry_point.WritesSettings(ownSettings) {
		return nil, fmt.Errorf("%s writes settings[\"better-tailwindcss\"], and zero config does not apply %s: %s. "+
			"Nothing would read those settings, so name its stylesheet in them as entryPoint, name %q in "+
			"\"extends\", or remove them", location.LintConfigFileName, settings.TailwindSetName,
			strings.TrimSuffix(detection.TailwindSkipped, ", so its rules are skipped"), settings.TailwindSetName)
	}
	if nested {
		return settings.LoadNestedDetectedSets(
			location.LintConfigFileName,
			location.Root,
			location.EnclosingRoot,
			registeredRuleNames(),
			detection,
		)
	}
	return settings.LoadDetectedSets(
		location.LintConfigFileName,
		location.Root,
		location.EnclosingRoot,
		registeredRuleNames(),
		detection,
	)
}

// loadOwnLintConfiguration loads the settings a project names its sets in, or takes them from the library it stands on
// through. A --lint-configuration naming a missing file is refused, as it always was: the person asked for that file,
// and the library its directory's tsconfig reaches would otherwise stand in for it unannounced.
func loadOwnLintConfiguration(location projectLocation) (*settings.Configuration, error) {
	if refuseMissingNamedSettingsError := refuseMissingNamedSettings(
		location.LintConfigFileName,
		location.LintConfigFileNameGiven,
	); refuseMissingNamedSettingsError != nil {
		return nil, refuseMissingNamedSettingsError
	}
	return settings.LoadFor(location.LintConfigFileName, location.Root, location.EnclosingRoot, registeredRuleNames())
}

// registeredRuleNames is every rule this binary runs, by name, which the config loader needs to tell a
// key spelled differently from the one it inherits apart from a twin rule's key.
func registeredRuleNames() []string {
	all := registry.All()
	names := make([]string, 0, len(all))
	for _, registered := range all {
		names = append(names, registered.Name)
	}
	return names
}

// loadNamedNestedConfiguration is a nested repository's settings when they name their own sets.
func loadNamedNestedConfiguration(location projectLocation) (*settings.Configuration, error) {
	return settings.LoadNestedFor(
		location.LintConfigFileName,
		location.Root,
		location.EnclosingRoot,
		registeredRuleNames(),
	)
}

// refuseMissingNamedSettings is the error for a settings file --lint-configuration named that isn't there, nil when it
// is there or was not named.
func refuseMissingNamedSettings(path string, named bool) error {
	if !named {
		return nil
	}
	if _, statError := os.Stat(path); statError != nil {
		return fmt.Errorf("reading lint config %s: %w", path, statError)
	}
	return nil
}

// usesDetectedSets reports whether the run takes the detected sets: its settings file is the default one and
// is missing, or names no set cohere carries.
func usesDetectedSets(location projectLocation) bool {
	if _, statError := os.Stat(location.LintConfigFileName); statError != nil && location.LintConfigFileNameGiven {
		return false
	}
	zero, isZeroConfigurationError := settings.IsZeroConfiguration(
		location.LintConfigFileName,
		location.Root,
		location.EnclosingRoot,
	)
	// A chain that cannot be read is not zero config: LoadFor reads it again and fails the run naming why.
	return isZeroConfigurationError == nil && zero
}

// detectedSetsSources is lintConfigSources under zero config: the detected sets and the project's own file, when it
// has one, so a cache keyed on them changes when either does.
func detectedSetsSources(location projectLocation) []string {
	if !usesDetectedSets(location) {
		return lintConfigSources(location.LintConfigFileName, location.Root, location.EnclosingRoot)
	}
	sources, detectedSetsSourcesError := settings.DetectedSetsSources(
		location.LintConfigFileName,
		location.Root,
		location.EnclosingRoot,
	)
	if detectedSetsSourcesError != nil {
		return []string{location.LintConfigFileName}
	}
	return sources
}

// writeSetsLine prints the line that says, under zero config, which sets apply where, and which
// were looked for and not applied, with the evidence for each. Nothing for a configuration that names
// its own sets. Then the same line for each nested repository judged by the detected sets or its library's sets,
// prefixed by its directory. Then the line that says which wrangler configs the project holds and what each runs on
// workerd, nothing for a project with none.
//
// Written to out and not as an invocation line: which sets applied is part of the verdict, true of the
// tree rather than of this run, so a replay prints it too and nothing is ever applied silently.
func writeSetsLine(out *bufio.Writer, lintConfiguration *settings.Configuration) {
	if line := lintConfiguration.SetsLine(); line != "" {
		fmt.Fprintln(out, line)
	}
	for _, line := range nestedSetsLines(lintConfiguration, lintConfiguration.Root) {
		fmt.Fprintln(out, line)
	}
	if line := lintConfiguration.WorkersLine(); line != "" {
		fmt.Fprintln(out, line)
	}
}

// errorDetectedSetsPerFile is --print-configuration's and --list-rules-enabled's answer under zero config. Which
// sets a file gets is read from the program, which those two flags do not build, so an answer without it
// would be a guess; --explain builds it and says what ran on one file and why.
var errorDetectedSetsPerFile = errors.New(
	"this project has no settings file that names its sets, so which sets " +
		"apply to a file is decided from the program per file, and --print-configuration does not build the program: " +
		"run cohere --explain <file> to see what runs on it and why",
)
