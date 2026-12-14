package settings_file

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/system-inc/cohere/internal/settings/project_kind"
	"github.com/system-inc/cohere/internal/settings/settings_file/typescript_literal"
)

// SourcesOf returns every file the configuration at path reads, itself first and then each file it
// extends, in order, and then, for a project's own file that names no `extends`, or only files in it,
// the tsconfig chain its library was looked for through (Detection): what Config.Sources holds, for a
// caller that keys on the configuration's bytes before or without building a Config.
//
// The run cache, the findings cache and the scoped-run widening guard each keyed on the project's
// own file alone. With `extends`, an edit to a base changes what runs exactly as an edit to the
// project's file does, and a key blind to the base replays the old verdict. The `paths` that reach a
// library decide the sets as a written `extends` would, so they are keyed the same way, and which
// library they reached is keyed by the sets it gave, which are layers of the chain.
func SourcesOf(path string) ([]string, error) {
	layers, readConfigurationLayersError := ReadLayers(path, nil)
	if readConfigurationLayersError != nil {
		return nil, readConfigurationLayersError
	}
	return SourcesOfLayers(layers), nil
}

// SourcesOfLayers is SourcesOf for a chain already read.
func SourcesOfLayers(layers []Layer) []string {
	sources := make([]string, 0, len(layers))
	for index := len(layers) - 1; index >= 0; index-- {
		sources = append(sources, layers[index].Path)
	}
	if len(layers) > 0 {
		sources = append(sources, layers[len(layers)-1].Detection.inputs()...)
	}
	return sources
}

// IgnorePatternsOf returns the ignorePatterns of the configuration at path, the base's first, exactly as
// the lint configuration's Load concatenates them, without decoding a single rule.
//
// The format walk shares this list with lint: a path the project excludes from checking is excluded
// from formatting too, from one list. It reads the list here rather than through Load because the walk
// has no opinion on rules, and a rule key Load would refuse must not stop the formatter from knowing
// which files it may touch.
func IgnorePatternsOf(path string) ([]string, error) {
	entries, ignoreEntriesOfError := IgnoreEntriesOf(path)
	if ignoreEntriesOfError != nil {
		return nil, ignoreEntriesOfError
	}
	return IgnorePatternsFrom(entries), nil
}

// IgnoreEntriesOf is IgnorePatternsOf with each entry whole: its pattern, its reason, kind and check when it
// gave them, and the file that wrote it. Discovery reads this, to say on every run which paths each entry kept
// out of it and why.
func IgnoreEntriesOf(path string) ([]IgnoreEntry, error) {
	layers, readConfigurationLayersError := ReadLayers(path, nil)
	if readConfigurationLayersError != nil {
		return nil, readConfigurationLayersError
	}
	return IgnoreEntriesOfLayers(layers)
}

// IgnorePatternsFrom is each entry's glob, in order: the list every reader that matches paths reads.
func IgnorePatternsFrom(entries []IgnoreEntry) []string {
	var patterns []string
	for _, entry := range entries {
		patterns = append(patterns, entry.Pattern)
	}
	return patterns
}

// IgnoreEntriesOfLayers is every layer's `ignorePatterns`, the base's first, each stamped with the file that wrote
// it.
//
// Inside our tiers, and in every set cohere carries, an entry says why, or the read is refused: the rule an off
// and a departure are held to, applied by the same predicate (#cxeq6jw). Here rather than in Load alone, since
// discovery and the format walk read the list through IgnorePatternsOf, and a run that loads no lint
// configuration, a Go root's, would never meet the check otherwise.
func IgnoreEntriesOfLayers(layers []Layer) ([]IgnoreEntry, error) {
	layerPaths := make([]string, 0, len(layers))
	for _, layer := range layers {
		layerPaths = append(layerPaths, layer.Path)
	}
	inOurTiers := InOurTiers(layerPaths)
	var entries []IgnoreEntry
	for _, layer := range layers {
		for _, entry := range layer.Raw.IgnorePatterns {
			if entry.Reason == "" && (inOurTiers || IsSet(layer.Path)) {
				return nil, fmt.Errorf("lint config %s ignores %q and gives no reason: an ignore that says nothing "+
					"reads as an allowance, so write it as {\"pattern\": %q, \"reason\": \"...\"} with why these "+
					"paths are never checked, or remove it so they are", layer.Path, entry.Pattern, entry.Pattern)
			}
			entry.File = layer.Path
			entries = append(entries, entry)
		}
	}
	return entries, nil
}

