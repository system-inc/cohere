package driver

import (
	"fmt"
	"path/filepath"
	"strconv"

	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/settings/settings_file"
)

// nestedPin is a nested repository whose own Cohere.ts pins cohere to releases the running binary is not (#r1wsj43,
// system_cohere's S6). A root run is one binary, and it judges every repository of its program with itself, so the
// pin never refuses the run: the footer says which release judged the repository, once per repository.
type nestedPin struct {
	// Repository is the nested repository's root, relative to the run's root and slash-separated.
	Repository string `json:"repository"`

	// SettingsFile is its Cohere.ts, relative to the run's root and slash-separated.
	SettingsFile string `json:"settingsFile"`

	// Pin is the range its `cohere` key writes, as written.
	Pin string `json:"pin"`

	// JudgedBy is the running binary's release, as its provenance says it, which may not read as a version.
	JudgedBy string `json:"judgedBy"`
}

// nestedPinsOf is each nested repository whose `cohere` pin running does not meet, in the order the configuration
// holds them, outermost first, each named from the configuration's root (nestedPinOf).
func nestedPinsOf(lintConfiguration *settings.Configuration, running string) []nestedPin {
	var pins []nestedPin
	for _, nested := range lintConfiguration.Nested() {
		if pin, unmet := nestedPinOf(
			nested.Configuration,
			lintConfiguration.Root,
			nested.SettingsFile,
			running,
		); unmet {
			pins = append(pins, pin)
		}
	}
	return pins
}

// nestedPinOf is the nested repository whose settings file is settingsFile, loaded as configuration, when its
// `cohere` pin running does not meet, named from root, and whether it is one. Not one when it pins nothing, or when
// running is "dev": a local build names no release, and no pin judges it, as the run's own pin does not. A running
// release that does not read as a version is named, never skipped as dev is: a dev build is a local build by its
// own word, and a release stamped unreadable is a broken build whose pin would otherwise read as met.
func nestedPinOf(
	configuration *settings.Configuration,
	root string,
	settingsFile string,
	running string,
) (nestedPin, bool) {
	pin := configuration.CohereVersion
	if pin == nil || running == "dev" {
		return nestedPin{}, false
	}
	if admitted, admitsError := pin.Admits(running); admitsError == nil && admitted {
		return nestedPin{}, false
	}
	return nestedPin{
		Repository:   relativeWhereBelow(root, filepath.Dir(settingsFile)),
		SettingsFile: relativeWhereBelow(root, settingsFile),
		Pin:          pin.Text,
		JudgedBy:     running,
	}, true
}

// runningRelease is the release the run is, as its request named it (cohereInvocation.provenance), "dev" for a local
// build: the linker's stamp, which a test sets by building a stamped binary.
func runningRelease(invocation *cohereInvocation) string {
	return invocation.provenance.Version
}

// nestedPinsSegments is the footer's words for each nested pin, one segment each:
//
//	libraries/base pins cohere 0.2.1213, judged by 0.2.1224
//	libraries/base pins cohere 0.2.1213, judged by a release that does not read as a version ("")
func nestedPinsSegments(pins []nestedPin) []string {
	segments := make([]string, 0, len(pins))
	for _, pin := range pins {
		segments = append(segments, nestedPinSegment(pin))
	}
	return segments
}

// nestedPinSegment is one nested pin's words, the footer's and `--print-configuration`'s.
func nestedPinSegment(pin nestedPin) string {
	judgedBy := pin.JudgedBy
	if !settings.ReadsAsVersion(pin.JudgedBy) {
		judgedBy = "a release that does not read as a version (" + strconv.Quote(pin.JudgedBy) + ")"
	}
	return pin.Repository + " pins cohere " + pin.Pin + ", judged by " + judgedBy
}

