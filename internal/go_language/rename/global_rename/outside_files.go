package global_rename

import (
	"fmt"
	"go/token"
	"maps"
)

// outsideFiles is what the Go files the load does not type-check can name. A file excluded by a build
// constraint (a _windows.go file, a //go:build tag) belongs to a loaded package yet is never checked, so any
// identifier in it may name a declaration a rename would move; so may a file outside every package (testdata,
// the compiler submodule) that imports a workspace package.
type outsideFiles struct {
	// names maps an identifier name to the files outside the load that spell it, relative to the root. A
	// selector on a package the file imports from outside the workspace, `runtime.GOOS`, spells that package's
	// name, not ours, and is not counted.
	names map[string][]string
	// files describes each file whose identifiers were read, by its relative name.
	files map[string]*outsideFile
	// fileSet positions the files read.
	fileSet *token.FileSet
	// seenFrom maps a workspace package path to a file outside the load that imports it, directly or through
	// other workspace packages, when that file's identifiers were not read.
	seenFrom map[string]string
	// scanned counts the files read.
	scanned int
	// assembly are the assembly files and headers under the root, by folder.
	assembly map[string][]*assemblyFile
	// importsOf are the packages each package imports, by path, the host's and those of the files read here.
	importsOf map[string]map[string]bool
	// closures holds what importsOf reaches from each package asked about.
	closures map[string]map[string]bool
	// links are, by a file's real path, the names under the root it is reached by, where that is more than one.
	links map[string][]string
	// unread is the first folder or file under the root that could not be read, with why, or "".
	unread string
}

// addImport records that the package at path imports another.
func (outside *outsideFiles) addImport(path string, imported string) {
	if outside.importsOf[path] == nil {
		outside.importsOf[path] = map[string]bool{}
	}
	outside.importsOf[path][imported] = true
}

// noteUnread keeps the first path the walk could not read: what it holds could name anything.
func (outside *outsideFiles) noteUnread(relative string, cause error) {
	if outside.unread == "" {
		outside.unread = fmt.Sprintf("%s could not be read: %v", relative, cause)
	}
}

// closure is every package the one at path imports, directly or not, and itself.
func (outside *outsideFiles) closure(path string) map[string]bool {
	if known, found := outside.closures[path]; found {
		return known
	}
	reached := map[string]bool{path: true}
	pending := []string{path}
	for len(pending) > 0 {
		current := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		for imported := range outside.importsOf[current] {
			if !reached[imported] {
				reached[imported] = true
				pending = append(pending, imported)
			}
		}
	}
	outside.closures[path] = reached
	return reached
}

// reaches is every package a file can name a value of: its own and what it imports, and what either imports, directly
// or not, since a function of its own package may return any of them.
func (outside *outsideFiles) reaches(file *outsideFile) map[string]bool {
	reached := map[string]bool{}
	if file.packagePath != "" {
		maps.Copy(reached, outside.closure(file.packagePath))
	}
	for path := range file.imports {
		maps.Copy(reached, outside.closure(path))
	}
	return reached
}

// reachesAny reports whether a file imports one of paths, directly or not.
func (outside *outsideFiles) reachesAny(file *outsideFile, paths map[string]bool) bool {
	for path := range file.imports {
		for reached := range outside.closure(path) {
			if paths[reached] {
				return true
			}
		}
	}
	return false
}

// handed is every package whose values can be handed to a file: what it reaches, and, for one in a package others
// import, what any of those does too, since a value travels as an interface to code that never names its type.
func (outside *outsideFiles) handed(file *outsideFile) map[string]bool {
	reached := outside.reaches(file)
	if file.packagePath == "" || file.isTest() {
		return reached
	}
	for path := range outside.importsOf {
		if closure := outside.closure(path); closure[file.packagePath] {
			maps.Copy(reached, closure)
		}
	}
	return reached
}