// Layer is one file in an `extends` chain: what it says, which top-level keys it wrote, and the layers it names in
// `extends`, by path.
type Layer struct {
	// Path is the file, absolute, or the set's name (`cohere:typescript`).
	Path string

	// Raw is what the file says, decoded.
	Raw RawConfiguration

	// Present is each top-level key the file wrote, so a key written empty is told from one left out.
	Present map[string]bool

	// Extended is each layer the file names in `extends`, by its Path, in order.
	Extended []string

	// Detection is how a project's own file that names no `extends`, or only files in it, was looked up, its sets taken
	// from the library recognized, if any (DetectionFor). Nil for every other layer, and for a project's file whose
	// `extends` names a set or is empty.
	Detection *Detection
}

// ReadLayers reads path and everything it extends, outermost base first.
//
// chain is the files already being read, so a file that extends itself, directly or through others,
// is refused by naming the loop rather than overflowing the stack.
//
// path is a file or an embedded set (`cohere:typescript`). A set is its own name, never a path, and it
// may extend only other sets: it has no directory for a relative path to resolve against.
//
// A project's own file, the head of a chain, that names no `extends` takes the sets of the library its
// tsconfig reaches, when it reaches one of ours (DetectionFor), exactly as if it had written them. One
// whose `extends` names only files takes them too, before the files, exactly as if it had written the
// sets first. A project with no settings file whose tsconfig reaches one
// reads as a file that says nothing but those sets, so every reader of the settings, discovery's ignores
// among them, sees what the project stands on. With no library recognized, a missing file is refused as
// it always was.
func ReadLayers(path string, chain []string) ([]Layer, error) {
	absolute := path
	if !IsSet(path) {
		resolved, absolutePathError := filepath.Abs(path)
		if absolutePathError != nil {
			return nil, fmt.Errorf("resolving lint config %s: %w", path, absolutePathError)
		}
		absolute = resolved
	}
	isHead := len(chain) == 0 && !IsSet(absolute)
	if isHead {
		if _, statError := os.Stat(absolute); errors.Is(statError, fs.ErrNotExist) {
			detection, detectionForError := DetectionFor(absolute)
			if detectionForError != nil {
				return nil, detectionForError
			}
			if detection.Found != nil {
				return withBases(Layer{
					Path:      absolute,
					Raw:       RawConfiguration{Extends: detection.Found.Extends()},
					Present:   map[string]bool{},
					Detection: detection,
				}, chain)
			}
		}
	}
	for _, seen := range chain {
		if seen == absolute {
			return nil, fmt.Errorf("lint config %s extends itself: %s",
				absolute, strings.Join(append(append([]string(nil), chain...), absolute), " -> "))
		}
	}

	contents, sourceContentsError := SourceContents(absolute)
	if sourceContentsError != nil {
		return nil, fmt.Errorf("reading lint config %s: %w", absolute, sourceContentsError)
	}
	if checkTopLevelKeysError := checkTopLevelKeys(contents, absolute); checkTopLevelKeysError != nil {
		return nil, checkTopLevelKeysError
	}
	if checkOverrideKeysError := checkOverrideKeys(contents, absolute); checkOverrideKeysError != nil {
		return nil, checkOverrideKeysError
	}

	var raw RawConfiguration
	if decodeError := json.Unmarshal(contents, &raw); decodeError != nil {
		return nil, fmt.Errorf("parsing lint config %s: %w", absolute, decodeError)
	}
	var keyed map[string]json.RawMessage
	if decodeError := json.Unmarshal(contents, &keyed); decodeError != nil {
		return nil, fmt.Errorf("parsing lint config %s: %w", absolute, decodeError)
	}
	present := make(map[string]bool, len(keyed))
	for key := range keyed {
		present[key] = true
	}
	if checkSwiftBlockPlacementError := checkSwiftBlockPlacement(
		absolute,
		chain,
		present,
	); checkSwiftBlockPlacementError != nil {
		return nil, checkSwiftBlockPlacementError
	}

	layer := Layer{Path: absolute, Raw: raw, Present: present}
	// A written set is a choice of sets, and an empty list a choice of none, so either is taken whole: only a file
	// that leaves `extends` out, or names only files in it, is given a library's sets.
	if isHead && (!present["extends"] || namesOnlyFiles(raw.Extends)) {
		detection, detectionForError := DetectionFor(absolute)
		if detectionForError != nil {
			return nil, detectionForError
		}
		layer.Detection = detection
		if present["extends"] {
			detection.WrittenFiles = raw.Extends
		}
		if detection.Found != nil {
			layer.Raw.Extends = append(detection.Found.Extends(), raw.Extends...)
		}
	}
	return withBases(layer, chain)
}

