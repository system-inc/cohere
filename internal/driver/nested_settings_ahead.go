package driver

import (
	"path/filepath"

	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/settings/settings_file"
)

// nestedSettingsAhead is the settings of each submodule the project declares, each read on a goroutine of its own while
// the program builds (#t6fjv4v). attachNestedConfigurations needs those of the submodules the program's files sit in,
// which it learns only from the program, and read there one after another they were 20 to 25ms between the build and
// the walk of a run that had nothing to check.
//
// A submodule no program file sits in is read for nothing, and so are its settings' errors: only what
// attachNestedConfigurations asks for is ever taken. One whose sets are detected from the program's files is left for
// it to read, as the run's own settings are (startLintConfigurationAhead).
type nestedSettingsAhead struct {
	// listed closes once settings holds every submodule that is being read.
	listed   chan struct{}
	settings map[string]*nestedSettingsReading
}

// nestedSettingsReading is one submodule's settings, set before done closes.
type nestedSettingsReading struct {
	done          chan struct{}
	configuration *settings.Configuration
	loadError     error
}

// startNestedSettingsAhead begins reading them and returns at once.
//
// Mutates: invocation the reading begun here is the run's, taken by configureLint
func startNestedSettingsAhead(invocation *cohereInvocation, location projectLocation) {
	ahead := &nestedSettingsAhead{listed: make(chan struct{}), settings: map[string]*nestedSettingsReading{}}
	go func() {
		defer close(ahead.listed)
		// Ignored: submodules that can't be listed are read where they are met, as without this.
		repositories, _, _ := declaredNestedRepositories(location.Root)
		for _, relative := range repositories {
			directory := filepath.Join(location.Root, relative)
			nested := nestedLocation(settings.NestedRepository{
				Directory:    directory,
				SettingsFile: settings_file.PathIn(directory),
			}, location.Root)
			reading := &nestedSettingsReading{done: make(chan struct{})}
			ahead.settings[nested.LintConfigurationFileName] = reading
			go func() {
				defer close(reading.done)
				if !usesDetectedSets(nested) {
					reading.configuration, reading.loadError = loadNamedNestedConfiguration(nested)
				}
			}()
		}
	}()
	invocation.nestedSettingsAhead = ahead
}

// take is what was read of location's settings, and false when nothing was. A nil ahead has read nothing.
func (ahead *nestedSettingsAhead) take(location projectLocation) (*settings.Configuration, error, bool) {
	if ahead == nil {
		return nil, nil, false
	}
	<-ahead.listed
	reading, isRead := ahead.settings[location.LintConfigurationFileName]
	if !isRead {
		return nil, nil, false
	}
	<-reading.done
	return reading.configuration, reading.loadError, reading.configuration != nil || reading.loadError != nil
}
