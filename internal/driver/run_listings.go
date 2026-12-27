package driver

import (
	"fmt"
	"path/filepath"
	"sort"

	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/registry"
)

// answerListing answers a run that asks about cohere and checks nothing: `--rules`, `--rules-enabled`,
// `--print-configuration`, `--version` and `--cache-dump`. isOver says it was one.
//
// Mutates: invocation the answer is printed on its streams
func answerListing(
	invocation *cohereInvocation,
	options *runOptions,
	given map[string]bool,
	workingDirectory string,
	location projectLocation,
	locateError error,
) (ending runEnd, isOver bool, problem error) {
	if options.listRules {
		// Sorted so two binaries can be diffed directly. The registry's own order is the order rules
		// were added, which is meaningful to a reader and useless to `diff`.
		names := make([]string, 0, len(registry.All()))
		for _, registered := range registry.All() {
			names = append(names, registered.Name)
		}
		sort.Strings(names)
		for _, name := range names {
			fmt.Fprintln(invocation.streams.output, name)
		}
		// The provenance travels with the list rather than waiting behind `-version`.
		//
		// A development build implements whatever was on disk when it was compiled, which in a shared
		// worktree includes another author's uncommitted work. Three of us read a count off this
		// surface on one night and reported it as the repository's, and `-version` had been saying so
		// the whole time. A disclosure that has to be sought is a disclosure that will be skipped,
		// especially when the number it qualifies looks plausible, so the qualification has to travel
		// with the number a reader carries away rather than sitting one command to the side.
		//
		// It goes to stderr so the rule list on stdout stays diffable between two binaries.
		if provenance := invocation.provenance; provenance.IsDevelopment() {
			fmt.Fprintln(invocation.streams.errors, rulesProvenanceNote(provenance, len(names)))
		}
		return runEnd{}, true, nil
	}

	if options.listRulesEnabled || options.printConfiguration {
		// Resolution is per file, because an override can turn a rule off for one path and leave it
		// on everywhere else, so there is no single answer for the whole tree. The probe path names
		// which file the answer is about, and it defaults to a plain TypeScript source at the root
		// rather than to nothing: a caller who forgets to pass one gets the ordinary case rather
		// than an error, and a caller who wants the generated-file answer asks for it by name.
		//
		// A typed probe is resolved where it was typed. Left relative, the config reads it as relative
		// to its own directory, so asking about `Thing.ts` from `modules/tasks` answered for a file at
		// the root that does not exist.
		probePath := "index.ts"
		if arguments := options.paths; len(arguments) > 0 {
			probePath = location.placedUnderRoot(absoluteFrom(absoluteFrom(workingDirectory, options.directory),
				arguments[0]))
		}
		lintConfigurationPath := location.LintConfigurationFileName
		projectDirectory := location.Root
		// Whether the probe is answered by a nested repository's own settings, whose `cohere` pin this run reports
		// rather than refuses, as its lint does (LoadNestedFor).
		nestedProbe := false
		// The run's own root when the probe is answered by a submodule's settings, as a run loads that submodule's.
		enclosingDirectory := ""
		if locateError != nil {
			if !given["lint-configuration"] {
				return runEnd{}, true, locateError
			}
			lintConfigurationPath = absoluteFrom(
				absoluteFrom(workingDirectory, options.directory),
				options.lintConfigurationFileName,
			)
			projectDirectory = ""
		} else if !given["lint-configuration"] && filepath.IsAbs(probePath) {
			// A typed probe is answered by the settings that govern it: the Cohere.ts at the root of its own
			// repository, a submodule's when it sits in one (#r1wsj43). Its library is recognized beside that file
			// unless it is the project's own.
			probeSettings, governingSettingsFileError := governingSettingsFileFrom(
				location.Root,
				filepath.Dir(probePath),
			)
			if governingSettingsFileError != nil {
				return runEnd{}, true, governingSettingsFileError
			}
			if probeSettings != lintConfigurationPath {
				lintConfigurationPath, projectDirectory = probeSettings, ""
				nestedProbe, enclosingDirectory = true, location.Root
			}
		}
		// Zero config is asked of the file that answers, so a probe in a submodule that keeps no Cohere.ts is told its
		// sets are decided per file, as one in a project with none is.
		answering := location
		answering.LintConfigurationFileName = lintConfigurationPath
		answering.EnclosingRoot = enclosingDirectory
		if projectDirectory == "" {
			answering.Root = filepath.Dir(lintConfigurationPath)
		}
		if locateError == nil && usesDetectedSets(answering) {
			return runEnd{}, true, errorDetectedSetsPerFile
		}
		if refuseMissingNamedSettingsError := refuseMissingNamedSettings(
			lintConfigurationPath,
			given["lint-configuration"],
		); refuseMissingNamedSettingsError != nil {
			return runEnd{}, true, refuseMissingNamedSettingsError
		}
		lintConfiguration, excluded, loadForError := loadProbeSettings(invocation, location, lintConfigurationPath,
			projectDirectory, nestedProbe, probePath)
		if loadForError != nil || excluded {
			return runEnd{}, true, probeLoadError(lintConfigurationPath, loadForError)
		}
		resolved := lintConfiguration.Resolve(probePath)
		if resolved.Ignored {
			fmt.Fprintf(
				invocation.streams.errors,
				"note: %s is excluded by ignore pattern %q, so no rule applies to it\n",
				probePath,
				resolved.IgnoredBy,
			)
			return runEnd{}, true, nil
		}
		if options.printConfiguration {
			return runEnd{}, true, writeResolvedConfiguration(
				invocation.streams.output,
				lintConfiguration,
				resolved,
				location,
				probePath,
			)
		}

		// Only rules the binary actually implements. A config key naming a rule this build does not
		// have resolves to a severity and still runs nothing, and printing it here would report a
		// rule as enabled that cannot fire. That gap is real rather than hypothetical: this config
		// carries several keys spelled for an older name, and they are exactly the rules whose
		// standing decision silently stopped applying.
		implemented := make(map[string]bool, len(registry.All()))
		for _, registered := range registry.All() {
			implemented[registered.Name] = true
		}

		type enabledRule struct {
			name     string
			severity string
		}
		var enabled []enabledRule
		unimplemented := 0
		for name, setting := range resolved.Rules {
			if setting.Severity == settings.SeverityOff {
				continue
			}
			if !implemented[name] {
				unimplemented++
				continue
			}
			enabled = append(enabled, enabledRule{name: name, severity: setting.Severity.String()})
		}
		sort.Slice(enabled, func(first, second int) bool { return enabled[first].name < enabled[second].name })
		for _, rule := range enabled {
			fmt.Fprintf(invocation.streams.output, "%s\t%s\n", rule.name, rule.severity)
		}

		fmt.Fprintf(invocation.streams.errors, "note: %d rules enabled for %s, of %d implemented by this binary\n",
			len(enabled), probePath, len(implemented))
		if unimplemented > 0 {
			fmt.Fprintf(invocation.streams.errors,
				"note: %d config keys name a rule this binary does not implement, so their setting applies to nothing\n",
				unimplemented)
		}
		return runEnd{}, true, nil
	}

	if options.showVersion {
		// The full provenance rather than a bare number, because the number alone does not identify
		// what ran: the pinned typescript-go commit is most of the code in this binary and moves
		// independently of the version. A bug report that names all of it is reproducible.
		fmt.Fprintln(invocation.streams.output, versionReport(invocation))
		return runEnd{}, true, nil
	}

	if options.cacheDump {
		if locateError != nil {
			return runEnd{}, true, locateError
		}
		return runEnd{}, true, dumpCacheTable(invocation, location)
	}
	return runEnd{}, false, nil
}
