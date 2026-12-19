package tailwind

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"sort"
	"strconv"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	tailwindcollapse "github.com/system-inc/cohere/internal/typescript_language/rules/tailwind/collapse"
	"github.com/system-inc/cohere/internal/typescript_language/tailwind_entry_point"
)

// decodeTailwindOptionsAt decodes a better-tailwindcss rule's options and anchors their paths at the
// config's directory. A bare severity decodes to the defaults, still anchored.
//
// The project's settings["better-tailwindcss"] sit between the defaults and the rule's own options,
// as upstream's createRule merges them (utils/rule.js at 4.7.0): defaults, then settings, then
// options, each key replacing the one before it whole. The rule's own element is decoded strictly
// first, so its errors are its own, and the settings are merged after: the keys of them this rule
// declares, overlaid by every key the element wrote. registry.CheckSettings has already refused a
// settings key no rule reads and a value a rule would refuse, before any rule decodes.
func decodeTailwindOptionsAt[Options any, Settled interface {
	*Options
	anchorAt(directory string)
	compileClassLiterals() error
}]() func(raw []byte, base rule.OptionsBase) (Options, error) {
	keys := map[string]bool{}
	for _, key := range rule.OptionKeys[Options]() {
		keys[key] = true
	}
	return func(raw []byte, base rule.OptionsBase) (Options, error) {
		var decoded Options
		merged := map[string]json.RawMessage{}
		if settings := tailwind_entry_point.SettingsIn(base.Settings); len(settings) > 0 {
			var written map[string]json.RawMessage
			if decodeError := json.Unmarshal(settings, &written); decodeError != nil {
				return decoded, fmt.Errorf(
					"decoding settings[%q]: %w",
					tailwind_entry_point.SettingsNamespaces[0],
					decodeError,
				)
			}
			for key, value := range written {
				if keys[key] {
					merged[key] = value
				}
			}
		}
		if len(raw) > 0 {
			if unmarshalOptionsError := rule.UnmarshalOptions(raw, &decoded); unmarshalOptionsError != nil {
				return decoded, fmt.Errorf("reading its options: %w", unmarshalOptionsError)
			}
			var own map[string]json.RawMessage
			if decodeError := json.Unmarshal(raw, &own); decodeError != nil {
				return decoded, fmt.Errorf("reading its options: %w", decodeError)
			}
			maps.Copy(merged, own)
		}
		if len(merged) > 0 {
			encoded, encodeError := json.Marshal(merged)
			if encodeError != nil {
				return decoded, fmt.Errorf("merging the settings into its options: %w", encodeError)
			}
			decoded = *new(Options)
			if unmarshalOptionsError := rule.UnmarshalOptions(encoded, &decoded); unmarshalOptionsError != nil {
				return decoded, fmt.Errorf("reading its options with the settings merged: %w", unmarshalOptionsError)
			}
		}
		anchor := base.ConfigurationDirectory
		if anchor == "" {
			anchor = base.ProjectRoot
		}
		Settled(&decoded).anchorAt(anchor)
		// Checked and compiled here, once per configuration selection, rather than by the rule on every
		// file.
		if compileClassLiteralsError := Settled(&decoded).compileClassLiterals(); compileClassLiteralsError != nil {
			return decoded, fmt.Errorf("reading its options: %w", compileClassLiteralsError)
		}
		return decoded, nil
	}
}

// tailwindOptionKeys is the keys each better-tailwindcss rule's options declare, by rule name, filled
// at registration.
var tailwindOptionKeys = map[string]map[string]bool{}

// splitTailwindSettings hands each better-tailwindcss rule the keys of the settings it declares, and
// refuses every key none of them declares. An upstream option not ported yet is one of those: it is
// refused here exactly as it is in a rule's own element, until its port lands.
func splitTailwindSettings(raw []byte) (map[string]json.RawMessage, error) {
	var written map[string]json.RawMessage
	if decodeError := json.Unmarshal(raw, &written); decodeError != nil {
		return nil, fmt.Errorf("expected an object of better-tailwindcss options: %w", decodeError)
	}
	parts := map[string]map[string]json.RawMessage{}
	read := map[string]bool{}
	for ruleName, keys := range tailwindOptionKeys {
		for key, value := range written {
			if keys[key] {
				if parts[ruleName] == nil {
					parts[ruleName] = map[string]json.RawMessage{}
				}
				parts[ruleName][key] = value
				read[key] = true
			}
		}
	}
	var unread []string
	for key := range written {
		if !read[key] {
			unread = append(unread, strconv.Quote(key))
		}
	}
	if len(unread) > 0 {
		sort.Strings(unread)
		return nil, fmt.Errorf("no better-tailwindcss rule cohere runs reads %s, so it would be ignored "+
			"silently. An upstream option cohere has not ported yet is refused until it is, as it is in a "+
			"rule's own options", strings.Join(unread, ", "))
	}
	encoded := make(map[string]json.RawMessage, len(parts))
	for ruleName, part := range parts {
		bytes, encodeError := json.Marshal(part)
		if encodeError != nil {
			return nil, encodeError
		}
		encoded[ruleName] = bytes
	}
	return encoded, nil
}

