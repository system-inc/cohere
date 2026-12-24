package driver

import (
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// directoryNoter is what makes a directory an input of invocation's run (rule.OptionsBase.NoteDirectory), nil when the
// run isn't recorded.
func directoryNoter(invocation *cohereInvocation) func(directory string) {
	if invocation.runCache == nil {
		return nil
	}
	return invocation.runCache.recorder.NoteDirectory
}

// optionsBase is what the options in lintConfiguration are decoded against: a rule's relative path is anchored at the
// lint config's own directory, and an absent one at the project root. noteDirectory is directoryNoter's, nil for a
// command that runs no rule.
//
// Every graph takes its options' base from here, so one rebuilt after fixing anchors them as the first did. Decoded
// with no base it would refuse a relative path the first graph took, and fail the run halfway for a config nobody
// changed.
func optionsBase(
	noteDirectory func(directory string),
	lintConfiguration *settings.Configuration,
	projectRoot string,
) rule.OptionsBase {
	base := rule.OptionsBase{ProjectRoot: projectRoot, NoteDirectory: noteDirectory}
	if lintConfiguration != nil {
		base.ConfigurationDirectory = lintConfiguration.Root
		base.Settings = lintConfiguration.Settings
		base.ProjectKind = lintConfiguration.ProjectKind
		base.Workers = lintConfiguration.Workers.Entries
		base.BaseModulesFolder = lintConfiguration.BaseFolders.Modules
		base.BaseWorkersFolder = lintConfiguration.BaseFolders.Workers
	}
	return base
}
