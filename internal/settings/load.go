package settings

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/system-inc/cohere/internal/settings/project_kind"
	"github.com/system-inc/cohere/internal/settings/settings_chain"
	"github.com/system-inc/cohere/internal/settings/settings_file"
)

const (
	// SeverityOff means the rule does not run for this file at all.
	SeverityOff Severity = iota

	// SeverityWarn reports without failing the run.
	SeverityWarn

	// SeverityError reports and fails the run.
	SeverityError
)

// RuleSetting is one rule's severity and its options, if it has any.
//
// Options travel with severity rather than in a parallel map, because an override that re-states a
// rule for a subset of files usually changes both, and splitting them makes it possible to apply
// one without the other.
type RuleSetting struct {
	Severity Severity

	// Options is every element the config wrote after the severity, in order, decoded but not
	// interpreted. Nil when the rule was configured with a bare severity.
	//
	// This is ESLint's `context.options` exactly: the wire format is `[severity, ...options]`, and a
	// rule whose upstream schema has more than one element reads all of them. `eqeqeq` is
	// `["error", "always", {"null": "ignore"}]`, `consistent-this` is `["error", "self", "vm"]`.
	//
	// It used to hold `tuple[1]` alone, and then `tuple[1]` plus an `AdditionalOptions` remainder that
	// nothing outside a test read. Both were the same defect: a config entry that loads, a rule that
	// runs, and an option the author wrote that has no effect. What happens to the elements now is
	// `OptionsRegistry.Decode`'s business, and its answer is that each one is either handed to the
	// rule or refused by name. None is dropped.
	//
	// A rule that requires an option and is handed nil either guards everything or nothing, and both
	// are silent. Four rules in the gate cohere replaces were dead for months underneath exactly
	// that, so the distinction between "no options" and "options I did not read" is kept.
	Options []json.RawMessage
}

// Override is a glob-scoped block that changes rule settings for matching files.
type Override struct {
	Files []string
	Rules map[string]RuleSetting

	// Reason is why the block exists, when its author gave one, and File is the configuration that
	// wrote it. Coverage prints every reason on every run, so an override standing in for unfinished
	// work stays visible until that work lands. A scoped override needs no reason (#25benkk); one that
	// matches every file is a top-level rule and answers under `departures` instead.
	Reason string
	File   string

	// RulesFrom is the carried sets the block narrows its files' lint to, as written, nil for a block that names
	// none. See narrowingOf.
	RulesFrom []string

	// narrowing is the rules RulesFrom's sets configure, each as its set configures it on its own: for the
	// block's files every rule in force is replaced by these, before the block's own Rules apply.
	narrowing map[string]RuleSetting

	// within is one more than the index of the narrowing block this block came from, 0 for a block written at
	// its own place. A named set's own overrides apply to the narrowed files alone, as they would to a project
	// extending the set, so such a block applies only where the block that named the set also matched.
	within int
}

// Departure is one rule a configuration sets differently from the file it extends, and why.
type Departure struct {
	// File is the configuration that departs, and Reason is the sentence it gave under `departures`.
	File   string
	Reason string
}

// OffReason is why a rule is off, and the configuration that said so.
type OffReason struct {
	File   string
	Reason string
}

// lookupByReach finds ruleName's entry by its own key, or else by the first key, sorted, that reaches it.
func lookupByReach(reasons map[string]OffReason, ruleName string) (OffReason, bool) {
	if offReason, found := reasons[ruleName]; found {
		return offReason, true
	}
	keys := make([]string, 0, len(reasons))
	for key := range reasons {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if KeyReachesRule(key, ruleName) {
			return reasons[key], true
		}
	}
	return OffReason{}, false
}

// PluginDefaultRules are the rules a `plugins` declaration turns on without any rules block naming
// them, keyed by rule name and valued by the plugin that contributes each.
//
// # Why this is a table rather than a computation
//
// oxlint's mechanism is `warn_correctness(plugins)` in `config_builder.rs:570`: every rule whose
// category is `Correctness` and whose plugin is declared, at severity `Warn`. Reproducing that
// directly needs each rule's category, and neither this registry nor the captured inventory carried
// one -- adding categories for 214 rules would be a fresh transcription of oxc's metadata, which is
// a larger and less trustworthy job than the one this solves.
//
// The table is not a transcription. The captured inventory's `enabledBy: pluginDefault` was
// established empirically, by planting violations and watching the real oxlint binary report rules
// named in no config -- `no-const-assign` and `react/no-children-prop` among them. That is a
// measurement of what the tool actually enables, which is what parity is about, rather than a
// second-hand copy of the metadata that produces it.
//
// # `eslint` is not a plugin, and the 16 core rules depend on that
//
// Sixteen of these have no namespace, and no `plugins` entry names `eslint`. In oxc, `ESLINT` is a
// bitflag with the value 0 (`config/plugins.rs:95`), so `plugins.contains(ESLINT)` is true whatever
// is declared, and upstream's own comment on `warn_correctness` says "there's no way to disable
// ESLint correctness rules". They are therefore contributed unconditionally, and `PluginEslint` is
// the name that records that rather than leaving sixteen entries looking unattributed.
var PluginDefaultRules = pluginDefaultRules()

// PluginEslint is the pseudo-plugin that contributes core rules. See PluginDefaultRules.
const PluginEslint = "eslint"

// pluginContributing returns which plugin a plugin-default rule arrives from.
func pluginContributing(ruleName string) string {
	namespace, _, namespaced := strings.Cut(ruleName, "/")
	if !namespaced {
		return PluginEslint
	}
	return namespace
}

