package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/system-inc/cohere/internal/settings/settings_chain"
	"github.com/system-inc/cohere/internal/settings/settings_file"
)

/*
 * Zero config applies the detected sets (Kirk, 2026-10-04, #bfxz13m).
 *
 * A project with no settings file, or one whose chain names no `cohere:` set, and whose tsconfig reaches no
 * library of ours (settings_file.DetectionFor), gets every set we pick, each where the program shows it
 * fits: cohere:typescript on every file, cohere:react on a file
 * that imports react or holds JSX, cohere:next on a file that imports next or is one of Next's own
 * files, and cohere:tailwind on every file when the project's stylesheet is Tailwind's. The evidence is
 * the program, never package.json: a dependency the code never imports applies nothing.
 *
 * Each file resolves through an ordinary configuration, one per combination of the per-file sets, so
 * every rule of a chain (departures, overrides, options, plugin defaults) means in zero config exactly
 * what it means in an `extends`. A rule a set the file does not get would have turned on reads as off
 * for that file, with the set's reason, so coverage says why it did not run rather than that nobody
 * configured it.
 */

// The detected sets, by name.
const (
	TypeScriptSetName = settings_file.SetPrefix + "typescript"
	ReactSetName      = settings_file.SetPrefix + "react"
	NextSetName       = settings_file.SetPrefix + "next"
	TailwindSetName   = settings_file.SetPrefix + "tailwind"
)

// DetectedSets is what the program showed about which sets fit where, gathered by the command
// (internal/typescript_language/detected_sets) and handed to LoadDetectedSets.
type DetectedSets struct {
	// ReactFiles and NextFiles are the absolute file names each per-file set applies to.
	ReactFiles map[string]bool
	NextFiles  map[string]bool

	// TailwindEntryPoint is the stylesheet that makes the project Tailwind's, or empty when there is
	// none, and then TailwindSkipped says why, in a clause.
	TailwindEntryPoint string
	TailwindSkipped    string
}

// AppliedSet is one of the detected sets and the evidence it was applied on, for the run's first line.
type AppliedSet struct {
	Name     string
	Evidence string
	// Applied is false for a set zero config looked for and found no evidence of, which is named rather
	// than left out, so "no file imports react" reads as a finding about the project.
	Applied bool
}

// detectedSetsVariant is which per-file sets a file gets.
type detectedSetsVariant struct {
	react bool
	next  bool
}

// IsZeroConfiguration reports whether the configuration at path takes the detected sets: there is no file
// there, or its chain names no set cohere carries, and its tsconfig reaches no library of ours
// (settings_file.DetectionFor).
//
// A chain that names any `cohere:` set chose its sets, and is loaded as written, and so is one whose sets a
// recognized library gave, which ReadLayers puts in the chain of a file that leaves `extends` out or names only files
// in it, so the chain this reads names them and both readers agree.
//
// projectDirectory is the project's own directory, whose tsconfig recognizes its library, empty for path's own, and
// enclosingDirectory the run's own project when this one is a repository nested in it, empty otherwise
// (settings_chain.ReadLayers).
func IsZeroConfiguration(path string, projectDirectory string, enclosingDirectory string) (bool, error) {
	if _, statError := os.Stat(path); errors.Is(statError, fs.ErrNotExist) {
		detection, detectionForError := settings_file.DetectionFor(path, projectDirectory, enclosingDirectory)
		if detectionForError != nil {
			return false, detectionForError
		}
		return detection.Found == nil, nil
	}
	sources, sourcesOfError := settings_chain.SourcesOf(path, projectDirectory, enclosingDirectory)
	if sourcesOfError != nil {
		return false, sourcesOfError
	}
	for _, source := range sources {
		if settings_file.IsSet(source) {
			return false, nil
		}
	}
	return true, nil
}

// DetectedSetsSources is every source a zero-config configuration at path reads: the detected sets, then the
// project's own file and what it extends when there is one. Anything keyed on a configuration's bytes
// reads these, so an edit to the project's file still changes the key. projectDirectory and enclosingDirectory are as
// IsZeroConfiguration reads them.
func DetectedSetsSources(path string, projectDirectory string, enclosingDirectory string) ([]string, error) {
	sources := []string{}
	if _, statError := os.Stat(path); statError == nil {
		own, sourcesOfError := settings_chain.SourcesOf(path, projectDirectory, enclosingDirectory)
		if sourcesOfError != nil {
			return nil, sourcesOfError
		}
		sources = append(sources, own...)
	}
	return append(sources, TailwindSetName, NextSetName, ReactSetName, TypeScriptSetName), nil
}