// namesOnlyFiles reports whether a written `extends` names at least one file and no set.
func namesOnlyFiles(extends extendsList) bool {
	return len(extends) > 0 && !slices.ContainsFunc(extends, IsSet)
}

// withBases is layer after everything it extends, each entry's chain in order, a layer already read keeping its first
// place: two sets that sit on one base share it, and it applies once, outermost.
func withBases(layer Layer, chain []string) ([]Layer, error) {
	absolute := layer.Path
	var layers []Layer
	read := map[string]bool{}
	for _, extended := range layer.Raw.Extends {
		base := extended
		if !IsSet(base) {
			if IsSet(absolute) {
				return nil, fmt.Errorf(
					"rule set %s extends %s, which is a path: a set may extend only other sets",
					absolute,
					extended,
				)
			}
			if !filepath.IsAbs(base) {
				base = filepath.Join(filepath.Dir(absolute), base)
			}
		}
		baseLayers, readConfigurationLayersError := ReadLayers(base, append(chain, absolute))
		if readConfigurationLayersError != nil {
			if layer.Detection != nil && layer.Detection.Found != nil {
				return nil, fmt.Errorf("lint config %s stands on %s, recognized by %s, whose sets name %s: %w",
					absolute, layer.Detection.Found.Recognition.Library, layer.Detection.Found.Module, extended,
					readConfigurationLayersError)
			}
			return nil, fmt.Errorf("lint config %s extends %s: %w", absolute, extended, readConfigurationLayersError)
		}
		for _, baseLayer := range baseLayers {
			if !read[baseLayer.Path] {
				read[baseLayer.Path] = true
				layers = append(layers, baseLayer)
			}
		}
		layer.Extended = append(layer.Extended, baseLayers[len(baseLayers)-1].Path)
	}
	return append(layers, layer), nil
}

// RawConfiguration is one settings file's top-level keys as written, before the lint configuration merges a chain of
// them.
type RawConfiguration struct {
	Extends        extendsList                `json:"extends"`
	Departures     map[string]string          `json:"departures"`
	Reasons        map[string]string          `json:"reasons"`
	Plugins        []string                   `json:"plugins"`
	Rules          map[string]json.RawMessage `json:"rules"`
	IgnorePatterns []IgnoreEntry              `json:"ignorePatterns"`
	Overrides      []RawOverride              `json:"overrides"`
	Cohere         string                     `json:"cohere"`
	Project        project_kind.Kind          `json:"project"`
	Settings       map[string]json.RawMessage `json:"settings"`
}