// PluginDefaultSeverity is the severity a plugin declaration contributes at.
//
// `Warn`, and not by choice: `warn_correctness` inserts `AllowWarnDeny::Warn` and the inventory
// records all forty as `warn`. This is a faithful statement of what a declaration contributes and is
// deliberately not bent to encode our preference; see below for where the preference lives.
//
// # The forty `error` lines in the config are deliberate, and removing them is a downgrade
//
// The config names all forty of these rules at `error`. They look like redundant leftovers now that
// a declaration resolves the same forty, and they are not: **the declaration contributes `warn`, so
// deleting those lines lowers all forty rather than changing nothing.**
//
// Ruled 2026-08-25 that they stay, and the reasoning is recorded here because this is where the next
// cleanup pass will look before deleting them:
//
//   - Parity is the acceptance criterion for which rules run, not for how loudly. Those are separable
//     and only the first is what this migration promised.
//   - The set does not contain a rule whose violation is arguably fine, which is what `warn` would
//     assert. `no-const-assign` is a runtime TypeError, `no-this-before-super` is a crash,
//     `no-obj-calls` calls a non-function, `react/no-direct-mutation-state` silently drops a render.
//   - The tool being replaced is the floor rather than the target. cohere exists because that gate
//     was insufficient, so inheriting its severity because it is the incumbent proves too much.
//
// The choice was originally made by someone who left no note, and `Cohere.ts` is untracked
// so there is no author or date to recover. That is a gap in the record rather than evidence the
// choice was careless: reverting an undocumented decision to a weaker one because it is undocumented
// is how a codebase loses hard-won strictness one blameless commit at a time.
//
// `TestBothPathsAgreeOnEveryPluginDefault` reports the divergence on every run, so this cannot go
// quiet.
const PluginDefaultSeverity = SeverityWarn

// RulesFromPlugins returns the settings a `plugins` declaration contributes, given what the rules
// block already names.
//
// A rule the config names explicitly is left alone: an explicit line is a decision and a default is
// not, so the default never overrides one. That is also what oxlint does, since a rules block entry
// is applied after `warn_correctness` seeds the map.
func RulesFromPlugins(plugins []string, named map[string]RuleSetting) map[string]RuleSetting {
	declared := map[string]bool{PluginEslint: true}
	for _, plugin := range plugins {
		declared[plugin] = true
	}

	contributed := map[string]RuleSetting{}
	for ruleName, plugin := range PluginDefaultRules {
		if !declared[plugin] {
			continue
		}
		if _, explicit := named[ruleName]; explicit {
			continue
		}
		contributed[ruleName] = RuleSetting{Severity: PluginDefaultSeverity}
	}
	return contributed
}

// Load reads a configuration file from disk, following its `extends` chain.
//
// A configuration that cannot be read is an error rather than an empty configuration. An empty config lints
// everything with nothing configured, which is indistinguishable from a clean run and is precisely
// the failure this project keeps finding: three configurations in the gate cohere replaces ran
// successfully having loaded zero plugins. The same holds for every file the chain names: a base
// that is missing, unreadable, or part of a cycle refuses the whole load.
//
// # How a chain merges
//
// Rulings live once, in a base each project extends (nexus, then structure or Base, then the
// project), so a ruling is made in one place and cannot drift between copies (#rkm5a31). Layers apply
// from the outermost base to the file cohere was pointed at:
//
//   - A rule entry replaces the inherited one. A bare severity keeps the inherited options, which is
//     what ESLint does, so an author reading `"rule": "off"` or `"rule": "error"` gets the reading they
//     already know.
//   - `plugins` are a union, and plugin defaults are computed once, over the merged rules.
//   - `ignorePatterns` and `overrides` concatenate, the base's first, so a later block still wins.
//     Every pattern resolves against Root: a set's pattern is a shape like `**/*.Test.ts`, not a path.
//   - A base may carry `format`: its reader (internal/format/format_options) follows the chain, applying
//     each file's block over the one it extends.
//   - A base may carry `settings`, so a set can hold the plugin settings every project on it shares
//     (cohere:system-inc/structure's better-tailwindcss). They merge by plugin namespace, as rules merge
//     by name: a file's block for a namespace replaces the inherited one whole (settingsOf).
//   - A rule set differently from the file it extends must be named under `departures` with a reason,
//     and a `departures` entry for a rule the file doesn't set is refused, so the list cannot rot. One for a
//     rule it sets to what the file it extends says loads, and the run reports it (RestatedRule): a set that
//     turns the rule on later must not stop a project that already had it on. In a carried set it is refused.
//   - A rule a file turns off at top level says why under `reasons`, unless the off departs from an
//     inherited ruling, where the departure's reason already does. A `reasons` entry for a rule the file
//     does not turn off at top level is refused, so that list cannot rot either. The reason follows the
//     rule up the chain until a later file turns it back on.
//   - An override's `rulesFrom` narrows its files' lint to the rules the named sets configure, each set
//     loaded on its own, and its own `rules` apply after (narrowingOf, Configuration.resolveMatch).
//   - Under LoadFor, a rule key in any file of the chain, at top level or in an override, that reaches no
//     registered rule is refused, so a ruling cannot load and apply to nothing (refuseKeysReachingNoRule). One that
//     names a rule cohere has retired is read as if it weren't there, and the run reports it (RetiredRule).
//
// Load matches inherited rulings by exact key. LoadFor, which the command uses, also knows which rules
// are registered, and that is what lets it tell a respelling from a twin; see sameRuling.
func Load(path string) (*Configuration, error) {
	return LoadFor(path, "", "", nil)
}

// LoadFor is Load knowing the registered rule names, so a key spelled differently from the one it
// inherits is matched to it by the rules the two actually reach rather than by the shape of the names, and the
// project's own directory, whose tsconfig recognizes its library, empty for path's own, and the run's own project when
// this one is a repository nested in it, empty otherwise (settings_chain.ReadLayers).
//
// A `cohere` pin this binary's release does not meet refuses the load, naming both versions (checkCoherePin).
func LoadFor(
	path string,
	projectDirectory string,
	enclosingDirectory string,
	registeredNames []string,
) (*Configuration, error) {
	loaded, loadError := loadFor(path, projectDirectory, enclosingDirectory, registeredNames)
	if loadError != nil {
		return nil, loadError
	}
	if loaded.unmetPin != nil {
		return nil, loaded.unmetPin
	}
	return loaded, nil
}