// loadProbeSettings loads the settings `--print-configuration` answers its probe, probePath, by, at path. The run's own
// file is loaded as always, its unmet pin refused. A nested repository's own, when nested says the probe is in one, is
// answered as the run's lint answers its file (settings.Configuration.Resolve through the repository dispatch):
//
//   - the run's own settings are loaded first, as the lint loads them, so a pin of the run's own this release does
//     not meet refuses the view as it refuses every run of this tree, which the view stands in for;
//   - then the run's ignores, and each enclosing nested repository's, outermost in, are asked of the probe, and the
//     first that takes it is said on standard error, naming the pattern and the file that wrote it, and excluded is
//     true, since a parent's ignore wins and no rule of the probe's own repository runs on it;
//   - only then is the probe's own file loaded as the lint loads it (LoadNestedFor), with the run's own root as its
//     enclosing project: its `cohere` pin a release does not meet refuses nothing, and the view notes it on standard
//     error, in the footer's words.
func loadProbeSettings(
	invocation *cohereInvocation,
	location projectLocation,
	path string,
	projectDirectory string,
	nested bool,
	probePath string,
) (configuration *settings.Configuration, excluded bool, loadError error) {
	if !nested {
		loaded, loadForError := settings.LoadFor(path, projectDirectory, "", registeredRuleNames())
		return loaded, false, loadForError
	}
	enclosingIgnore, enclosingIgnoreError := enclosingIgnoreOf(location, path, probePath)
	if enclosingIgnoreError != nil {
		return nil, false, enclosingIgnoreError
	}
	if enclosingIgnore != "" {
		fmt.Fprintf(invocation.streams.errors, "note: %s is excluded by %s, so no rule applies to it\n", probePath,
			enclosingIgnore)
		return nil, true, nil
	}
	loaded, loadNestedForError := settings.LoadNestedFor(path, projectDirectory, location.Root, registeredRuleNames())
	if loadNestedForError != nil {
		return nil, false, loadNestedForError
	}
	if pin, unmet := nestedPinOf(loaded, location.Root, path, runningRelease(invocation)); unmet {
		fmt.Fprintf(invocation.streams.errors, "note: %s\n", nestedPinSegment(pin))
	}
	return loaded, false, nil
}

// probeLoadError is the error `--print-configuration` ends on after loadProbeSettings, path's in words, nil when it
// loaded or excluded the probe without one.
func probeLoadError(path string, loadError error) error {
	if loadError == nil {
		return nil
	}
	return fmt.Errorf("reading %s: %w", path, loadError)
}

// enclosingIgnoreOf is the ignore of the run's settings, or of a nested repository enclosing the one whose settings
// file is governing, that takes probePath, outermost first, as `ignore pattern "library/**" in Cohere.ts`, empty when
// none does. The run's own settings refuse as the lint's load refuses them, an unmet pin among them; an enclosing
// nested repository's are loaded as the lint loads them, never refused for their pin (LoadNestedFor,
// LoadNestedDetectedSets).
func enclosingIgnoreOf(location projectLocation, governing string, probePath string) (string, error) {
	resolver := settings_file.NewGoverningResolver(location.Root)
	root, rootError := resolver.For(location.Root)
	if rootError != nil {
		return "", rootError
	}
	enclosing := []projectLocation{location}
	var between []projectLocation
	for directory := filepath.Dir(filepath.Dir(governing)); ; {
		boundary, boundaryError := resolver.For(directory)
		if boundaryError != nil {
			return "", boundaryError
		}
		if boundary.Directory == root.Directory || filepath.Dir(boundary.Directory) == boundary.Directory {
			break
		}
		between = append([]projectLocation{{
			Root:                      boundary.Directory,
			LintConfigurationFileName: boundary.File,
			EnclosingRoot:             location.Root,
		}}, between...)
		directory = filepath.Dir(boundary.Directory)
	}
	enclosing = append(enclosing, between...)
	for index, repository := range enclosing {
		configuration, loadError := loadEnclosingSettings(repository, index > 0)
		if loadError != nil {
			return "", loadError
		}
		if resolved := configuration.Resolve(probePath); resolved.Ignored {
			return "ignore pattern " + strconv.Quote(resolved.IgnoredBy) + " in " +
				relativeWhereBelow(location.Root, repository.LintConfigurationFileName), nil
		}
	}
	return "", nil
}

// loadEnclosingSettings loads location's settings as the lint loads them, with no program to detect per-file sets
// from, which ignores never depend on: every detected set's under zero config. nested is whether they are a nested
// repository's, whose unmet pin is kept rather than refused.
func loadEnclosingSettings(location projectLocation, nested bool) (*settings.Configuration, error) {
	switch {
	case usesDetectedSets(location) && nested:
		return settings.LoadNestedDetectedSets(
			location.LintConfigurationFileName,
			location.Root,
			location.EnclosingRoot,
			registeredRuleNames(),
			settings.DetectedSets{},
		)
	case usesDetectedSets(location):
		return settings.LoadDetectedSets(location.LintConfigurationFileName, location.Root, location.EnclosingRoot,
			registeredRuleNames(), settings.DetectedSets{})
	case nested:
		return settings.LoadNestedFor(location.LintConfigurationFileName, location.Root, location.EnclosingRoot,
			registeredRuleNames())
	default:
		return settings.LoadFor(location.LintConfigurationFileName, location.Root, location.EnclosingRoot,
			registeredRuleNames())
	}
}
