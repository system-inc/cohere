package global_rename

import (
	"os"
	"path"
	"path/filepath"
	"strings"

	"golang.org/x/mod/modfile"
)

// moduleFolders answers which package a folder under root would be, by the nearest go.mod above it.
type moduleFolders struct {
	root string
	// paths holds each folder's module path, "" where it holds no go.mod.
	paths map[string]string
}

func newModuleFolders(root string) *moduleFolders {
	return &moduleFolders{root: root, paths: map[string]string{}}
}

// importPath is the path a package in folder is imported by, or "" when no go.mod is above it under the root.
func (modules *moduleFolders) importPath(folder string) string {
	above := folder
	for above == modules.root || strings.HasPrefix(above, modules.root+string(filepath.Separator)) {
		modulePath, isKnown := modules.paths[above]
		if !isKnown {
			if contents, readError := os.ReadFile(filepath.Join(above, "go.mod")); readError == nil {
				modulePath = modfile.ModulePath(contents)
			}
			modules.paths[above] = modulePath
		}
		if modulePath != "" {
			return path.Join(modulePath, filepath.ToSlash(strings.TrimPrefix(folder, above)))
		}
		above = filepath.Dir(above)
	}
	return ""
}