// LoadNestedFor is LoadFor for a nested repository's own settings file, loaded by a run started above it (#r1wsj43).
// A root run is one binary, which judges every repository of its program with itself, so a nested file's `cohere`
// pin that this release does not meet never refuses the run: the configuration keeps the pin in CohereVersion, and
// the run says on its footer which release judged it. enclosingDirectory is the run's own project, as LoadFor reads it.
func LoadNestedFor(
	path string,
	projectDirectory string,
	enclosingDirectory string,
	registeredNames []string,
) (*Configuration, error) {
	return loadFor(path, projectDirectory, enclosingDirectory, registeredNames)
}

// loadFor is LoadFor with an unmet `cohere` pin kept on the configuration rather than refused.
func loadFor(
	path string,
	projectDirectory string,
	enclosingDirectory string,
	registeredNames []string,
) (*Configuration, error) {
	root, absolutePathError := filepath.Abs(filepath.Dir(path))
	if absolutePathError != nil {
		return nil, fmt.Errorf("resolving the config directory for %s: %w", path, absolutePathError)
	}

	layers, readConfigurationLayersError := settings_chain.ReadLayers(path, projectDirectory, enclosingDirectory, nil)
	if readConfigurationLayersError != nil {
		return nil, readConfigurationLayersError
	}
	return loadLayers(layers, root, registeredNames)
}

