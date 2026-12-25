package load

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/mod/modfile"
	"golang.org/x/tools/go/packages"

	"github.com/system-inc/cohere/internal/go_language/package_walk"
)

// moduleFileNames are the files of a module's own directory, by their slash paths below it, that go reads of a main
// module to choose versions.
var moduleFileNames = []string{"go.mod", "go.sum", "vendor/modules.txt"}

// moduleGraph is what go reads from the disk to choose the modules a load builds against and the version of each: the
// kept listing's fingerprint holds its files (listingReads), and the inputs record names them (collectInputs), so
// neither answers after one moved.
type moduleGraph struct {
	// mains are the main modules' directories: each the go.work uses, or the one module's with none in use.
	mains []string

	// paths are each main module's path, by its directory, but for one whose go.mod can't be read.
	paths map[string]string

	// replaced are the directories of the modules a directory replaces.
	replaced []string

	// folders are the modules of the build whose folder can move, each with its path: a main module whose go.mod can be
	// read, and one a directory replaces, by the path it's replaced under.
	folders []folderModule

	// files are the go.work in use, its sums and the modules.txt beside it, each main module's go.mod, go.sum and
	// modules.txt, the file `-modfile` names in the go.mod's place with its sums, and the go.mod of every module a
	// directory replaces. Each is absolute, sorted and once, and may be absent.
	files []string
}

// folderModule is a module go reads from a folder that can move, where every other is the module cache's.
type folderModule struct {
	path      string
	directory string
}

// readModuleGraph is the module graph of a load in workspace, absolute, under reported. go builds against the highest
// version any module of the graph requires, so a main module with no listed package decides versions as any other does,
// and so does a replaced one that is only required: each is named here from the go.work and the go.mod files
// themselves, never from what was listed. Only a main module's replace and the go.work's are in force, so no other
// go.mod names a file, and every file that decides which files these are is one of them: while none moves, the set
// is the same.
//
// A module with a version comes from the module cache, whose go.mod go.sum pins. A go.work or a go.mod that can't be
// read or parsed names no other file, and go refuses the same file, so no load answers from it.
func readModuleGraph(workspace string, reported reportedEnvironment) moduleGraph {
	graph := &moduleGraph{paths: map[string]string{}}
	switch {
	case reported.workspaceFile != "" && reported.workspaceFile != "off":
		graph.readWork(filepath.Clean(reported.workspaceFile))
	case reported.moduleFile != "" && reported.moduleFile != os.DevNull:
		main := filepath.Dir(filepath.Clean(reported.moduleFile))
		declared := filepath.Join(main, "go.mod")
		if named := goFlagFile(workspace, reported.goFlags, "modfile"); named != "" {
			declared = named
			graph.files = append(graph.files, named, strings.TrimSuffix(named, ".mod")+".sum")
		}
		graph.readMain(main, declared)
	}
	slices.Sort(graph.files)
	graph.files = slices.Compact(graph.files)
	return *graph
}

// readWork adds the go.work at file, each module it uses, and the modules it replaces by a directory, every path from
// the go.work's own directory.
func (graph *moduleGraph) readWork(file string) {
	directory := filepath.Dir(file)
	graph.files = append(graph.files, file, file+".sum", filepath.Join(directory, "vendor", "modules.txt"))
	contents, readError := os.ReadFile(file)
	if readError != nil {
		return
	}
	work, parseError := modfile.ParseWork(file, contents, nil)
	if parseError != nil {
		return
	}
	for _, use := range work.Use {
		main := absoluteFrom(directory, use.Path)
		graph.readMain(main, filepath.Join(main, "go.mod"))
	}
	graph.addReplacements(directory, work.Replace)
}

// readMain adds the main module in directory, whose go.mod go reads at declared, and the modules it replaces by a
// directory, each path from the module's directory wherever declared is.
func (graph *moduleGraph) readMain(directory string, declared string) {
	graph.mains = append(graph.mains, directory)
	for _, name := range moduleFileNames {
		graph.files = append(graph.files, filepath.Join(directory, filepath.FromSlash(name)))
	}
	contents, readError := os.ReadFile(declared)
	if readError != nil {
		return
	}
	// Parse and never ParseLax, which reads no replace.
	parsed, parseError := modfile.Parse(declared, contents, nil)
	if parseError != nil {
		return
	}
	if parsed.Module != nil {
		graph.paths[directory] = parsed.Module.Mod.Path
		graph.folders = append(graph.folders, folderModule{path: parsed.Module.Mod.Path, directory: directory})
	}
	graph.addReplacements(directory, parsed.Replace)
}

// matchedDirectories are the directories go walks for the packages of patterns in workspace, whether or not it finds
// any: a directory pattern's own, and each main module a module pattern names or whose path is below it.
func (graph moduleGraph) matchedDirectories(workspace string, patterns []string) []string {
	var matched []string
	for _, pattern := range patterns {
		prefix, wildcard := strings.CutSuffix(pattern, "/...")
		if !wildcard {
			continue
		}
		if prefix == "." || prefix == ".." || strings.HasPrefix(prefix, "./") || strings.HasPrefix(prefix, "../") ||
			filepath.IsAbs(prefix) {
			matched = append(matched, absoluteFrom(workspace, prefix))
			continue
		}
		for _, main := range graph.mains {
			if path, named := graph.paths[main]; named && (path == prefix || strings.HasPrefix(path, prefix+"/")) {
				matched = append(matched, main)
			}
		}
	}
	return matched
}

