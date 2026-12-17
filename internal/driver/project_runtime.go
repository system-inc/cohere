package driver

import "github.com/system-inc/cohere/internal/settings"

// projectRuntime is one runtime a configuration of the run names, with what it is read against: the configuration
// that names it, whose Root its glob roots are matched from, and, for a nested repository's, that repository.
type projectRuntime struct {
	runtime       settings.Runtime
	configuration *settings.Configuration

	// repository is the nested repository's directory from the run's root, in slashes, and repositoryDirectory the
	// same absolute, both empty for a runtime of the run's own settings.
	repository          string
	repositoryDirectory string
}

// label is how the run names the runtime: its name for one of the run's own, and the repository's path before it for a
// nested repository's, `libraries/base: Node`, since a name is unique only within the configuration that writes it.
func (runtime projectRuntime) label() string {
	if runtime.repository == "" {
		return runtime.runtime.Name
	}
	return runtime.repository + ": " + runtime.runtime.Name
}

// spoken is how a line of the run's account names the runtime: its name for one of the run's own, and `Node in
// libraries/base` for a nested repository's, which reads as a sentence where the label's colon would stand beside the
// line's own.
func (runtime projectRuntime) spoken() string {
	if runtime.repository == "" {
		return runtime.runtime.Name
	}
	return runtime.runtime.Name + " in " + runtime.repository
}

// projectRuntimesOf is every runtime the run's configurations name: configuration's own, in name order, then each
// nested repository's, outermost first. A repository that governs no file the run checks (GovernsNoFile) has nothing
// for its runtimes to root, and is passed over: the run reads it for its ignores alone.
func projectRuntimesOf(configuration *settings.Configuration, root string) []projectRuntime {
	var runtimes []projectRuntime
	for _, runtime := range configuration.Runtimes {
		runtimes = append(runtimes, projectRuntime{runtime: runtime, configuration: configuration})
	}
	for _, repository := range configuration.Nested() {
		if repository.GovernsNoFile {
			continue
		}
		for _, runtime := range repository.Configuration.Runtimes {
			runtimes = append(runtimes, projectRuntime{
				runtime:             runtime,
				configuration:       repository.Configuration,
				repository:          relativeWhereBelow(root, repository.Directory),
				repositoryDirectory: repository.Directory,
			})
		}
	}
	return runtimes
}
