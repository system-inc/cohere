package driver

import (
	"fmt"
	"path/filepath"

	"github.com/system-inc/cohere/internal/format/format_files"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// programFiles is every file the program holds, cleaned to the form the format scope holds names in. It is what
// decides which files under testdata are source rather than fixtures.
func programFiles(graph *program.Graph) map[string]struct{} {
	held := map[string]struct{}{}
	if graph == nil {
		return held
	}
	for _, sourceFile := range graph.ProjectFiles() {
		held[filepath.Clean(sourceFile.FileName().AsString())] = struct{}{}
	}
	return held
}

// programIncluded is programFiles for a run that builds no graph, `--format-only`: the files the tsconfig includes,
// read from the config alone, as adamicIncluded reads the `.a` ones.
func programIncluded(configurationFileName string) (map[string]struct{}, error) {
	configuration, readProjectConfigurationError := program.ReadProjectConfiguration(configurationFileName)
	if readProjectConfigurationError != nil {
		return nil, readProjectConfigurationError
	}
	held := make(map[string]struct{}, len(configuration.FileNames))
	for _, fileName := range configuration.FileNames {
		held[fileName] = struct{}{}
	}
	return held, nil
}

// joinFixtures adds the program's files under testdata to the format scope. The walk never enters testdata, but
// a file the program compiles is in format scope wherever it sits (format_files.JoinFixtures). It returns the scope
// with them taken (takeFixtures) and every file joined, for the format record to keep their entries.
//
// The directories the join entered, their ignore files and the files it admitted are declared to the run cache as the
// walk's are, so an edit to one of them is not replayed over. They are declared after the walk's own, which a scope
// drawn earlier has already declared.
//
// Mutates: invocation the run cache's inputs gain what the join read, and a failed join is said on its errors
func joinFixtures(
	invocation *cohereInvocation,
	scope formatScope,
	formatter fileFormatter,
	configurationFileName string,
	graph *program.Graph,
) (formatScope, []string) {
	if scope.fixtures == nil || len(scope.fixtures.SkippedFixtures) == 0 || !scope.joinsClaimed {
		return scope, nil
	}
	var held map[string]struct{}
	if graph != nil {
		held = programFiles(graph)
	} else {
		// The tsconfig is an input this run declared it never reads, so it is not replayed.
		declineRunCache(invocation, "the tsconfig says which files under testdata are source")
		included, includedError := programIncluded(configurationFileName)
		if includedError != nil {
			fmt.Fprintf(
				invocation.streams.errors,
				"⚠ the program's files under testdata were not formatted: reading the tsconfig to see which are source: %v\n",
				includedError,
			)
			return scope, nil
		}
		held = included
	}
	held = ownedHere(invocation, held)
	directories, ignoreFiles := len(scope.fixtures.Directories), len(scope.fixtures.IgnoreFiles)
	joined, joinError := format_files.JoinFixtures(scope.fixtures, held, formatter.Handles, nil)
	if joinError != nil {
		// Said rather than swallowed: the files stay out of the scope, and the reason is the run's.
		fmt.Fprintf(
			invocation.streams.errors,
			"⚠ the program's files under testdata were not formatted: %v\n",
			joinError,
		)
		return scope, nil
	}
	declareFormatWalk(invocation, format_files.Enumeration{
		Root:        scope.fixtures.Root,
		Directories: scope.fixtures.Directories[directories:],
		IgnoreFiles: scope.fixtures.IgnoreFiles[ignoreFiles:],
		Files:       joined,
	})
	return scope.takeFixtures(joined), joined
}

// ownedHere is the program's files less those another run formats: the nested projects' and the languages this run
// leaves out, which the walk leaves out too, so a file under testdata is joined only where this run is the one to
// format it.
func ownedHere(invocation *cohereInvocation, held map[string]struct{}) map[string]struct{} {
	files := make([]string, 0, len(held))
	for fileName := range held {
		files = append(files, fileName)
	}
	owned := make(map[string]struct{}, len(held))
	for _, fileName := range withoutYieldedDirectories(invocation, format_files.Enumeration{Files: files}).Files {
		owned[fileName] = struct{}{}
	}
	return owned
}
