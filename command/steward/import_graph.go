package main

import (
	"bytes"
	"go/parser"
	"go/token"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
)

// buildSourceSuffixes are the files other than Go's that go builds into a package, beside its .go files.
var buildSourceSuffixes = []string{".c", ".cc", ".cxx", ".cpp", ".m", ".h", ".hh", ".hpp", ".hxx", ".f", ".F",
	".for", ".f90", ".s", ".S", ".sx", ".swig", ".swigcxx", ".syso"}

// importGraph is a tree's Go packages as git holds them, read without the go command: every directory holding a Go
// file go reads, each file counted whatever its build tags; which of them embed a file; and each one's imports of our
// own modules' directories, its builds' and, apart, the ones only its tests add.
type importGraph struct {
	modules  map[string]string
	packages map[string]bool
	embeds   map[string]bool
	// testEmbeds are the packages whose test files embed, which a go that lists or builds their tests reads
	// (goChildReads), and which reruns, judging builds, leaves out.
	testEmbeds  map[string]bool
	imports     map[string][]string
	testImports map[string][]string
}

// readImportGraph reads listing's tree as an importGraph, every Go file read in one batch. A file that doesn't parse
// imports nothing, and still makes its directory a package.
func readImportGraph(listing *treeListing, worktree string) (importGraph, error) {
	modules, modulesError := listing.modules(worktree)
	if modulesError != nil {
		return importGraph{}, modulesError
	}
	graph := importGraph{modules: modules, packages: map[string]bool{}, embeds: map[string]bool{},
		testEmbeds: map[string]bool{}, imports: map[string][]string{}, testImports: map[string][]string{}}
	sources := map[string]string{}
	for entryPath, object := range listing.objects {
		if strings.HasSuffix(entryPath, ".go") && !ignoredByGo(path.Dir(entryPath)) {
			sources[entryPath] = object
		}
	}
	contents, readError := listing.readObjects(worktree, slices.Collect(maps.Values(sources)))
	if readError != nil {
		return importGraph{}, readError
	}
	for entryPath, object := range sources {
		directory := path.Dir(entryPath)
		graph.packages[directory] = true
		isTest := strings.HasSuffix(entryPath, "_test.go")
		// Read whole rather than parsed: an embed line follows the imports, which a parse of the imports alone stops
		// before, and a mention of one in a comment only counts a package as embedding, which reruns more, never less.
		if bytes.Contains(contents[object], []byte("//go:embed")) {
			if isTest {
				graph.testEmbeds[directory] = true
			} else {
				graph.embeds[directory] = true
			}
		}
		file, parseError := parser.ParseFile(token.NewFileSet(), entryPath, contents[object], parser.ImportsOnly)
		if parseError != nil {
			continue
		}
		for _, imported := range file.Imports {
			importPath, unquoteError := strconv.Unquote(imported.Path.Value)
			if unquoteError != nil {
				continue
			}
			reached, ours := ourDirectory(modules, importPath)
			if !ours || reached == directory {
				continue
			}
			if isTest {
				graph.testImports[directory] = append(graph.testImports[directory], reached)
			} else {
				graph.imports[directory] = append(graph.imports[directory], reached)
			}
		}
	}
	return graph, nil
}

// ignoredByGo reports whether go reads no package in directory: one under a testdata directory, or a directory whose
// name, or a parent's, opens with a dot or an underscore.
func ignoredByGo(directory string) bool {
	if directory == "." {
		return false
	}
	for element := range strings.SplitSeq(directory, "/") {
		if element == "testdata" || strings.HasPrefix(element, ".") || strings.HasPrefix(element, "_") {
			return true
		}
	}
	return false
}

// owner is the package a path lies in, the nearest directory holding it that is one, and whether there is any.
func (graph importGraph) owner(entryPath string) (string, bool) {
	for directory := path.Dir(entryPath); ; directory = path.Dir(directory) {
		if graph.packages[directory] {
			return directory, true
		}
		if directory == "." || directory == "/" {
			return "", false
		}
	}
}

// reruns is every package directory whose tests changed paths rerun: each package whose build reads one of them, and
// every package importing one of those however deep, rerun with their tests and with every test importing one; a
// package whose tests alone read one reruns alone. A changed path whose directory is no package of the graph may be one
// the change deleted or moved away, which whatever still imports it no longer builds against, so its importers rerun
// as a changed package's do, and it, gone, reruns nothing itself. It also counts the paths no package holds.
func (graph importGraph) reruns(changed []string) (map[string]bool, int) {
	built, tested, gone, unowned := map[string]bool{}, map[string]bool{}, map[string]bool{}, 0
	for _, changedPath := range changed {
		if directory := path.Dir(changedPath); !graph.packages[directory] {
			gone[directory] = true
		}
		owner, owned := graph.owner(changedPath)
		if !owned {
			unowned++
			continue
		}
		name, direct := path.Base(changedPath), path.Dir(changedPath) == owner
		switch {
		case direct && strings.HasSuffix(name, "_test.go"):
			tested[owner] = true
		case direct && (strings.HasSuffix(name, ".go") || slices.ContainsFunc(buildSourceSuffixes,
			func(suffix string) bool { return strings.HasSuffix(name, suffix) })):
			built[owner] = true
		case graph.embeds[owner]:
			built[owner] = true
		default:
			tested[owner] = true
		}
	}
	importers := map[string][]string{}
	for directory, imported := range graph.imports {
		for _, reached := range imported {
			importers[reached] = append(importers[reached], directory)
		}
	}
	queue := slices.Concat(slices.Collect(maps.Keys(built)), slices.Collect(maps.Keys(gone)))
	for len(queue) > 0 {
		directory := queue[0]
		queue = queue[1:]
		for _, importer := range importers[directory] {
			if !built[importer] {
				built[importer] = true
				queue = append(queue, importer)
			}
		}
	}
	reruns := maps.Clone(built)
	maps.Copy(reruns, tested)
	for directory, imported := range graph.testImports {
		if slices.ContainsFunc(imported, func(reached string) bool { return built[reached] || gone[reached] }) {
			reruns[directory] = true
		}
	}
	return reruns, unowned
}
