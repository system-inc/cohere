package driver

import (
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule_names"
)

// attachBaseFolders reads where a Base project keeps its modules and its workers (settings_file.ReadBaseFolders), from
// the package.json beside the project's settings file, and keeps them on the configuration. The program must be built
// first: the read goes through the program's own file system, so the run cache records it, the package.json read or
// looked for and absent, and an edit to it is a changed input. The findings cache learns the same from the rule's
// program fingerprint, which holds both folders.
//
// Only base/boundary-no-module-worker-import reads the folders, so a run where that rule is on for no file of the
// program reads no package.json for them.
//
// Mutates: lintConfiguration its BaseFolders are the folders read
func attachBaseFolders(graph *program.Graph, lintConfiguration *settings.Configuration) {
	projectFiles := graph.ProjectFiles()
	fileNames := make([]string, 0, len(projectFiles))
	for _, projectFile := range projectFiles {
		fileNames = append(fileNames, projectFile.FileName().AsString())
	}
	if !ruleOnForSomeFile(lintConfiguration, rule_names.BoundaryNoModuleWorkerImport, fileNames) {
		return
	}
	lintConfiguration.BaseFolders = settings_file.ReadBaseFolders(lintConfiguration.Root, graph.Program.Host().FS())
}
