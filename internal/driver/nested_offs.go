package driver

import (
	"path/filepath"
	"sort"

	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// nestedOffs is what one nested repository's own settings turn off for its files (#r1wsj43): each rule some file it
// governs resolves off where the setting in force was written by a file of its own chain, never a `cohere:` set, and
// how many of its linted files carry at least one such off. A root run's footer names it, so the debt a submodule
// keeps in its own Cohere.ts stays visible from the root.
type nestedOffs struct {
	// Repository is the nested repository's root, relative to the run's root and slash-separated.
	Repository string `json:"repository"`

	// SettingsFile is its Cohere.ts, relative to the run's root and slash-separated.
	SettingsFile string `json:"settingsFile"`

	// Rules are the rule keys its own chain turns off for some file it governs, sorted.
	Rules []string `json:"rules"`

	// Files is how many of its linted files have at least one of Rules off.
	Files int `json:"files"`
}

// nestedOffsOf is the offs of every nested repository the configuration dispatches to, sorted by repository, over the
// whole program's files whatever the run walks, as RuleLessSevereSomewhere reads them. A repository whose own chain
// turns nothing off, one that keeps no Cohere.ts among them, has no entry: its sets line says what judges it. Nil with
// no configuration or no nested repository.
func nestedOffsOf(graph *program.Graph, lintConfiguration *settings.Configuration) []nestedOffs {
	nested := lintConfiguration.Nested()
	if len(nested) == 0 {
		return nil
	}
	type offs struct {
		rules map[string]bool
		files int
	}
	bySettingsFile := map[string]*offs{}
	// Which keys a resolution's own chain turns off depends on the overrides it matched, which its identity names,
	// so each distinct resolution is read once.
	byIdentity := map[*settings.ResolutionIdentity][]string{}
	for _, sourceFile := range graph.ProjectFiles() {
		path := sourceFile.FileName().AsString()
		resolution := lintConfiguration.Resolve(path)
		if resolution.Ignored || resolution.SettingsFile == "" {
			continue
		}
		keys, read := byIdentity[resolution.Identity()]
		if !read || resolution.Identity() == nil {
			keys = ownOffKeys(lintConfiguration, path, resolution)
			if resolution.Identity() != nil {
				byIdentity[resolution.Identity()] = keys
			}
		}
		if len(keys) == 0 {
			continue
		}
		entry := bySettingsFile[resolution.SettingsFile]
		if entry == nil {
			entry = &offs{rules: map[string]bool{}}
			bySettingsFile[resolution.SettingsFile] = entry
		}
		entry.files++
		for _, key := range keys {
			entry.rules[key] = true
		}
	}
	var entries []nestedOffs
	for _, repository := range nested {
		entry := bySettingsFile[repository.SettingsFile]
		if entry == nil {
			continue
		}
		rules := make([]string, 0, len(entry.rules))
		for key := range entry.rules {
			rules = append(rules, key)
		}
		sort.Strings(rules)
		entries = append(entries, nestedOffs{
			Repository:   relativeWhereBelow(lintConfiguration.Root, repository.Directory),
			SettingsFile: relativeWhereBelow(lintConfiguration.Root, repository.SettingsFile),
			Rules:        rules,
			Files:        entry.files,
		})
	}
	sort.Slice(entries, func(first, second int) bool { return entries[first].Repository < entries[second].Repository })
	return entries
}

// ownOffKeys is the rule keys resolution has off at path where a file of the governing chain wrote the setting in
// force, never a set: a set's off is the set's ruling, not the repository's debt.
func ownOffKeys(lintConfiguration *settings.Configuration, path string, resolution settings.Resolved) []string {
	var keys []string
	for key, setting := range resolution.Rules {
		if setting.Severity != settings.SeverityOff || settings.IsLinterCheck(key) {
			continue
		}
		if writer := lintConfiguration.SettingWriter(path, key); writer != "" && !settings_file.IsSet(writer) {
			keys = append(keys, key)
		}
	}
	return keys
}

// nestedOffsSegments is the footer's words for each nested repository's offs, one segment each:
//
//	libraries/base: 2 rules off for 2 files (its Cohere.ts)
//
// Named after the settings file's base name, since a repository whose file is Cohere.jsonc says so.
func nestedOffsSegments(entries []nestedOffs) []string {
	segments := make([]string, 0, len(entries))
	for _, entry := range entries {
		segments = append(segments, entry.Repository+": "+counted(len(entry.Rules), "rule", "rules")+" off for "+
			counted(entry.Files, "file", "files")+" (its "+filepath.Base(filepath.FromSlash(entry.SettingsFile))+")")
	}
	return segments
}