// addReplacements adds the directory and the go.mod of each module replaces name by a directory, from directory when it
// is relative. One replaced by a version is the module cache's.
func (graph *moduleGraph) addReplacements(directory string, replaces []*modfile.Replace) {
	for _, replace := range replaces {
		if replace.New.Version == "" {
			replaced := absoluteFrom(directory, replace.New.Path)
			graph.replaced = append(graph.replaced, replaced)
			graph.folders = append(graph.folders, folderModule{path: replace.Old.Path, directory: replaced})
			graph.files = append(graph.files, filepath.Join(replaced, "go.mod"))
		}
	}
}

// otherPlace is where a module go didn't find a package in would hold it, as far as the folders to it are there.
type otherPlace struct {
	// module is the module's directory.
	module string

	// folders are the ones there now on the way from the module's directory to the package's place. The last of them
	// is the place itself, the one whose go.mod ends the module, or the one the next is missing from, and the module's
	// directory is among them only where it's that last.
	folders []string

	// unseen is the missing folder where the entries of the last of folders wouldn't tell of its making, since go's
	// walk leaves out its name (package_walk.Skips), and empty otherwise.
	unseen string
}

// placeFinder finds where else in the build packages could come to be (otherPlaces), each folder asked of the disk
// once, since many packages lie on the way through the same few (#07sw42x). It holds what it was told, so one serves a
// single gathering of what a listing or a load read and is dropped with it: never kept for the next, nor for the check
// that a kept listing still stands, whose fingerprint reads the folders themselves.
type placeFinder struct {
	modules []folderModule

	// folders are the answers of isFolder, and ends whether a folder holds a go.mod, by path.
	folders map[string]bool
	ends    map[string]bool
}

// placeFinder is one that has asked the disk nothing yet.
func (graph moduleGraph) placeFinder() *placeFinder {
	return &placeFinder{modules: graph.folders, folders: map[string]bool{}, ends: map[string]bool{}}
}

// asked is answers' answer for path, asked of ask the first time.
//
// Mutates: answers gains path's
func asked(answers map[string]bool, path string, ask func(path string) bool) bool {
	answer, known := answers[path]
	if !known {
		answer = ask(path)
		answers[path] = answer
	}
	return answer
}

// otherPlaces are where else in the build importPath, found in the module owner, could come to be: in each other
// module read from a folder whose path begins it. go looks for a package in the modules whose path begins its import
// path, the main ones and those they require first, and refuses one two of them hold, `ambiguous import: found package
// ... in multiple modules`, or takes the only one it finds first, so a first Go file saved in one of these changes what
// an import of it means though no file or folder of a listed package moves (#xsfay35). It counts a folder below a
// module as the module's only where no go.mod is in it or between the two, so the way there ends at one (go1.27.4's
// cmd/go/internal/modload/import.go, importFromModules and dirInModule).
func (finder *placeFinder) otherPlaces(importPath string, owner string) []otherPlace {
	var places []otherPlace
	for _, module := range finder.modules {
		below, begins := strings.CutPrefix(importPath, module.path)
		if !begins || module.path == owner || below != "" && !strings.HasPrefix(below, "/") {
			continue
		}
		place := otherPlace{module: module.directory}
		reached := module.directory
		for element := range strings.SplitSeq(strings.TrimPrefix(below, "/"), "/") {
			next := filepath.Join(reached, element)
			if element == "" || !asked(finder.folders, next, isFolder) {
				if package_walk.Skips(element) {
					place.unseen = next
				}
				break
			}
			reached = next
			place.folders = append(place.folders, reached)
			if asked(finder.ends, reached, holdsGoMod) {
				break
			}
		}
		if reached == module.directory {
			place.folders = append(place.folders, reached)
		}
		places = append(places, place)
	}
	return places
}

// foldersBetween are the folders between directory, a package's, and moduleRoot, its module's directory, neither of the
// two among them. A go.mod made in one takes the package out of the module, though nothing of the package moves, and
// go's walk enters none below a folder it leaves out by name, as testdata, so both the kept listing and the inputs
// name each (#dkj0aby).
func foldersBetween(moduleRoot string, directory string) []string {
	var folders []string
	for each := filepath.Dir(directory); inside(moduleRoot, each); each = filepath.Dir(each) {
		folders = append(folders, each)
	}
	return folders
}

// readFromFolder reports whether go reads module from a folder that can move, a main module's or one that replaces it,
// where every other is the module cache's, which never rewrites a version.
func readFromFolder(module *packages.Module) bool {
	return module.Version == "" || module.Replace != nil && module.Replace.Version == ""
}

// holdsGoMod reports whether directory holds a go.mod, which starts a module there.
func holdsGoMod(directory string) bool {
	return exists(filepath.Join(directory, "go.mod"))
}

// isFolder reports whether path is a directory, or a link to one.
func isFolder(path string) bool {
	information, statError := os.Stat(path)
	return statError == nil && information.IsDir()
}

// absoluteFrom is path, slash separated or the system's, cleaned, from directory when it is relative.
func absoluteFrom(directory string, path string) string {
	named := filepath.FromSlash(path)
	if filepath.IsAbs(named) {
		return filepath.Clean(named)
	}
	return filepath.Join(directory, named)
}

// goFlagFile is the file the last flag of goFlags named name gives, `-name=file` with one dash or two, absolute, a
// relative one from workspace, where go runs, and empty when no flag gives one.
func goFlagFile(workspace string, goFlags []string, name string) string {
	file := ""
	for _, flag := range goFlags {
		if flagName, value, _ := strings.Cut(strings.TrimLeft(flag, "-"), "="); flagName == name {
			file = value
		}
	}
	if file == "" {
		return ""
	}
	return absoluteFrom(workspace, file)
}
