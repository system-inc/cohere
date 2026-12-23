// Package package_closure reads which of a repository's Go packages a go command started from some of them reads:
// those, and every package of the repository's own they import, to the end (#xc18hvv). steward keys a test that starts
// go by what it holds (command/steward's goChildReads), and that test, in the tree the key is for, holds it to go
// list's own answer by the same code, so a change to how an import is read here reruns the test that would refuse it.
//
// It opens no file but go.work, the go.mod of each module that uses, and the Go files of the packages it holds, so a
// test keyed by what it holds may read it without reading past its key.
package package_closure

import (
	"bytes"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/mod/modfile"
)

// BuildSourceSuffixes are the files other than Go's that go builds into a package, beside its .go files.
var BuildSourceSuffixes = []string{".c", ".cc", ".cxx", ".cpp", ".m", ".h", ".hh", ".hpp", ".hxx", ".f", ".F",
	".for", ".f90", ".s", ".S", ".sx", ".swig", ".swigcxx", ".syso"}

// Closure is the packages a go command started from some of a repository's reads, each by its directory, slash
// separated from the repository's root.
type Closure struct {
	// directories are the packages, and each directory an import of ours names, a package there or not, since one that
	// arrives there is read.
	directories map[string]bool
	// embeds are the directories whose Go files, tests included, embed.
	embeds map[string]bool
	// foldedDirectories and foldedEmbeds are the same with their letters folded (Holds).
	foldedDirectories map[string]bool
	foldedEmbeds      map[string]bool
}

// Read is the closure of the packages patterns name in tree, a repository's root: each pattern a directory as go takes
// it, `./internal/text`, or every package at or below one, `./internal/text/...`, whose tests go lists or builds too. A
// file counts whatever its build tags, so the closure holds what any platform's build reads. A pattern that names no
// package is an error, since it names what the tree no longer holds.
func Read(tree fs.FS, patterns []string) (Closure, error) {
	modules, modulesError := workspaceModules(tree)
	if modulesError != nil {
		return Closure{}, modulesError
	}
	closure := Closure{directories: map[string]bool{}, embeds: map[string]bool{}}
	queue := []string{}
	enter := func(directory string) {
		if !closure.directories[directory] {
			closure.directories[directory] = true
			queue = append(queue, directory)
		}
	}
	for _, pattern := range patterns {
		named, patternError := packagesNamed(tree, pattern)
		if patternError != nil {
			return Closure{}, patternError
		}
		for _, directory := range named {
			enter(directory)
		}
	}
	// Go follows the imports of the tests of the packages it is started from, and of no other's.
	for started := len(queue); len(queue) > 0; started-- {
		directory := queue[0]
		queue = queue[1:]
		imported, embeds, readError := packageReads(tree, directory, started > 0)
		if readError != nil {
			return Closure{}, readError
		}
		if embeds {
			closure.embeds[directory] = true
		}
		for _, importPath := range imported {
			if reached, ours := OurDirectory(modules, importPath); ours {
				enter(reached)
			}
		}
	}
	closure.foldedDirectories, closure.foldedEmbeds = folded(closure.directories), folded(closure.embeds)
	return closure, nil
}

// folded is directories with their letters folded.
func folded(directories map[string]bool) map[string]bool {
	lower := map[string]bool{}
	for directory := range directories {
		lower[strings.ToLower(directory)] = true
	}
	return lower
}

// Holds reports whether go reads entryPath, a slash-separated path from the repository's root, for closure's packages:
// a Go file or another go builds from (BuildSourceSuffixes) directly in one's directory, a test among them, or any file
// below one that embeds, which is a superset of what its patterns embed. The module files go resolves a build through
// belong to no package, and are the caller's to hold. A path is held however its letters are cased, since a
// case-insensitive volume, macOS's default, finds it where go looks for the other.
func (closure Closure) Holds(entryPath string) bool {
	lower := strings.ToLower(entryPath)
	extension := path.Ext(lower)
	isBuilt := extension == ".go" || slices.ContainsFunc(BuildSourceSuffixes, func(suffix string) bool {
		return strings.EqualFold(suffix, extension)
	})
	if isBuilt && closure.foldedDirectories[path.Dir(lower)] {
		return true
	}
	return Below(closure.foldedEmbeds, lower)
}

// Below reports whether entryPath lies below one of directories, at any depth.
func Below(directories map[string]bool, entryPath string) bool {
	for directory := path.Dir(entryPath); ; directory = path.Dir(directory) {
		if directories[directory] {
			return true
		}
		if directory == "." || directory == "/" {
			return false
		}
	}
}