// loadLayers merges a chain already read, outermost base first, the project's own file last.
//
// # Reasons are required inside our tiers, and of our own sets
//
// A chain that reaches a `cohere:system-inc/*` set is one of ours (InOurTiers), and every off, every
// departure and every ignore in it says why, or the load is refused (settings_file.IgnoreEntriesOfLayers holds the
// ignores). Outside our tiers a project goes its own way (#bfxz13m): its own file may turn a rule off or change its
// options with no reason, and coverage counts each unreasoned off by rule so the choice stays visible. The
// sets cohere carries are ours wherever they are read, so an off, a departure or an ignore written in one is
// held to a reason in every chain.
func loadLayers(layers []settings_file.Layer, root string, registeredNames []string) (*Configuration, error) {
	layerPaths := make([]string, 0, len(layers))
	for _, layer := range layers {
		layerPaths = append(layerPaths, layer.Path)
	}
	inOurTiers := settings_file.InOurTiers(layerPaths)

	ignoreEntries, ignoreEntriesOfError := settings_file.IgnoreEntriesOfLayers(layers)
	if ignoreEntriesOfError != nil {
		return nil, ignoreEntriesOfError
	}

	loaded := &Configuration{
		Rules:      map[string]RuleSetting{},
		Root:       root,
		Departures: map[string]Departure{},
		OffReasons: map[string]OffReason{},
		// The base's first, as every layer's list concatenates.
		IgnoreEntries:  ignoreEntries,
		IgnorePatterns: settings_file.IgnorePatternsFrom(ignoreEntries),
	}
	declaredPlugins := map[string]bool{}
	pluginDeclaredBy := map[string]string{}
	reach := newRuleReach(registeredNames)
	ancestors := ancestorsByLayer(layers)
	// Which layer last wrote each top-level rule, so a rule two unrelated sets both configure is caught.
	writtenBy := map[string]string{}

	for index, written := range layers {
		// A rule cohere has retired is read as if the file didn't name it, before anything asks about its keys.
		layer, retired := withoutRetiredRules(written, reach)
		loaded.Retired = append(loaded.Retired, retired...)
		isBase := index < len(layers)-1
		if isBase && layer.Present["cohere"] {
			return nil, fmt.Errorf("lint config %s pins \"cohere\", and it is extended by %s: only the project's "+
				"own file may pin a release, since every project extending %s would inherit the pin. Move it "+
				"to the project's own file", layer.Path, layers[len(layers)-1].Path, layer.Path)
		}
		if (isBase || settings_file.IsSet(layer.Path)) && layer.Present["project"] {
			return nil, fmt.Errorf("lint config %s declares \"project\", and only a project's own file may say "+
				"what the project is: a set is never a project, and every project extending %s would inherit "+
				"the kind. Move it to the project's own file", layer.Path, layer.Path)
		}
		if (isBase || settings_file.IsSet(layer.Path)) && layer.Present["runtimes"] {
			return nil, fmt.Errorf("lint config %s declares \"runtimes\", and only a project's own file may say "+
				"which runtimes its files run in: a set is never a project, and every project extending %s would "+
				"inherit them. Move it to the project's own file", layer.Path, layer.Path)
		}
		if isBase && layer.Present["output"] {
			return nil, fmt.Errorf("lint config %s declares \"output\", and it is extended by %s: "+
				"the run reads \"output\" from the project's own file only, so the value would be ignored "+
				"silently. Keep \"output\" in the project's own file",
				layer.Path, layers[len(layers)-1].Path)
		}

		// What the layers below wrote, frozen before this one writes anything. Comparing against the
		// live map would let two spellings in this same file read as one inheriting from the other, in
		// whichever order Go's map iteration happened to yield them.
		fromBases := maps.Clone(loaded.Rules)
		saidBy := maps.Clone(writtenBy)
		departed := map[string]bool{}
		restated := newRestatedRules(layer)
		holdsToReasons := inOurTiers || settings_file.IsSet(layer.Path)
		if checkReasonsError := checkReasons(layer); checkReasonsError != nil {
			return nil, checkReasonsError
		}
		if refuseError := refuseKeysReachingNoRule(layer, reach); refuseError != nil {
			return nil, refuseError
		}
		for name, value := range layer.Raw.Rules {
			setting, parseRuleSettingError := parseRuleSetting(value)
			if parseRuleSettingError != nil {
				return nil, fmt.Errorf("rule %q in %s: %w", name, layer.Path, parseRuleSettingError)
			}

			inheritedName, inherited, isInherited, replacesInherited := inheritedRuleSetting(fromBases, name, reach)
			inheritedOffReason, inheritedIsReasoned := loaded.OffReasons[inheritedName]
			// Layers that do not extend one another are composed side by side, `cohere:react` beside
			// `cohere:next`. Each rule belongs to one of them: if both wrote it, which one wins would be
			// decided by the order of a list rather than by anyone's ruling, and neither file says so.
			if isInherited && !ancestors[layer.Path][writtenBy[inheritedName]] {
				return nil, fmt.Errorf("rule %q is configured by both %s and %s, and neither extends the other: "+
					"a rule belongs to one set, so configure it in one of them or in a file that extends both",
					name, writtenBy[inheritedName], layer.Path)
			}
			if isInherited {
				if setting.Options == nil {
					setting.Options = inherited.Options
				}
				if !sameRuleSetting(setting, inherited) {
					// Go whitespace: a reason in cohere's own lint config, which no JavaScript tool reads.
					reason := strings.TrimSpace(layer.Raw.Departures[name])
					switch {
					case reason != "":
						departed[name] = true
						loaded.Departures[name] = Departure{File: layer.Path, Reason: reason}
					case holdsToReasons:
						return nil, fmt.Errorf("lint config %s sets %q differently from the file it extends "+
							"and gives no reason: name it under \"departures\" with why this project "+
							"differs, or remove the line so the ruling it extends applies",
							layer.Path, name)
					}
					// Outside our tiers a departure with no reason is the project's own choice. It is not
					// recorded as one, since a departure prints with its reason, and an off among them still
					// counts in coverage as an off with no reason.
				} else if name == inheritedName || replacesInherited && reach.reachesEvery(inheritedName, name) {
					// A key that reaches a rule the inherited one doesn't says something of its own.
					restated.rows[name] = saidBy[inheritedName]
				}
				// The inherited key goes only when the new one reaches every rule it did: a respelling.
				// A twin keeps its own key, or the rule only the inherited key reached would be left
				// unconfigured and silently stop running.
				if replacesInherited {
					delete(loaded.Rules, inheritedName)
					delete(loaded.OffReasons, inheritedName)
				}
			}
			loaded.Rules[name] = setting
			writtenBy[name] = layer.Path

			switch {
			case setting.Severity != SeverityOff:
				delete(loaded.OffReasons, name)
			// Go whitespace: a reason in cohere's own lint config, which no JavaScript tool reads.
			case strings.TrimSpace(layer.Raw.Reasons[name]) != "":
				loaded.OffReasons[name] = OffReason{
					File: layer.Path,
					// Go whitespace: a reason in cohere's own lint config, which no JavaScript tool reads.
					Reason: strings.TrimSpace(layer.Raw.Reasons[name]),
				}
			case departed[name]:
				loaded.OffReasons[name] = OffReason{File: layer.Path, Reason: loaded.Departures[name].Reason}
			case isInherited && inheritedIsReasoned:
				// Restating an inherited off keeps the reason the file that ruled it gave.
				loaded.OffReasons[name] = inheritedOffReason
			default:
				delete(loaded.OffReasons, name)
			}
		}

		for _, plugin := range layer.Raw.Plugins {
			if !declaredPlugins[plugin] {
				declaredPlugins[plugin] = true
				pluginDeclaredBy[plugin] = layer.Path
				loaded.Plugins = append(loaded.Plugins, plugin)
			}
		}

		for overrideIndex, rawOverride := range layer.Raw.Overrides {
			override := Override{
				Files: rawOverride.Files,
				Rules: map[string]RuleSetting{},
				// Go whitespace: a reason in cohere's own lint config, which no JavaScript tool reads.
				Reason: strings.TrimSpace(rawOverride.Reason),
				File:   layer.Path,
			}
			coversEverything := CoversEveryFileOfItsKind(rawOverride.Files)
			for name, value := range rawOverride.Rules {
				setting, parseRuleSettingError := parseRuleSetting(value)
				if parseRuleSettingError != nil {
					return nil, fmt.Errorf(
						"override %d, rule %q in %s: %w",
						overrideIndex,
						name,
						layer.Path,
						parseRuleSettingError,
					)
				}
				override.Rules[name] = setting

				// An override that matches every file of its kind is a top-level rule written in another
				// place, so it departs from an inherited ruling exactly as a top-level entry would. api's
				// `["**/*.ts", "**/*.tsx"]` block turned off thirteen rulings the Nexus tier holds at error,
				// and with only top-level entries checked it loaded with no reason and printed nothing
				// (#25benkk). A scoped override, `**/generated/**` or `**/*.Test.ts`, stays a project's own
				// business and needs no reason.
				if !coversEverything {
					continue
				}
				inheritedName, inherited, isInherited, _ := inheritedRuleSetting(fromBases, name, reach)
				if !isInherited {
					continue
				}
				compared := setting
				if compared.Options == nil {
					compared.Options = inherited.Options
				}
				if sameRuleSetting(compared, inherited) {
					restated.overrides[name] = saidBy[inheritedName]
					continue
				}
				// Go whitespace: a reason in cohere's own lint config, which no JavaScript tool reads.
				reason := strings.TrimSpace(layer.Raw.Departures[name])
				if reason == "" && !holdsToReasons {
					continue
				}
				departed[name] = true
				if reason == "" {
					return nil, fmt.Errorf("lint config %s overrides %q for every file (%s) differently from the "+
						"file it extends and gives no reason: an override that matches every file is a "+
						"top-level rule, so name it under \"departures\" with why this project differs",
						layer.Path, name, strings.Join(rawOverride.Files, ", "))
				}
				loaded.Departures[name] = Departure{File: layer.Path, Reason: reason}
			}
			if rawOverride.RulesFrom == nil {
				loaded.Overrides = append(loaded.Overrides, override)
				continue
			}
			narrowing, setOverrides, narrowingOfError := narrowingOf(
				layer.Path,
				overrideIndex,
				rawOverride,
				root,
				registeredNames,
			)
			if narrowingOfError != nil {
				return nil, narrowingOfError
			}
			override.RulesFrom = rawOverride.RulesFrom
			override.narrowing = narrowing
			loaded.Overrides = append(loaded.Overrides, override)
			narrowingPosition := len(loaded.Overrides)
			for _, setOverride := range setOverrides {
				setOverride.within = narrowingPosition
				loaded.Overrides = append(loaded.Overrides, setOverride)
			}
		}

		for name := range layer.Raw.Departures {
			if !departed[name] && (settings_file.IsSet(layer.Path) || !restated.holds(name)) {
				return nil, fmt.Errorf("lint config %s names %q under \"departures\", but it sets that "+
					"rule the same as the file it extends, or not at all: remove the entry", layer.Path, name)
			}
		}
		if !settings_file.IsSet(layer.Path) {
			loaded.Restated = append(loaded.Restated, restated.found(departed)...)
		}
	}

	if refuseUnreasonedOffsError := refuseUnreasonedOffs(
		loaded,
		writtenBy,
		inOurTiers,
	); refuseUnreasonedOffsError != nil {
		return nil, refuseUnreasonedOffsError
	}

	// Applied after every layer's rules, and reading them: an explicit line is a decision and a
	// default is not, so `RulesFromPlugins` skips any rule already named. Seeding before would let a
	// default overwrite a deliberate `off`.
	loaded.ruleWriters = maps.Clone(writtenBy)
	for name, setting := range RulesFromPlugins(loaded.Plugins, loaded.Rules) {
		loaded.Rules[name] = setting
		loaded.ruleWriters[name] = pluginDeclaredBy[pluginContributing(name)]
	}
	for _, override := range loaded.Overrides {
		for name := range override.Rules {
			if _, written := loaded.ruleWriters[name]; !written {
				loaded.ruleWriters[name] = override.File
			}
		}
	}

	mergedSettings, settingsOfError := settingsOf(layers, ancestors)
	if settingsOfError != nil {
		return nil, settingsOfError
	}
	loaded.Settings = mergedSettings

	loaded.ProjectKind = project_kind.Application
	if own := layers[len(layers)-1]; own.Present["project"] {
		if !slices.Contains(project_kind.Kinds, own.Raw.Project) {
			return nil, fmt.Errorf("lint config %s declares \"project\" as %q, and a project is %q or %q",
				own.Path, own.Raw.Project, project_kind.Application, project_kind.Library)
		}
		loaded.ProjectKind = own.Raw.Project
	}

	if own := layers[len(layers)-1]; own.Present["runtimes"] {
		runtimes, runtimesOfError := runtimesOf(own)
		if runtimesOfError != nil {
			return nil, runtimesOfError
		}
		loaded.Runtimes = runtimes
	}

	if own := layers[len(layers)-1]; own.Present["cohere"] {
		versionRange, parseVersionRangeError := ParseVersionRange(own.Raw.Cohere)
		if parseVersionRangeError != nil {
			return nil, fmt.Errorf("lint config %s: %w", own.Path, parseVersionRangeError)
		}
		// Kept rather than returned, so a nested repository's load can report it where the run's own refuses it
		// (LoadFor, LoadNestedFor).
		loaded.unmetPin = checkCoherePin(own.Path, versionRange)
		loaded.CohereVersion = &versionRange
	}

	loaded.Sources = settings_file.SourcesOfLayers(layers)
	loaded.SourceDigests = settings_file.SourceDigestsOfLayers(layers)
	loaded.Detection = layers[len(layers)-1].Detection
	loaded.reach = reach
	return loaded, nil
}

