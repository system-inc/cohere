package load

import (
	"crypto/sha256"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/mod/modfile"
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

	// files are the go.work in use, its sums and the modules.txt beside it, each main module's go.mod, go.sum and
	// modules.txt, the file `-modfile` names in the go.mod's place with its sums, and the go.mod of every module a
	// directory replaces. Each is absolute, sorted and once, and may be absent.
	files []string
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
	graph := &moduleGraph{}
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

// moduleFilesNow is each file of graph as it is on the disk now, by its path, but for one a go command of the run can
// rewrite (rewritableByGo).
func moduleFilesNow(graph moduleGraph) map[string]moduleFileState {
	files := make(map[string]moduleFileState, len(graph.files))
	for _, file := range graph.files {
		if !rewritableByGo(file) {
			files[file] = moduleFileStateOf(moduleFileDigest(file))
		}
	}
	return files
}

// moduleFileState is a module file as moduleFileDigest reads it: the digest of its bytes, that it is absent, or that it
// couldn't be read.
type moduleFileState struct {
	digest   [sha256.Size]byte
	absent   bool
	readable bool
}

// moduleFileStateOf is what moduleFileDigest gave, as one value.
func moduleFileStateOf(digest [sha256.Size]byte, absent bool, readable bool) moduleFileState {
	return moduleFileState{digest: digest, absent: absent, readable: readable}
}

// moduleFilesMoved reports whether a module file is no longer, as fingerprints read it, what it was before any go
// command listed under the answer. go reads these files once, as its listing starts, and a kept listing's fingerprint
// reads them once it has ended: one saved between the two would be in the fingerprint and not in the listing, which
// would then read as current in every later run, against the versions and replacements the file no longer names
// (#ybe1md5). A go.work.sum isn't judged, since the run's own go commands write it.
func (goEnvironment *GoEnvironment) moduleFilesMoved(fingerprints *Fingerprints) bool {
	for file, before := range goEnvironment.moduleFiles {
		if moduleFileStateOf(fingerprints.moduleFile(file)) != before {
			return true
		}
	}
	return false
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
	graph.addReplacements(directory, parsed.Replace)
}

// addReplacements adds the go.mod of each module replaces name by a directory, from directory when it is relative. One
// replaced by a version is the module cache's.
func (graph *moduleGraph) addReplacements(directory string, replaces []*modfile.Replace) {
	for _, replace := range replaces {
		if replace.New.Version == "" {
			graph.files = append(graph.files, filepath.Join(absoluteFrom(directory, replace.New.Path), "go.mod"))
		}
	}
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