// Imports is each import path the Go source contents imports, none for one that doesn't parse.
func Imports(contents []byte) []string {
	file, parseError := parser.ParseFile(token.NewFileSet(), "", contents, parser.ImportsOnly)
	if parseError != nil {
		return nil
	}
	imported := []string{}
	for _, each := range file.Imports {
		if importPath, unquoteError := strconv.Unquote(each.Path.Value); unquoteError == nil {
			imported = append(imported, importPath)
		}
	}
	return imported
}

// Embeds reports whether the Go source contents may embed a file. It is read whole rather than parsed: an embed line
// follows the imports, which a parse of the imports alone stops before, and a mention of one in a comment only counts a
// package as embedding, which reruns more, never less.
func Embeds(contents []byte) bool {
	return bytes.Contains(contents, []byte("//go:embed"))
}

// OurDirectory is the directory of an import path in one of our modules, by the longest module path that holds it.
func OurDirectory(modules map[string]string, importPath string) (string, bool) {
	longest := ""
	for modulePath := range modules {
		if (importPath == modulePath || strings.HasPrefix(importPath, modulePath+"/")) &&
			len(modulePath) > len(longest) {
			longest = modulePath
		}
	}
	if longest == "" {
		return "", false
	}
	return path.Join(modules[longest], strings.TrimPrefix(importPath, longest)), true
}

// IgnoredByGo reports whether go reads no package in directory: one under a testdata directory, or a directory whose
// name, or a parent's, opens with a dot or an underscore.
func IgnoredByGo(directory string) bool {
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

// workspaceModules maps each of tree's modules' paths to its directory: the root's, and every one go.work uses. A
// directory go.work uses that holds no go.mod, as a submodule that isn't checked out, is no module.
func workspaceModules(tree fs.FS) (map[string]string, error) {
	directories := []string{"."}
	workspace, readError := fs.ReadFile(tree, "go.work")
	if readError != nil && !errors.Is(readError, fs.ErrNotExist) {
		return nil, readError
	}
	if readError == nil {
		work, parseError := modfile.ParseWork("go.work", workspace, nil)
		if parseError != nil {
			return nil, fmt.Errorf("reading go.work: %w", parseError)
		}
		for _, use := range work.Use {
			directories = append(directories, path.Clean(use.Path))
		}
	}
	modules := map[string]string{}
	for _, directory := range directories {
		contents, moduleError := fs.ReadFile(tree, path.Join(directory, "go.mod"))
		if errors.Is(moduleError, fs.ErrNotExist) {
			continue
		}
		if moduleError != nil {
			return nil, moduleError
		}
		if modulePath := modfile.ModulePath(contents); modulePath != "" {
			modules[modulePath] = directory
		}
	}
	return modules, nil
}

// packagesNamed is each directory of tree holding a Go file that pattern names (Read).
func packagesNamed(tree fs.FS, pattern string) ([]string, error) {
	start, isEvery := strings.CutSuffix(pattern, "/...")
	start = path.Clean(start)
	named := []string{}
	walkError := fs.WalkDir(tree, start, func(entryPath string, entry fs.DirEntry, walkError error) error {
		switch {
		case walkError != nil:
			return walkError
		case entry.IsDir() && entryPath != start && (!isEvery || IgnoredByGo(entryPath)):
			return fs.SkipDir
		case !entry.IsDir() && path.Ext(entryPath) == ".go" && !slices.Contains(named, path.Dir(entryPath)):
			named = append(named, path.Dir(entryPath))
		}
		return nil
	})
	if walkError != nil {
		return nil, fmt.Errorf("the packages %q names: %w", pattern, walkError)
	}
	if len(named) == 0 {
		return nil, fmt.Errorf("the pattern %q names no package of the tree", pattern)
	}
	return named, nil
}

// packageReads is what directory's Go files import, its tests' imports left out unless tests is set, and whether any of
// them, a test among them, embeds; nothing for a directory that isn't there, which an import may name.
func packageReads(tree fs.FS, directory string, tests bool) ([]string, bool, error) {
	entries, readError := fs.ReadDir(tree, directory)
	if errors.Is(readError, fs.ErrNotExist) {
		return nil, false, nil
	}
	if readError != nil {
		return nil, false, readError
	}
	imported, embeds := []string{}, false
	for _, entry := range entries {
		if entry.IsDir() || path.Ext(entry.Name()) != ".go" {
			continue
		}
		contents, contentsError := fs.ReadFile(tree, path.Join(directory, entry.Name()))
		if contentsError != nil {
			return nil, false, contentsError
		}
		embeds = embeds || Embeds(contents)
		if tests || !strings.HasSuffix(entry.Name(), "_test.go") {
			imported = append(imported, Imports(contents)...)
		}
	}
	return imported, embeds, nil
}
