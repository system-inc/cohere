package driver

import (
	"github.com/microsoft/TypeScript/tsc/shim/tspath"

	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// attachWorkers finds the wrangler configs in the project's directories and what each runs on workerd
// (settings_file.FindWorkers), and keeps them on the configuration, each config among its Sources. The program must
// be built first: a config is looked for beside the program's files, and its `main` must be one of them.
//
// The probes go through the program's own file system, so the run cache records each config read and each looked for
// and absent, and an edit to one, or one created, is a changed input.
//
// Mutates: lintConfiguration its Workers and Sources are the configs found
func attachWorkers(graph *program.Graph, lintConfiguration *settings.Configuration, projectRoot string) error {
	projectFiles := graph.ProjectFiles()
	fileNames := make([]string, 0, len(projectFiles))
	for _, projectFile := range projectFiles {
		fileNames = append(fileNames, projectFile.FileName().AsString())
	}
	workers, findWorkersError := settings_file.FindWorkers(
		projectRoot,
		fileNames,
		graph.Program.Host().FS(),
		func(fileName string) bool { return graph.Program.GetSourceFile(tspath.RootedFilePath(fileName)) != nil },
	)
	if findWorkersError != nil {
		return findWorkersError
	}
	lintConfiguration.Workers = workers
	lintConfiguration.Sources = append(lintConfiguration.Sources, workers.Configurations...)
	return nil
}
