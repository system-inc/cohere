package settings_file

import (
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/testing/written_project"
)

// readBaseFoldersIn reads the folders of a project written by written_project.Files, and returns them with the root,
// slash separated.
func readBaseFoldersIn(test *testing.T, files map[string]string) (BaseFolders, string) {
	test.Helper()
	root := filepath.ToSlash(written_project.Files(test, files))
	return ReadBaseFolders(root, diskFileSystem{}), root
}

// package.json's base.workersFolder names the workers folder, resolved against its directory, and the modules folder
// is Base's source/modules.
func TestReadBaseFoldersReadsTheWorkersFolderPackageJsonNames(test *testing.T) {
	test.Parallel()
	for written, want := range map[string]string{
		`{ "base": { "workersFolder": "./examples" } }`:        "examples",
		`{ "base": { "workersFolder": "apps/workers/" } }`:     "apps/workers",
		`{ "base": { "workersFolder": "./workers" } }`:         "workers",
		`{ "base": { "workersFolder": "." } }`:                 "",
		`{ "base": { "persistTo": "./.wrangler/state" } }`:     "workers",
		`{ "base": { "workersFolder": "" } }`:                  "workers",
		`{ "base": { "workersFolder": 3 } }`:                   "workers",
		`{ "base": "workers" }`:                                "workers",
		`{ "name": "api" }`:                                    "workers",
		`{ "base": { "workersFolder": "./examples" }`:          "workers",
		`{ "scripts": { "base": "node base.cjs" } }`:           "workers",
		`{ "base": { "workersFolder": "../shared/workers" } }`: "../shared/workers",
	} {
		folders, root := readBaseFoldersIn(test, map[string]string{"package.json": written})
		wantWorkers := filepath.ToSlash(filepath.Clean(root + "/" + want))
		if folders.Workers != wantWorkers {
			test.Errorf("%s: the workers folder is %q, want %q", written, folders.Workers, wantWorkers)
		}
		if folders.Modules != root+"/source/modules" {
			test.Errorf("%s: the modules folder is %q, want %q", written, folders.Modules, root+"/source/modules")
		}
	}
}

// A project with no package.json takes Base's default, its workers folder.
func TestReadBaseFoldersTakesBasesDefaultWithNoPackageJson(test *testing.T) {
	test.Parallel()
	folders, root := readBaseFoldersIn(test, map[string]string{"tsconfig.json": "{}"})
	if want := (BaseFolders{Modules: root + "/source/modules", Workers: root + "/workers"}); folders != want {
		test.Errorf("read %+v, want %+v", folders, want)
	}
}
