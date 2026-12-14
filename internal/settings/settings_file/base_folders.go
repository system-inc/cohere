package settings_file

import (
	"encoding/json"
	"path"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"
)

/*
 * Where a Base project keeps its modules and its workers (#eevvm2e), which base/boundary-no-module-worker-import reads.
 *
 * Base fixes its modules folder as a path, `source/modules` of the project (command-line/graphql/
 * GraphQlSchemaDestination.ts, projectModulesSourcePath), and lets a project name its workers folder in package.json,
 * `"base": { "workersFolder": "..." }` (command-line/worker/BaseWorkerLocation.ts), so both are read the way Base
 * reads them. The workers folder, never each worker's `main` directory, is the boundary: the folder holds
 * WorkerRegistries.ts, which names every worker, so a module importing it drags every worker in at once, and it sits
 * beside the workers rather than in any one of them.
 */

// baseModulesFolder is where Base keeps a project's own modules, from the project's directory.
const baseModulesFolder = "source/modules"

// baseDefaultWorkersFolder is the workers folder Base takes when package.json names none, from the project's
// directory.
const baseDefaultWorkersFolder = "workers"

// BaseFolders are a Base project's modules folder and workers folder, absolute and slash separated, as the program
// names its files. Empty when the run read neither.
type BaseFolders struct {
	Modules string
	Workers string
}

// ReadBaseFolders reads the folders of a project whose settings file sits in root, through the program's own file
// system, so the run cache records the package.json read, or looked for and absent, as an input.
//
// The workers folder is package.json's `base.workersFolder` beside the settings file, a non-empty string resolved
// against that directory, and otherwise root's `workers`, as Base's resolveBaseWorkerLocation decides it with the two
// steps cohere has no part in left out: its `--workersFolder` flag and a working directory that is itself a worker,
// since a project is judged from its settings file and never from where a command was typed. Base walks up from its
// working directory to the nearest package.json naming the key; root's own is the one a project's settings file
// sits beside, so that is the one read.
//
// A package.json that can't be read or parsed, or whose `base` isn't an object, reads as naming none, as Base's
// readBaseKeyFromPackageJson reads it. When root has no `workers` folder Base takes root itself; the rule judges
// nothing there either way, since root holds the modules folder, so the folder is never looked for on disk.
func ReadBaseFolders(root string, fileSystem WorkerFileSystem) BaseFolders {
	directory := strings.TrimSuffix(tspath.NormalizePath(root), "/")
	folders := BaseFolders{
		Modules: path.Join(directory, baseModulesFolder),
		Workers: path.Join(directory, baseDefaultWorkersFolder),
	}
	packageJson := path.Join(directory, packageJsonFileName)
	if !fileSystem.FileExists(tspath.RootedFilePath(packageJson)) {
		return folders
	}
	contents, read := fileSystem.ReadFile(tspath.RootedFilePath(packageJson))
	if !read {
		return folders
	}
	var manifest struct {
		Base json.RawMessage `json:"base"`
	}
	if decodeError := json.Unmarshal([]byte(contents), &manifest); decodeError != nil || len(manifest.Base) == 0 {
		return folders
	}
	var base map[string]json.RawMessage
	if decodeError := json.Unmarshal(manifest.Base, &base); decodeError != nil || base == nil {
		return folders
	}
	var workersFolder string
	if decodeError := json.Unmarshal(base["workersFolder"], &workersFolder); decodeError != nil ||
		workersFolder == "" {
		return folders
	}
	workersFolder = tspath.NormalizePath(workersFolder)
	if !path.IsAbs(workersFolder) {
		workersFolder = path.Join(directory, workersFolder)
	}
	folders.Workers = path.Clean(workersFolder)
	return folders
}
