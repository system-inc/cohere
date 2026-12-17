package driver

import (
	"fmt"
	"path/filepath"
	"strconv"

	"github.com/system-inc/cohere/internal/settings"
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

// loadProbeSettings loads the settings `--print-configuration` answers its probe by, at path. A nested repository's
// own, when nested says the probe is in one, is loaded as the run's lint loads it (LoadNestedFor): its `cohere` pin a
// release does not meet refuses nothing, and the view notes it on standard error, in the footer's words. The run's own
// file is loaded as always, its unmet pin refused.
func loadProbeSettings(
	invocation *cohereInvocation,
	location projectLocation,
	path string,
	projectDirectory string,
	nested bool,
) (*settings.Configuration, error) {
	if !nested {
		return settings.LoadFor(path, projectDirectory, registeredRuleNames())
	}
	loaded, loadError := settings.LoadNestedFor(path, projectDirectory, registeredRuleNames())
	if loadError != nil {
		return nil, loadError
	}
	if pin, unmet := nestedPinOf(loaded, location.Root, path, runningRelease(invocation)); unmet {
		fmt.Fprintf(invocation.streams.errors, "note: %s\n", nestedPinSegment(pin))
	}
	return loaded, nil
}
