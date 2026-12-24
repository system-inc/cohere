package driver

import (
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/registry"
)

// lintConfigAhead is the lint config read on its own goroutine while the graph builds (#g3046x5).
//
// Loading the config and checking its settings need nothing from the program for a project whose settings name
// their own sets. On a cold run of a large project the two sat on the path between the graph and the walk for 45 to
// 50ms: about 19ms of work measured alone (11.5ms loading, 6.7ms of the first settings check), the rest the main
// goroutine waiting for a core beside the ten others busy then. Begun before the build, they run during it, which
// is bound by the kernel's file opens rather than the cores. Only the selectors, which ask which files an
// override reaches, wait for the program, and they took about 2.5ms.
//
// A zero-config project's sets are detected from the program's files (detected_sets.Detect), so its config is read
// after the build, as it always was: startLintConfigAhead returns nil for it.
type lintConfigAhead struct {
	done chan struct{}

	// Set before done closes. The errors are kept apart so configureLint reports them in the order it always did:
	// the load's, then the selectors', then the settings'.
	configuration *settings.Configuration
	loadError     error
	settingsError error
	options       settings.OptionsRegistry
}

// startLintConfigAhead begins reading the config and returns at once, or returns nil when the config can only be
// read with the program built.
func startLintConfigAhead(invocation *cohereInvocation, location projectLocation) *lintConfigAhead {
	if usesDetectedSets(location) {
		return nil
	}
	ahead := &lintConfigAhead{done: make(chan struct{})}
	// Taken here, since a build that fails lets the run's recording go while this still reads (abandonRunCache).
	noteDirectory := directoryNoter(invocation)
	go func() {
		defer close(ahead.done)
		// What loadLintConfiguration does for a project that names its sets.
		ahead.configuration, ahead.loadError = loadOwnLintConfiguration(location)
		if ahead.loadError != nil {
			return
		}
		base := optionsBase(noteDirectory, ahead.configuration, location.Root)
		ahead.settingsError = registry.CheckSettings(base)
		if ahead.settingsError == nil {
			ahead.options = registry.OptionsAt(base)
		}
	}()
	return ahead
}