// OwnSettingsOf returns the `settings` the project's own file at path and the files it extends write,
// merged as Load merges them (settingsOf), which zero config's detection reads before LoadDetectedSets runs, or nil
// when there is no file or its chain writes none. projectDirectory and enclosingDirectory are as IsZeroConfiguration
// reads them.
func OwnSettingsOf(
	path string,
	projectDirectory string,
	enclosingDirectory string,
) (map[string]json.RawMessage, error) {
	if _, statError := os.Stat(path); statError != nil {
		return nil, nil
	}
	layers, readConfigurationLayersError := settings_chain.ReadLayers(path, projectDirectory, enclosingDirectory, nil)
	if readConfigurationLayersError != nil {
		return nil, readConfigurationLayersError
	}
	return settingsOf(layers, ancestorsByLayer(layers))
}

// LoadDetectedSets loads the zero-config configuration for the project whose settings would live at path,
// applying each set where detection shows it fits, with the project's own file, if any, on top.
//
// The returned configuration is every detected set at once: its rules are every rule any set asks for,
// which is what parity, coverage and selector validation read. Resolve answers per file from the
// variant that file gets. projectDirectory and enclosingDirectory are as IsZeroConfiguration reads them.
//
// A `cohere` pin this binary's release does not meet refuses the load, as LoadFor refuses it.
func LoadDetectedSets(
	path string,
	projectDirectory string,
	enclosingDirectory string,
	registeredNames []string,
	detection DetectedSets,
) (*Configuration, error) {
	loaded, loadError := loadDetectedSets(path, projectDirectory, enclosingDirectory, registeredNames, detection)
	if loadError != nil {
		return nil, loadError
	}
	if loaded.unmetPin != nil {
		return nil, loaded.unmetPin
	}
	return loaded, nil
}

// LoadNestedDetectedSets is LoadDetectedSets for a nested repository's own settings file, whose unmet `cohere` pin is
// kept on the configuration rather than refused, as LoadNestedFor keeps it.
func LoadNestedDetectedSets(
	path string,
	projectDirectory string,
	enclosingDirectory string,
	registeredNames []string,
	detection DetectedSets,
) (*Configuration, error) {
	return loadDetectedSets(path, projectDirectory, enclosingDirectory, registeredNames, detection)
}

// loadDetectedSets is LoadDetectedSets with an unmet `cohere` pin kept on the configuration rather than refused. The
// whole stack's configuration keeps it, since it is the one the run holds.
func loadDetectedSets(
	path string,
	projectDirectory string,
	enclosingDirectory string,
	registeredNames []string,
	detection DetectedSets,
) (*Configuration, error) {
	root, absolutePathError := filepath.Abs(filepath.Dir(path))
	if absolutePathError != nil {
		return nil, fmt.Errorf("resolving the config directory for %s: %w", path, absolutePathError)
	}
	var ownLayers []settings_file.Layer
	if _, statError := os.Stat(path); statError == nil {
		var readConfigurationLayersError error
		ownLayers, readConfigurationLayersError = settings_chain.ReadLayers(
			path,
			projectDirectory,
			enclosingDirectory,
			nil,
		)
		if readConfigurationLayersError != nil {
			return nil, readConfigurationLayersError
		}
	}

	tailwind := detection.TailwindEntryPoint != ""
	whole, loadDetectedSetsVariantError := loadDetectedSetsVariant(
		ownLayers,
		root,
		registeredNames,
		detectedSetsVariant{react: true, next: true},
		true,
	)
	if loadDetectedSetsVariantError != nil {
		return nil, loadDetectedSetsVariantError
	}
	dispatch := &detectedSetsDispatch{
		detection:    detection,
		variants:     map[detectedSetsVariant]*Configuration{},
		gatedReasons: map[string]OffReason{},
	}
	for _, variant := range []detectedSetsVariant{{}, {react: true}, {next: true}, {react: true, next: true}} {
		loaded, loadDetectedSetsVariantError := loadDetectedSetsVariant(
			ownLayers,
			root,
			registeredNames,
			variant,
			tailwind,
		)
		if loadDetectedSetsVariantError != nil {
			return nil, loadDetectedSetsVariantError
		}
		// The detected sets ignore what they ignore for every file, whichever set wrote the pattern.
		loaded.IgnorePatterns = whole.IgnorePatterns
		loaded.IgnoreEntries = whole.IgnoreEntries
		dispatch.variants[variant] = loaded
	}

	dispatch.applied = []AppliedSet{
		{Name: TypeScriptSetName, Evidence: "every file", Applied: true},
		perFileSet(ReactSetName, len(detection.ReactFiles), "import react or contain JSX"),
		perFileSet(NextSetName, len(detection.NextFiles), "import next or are Next's own files"),
	}
	if tailwind {
		dispatch.applied = append(dispatch.applied, AppliedSet{Name: TailwindSetName, Applied: true,
			Evidence: "every file, since " +
				relativeTo(root, detection.TailwindEntryPoint) +
				" is a Tailwind stylesheet"})
	} else {
		dispatch.applied = append(
			dispatch.applied,
			AppliedSet{Name: TailwindSetName, Evidence: detection.TailwindSkipped},
		)
	}

	// Every rule the whole stack would run, padded into each variant that lacks it as an off, so a file
	// a set does not fit reads that set's rules as off for a reason rather than as unconfigured.
	setReasons := map[string]string{
		ReactSetName:    "cohere:react applies only to files that import react or contain JSX",
		NextSetName:     "cohere:next applies only to files that import next or are Next's own files",
		TailwindSetName: "cohere:tailwind is not applied: " + detection.TailwindSkipped,
	}
	wholeKeys := whole.RuleKeys()
	for _, variant := range dispatch.variants {
		have := map[string]bool{}
		for _, key := range variant.RuleKeys() {
			have[key] = true
		}
		for _, key := range wholeKeys {
			if have[key] {
				continue
			}
			variant.Rules[key] = RuleSetting{Severity: SeverityOff}
			if _, reasoned := dispatch.gatedReasons[key]; !reasoned {
				dispatch.gatedReasons[key] = OffReason{
					File:   whole.ruleWriters[key],
					Reason: setReasons[whole.ruleWriters[key]],
				}
			}
		}
	}
	whole.detectedSets = dispatch
	return whole, nil
}

