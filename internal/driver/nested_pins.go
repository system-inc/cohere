package driver

import (
	release "github.com/system-inc/cohere/internal/release/packaging"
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

	// JudgedBy is the running binary's release.
	JudgedBy string `json:"judgedBy"`
}

// nestedPinsOf is each nested repository whose `cohere` pin running does not meet, in the order the configuration
// holds them, outermost first. None when running is "dev": a local build names no release, and no pin judges it, as
// the run's own pin does not. A pin running does not read against is named too, since the run judged the
// repository all the same.
func nestedPinsOf(lintConfiguration *settings.Configuration, running string) []nestedPin {
	if running == "dev" {
		return nil
	}
	var pins []nestedPin
	for _, nested := range lintConfiguration.Nested() {
		pin := nested.Configuration.CohereVersion
		if pin == nil {
			continue
		}
		if admitted, admitsError := pin.Admits(running); admitsError == nil && admitted {
			continue
		}
		pins = append(pins, nestedPin{
			Repository:   relativeWhereBelow(lintConfiguration.Root, nested.Directory),
			SettingsFile: relativeWhereBelow(lintConfiguration.Root, nested.SettingsFile),
			Pin:          pin.Text,
			JudgedBy:     running,
		})
	}
	return pins
}

// runningRelease is the release this binary was published as, "dev" for a local build. COHERE_TEST_RELEASE_VERSION
// stands one in for a test run, which is a local build, so a nested pin's footer can be read end to end; the run's
// own pin is still judged by the binary's own release (settings.LoadFor).
func runningRelease(invocation *cohereInvocation) string {
	if standIn := invocation.environmentValue("COHERE_TEST_RELEASE_VERSION"); standIn != "" {
		return standIn
	}
	return release.Current().Version
}

// nestedPinsSegments is the footer's words for each nested pin, one segment each:
//
//	libraries/base pins cohere 0.2.1213, judged by 0.2.1224
func nestedPinsSegments(pins []nestedPin) []string {
	segments := make([]string, 0, len(pins))
	for _, pin := range pins {
		segments = append(segments, pin.Repository+" pins cohere "+pin.Pin+", judged by "+pin.JudgedBy)
	}
	return segments
}
