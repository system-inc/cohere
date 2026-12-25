package load

import (
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"

	"github.com/system-inc/cohere/internal/go_language/package_walk"
)

// inputSet gathers the paths of Inputs, each once.
type inputSet struct {
	files       map[string]bool
	directories map[string]bool
	absent      map[string]bool
}

// addModule names a package's module's go.mod, and its replacement's, and keeps a main module's directory as a module
// root and a replacement by a local directory, which has no version to pin it, as one to walk too. The standard
// library's packages have no module. go gives a main module's go.mod as a relative `-modfile` spells it, from
// workspace, where go ran, and every other one absolute.
//
// Mutates: moduleRoots gains a main module's directory
// Mutates: localReplacements gains a local replacement's directory
func (set *inputSet) addModule(
	workspace string,
	module *packages.Module,
	moduleRoots map[string]bool,
	localReplacements map[string]bool,
) {
	if module == nil {
		return
	}
	if module.GoMod != "" {
		set.files[absoluteFrom(workspace, module.GoMod)] = true
	}
	if module.Replace != nil && module.Replace.GoMod != "" {
		set.files[absoluteFrom(workspace, module.Replace.GoMod)] = true
	}
	if module.Replace != nil && module.Replace.Version == "" && module.Replace.Dir != "" {
		localReplacements[filepath.Clean(module.Replace.Dir)] = true
	}
	if module.Main && module.Dir != "" {
		moduleRoots[filepath.Clean(module.Dir)] = true
	}
}

// addModuleGraph names the files go chose the load's modules and their versions by (readModuleGraph), each present or
// absent as it is now, but for the go.work in use, which go found: one that has gone since is one the driver counts as
// moved. Each main module's directory is a module root.
//
// Mutates: moduleRoots gains the main modules
func (set *inputSet) addModuleGraph(graph moduleGraph, reported reportedEnvironment, moduleRoots map[string]bool) {
	for _, file := range graph.files {
		set.addFileOrAbsent(file)
	}
	for _, main := range graph.mains {
		moduleRoots[main] = true
	}
	if reported.workspaceFile != "" && reported.workspaceFile != "off" {
		inUse := filepath.Clean(reported.workspaceFile)
		delete(set.absent, inUse)
		set.files[inUse] = true
	}
}

// addOtherPlaces names the folders on the way to each other place in the build that the package at importPath, found in
// module, could come to be (placeFinder.otherPlaces). The driver keeps when a folder's entries last changed, so the
// last of them tells of any folder made in it, one go's walk leaves out by name among them (otherPlace.unseen). The
// standard library's packages have no module, and go looks for one nowhere else.
//
// Mutates: otherModules gains the directory of each module that could come to hold it
func (set *inputSet) addOtherPlaces(
	finder *placeFinder,
	importPath string,
	module *packages.Module,
	otherModules map[string]bool,
) {
	if module == nil {
		return
	}
	for _, place := range finder.otherPlaces(importPath, module.Path) {
		otherModules[place.module] = true
		for _, folder := range place.folders {
			set.directories[folder] = true
		}
	}
}

// addAbsentWorkspaceFiles names, with no go.work in use and `GOWORK` not `off`, the go.work go looked for from the
// workspace upward and from each module root it was told of, so one in any directory above them is absent, since one
// appearing would change the load.
func (set *inputSet) addAbsentWorkspaceFiles(workspace string, workspaceFile string, moduleRoots map[string]bool) {
	if workspaceFile != "" {
		return
	}
	starts := append([]string{workspace}, slices.Sorted(maps.Keys(moduleRoots))...)
	for _, start := range starts {
		for directory := filepath.Clean(start); ; directory = filepath.Dir(directory) {
			set.absent[filepath.Join(directory, "go.work")] = true
			if filepath.Dir(directory) == directory {
				break
			}
		}
	}
}

// addReachableDirectories names every directory under a module root that a `./...` pattern could reach
// (reachableDirectories), from the run's walk of root when walks is set, walked once for every load.
func (set *inputSet) addReachableDirectories(root string, walks *ModuleRootWalks) {
	for _, directory := range walks.reachable(root) {
		set.directories[directory] = true
	}
}

// reachableDirectories is every directory under a module root that a `./...` pattern could reach, cleaned, walked as
// go walks one, a root that is a symbolic link where it leads (package_walk.FollowedRoot): never into a directory whose
// name starts with `.` or `_`, nor testdata, nor below a directory with a go.mod of its own, which is named, since a
// go.mod leaving it would make its packages the module's. More is named than go matches (a vendor tree, a directory a
// go.mod `ignore` directive names), which only costs a miss.
func reachableDirectories(root string) []string {
	var directories []string
	// Ignored: the walk's callback returns no error, so neither does the walk.
	_ = filepath.WalkDir(package_walk.FollowedRoot(root), func(path string, entry fs.DirEntry, pathError error) error {
		if pathError != nil || !entry.IsDir() {
			// A directory that cannot be read was named when the walk reached it, and the driver, which cannot
			// list it either, counts it as moved.
			return nil
		}
		directory := filepath.Clean(path)
		if directory != root {
			name := entry.Name()
			if name == "testdata" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
				return filepath.SkipDir
			}
		}
		directories = append(directories, directory)
		if directory != root && exists(filepath.Join(directory, "go.mod")) {
			return filepath.SkipDir
		}
		return nil
	})
	return directories
}

// addFileOrAbsent names path as a file when it exists and as absent when it does not.
func (set *inputSet) addFileOrAbsent(path string) {
	cleaned := filepath.Clean(path)
	if exists(cleaned) {
		set.files[cleaned] = true
		return
	}
	set.absent[cleaned] = true
}
