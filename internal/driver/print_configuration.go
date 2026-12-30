package driver

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/next_js"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/registry"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

type printedOverride struct {
	Index  int                          `json:"index"`
	File   string                       `json:"file"`
	Files  []string                     `json:"files"`
	Reason string                       `json:"reason"`
	Rules  map[string][]json.RawMessage `json:"rules"`
}

// printedRuntime is one runtime the project names, and whether the file asked about is one of its roots. Which
// runtimes hold the file and load it at run time join this once each runtime's program is built (#zbed9xx).
type printedRuntime struct {
	Name          string               `json:"name"`
	Configuration string               `json:"configuration"`
	Roots         []printedRuntimeRoot `json:"roots"`
	Root          bool                 `json:"root"`
}

type printedRuntimeRoot struct {
	Glob      string `json:"glob,omitempty"`
	Directive string `json:"directive,omitempty"`
}

type printedDeparture struct {
	File   string `json:"file"`
	Reason string `json:"reason"`
}

// writeResolvedConfiguration answers language questions from the same program the lint run builds.
// Globals come from TypeScript declarations, including the selected standard libraries; naming the
// declaration files explains their origin without pretending ESLint's writable/readonly knob exists.
func writeResolvedConfiguration(
	out *bufio.Writer,
	lintConfiguration *settings.Configuration,
	resolved settings.Resolved,
	location projectLocation,
	path string,
) error {
	base := optionsBase(nil, lintConfiguration, location.Root)
	if checkSettingsError := registry.CheckSettings(base); checkSettingsError != nil {
		return fmt.Errorf("validating the lint config: %w", checkSettingsError)
	}
	settings, settingsForFileError := settingsForFile(base, resolved, rule.RegisteredSettings())
	if settingsForFileError != nil {
		return settingsForFileError
	}
	graph, buildError := program.Build(
		program.Options{
			ConfigurationFileName: location.ConfigurationFileName,
			FallbackModules:       cohereFallbackModules(),
			CurrentDirectory:      location.Root,
			SingleThreaded:        true,
		},
	)
	if buildError != nil {
		return buildError
	}
	absolutePath := path
	if !tspath.IsRootedDiskPath(path) {
		absolutePath = absoluteFrom(lintConfiguration.Root, path)
	}
	absolutePath = location.placedUnderRoot(absolutePath)
	source := graph.Program.GetSourceFile(tspath.RootedFilePath(absolutePath))
	if source == nil {
		return fmt.Errorf("%s does not belong to %s", absolutePath, graph.ConfigurationFileName)
	}
	sourceType := "script"
	if ast.IsExternalModule(source) {
		sourceType = "module"
	} else if source.CommonJSModuleIndicator != nil {
		sourceType = "commonjs"
	}
	globals := map[string][]string{}
	checker, release := graph.CheckerForFile(context.Background(), source)
	defer release()
	for _, symbol := range checker.GetSymbolsInScope(source.AsNode(), ast.SymbolFlagsValue) {
		global := checker.GetGlobalSymbol(symbol.Name(), ast.SymbolFlagsValue, nil)
		if global == nil {
			continue
		}
		declarations := []string{}
		for _, declaration := range global.Declarations() {
			if file := ast.GetSourceFileOfNode(declaration); file != nil {
				declarations = append(declarations, string(file.FileName()))
			}
		}
		slices.Sort(declarations)
		globals[symbol.Name()] = slices.Compact(declarations)
	}
	overrides := []printedOverride{}
	for _, index := range resolved.MatchedOverrideIndices() {
		override := lintConfiguration.Overrides[index]
		rules := map[string][]json.RawMessage{}
		for name, setting := range override.Rules {
			rules[name] = append(
				[]json.RawMessage{json.RawMessage(strconv.Itoa(int(setting.Severity)))},
				setting.Options...,
			)
		}
		overrides = append(overrides, printedOverride{
			Index:  index,
			File:   override.File,
			Files:  override.Files,
			Reason: override.Reason,
			Rules:  rules,
		})
	}
	runtimes := []printedRuntime{}
	for _, runtime := range lintConfiguration.Runtimes {
		roots := make([]printedRuntimeRoot, 0, len(runtime.Roots))
		for _, root := range runtime.Roots {
			roots = append(roots, printedRuntimeRoot{Glob: root.Glob, Directive: root.Directive})
		}
		runtimes = append(runtimes, printedRuntime{
			Name:          runtime.Name,
			Configuration: runtime.Configuration,
			Roots:         roots,
			Root: lintConfiguration.Rooted(runtime, absolutePath, func(directive string) bool {
				return next_js.HasFileDirective(source, directive)
			}),
		})
	}
	departures := map[string]printedDeparture{}
	for name, departure := range lintConfiguration.Departures {
		departures[name] = printedDeparture{File: departure.File, Reason: departure.Reason}
	}
	// Struct field order fixes the public top-level order; encoding/json sorts every map's keys.
	document := struct {
		// ExtendsFrom says where the project's sets came from when the library it stands on gave them, since no
		// settings file of the project names them.
		ExtendsFrom     string                     `json:"extendsFrom,omitempty"`
		Settings        map[string]json.RawMessage `json:"settings"`
		LanguageOptions struct {
			SourceType string              `json:"sourceType"`
			Target     string              `json:"target"`
			Tsconfig   string              `json:"tsconfig"`
			Globals    map[string][]string `json:"globals"`
		} `json:"languageOptions"`
		Overrides []printedOverride `json:"overrides"`
		// Runtimes is the project's runtimes, left out for a project that names none, so a run with no runtimes
		// prints what it always has.
		Runtimes    []printedRuntime            `json:"runtimes,omitempty"`
		Departures  map[string]printedDeparture `json:"departures"`
		RuleAliases map[string]string           `json:"ruleAliases"`
		// UnusedDisable is the child's dead-directive check, set under `unused-disable` in a config's rules
		// but not a registered rule, so it stands apart from Rules, which --rules can always answer for. It
		// is ESLint's linterOptions.reportUnusedDisableDirectives, as a severity.
		UnusedDisable int                          `json:"unusedDisable"`
		Rules         map[string][]json.RawMessage `json:"rules"`
	}{
		ExtendsFrom:   lintConfiguration.SetsAccount(),
		Settings:      settings,
		Overrides:     overrides,
		Runtimes:      runtimes,
		Departures:    departures,
		RuleAliases:   resolved.RuleAliases(registeredRuleNames()),
		UnusedDisable: int(resolved.UnusedDisableSeverity()),
		Rules:         resolvedConfigurationRules(resolved),
	}
	document.LanguageOptions.SourceType = sourceType
	document.LanguageOptions.Target = strings.ToLower(graph.Program.Options().GetEmitScriptTarget().String())
	document.LanguageOptions.Tsconfig = graph.ConfigurationFileName
	document.LanguageOptions.Globals = globals
	encoder := json.NewEncoder(out)
	encoder.SetIndent("", "  ")
	return encoder.Encode(document)
}