// narrowingOf is what an override's `rulesFrom` narrows its files' lint to: the rules each named set configures,
// and the set's own overrides, which then apply within the block's files as they would to a project extending the
// set. Each set is loaded on its own, through its own extends chain, as `extends` reads it.
//
// The rules taken are the ones a file of the set's chain wrote or turned on by declaring a plugin. The core
// correctness rules every load contributes with no file naming them (PluginDefaultRules' `eslint`) are the
// binary's rather than the set's, so a file narrowed to cohere:adamic runs cohere:adamic's rules and those alone.
//
// Refused at load: a block with no reason, since a narrowing turns off every ruling but the named sets' for its
// files and a reader must be told why; a list naming nothing; a name that is not a `cohere:` set, which is all the
// field reads; a set cohere does not carry; two sets ruling one rule differently, since which one won would be
// decided by the order of a list; and a narrowing written in a set, which composes through `extends` instead.
func narrowingOf(
	path string,
	overrideIndex int,
	rawOverride settings_file.RawOverride,
	root string,
	registeredNames []string,
) (map[string]RuleSetting, []Override, error) {
	where := fmt.Sprintf("lint config %s: override %d", path, overrideIndex)
	if settings_file.IsSet(path) {
		return nil, nil, fmt.Errorf("%s names \"rulesFrom\", and a rule set composes other sets through "+
			"\"extends\": remove it", where)
	}
	if len(rawOverride.RulesFrom) == 0 {
		return nil, nil, fmt.Errorf("%s names no set under \"rulesFrom\", which would turn every rule off for its "+
			"files: name the sets whose rules they keep, or remove the key", where)
	}
	for _, name := range rawOverride.RulesFrom {
		if !settings_file.IsSet(name) {
			setNames, setNamesError := settings_chain.SetNames()
			if setNamesError != nil {
				return nil, nil, fmt.Errorf("%s names %q under \"rulesFrom\", which takes only the rule sets cohere "+
					"carries, and %w", where, name, setNamesError)
			}
			return nil, nil, fmt.Errorf(
				"%s names %q under \"rulesFrom\", which takes only the rule sets cohere "+
					"carries, each named %s<name>: %s",
				where,
				name,
				settings_file.SetPrefix,
				strings.Join(setNames, ", "),
			)
		}
	}
	// Go whitespace: a reason in cohere's own lint config, which no JavaScript tool reads.
	if strings.TrimSpace(rawOverride.Reason) == "" {
		return nil, nil, fmt.Errorf("%s narrows its files to %s under \"rulesFrom\" and gives no reason: every "+
			"other rule is off for them, so say why under \"reason\", in a sentence", where,
			strings.Join(rawOverride.RulesFrom, ", "))
	}
	narrowing := map[string]RuleSetting{}
	writtenBy := map[string]string{}
	var setOverrides []Override
	for _, name := range rawOverride.RulesFrom {
		setLayers, readConfigurationLayersError := settings_chain.ReadLayers(name, "", "", nil)
		if readConfigurationLayersError != nil {
			return nil, nil, fmt.Errorf("%s names %q under \"rulesFrom\": %w", where, name,
				readConfigurationLayersError)
		}
		setLayerPaths := map[string]bool{}
		for _, setLayer := range setLayers {
			setLayerPaths[setLayer.Path] = true
		}
		set, loadLayersError := loadLayers(setLayers, root, registeredNames)
		if loadLayersError != nil {
			return nil, nil, fmt.Errorf("%s names %q under \"rulesFrom\": %w", where, name, loadLayersError)
		}
		ruleNames := make([]string, 0, len(set.Rules))
		for ruleName := range set.Rules {
			ruleNames = append(ruleNames, ruleName)
		}
		sort.Strings(ruleNames)
		for _, ruleName := range ruleNames {
			if !setLayerPaths[set.ruleWriters[ruleName]] {
				continue
			}
			setting := set.Rules[ruleName]
			if earlier, named := writtenBy[ruleName]; named && !sameRuleSetting(narrowing[ruleName], setting) {
				return nil, nil, fmt.Errorf("%s names %s and %s under \"rulesFrom\", and they configure %q "+
					"differently: which one applied would be decided by the order of the list, so name one",
					where, earlier, name, ruleName)
			}
			narrowing[ruleName] = setting
			writtenBy[ruleName] = name
		}
		setOverrides = append(setOverrides, set.Overrides...)
	}
	return narrowing, setOverrides, nil
}

