package global_rename

import (
	"os"
	"path"
	"path/filepath"
	"strings"

	"golang.org/x/mod/modfile"
)

// moduleFolders answers which module a folder under the root is in, by the nearest go.mod above it.
type moduleFolders struct {
	renaming *renaming
	// paths holds each folder's module path, "" where it holds no go.mod.
	paths map[string]string
	// used are the folders that hold a package the host loaded, and every folder above one.
	used map[string]bool
}

func newModuleFolders(renaming *renaming) *moduleFolders {
	return &moduleFolders{renaming: renaming, paths: map[string]string{}, used: renaming.usedFolders()}
}

// of is the import path of the package in directory, "" when no go.mod is above it, and, when the workspace does not
// use its module, that module's folder relative to the root.
func (modules *moduleFolders) of(directory string) (string, string) {
	root := modules.renaming.workspace.Root
	for folder := directory; folder == root || strings.HasPrefix(folder, root+string(filepath.Separator)); folder =
		filepath.Dir(folder) {
		modulePath, known := modules.paths[folder]
		if !known {
			if contents, readError := os.ReadFile(filepath.Join(folder, "go.mod")); readError == nil {
				modulePath = modfile.ModulePath(contents)
			}
			modules.paths[folder] = modulePath
		}
		if modulePath == "" {
			continue
		}
		below, relativeError := filepath.Rel(folder, directory)
		if relativeError != nil {
			return "", ""
		}
		unused := ""
		if !modules.used[folder] {
			unused = modules.renaming.relative(folder)
		}
		return path.Join(modulePath, filepath.ToSlash(below)), unused
	}
	return "", ""
}