// tailwindRegistration registers one better-tailwindcss rule with its options, recording the keys
// those options declare for splitTailwindSettings.
func tailwindRegistration[Options any, Settled interface {
	*Options
	anchorAt(directory string)
	compileClassLiterals() error
}](tailwindRule rule.Rule[Options]) rule.Registration[Options] {
	keys := map[string]bool{}
	for _, key := range rule.OptionKeys[Options]() {
		keys[key] = true
	}
	tailwindOptionKeys[tailwindRule.Name] = keys
	return rule.Registration[Options]{Rule: tailwindRule, DecodeAt: decodeTailwindOptionsAt[Options, Settled]()}
}

// skipWithoutTailwind skips the file when err is a missing Tailwind, and says whether it did. A
// design system that failed to build is not a skip, and the rule declines it loudly instead. Each
// reason is written at its Skip, where TestEverySkipSaysWhichKindItIs reads it.
func skipWithoutTailwind(ruleContext rule.Context, candidateError error) bool {
	switch {
	case errors.Is(candidateError, ErrorNoTailwindEntryPoint):
		ruleContext.Skip("no Tailwind entry point is configured")
	case errors.Is(candidateError, tailwind_entry_point.ErrorTailwindNotInstalled):
		ruleContext.Skip("tailwindcss does not resolve from the configured cwd")
	default:
		return false
	}
	return true
}

// loadConfiguredDesignSystem is upstream's resolution for a rule that named a location.
func loadConfiguredDesignSystem(
	projectRoot string,
	fileSystem *rule.RecordingFileSystem,
	location tailwind_entry_point.DesignSystemLocation,
) DesignSystemResult {
	entryPoint, packageRoot, configuredEntryPointError := tailwind_entry_point.ConfiguredEntryPoint(
		projectRoot,
		location,
		func(path string) bool { return fileSystem.FileExists(tspath.RootedFilePath(path)) },
	)
	if configuredEntryPointError != nil {
		return DesignSystemResult{Error: configuredEntryPointError}
	}

	resolve, stylesheetResolverAtError := stylesheetResolverAt(
		location.WorkingDirectoryFrom(projectRoot),
		location.Tsconfig,
		packageRoot,
		fileSystem,
	)
	if stylesheetResolverAtError != nil {
		return DesignSystemResult{EntryPoint: entryPoint, Error: stylesheetResolverAtError}
	}
	system, loadDesignSystemError := tailwindcollapse.LoadDesignSystem(tailwindcollapse.LoadOptions{
		EntryPoint:          entryPoint,
		TailwindPackageRoot: packageRoot,
		Resolve:             resolve,
	})
	if loadDesignSystemError != nil {
		return DesignSystemResult{EntryPoint: entryPoint, Error: loadDesignSystemError}
	}
	for _, stylesheet := range system.Stylesheets {
		fileSystem.Stat(tspath.RootedPath(stylesheet))
	}
	return loadedDesignSystemResult(system, entryPoint)
}

// stylesheetResolverAt is the resolver a design system's `@import`s go through: the installed
// tailwindcss's, behind node_modules for a bare package specifier (packageStylesheetResolver), with the
// tsconfig upstream would find from cwd in front of both. Every question about the disk goes through
// fileSystem, so the tsconfig, everything it extends, every path it maps and every package probed are
// inputs the run cache signs.
func stylesheetResolverAt(
	cwd string,
	configured string,
	packageRoot string,
	fileSystem *rule.RecordingFileSystem,
) (tailwindcollapse.StylesheetResolver, error) {
	fileExists := func(path string) bool { return fileSystem.FileExists(tspath.RootedFilePath(path)) }
	readFile := func(path string) (string, bool) { return fileSystem.ReadFile(tspath.RootedFilePath(path)) }
	next := packageStylesheetResolver(tailwindcollapse.NodeStylesheetResolver(packageRoot), fileSystem)
	configurationPath := findTsconfig(cwd, configured, fileExists)
	if configurationPath == "" {
		return next, nil
	}
	mapping, loadTsconfigPathsError := loadTsconfigPaths(configurationPath, readFile, fileExists)
	if loadTsconfigPathsError != nil {
		return nil, loadTsconfigPathsError
	}
	return tsconfigStylesheetResolver(mapping, next, readFile, fileExists), nil
}