// settingsForFile asks the registered readers which keys enabled rules consume. Settings keep their
// configured values (paths are relative to ConfigDirectory), rather than mixing in a rule's own
// options or inventing plugin defaults. A later settings reader needs no change to this command.
func settingsForFile(
	base rule.OptionsBase,
	resolved settings.Resolved,
	registrations []rule.SettingsRegistration,
) (map[string]json.RawMessage, error) {
	settings := map[string]json.RawMessage{}
	for _, registration := range registrations {
		for _, namespace := range registration.Namespaces {
			raw, written := base.Settings[namespace]
			if !written {
				continue
			}
			parts, splitError := registration.Split(raw)
			if splitError != nil {
				return nil, fmt.Errorf("settings[%q]: %w", namespace, splitError)
			}
			read := map[string]json.RawMessage{}
			for name, part := range parts {
				if !resolved.Enabled(name) {
					continue
				}
				var keys map[string]json.RawMessage
				if decodeError := json.Unmarshal(part, &keys); decodeError != nil {
					return nil, fmt.Errorf("settings[%q], as %s reads it: %w", namespace, name, decodeError)
				}
				for key, value := range keys {
					read[key] = value
				}
			}
			if len(read) > 0 {
				encoded, encodeError := json.Marshal(read)
				if encodeError != nil {
					return nil, encodeError
				}
				settings[namespace] = encoded
			}
		}
	}
	return settings, nil
}

// resolvedConfigurationRules preserves the registered-rule view and adds this file's alternate configuration
// spellings. Every name in it is a registered rule or reaches one.
func resolvedConfigurationRules(resolved settings.Resolved) map[string][]json.RawMessage {
	rules := map[string][]json.RawMessage{}
	for _, registered := range registry.All() {
		status, setting := resolved.StatusOf(registered.Name)
		var severity int
		switch status {
		case settings.StatusEnabled:
			severity = int(setting.Severity)
		case settings.StatusScopedOff:
			severity = 0
		default:
			continue
		}
		entry := []json.RawMessage{json.RawMessage(strconv.Itoa(severity))}
		entry = append(entry, setting.Options...)
		rules[registered.Name] = entry
	}
	for alias, name := range resolved.RuleAliases(registeredRuleNames()) {
		if entry, found := rules[name]; found {
			rules[alias] = entry
		}
	}
	return rules
}
