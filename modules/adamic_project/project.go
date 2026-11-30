package adamic_project

import (
	"encoding/json"
	"fmt"
	"slices"
)

// A Project is what an Adamic.jsonc says. Include, Exclude and Files are TypeScript's patterns and paths,
// relative to the project's directory.
type Project struct {
	Include []string
	Exclude []string
	Files   []string
	Host    Host
}

// CompilerOptions are the fixed compiler options for the project's host, as JSON values. They are a copy,
// so a caller may change them without changing the table.
//
//cohere:ignore consistency-no-any the options are JSON values of several types, as a tsconfig.json holds them
func (project Project) CompilerOptions() map[string]any {
	fixed, isHost := FixedCompilerOptions[project.Host]
	if !isHost {
		// Invariant: Parse makes a project of one of the two hosts alone, so one of another was built wrong by
		// hand, and the language fixes no options for a host it doesn't know.
		panic(fmt.Sprintf("adamic_project: %q is not a host; it is %q or %q", project.Host, HostStandalone, HostNode))
	}
	options := make(map[string]any, len(fixed))
	for name, value := range fixed {
		if values, isArray := value.([]any); isArray {
			options[name] = slices.Clone(values)
			continue
		}
		options[name] = value
	}
	return options
}

// TsconfigJson is the tsconfig.json equivalent to the project, the one cohere's TypeScript fork reads: the
// fixed compiler options for its host, sourceExtensions beside them (a key of the fork's own, read at the
// top level rather than inside compilerOptions), and the project's include, with its exclude and files when
// it sets any. Its keys are sorted, so the same project is the same bytes every time.
func (project Project) TsconfigJson() []byte {
	tsconfig := map[string]any{
		"compilerOptions":  project.CompilerOptions(),
		"sourceExtensions": []string{SourceExtension},
		// An include of nil would print as null, which TypeScript refuses.
		"include": append([]string{}, project.Include...),
	}
	if len(project.Exclude) > 0 {
		tsconfig["exclude"] = project.Exclude
	}
	if len(project.Files) > 0 {
		tsconfig["files"] = project.Files
	}
	// encoding/json writes a map's keys in sorted order.
	contents, marshalError := json.MarshalIndent(tsconfig, "", "\t")
	if marshalError != nil {
		// Invariant: every value here is a map, a string, a boolean or a list of them, which always marshal.
		panic(marshalError)
	}
	return append(contents, '\n')
}