func perFileSet(name string, files int, evidence string) AppliedSet {
	if files == 0 {
		return AppliedSet{Name: name, Evidence: "no file " + singularVerb(1, evidence)}
	}
	noun := "files that"
	if files == 1 {
		noun = "file that"
	}
	return AppliedSet{
		Name:     name,
		Applied:  true,
		Evidence: fmt.Sprintf("%d %s %s", files, noun, singularVerb(files, evidence)),
	}
}

// singularVerb turns "import react or contain JSX" into "imports react or contains JSX" for one file.
func singularVerb(files int, evidence string) string {
	if files != 1 {
		return evidence
	}
	return strings.NewReplacer("import ", "imports ", "contain ", "contains ", "are ", "is one of ").Replace(evidence)
}

func relativeTo(root string, path string) string {
	if relative, relativePathError := filepath.Rel(
		root,
		path,
	); relativePathError == nil && !strings.HasPrefix(relative, "..") {
		return filepath.ToSlash(relative)
	}
	return path
}

// loadDetectedSetsVariant loads cohere:typescript, the per-file sets variant names, cohere:tailwind when
// tailwind is true, and the project's own layers on top, each of which extends every set so a rule it
// writes replaces the set's ruling rather than colliding with it.
func loadDetectedSetsVariant(
	ownLayers []settings_file.Layer,
	root string,
	registeredNames []string,
	variant detectedSetsVariant,
	tailwind bool,
) (*Configuration, error) {
	sets := []string{TypeScriptSetName}
	if variant.react {
		sets = append(sets, ReactSetName)
	}
	if variant.next {
		sets = append(sets, NextSetName)
	}
	if tailwind {
		sets = append(sets, TailwindSetName)
	}
	var layers []settings_file.Layer
	read := map[string]bool{}
	for _, set := range sets {
		setLayers, readConfigurationLayersError := settings_chain.ReadLayers(set, "", "", nil)
		if readConfigurationLayersError != nil {
			return nil, readConfigurationLayersError
		}
		for _, setLayer := range setLayers {
			if !read[setLayer.Path] {
				read[setLayer.Path] = true
				layers = append(layers, setLayer)
			}
		}
	}
	for _, ownLayer := range ownLayers {
		ownLayer.Extended = append(append([]string(nil), ownLayer.Extended...), sets...)
		layers = append(layers, ownLayer)
	}
	loaded, loadLayersError := loadLayers(layers, root, registeredNames)
	if loadLayersError != nil {
		return nil, loadLayersError
	}
	loaded.Restated = restatedOverDetectedSets(loaded.Restated)
	return loaded, nil
}