// parsedTopLevelKeys are the keys `RawConfiguration` decodes and the loader acts on.
var parsedTopLevelKeys = map[string]bool{
	"extends":        true,
	"departures":     true,
	"reasons":        true,
	"plugins":        true,
	"rules":          true,
	"ignorePatterns": true,
	"overrides":      true,
	"cohere":         true,
	"project":        true,
	"settings":       true,
}

// ignoredTopLevelKeys are the keys the loader deliberately does not act on, each with the reason.
//
// A reason is required, and the requirement is enforced below rather than left to convention. An
// entry with no reason says only that somebody wanted the config to load, which is the move this
// whole guard exists to stop -- the same defect one level down.
var ignoredTopLevelKeys = map[string]string{
	"jsPlugins": "paths to the JavaScript rule implementations the gate being replaced loads at " +
		"runtime. This linter compiles its rules in, so there is nothing to load and nothing to " +
		"honour. Ignored deliberately, and it stays in the config because oxlint still reads it " +
		"while both tools run side by side.",

	"format": "the formatter's options (printWidth, tabWidth and the rest), read by " +
		"internal/format/format_options. They moved here from package.json's prettier block when cohere's " +
		"native printers replaced Prettier, so the linter leaves them alone on purpose: they are the " +
		"formatter's, not a rule's.",

	"output": "how a run prints, read by the command (internal/driver/output_settings.go) from the file cohere " +
		"reads first. It decides nothing a rule does, so the linter leaves it alone on purpose.",

	"go": "cohere-go's rules, read by internal/go_language/settings. A repository that holds both a tsconfig and " +
		"a go.mod keeps one settings file for both languages, so the TypeScript linter leaves the key alone on " +
		"purpose: its rules are cohere-go's, not this linter's.",

	swiftBlockKey: "cohere-swift's rules, read by cohere-swift itself " +
		"(swift_language/Sources/CohereSwift/Command/RuleConfiguration.swift), which refuses what it does not read. " +
		"One settings file configures every language, so this loader leaves the block's insides to that language, " +
		"and refuses only a block no Swift run reads (swift_block.go).",
}

// retiredTopLevelKeys are keys settings files used to write that nothing reads now, each with what to do about it. A
// retired key is refused by name where an ignored one is accepted: it names a setting that no longer exists, so
// leaving it in the file would read as a choice cohere honours.
var retiredTopLevelKeys = map[string]string{
	"$schema": "delete it: the satisfies on " + typescript_literal.InterfaceName + " checks this file now",
}