// settingsOf is the chain's `settings`, merged by plugin namespace, the outermost base first: a file's
// block for a namespace replaces the block the files it extends wrote for it, whole, or nil when no file
// writes `settings`.
//
// Whole rather than key by key, as a rule entry replaces the inherited one: a project that writes its
// own better-tailwindcss block gets exactly the block it wrote, and the set's entryPoint cannot reach
// into it unseen. Two layers that do not extend one another and both write a namespace are refused, as
// for a rule (loadLayers), since which one won would be decided by the order of a list.
//
// Every cache that keys on settings keys on the bytes of each source in the chain (SourceContents), and
// an embedded set's bytes are among them, so a set's settings are in every key a project's are.
func settingsOf(
	layers []settings_file.Layer,
	ancestors map[string]map[string]bool,
) (map[string]json.RawMessage, error) {
	var merged map[string]json.RawMessage
	writtenBy := map[string]string{}
	for _, layer := range layers {
		if layer.Raw.Settings == nil {
			continue
		}
		if merged == nil {
			merged = map[string]json.RawMessage{}
		}
		namespaces := make([]string, 0, len(layer.Raw.Settings))
		for namespace := range layer.Raw.Settings {
			namespaces = append(namespaces, namespace)
		}
		sort.Strings(namespaces)
		for _, namespace := range namespaces {
			if writer, written := writtenBy[namespace]; written && !ancestors[layer.Path][writer] {
				return nil, fmt.Errorf("settings[%q] is written by both %s and %s, and neither extends the "+
					"other: a namespace's settings belong to one file, so write them in one of them or in a "+
					"file that extends both", namespace, writer, layer.Path)
			}
			merged[namespace] = layer.Raw.Settings[namespace]
			writtenBy[namespace] = layer.Path
		}
	}
	return merged, nil
}

// ancestorsByLayer is every layer each layer extends, directly or through others, keyed by path.
func ancestorsByLayer(layers []settings_file.Layer) map[string]map[string]bool {
	extendedByPath := make(map[string][]string, len(layers))
	for _, layer := range layers {
		extendedByPath[layer.Path] = layer.Extended
	}
	ancestors := make(map[string]map[string]bool, len(layers))
	var collect func(path string, into map[string]bool)
	collect = func(path string, into map[string]bool) {
		for _, extended := range extendedByPath[path] {
			if !into[extended] {
				into[extended] = true
				collect(extended, into)
			}
		}
	}
	for _, layer := range layers {
		ancestors[layer.Path] = map[string]bool{}
		collect(layer.Path, ancestors[layer.Path])
	}
	return ancestors
}

// inheritedRuleSetting finds the entry an earlier layer wrote for the same ruling as name, and says
// whether name replaces that entry outright.
//
// The same key is always the same ruling. A different spelling is the same ruling when the two keys
// reach a registered rule in common (see sameRuling), so a project cannot step around the ruling it extends
// by spelling the key differently. Without registered names only the same key matches.
func inheritedRuleSetting(
	rules map[string]RuleSetting,
	name string,
	reach *ruleReach,
) (string, RuleSetting, bool, bool) {
	if setting, found := rules[name]; found {
		return name, setting, true, true
	}
	matches := make([]string, 0, 1)
	for inheritedName := range rules {
		if reach.sameRuling(inheritedName, name) {
			matches = append(matches, inheritedName)
		}
	}
	if len(matches) == 0 {
		return "", RuleSetting{}, false, false
	}
	// Sorted so two spellings in one base resolve the same way on every run.
	sort.Strings(matches)
	inheritedName := matches[0]
	return inheritedName, rules[inheritedName], true, reach.reachesEvery(name, inheritedName)
}

func newRuleReach(registeredNames []string) *ruleReach {
	return &ruleReach{registeredNames: registeredNames, byKey: map[string]map[string]bool{}}
}

// wholeTreePattern is a glob that names no directory and no file name, only an extension or nothing
// at all: `**/*`, `**/*.ts`, `**/*.{ts,tsx}`. It matches every file of its kind wherever the file sits,
// which is decided by its shape rather than guessed from a file listing. `**/*.Test.ts` names part of a
// file name and `source/**/*.ts` names a directory, so neither is one.
var wholeTreePattern = regexp.MustCompile(`^\*\*/\*(\.[A-Za-z0-9]+|\.\{[A-Za-z0-9]+(,[A-Za-z0-9]+)*\})?$`)

// CoversEveryFileOfItsKind reports whether every pattern of an override is a whole-tree pattern, so
// the override applies to every file of the kinds it names.
func CoversEveryFileOfItsKind(patterns []string) bool {
	if len(patterns) == 0 {
		return false
	}
	for _, pattern := range patterns {
		if !wholeTreePattern.MatchString(pattern) {
			return false
		}
	}
	return true
}

