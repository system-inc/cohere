package recorded_reads

import (
	"fmt"
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"go/types"
	"path/filepath"
)

// libraryImporter type-checks packages of the standard library from the source of the toolchain at root, without cgo,
// and nothing else: go/importer's own reads go/build's default context, whose root a binary built with -trimpath
// doesn't hold, and looks for each package below the machine's `GOPATH` as well.
type libraryImporter struct {
	context  build.Context
	fileSet  *token.FileSet
	imported map[string]*types.Package
}

// newLibraryImporter is an importer of the library of the toolchain at root, its files in fileSet.
func newLibraryImporter(root string, fileSet *token.FileSet) *libraryImporter {
	context := build.Default
	context.GOROOT, context.GOPATH, context.CgoEnabled = root, "", false
	return &libraryImporter{context: context, fileSet: fileSet,
		imported: map[string]*types.Package{"unsafe": types.Unsafe}}
}

// parse parses the Go files a build of the package at path compiles for this host, sorted by name, each beside its
// path.
func (library *libraryImporter) parse(path string) ([]string, []*ast.File, error) {
	directory := filepath.Join(library.context.GOROOT, "src", filepath.FromSlash(path))
	built, buildError := library.context.ImportDir(directory, 0)
	if buildError != nil {
		return nil, nil, buildError
	}
	var names []string
	var files []*ast.File
	for _, base := range built.GoFiles {
		name := filepath.Join(directory, base)
		file, parseError := parser.ParseFile(library.fileSet, name, nil, parser.SkipObjectResolution)
		if parseError != nil {
			return nil, nil, parseError
		}
		names, files = append(names, name), append(files, file)
	}
	return names, files, nil
}

// Import is the package at path, checked once, by its declarations alone.
func (library *libraryImporter) Import(path string) (*types.Package, error) {
	if imported := library.imported[path]; imported != nil {
		return imported, nil
	}
	_, files, parseError := library.parse(path)
	if parseError != nil {
		return nil, parseError
	}
	configuration := types.Config{Importer: library, IgnoreFuncBodies: true}
	checked, checkError := configuration.Check(path, library.fileSet, files, nil)
	if checkError != nil {
		return nil, fmt.Errorf("type-checking %s: %w", path, checkError)
	}
	library.imported[path] = checked
	return checked, nil
}
