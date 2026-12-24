package settings_chain

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/settings/settings_file"
)

// SourcesOf returns every file the configuration at path reads, itself first and then each file it
// extends, in order, and then, for a project's own file that names no `extends`, or only files in it,
// the tsconfig chain its library was looked for through (settings_file.Detection): what Config.Sources holds, for a
// caller that keys on the configuration's bytes before or without building a Config.
//
// The run cache, the findings cache and the scoped-run widening guard each keyed on the project's
// own file alone. With `extends`, an edit to a base changes what runs exactly as an edit to the
// project's file does, and a key blind to the base replays the old verdict. The `paths` that reach a
// library decide the sets as a written `extends` would, so they are keyed the same way, and which
// library they reached is keyed by the sets it gave, which are layers of the chain.
//
// projectDirectory is the project's own directory, whose tsconfig recognizes its library (settings_file.DetectionFor),
// empty for the settings file's own, and enclosingDirectory the run's own project when this one is a repository nested
// in it, empty otherwise (ReadLayers).
func SourcesOf(path string, projectDirectory string, enclosingDirectory string) ([]string, error) {
	layers, readConfigurationLayersError := ReadLayers(path, projectDirectory, enclosingDirectory, nil)
	if readConfigurationLayersError != nil {
		return nil, readConfigurationLayersError
	}
	return settings_file.SourcesOfLayers(layers), nil
}

// IgnorePatternsOf returns the ignorePatterns of the configuration at path, the base's first, exactly as
// the lint configuration's Load concatenates them, without decoding a single rule.
//
// The format walk shares this list with lint: a path the project excludes from checking is excluded
// from formatting too, from one list. It reads the list here rather than through Load because the walk
// has no opinion on rules, and a rule key Load would refuse must not stop the formatter from knowing
// which files it may touch.
//
// The format walk has no project of its own, so the library is recognized beside path.
func IgnorePatternsOf(path string) ([]string, error) {
	entries, ignoreEntriesOfError := IgnoreEntriesOf(path, "")
	if ignoreEntriesOfError != nil {
		return nil, ignoreEntriesOfError
	}
	return settings_file.IgnorePatternsFrom(entries), nil
}

// IgnoreEntriesOf is IgnorePatternsOf with each entry whole: its pattern, its reason, kind and check when it
// gave them, and the file that wrote it. Discovery reads this, to say on every run which paths each entry kept
// out of it and why. projectDirectory is as SourcesOf reads it. Every reader of it reads the run's own settings, or a
// lone settings file with no run around it, so it names no enclosing project.
func IgnoreEntriesOf(path string, projectDirectory string) ([]settings_file.IgnoreEntry, error) {
	layers, readConfigurationLayersError := ReadLayers(path, projectDirectory, "", nil)
	if readConfigurationLayersError != nil {
		return nil, readConfigurationLayersError
	}
	return settings_file.IgnoreEntriesOfLayers(layers)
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
// tsconfig reaches, when it reaches one of ours (settings_file.DetectionFor), exactly as if it had written them. One
// whose `extends` names only files takes them too, before the files, exactly as if it had written the
// sets first. A project with no settings file whose tsconfig reaches one
// reads as a file that says nothing but those sets, so every reader of the settings, discovery's ignores
// among them, sees what the project stands on. With no library recognized, a missing file is refused as
// it always was.
//
// projectDirectory is the project's own directory, whose tsconfig and package.json the library is recognized through:
// below path's when the project sits below its repository's root, whose Cohere.ts governs it (#r1wsj43), and empty for
// path's own. Only the head reads it, so a set or a base is read with none. enclosingDirectory is the run's own
// project when path is the settings file of a repository nested in it that the run loads, whose tsconfig an AliasRoot
// row asks, and empty for the run's own settings and for a reader with no run (settings_file.DetectionFor). Only the
// head reads it too.
func ReadLayers(
	path string,
	projectDirectory string,
	enclosingDirectory string,
	chain []string,
) ([]settings_file.Layer, error) {
	absolute := path
	if !settings_file.IsSet(path) {
		resolved, absolutePathError := filepath.Abs(path)
		if absolutePathError != nil {
			return nil, fmt.Errorf("resolving lint config %s: %w", path, absolutePathError)
		}
		absolute = resolved
	}
	isHead := len(chain) == 0 && !settings_file.IsSet(absolute)
	if isHead {
		if _, statError := os.Stat(absolute); errors.Is(statError, fs.ErrNotExist) {
			detection, detectionForError := settings_file.DetectionFor(absolute, projectDirectory, enclosingDirectory)
			if detectionForError != nil {
				return nil, detectionForError
			}
			if detection.Found != nil {
				return withBases(settings_file.Layer{
					Path:      absolute,
					IsAbsent:  true,
					Raw:       settings_file.RawConfiguration{Extends: detection.Found.Extends()},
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
	if checkTopLevelKeysError := settings_file.CheckTopLevelKeys(contents, absolute); checkTopLevelKeysError != nil {
		return nil, checkTopLevelKeysError
	}
	if checkOverrideKeysError := settings_file.CheckOverrideKeys(contents, absolute); checkOverrideKeysError != nil {
		return nil, checkOverrideKeysError
	}

	var raw settings_file.RawConfiguration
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
	if checkSwiftBlockPlacementError := settings_file.CheckSwiftBlockPlacement(
		absolute,
		chain,
		present,
	); checkSwiftBlockPlacementError != nil {
		return nil, checkSwiftBlockPlacementError
	}

	layer := settings_file.Layer{Path: absolute, Digest: sha256.Sum256(contents), Raw: raw, Present: present}
	// A written set is a choice of sets, and an empty list a choice of none, so either is taken whole: only a file
	// that leaves `extends` out, or names only files in it, is given a library's sets.
	if isHead && (!present["extends"] || namesOnlyFiles(raw.Extends)) {
		detection, detectionForError := settings_file.DetectionFor(absolute, projectDirectory, enclosingDirectory)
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
func namesOnlyFiles(extends []string) bool {
	return len(extends) > 0 && !slices.ContainsFunc(extends, settings_file.IsSet)
}

// withBases is layer after everything it extends, each entry's chain in order, a layer already read keeping its first
// place: two sets that sit on one base share it, and it applies once, outermost.
func withBases(layer settings_file.Layer, chain []string) ([]settings_file.Layer, error) {
	absolute := layer.Path
	var layers []settings_file.Layer
	read := map[string]bool{}
	for _, extended := range layer.Raw.Extends {
		base := extended
		if !settings_file.IsSet(base) {
			if settings_file.IsSet(absolute) {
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
		baseLayers, readConfigurationLayersError := ReadLayers(base, "", "", append(chain, absolute))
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