// sameRuleSetting reports whether two settings run the rule identically: one severity, and options
// equal element by element after compaction, so whitespace in the JSON is not a departure.
func sameRuleSetting(left RuleSetting, right RuleSetting) bool {
	if left.Severity != right.Severity || len(left.Options) != len(right.Options) {
		return false
	}
	for index := range left.Options {
		if compactJson(left.Options[index]) != compactJson(right.Options[index]) {
			return false
		}
	}
	return true
}

// compactJson renders a raw element without insignificant whitespace, or as written if it does not
// parse, which parseRuleSetting has already ruled out.
func compactJson(raw json.RawMessage) string {
	var buffer bytes.Buffer
	if compactError := json.Compact(&buffer, raw); compactError != nil {
		return string(raw)
	}
	return buffer.String()
}

// checkReasons refuses a `reasons` entry that explains nothing: one with no sentence, one for a rule the
// file does not turn off at top level, and one for an off the file already explains under `departures`.
//
// The second is the guard that keeps the list from rotting. A reason left behind after its rule was
// turned back on, or written for a rule another file turns off, reads as a decision while deciding
// nothing, exactly as a departure that departs from nothing would.
func checkReasons(layer settings_file.Layer) error {
	names := make([]string, 0, len(layer.Raw.Reasons))
	for name := range layer.Raw.Reasons {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		// Go whitespace: a reason in cohere's own lint config, which no JavaScript tool reads.
		if strings.TrimSpace(layer.Raw.Reasons[name]) == "" {
			return fmt.Errorf("lint config %s names %q under \"reasons\" and gives no reason: say why the "+
				"rule is off, in a sentence", layer.Path, name)
		}
		value, written := layer.Raw.Rules[name]
		turnsOff := false
		if written {
			setting, parseRuleSettingError := parseRuleSetting(value)
			turnsOff = parseRuleSettingError == nil && setting.Severity == SeverityOff
		}
		if !turnsOff {
			return fmt.Errorf("lint config %s names %q under \"reasons\", but it does not turn that rule "+
				"off in its own top-level rules: a reason belongs to the file whose off it explains, so "+
				"remove the entry", layer.Path, name)
		}
		if _, departs := layer.Raw.Departures[name]; departs {
			return fmt.Errorf("lint config %s names %q under both \"reasons\" and \"departures\": the "+
				"departure's reason already says why this file turns it off, so remove the \"reasons\" entry",
				layer.Path, name)
		}
	}
	return nil
}

// refuseKeysReachingNoRule refuses a rule key, at top level or in an override, that configures no registered
// rule: a typo, a name a rule was renamed from, or a rule only a newer cohere has (#yv90vjs).
//
// Such a key loaded, resolved to nothing, and the run read green with its ruling applied nowhere: an `error`
// enforcing nothing, an `off` recording a decision about no rule. Only `--verbose` said so, and only of
// top-level keys. It is the silent drop settings_file.CheckTopLevelKeys refuses, one level down, and refused rather
// than warned of for the reason given there. cohere-go refuses an unknown key in its `go` block at load, and
// cohere-swift one in its `swift` block; this is the TypeScript loader's.
//
// Asked through reach, which asks KeyReachesRule, the resolver's own test, so a key refused here is exactly
// one the resolver could never apply. `unused-disable` and `consistency-no-abbreviated-folder-name` are the linter's
// own checks rather than rules (IsLinterCheck), and pass.
// `reasons` and `departures` need no check of their own: an entry in either must name a key the same file
// writes under "rules" (checkReasons, and the departures check in loadLayers), and that key is judged here.
//
// Load knows no registered names, so it judges nothing: every command load goes through LoadFor.
func refuseKeysReachingNoRule(layer settings_file.Layer, reach *ruleReach) error {
	if reach.registeredNames == nil {
		return nil
	}
	if unknown := keysReachingNoRule(layer.Raw.Rules, reach); len(unknown) > 0 {
		return unknownRuleKeysError("lint config "+layer.Path, unknown)
	}
	for overrideIndex, rawOverride := range layer.Raw.Overrides {
		if unknown := keysReachingNoRule(rawOverride.Rules, reach); len(unknown) > 0 {
			return unknownRuleKeysError(fmt.Sprintf("lint config %s: override %d", layer.Path, overrideIndex), unknown)
		}
	}
	return nil
}

// unknownRuleKeysError is the refusal of keys that reach no rule, one sentence for a top-level block and an
// override alike, where saying which block.
func unknownRuleKeysError(where string, unknown []string) error {
	names := "that name"
	if len(unknown) > 1 {
		names = "those names"
	}
	return fmt.Errorf("%s names %s under \"rules\", and this cohere registers no rule by %s: the setting would "+
		"load and apply to nothing, so the run would read as enforcing it. Correct the name (cohere --rules "+
		"lists every rule), or remove the entry", where, strings.Join(settings_file.QuoteEach(unknown), ", "), names)
}

// keysReachingNoRule is every key of rules that reaches no registered rule, sorted, so one refusal names
// them all and names them in the same order on every run.
func keysReachingNoRule(rules map[string]json.RawMessage, reach *ruleReach) []string {
	var unknown []string
	for key := range rules {
		if IsLinterCheck(key) || len(reach.of(key)) > 0 {
			continue
		}
		unknown = append(unknown, key)
	}
	sort.Strings(unknown)
	return unknown
}

