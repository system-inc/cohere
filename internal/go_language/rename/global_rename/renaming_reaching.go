package global_rename

import "path/filepath"

// reaching is which of sources can hold a value of a workspace package's type or name what one declares, and the
// import path of each package among them that the load does not hold. One in a loaded package's folder can, and one
// that imports a workspace package, and so can any in the folder of one that can or that imports its package: a call
// there gives a value it need not import the type of. A file in none of these builds nothing here, as most that a
// compiler's own tests keep do not.
func (renaming *renaming) reaching(sources []*unreadSource) ([]*unreadSource, map[string]bool) {
	modules := newModuleFolders(renaming.workspace.Root)
	folders, paths := map[string]bool{}, map[string]bool{}
	can := func(source *unreadSource) bool {
		if source.isIgnored || folders[filepath.Dir(source.filename)] {
			return true
		}
		for path := range source.imports {
			if renaming.workspacePaths[path] || paths[path] {
				return true
			}
		}
		return false
	}
	var reached []*unreadSource
	for remaining := sources; ; {
		var left []*unreadSource
		for _, source := range remaining {
			if !can(source) {
				left = append(left, source)
				continue
			}
			reached = append(reached, source)
			if folder := filepath.Dir(source.filename); !source.isIgnored && !folders[folder] {
				folders[folder] = true
				if path := modules.importPath(folder); path != "" {
					paths[path] = true
				}
			}
		}
		if len(left) == len(remaining) {
			return reached, paths
		}
		remaining = left
	}
}