// checkTopLevelKeys refuses a config carrying a key the loader does not implement, or one it retired.
//
// # Why this refuses rather than warning
//
// `encoding/json` drops an unlisted key silently and returns no error, so a config could declare
// something and have it do nothing with every check passing. Four keys were in exactly that state:
// `plugins`, `jsPlugins` and `settings` were all being discarded, and `settings` named a Tailwind
// entry point that a hardcoded candidate list happened to probe first.
//
// None of them was found by a mechanism. `plugins` surfaced while someone investigated why 40
// rules ran on zero files; the other two surfaced only because that investigation prompted a read of
// the whole file. Nothing would have surfaced the next one.
//
// That is the same defect as a rule offered no files, sitting in this tool's own driver: the
// author believes something is configured, every check is green, and nothing runs. Refusing is the
// shape the rest of the tool already takes -- `Load` errors rather than returning an empty config for
// exactly this reason, and its comment says three configurations in the gate cohere replaces "ran
// successfully having loaded zero plugins."
//
// Warning was the alternative and it was rejected on the tool's own thesis. A warning goes into an
// output that already carries two hundred coverage notes, and a config author who edits one key does
// not re-read that output. A warning nobody reads is the silence this is meant to break, with a
// line of text in front of it. The kindness argument for warning is real, and the answer is that
// the error names the key and the file, so the fix is one edit rather than an investigation.
func checkTopLevelKeys(contents []byte, path string) error {
	var keyed map[string]json.RawMessage
	if decodeError := json.Unmarshal(contents, &keyed); decodeError != nil {
		// Not this function's error to report. Returning nil hands the real parse failure to the
		// caller's own Unmarshal, which produces the better message for a malformed file.
		return nil
	}

	var retired []string
	for key := range keyed {
		if _, isRetired := retiredTopLevelKeys[key]; isRetired {
			retired = append(retired, key)
		}
	}
	if len(retired) > 0 {
		sort.Strings(retired)
		key := retired[0]
		where := ""
		if line, column, found := keyPosition(path, key); found {
			where = fmt.Sprintf(" on line %d, column %d", line, column)
		}
		return fmt.Errorf("lint config %s declares %q%s, which is retired: %s", path, key, where,
			retiredTopLevelKeys[key])
	}

	var unimplemented []string
	for key := range keyed {
		if parsedTopLevelKeys[key] {
			continue
		}
		reason, ignored := ignoredTopLevelKeys[key]
		if !ignored {
			unimplemented = append(unimplemented, key)
			continue
		}
		if reason == "" {
			return fmt.Errorf(
				"lint config %s declares %q, which is listed as deliberately ignored with no reason "+
					"given: an entry with no reason says only that somebody wanted this to load",
				path, key)
		}
	}
	if len(unimplemented) == 0 {
		return nil
	}
	sort.Strings(unimplemented)

	return fmt.Errorf(
		"lint config %s declares %s, which this loader does not implement: the key would be "+
			"discarded silently and whatever it configures would never take effect. Either "+
			"implement it in `settings_file.RawConfiguration` and act on it, or add it to `ignoredTopLevelKeys` "+
			"with a note saying why ignoring it is correct",
		path, strings.Join(QuoteEach(unimplemented), ", "))
}

// QuoteEach quotes each name so a multi-key message reads unambiguously.
func QuoteEach(names []string) []string {
	quoted := make([]string, 0, len(names))
	for _, name := range names {
		quoted = append(quoted, strconv.Quote(name))
	}
	return quoted
}

// RawOverride is one block of a settings file's `overrides` as written.
type RawOverride struct {
	Files     []string                   `json:"files"`
	Rules     map[string]json.RawMessage `json:"rules"`
	Reason    string                     `json:"reason"`
	RulesFrom []string                   `json:"rulesFrom"`
}

// overrideKeys are the keys an override block may carry. Anything else is refused for the reason
// checkTopLevelKeys gives, one level down: `encoding/json` drops an unknown key without a word. The
// likeliest one is ESLint's `excludedFiles`, and dropping it widens the block to files its author
// meant to leave out.
var overrideKeys = map[string]bool{"files": true, "rules": true, "reason": true, "rulesFrom": true}

// checkOverrideKeys refuses an override block carrying a key the loader does not read.
func checkOverrideKeys(contents []byte, path string) error {
	var shaped struct {
		Overrides []map[string]json.RawMessage `json:"overrides"`
	}
	if decodeError := json.Unmarshal(contents, &shaped); decodeError != nil {
		// The caller's own Unmarshal reports a malformed file with the better message.
		return nil
	}
	for index, override := range shaped.Overrides {
		var unknown []string
		for key := range override {
			if !overrideKeys[key] {
				unknown = append(unknown, key)
			}
		}
		if len(unknown) == 0 {
			continue
		}
		sort.Strings(unknown)
		return fmt.Errorf(
			"lint config %s: override %d declares %s, which this loader does not read: the key would be "+
				"discarded silently. An override takes \"files\", \"rules\", \"reason\" and \"rulesFrom\"",
			path, index, strings.Join(QuoteEach(unknown), ", "))
	}
	return nil
}

// Truncate is value cut to its first 60 bytes, so a message quoting what a file wrote stays one line.
func Truncate(value string) string {
	if len(value) <= 60 {
		return value
	}
	return value[:60] + "..."
}