// refuseUnreasonedOffs refuses a chain that turns a rule off at top level with no file saying why.
//
// An off with no reason is an allowance: it reads as a decision while recording none, and the next
// reader cannot tell a ruling from a rule somebody wanted quiet. Coverage printed each one while the sets
// and repositories were given their reasons; once every one carried a reason, the standard became a
// refusal so it cannot rot back (#2qq4yr7). The error names each rule and the file that turned it off, so
// the fix is one entry under that file's "reasons".
//
// Inside our tiers, and in the sets cohere carries. Outside them an off in the project's own files is
// its choice to make (#bfxz13m), and coverage counts it rather than the load refusing it.
func refuseUnreasonedOffs(loaded *Configuration, writtenBy map[string]string, inOurTiers bool) error {
	var unreasoned []string
	for name, setting := range loaded.Rules {
		if setting.Severity != SeverityOff {
			continue
		}
		if _, reasoned := loaded.OffReasons[name]; reasoned {
			continue
		}
		if !inOurTiers && !settings_file.IsSet(writtenBy[name]) {
			continue
		}
		unreasoned = append(unreasoned, fmt.Sprintf("%q in %s", name, writtenBy[name]))
	}
	if len(unreasoned) == 0 {
		return nil
	}
	sort.Strings(unreasoned)
	return fmt.Errorf("lint config turns off %s with no reason: an off that says nothing reads as an "+
		"allowance, so name each under \"reasons\" in the file that turns it off, with why, in a sentence",
		strings.Join(unreasoned, ", "))
}

// parseRuleSetting decodes the two shapes a rule value takes: a bare severity, or an array of the
// severity followed by every option element, which is ESLint's `[severity, ...options]`.
//
// Every element after the severity is kept. Whether a rule accepts that many is decided by
// `OptionsRegistry.Decode`, which knows each rule's arity; this layer does not, so the one thing it
// must not do is decide by truncating.
func parseRuleSetting(value json.RawMessage) (RuleSetting, error) {
	var severityName string
	if decodeError := json.Unmarshal(value, &severityName); decodeError == nil {
		severity, parseSeverityError := parseSeverity(severityName)
		return RuleSetting{Severity: severity}, parseSeverityError
	}

	var tuple []json.RawMessage
	if decodeError := json.Unmarshal(value, &tuple); decodeError != nil {
		return RuleSetting{}, fmt.Errorf(
			"expected a severity string or a [severity, ...options] array, got %s",
			settings_file.Truncate(string(value)),
		)
	}
	if len(tuple) == 0 {
		return RuleSetting{}, fmt.Errorf("empty rule configuration array")
	}

	if decodeError := json.Unmarshal(tuple[0], &severityName); decodeError != nil {
		return RuleSetting{}, fmt.Errorf(
			"first element is not a severity string: %s",
			settings_file.Truncate(string(tuple[0])),
		)
	}
	severity, parseSeverityError := parseSeverity(severityName)
	if parseSeverityError != nil {
		return RuleSetting{}, parseSeverityError
	}

	setting := RuleSetting{Severity: severity}
	if len(tuple) > 1 {
		setting.Options = tuple[1:]
	}
	return setting, nil
}

// parseSeverity accepts the spellings the config files use, and refuses the rest loudly.
//
// An unrecognized severity silently treated as "off" is the worst available outcome: a typo in a
// rule name's severity would disable that rule across the whole tree with nothing reporting it.
func parseSeverity(name string) (Severity, error) {
	switch strings.ToLower(name) {
	case "off", "allow":
		return SeverityOff, nil
	case "warn", "warning":
		return SeverityWarn, nil
	case "error", "deny":
		return SeverityError, nil
	}
	return SeverityOff, fmt.Errorf("unknown severity %q (expected off, warn, or error)", name)
}

// pluginDefaultRules builds the table. See PluginDefaultRules for why it is a table.
//
// These 41 entries were derived from a captured inventory of what oxlint's `plugins` declarations
// turn on without any rules block naming them, proven at capture time by planting violations rather
// than by reading a config. That inventory is deleted and this table is now the only record of it,
// which is a deliberate trade: the catalog was a frozen snapshot, so the test that pinned this
// against it could only ever catch a hand-edit here, never real upstream drift.
//
// What that means for a change: adding or removing an entry is no longer checked by anything. If
// oxlint's defaults move, the way to find out is to plant a violation for the rule and see whether
// the gate reports it with no config entry naming it -- the same probe that produced this list.
func pluginDefaultRules() map[string]string {
	return map[string]string{
		"constructor-super":                   PluginEslint,
		"getter-return":                       PluginEslint,
		"no-caller":                           PluginEslint,
		"no-class-assign":                     PluginEslint,
		"no-const-assign":                     PluginEslint,
		"no-dupe-class-members":               PluginEslint,
		"no-eval":                             PluginEslint,
		"no-func-assign":                      PluginEslint,
		"no-import-assign":                    PluginEslint,
		"no-iterator":                         PluginEslint,
		"no-new-native-nonconstructor":        PluginEslint,
		"no-obj-calls":                        PluginEslint,
		"no-setter-return":                    PluginEslint,
		"no-this-before-super":                PluginEslint,
		"no-unsafe-negation":                  PluginEslint,
		"no-with":                             PluginEslint,
		"react/forward-ref-uses-ref":          "react",
		"react/jsx-no-duplicate-props":        "react",
		"react/jsx-no-undef":                  "react",
		"react/jsx-props-no-spread-multi":     "react",
		"react/no-children-prop":              "react",
		"react/no-danger-with-children":       "react",
		"react/no-did-mount-set-state":        "react",
		"react/no-did-update-set-state":       "react",
		"react/no-direct-mutation-state":      "react",
		"react/no-find-dom-node":              "react",
		"react/no-is-mounted":                 "react",
		"react/no-render-return-value":        "react",
		"react/no-string-refs":                "react",
		"react/no-this-in-sfc":                "react",
		"react/no-unescaped-entities":         "react",
		"react/no-unsafe":                     "react",
		"react/no-will-update-set-state":      "react",
		"react/void-dom-elements-no-children": "react",
		"react-hooks/void-use-memo":           "react-hooks",
		"@typescript-eslint/no-array-delete":  "@typescript-eslint",
		"@typescript-eslint/no-for-in-array":  "@typescript-eslint",
		"@typescript-eslint/no-implied-eval":  "@typescript-eslint",
		"@typescript-eslint/no-unnecessary-parameter-property-assignment": "@typescript-eslint",
		"@typescript-eslint/no-unsafe-unary-minus":                        "@typescript-eslint",
		"@typescript-eslint/no-useless-empty-export":                      "@typescript-eslint",
	}
}
