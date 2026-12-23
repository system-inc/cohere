package global_rename

import (
	"go/ast"
	"go/build/constraint"
	"go/parser"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/system-inc/cohere/internal/gitignore"
	"github.com/system-inc/cohere/internal/typescript_submodule"

	"golang.org/x/tools/go/packages"
)

// whyOutside is what keeps file out of the load, as a clause: its own build constraint, its name, or the module it is
// in.
func whyOutside(file *ast.File, isIgnored bool) string {
	for _, group := range file.Comments {
		for _, comment := range group.List {
			if comment.Pos() < file.Package && constraint.IsGoBuild(comment.Text) {
				return "which " + strings.TrimSpace(comment.Text) + " keeps out of this load"
			}
		}
	}
	if isIgnored {
		return "which this platform does not build"
	}
	return "which is in no package this load holds"
}

// importersOutside is the first file outside the load, by name, that imports each package itself.
func importersOutside(outside *outsideFiles) map[string]string {
	importers := maps.Clone(outside.direct)
	for relative, file := range outside.files {
		for path := range file.imports {
			if first := importers[path]; first == "" || relative < first {
				importers[path] = relative
			}
		}
	}
	return importers
}

// seersOutside is the first file outside the load, by name, that is a package's own, as a clause that says why it is
// outside, by seerKey. One whose package clause does not parse has no name, and may be any package's in its folder.
func seersOutside(outside *outsideFiles) map[string]string {
	seers := map[string]string{}
	for _, relative := range slices.Sorted(maps.Keys(outside.files)) {
		file := outside.files[relative]
		key := seerKey(file.directory, file.packageName)
		if seers[key] == "" {
			seers[key] = relative + ", " + file.why
		}
	}
	return seers
}

// seerKey is a package's folder and its name, since one folder may hold a package, its outside tests and a script.
func seerKey(directory string, name string) string { return directory + "\x00" + name }

// packageFolder is the folder of goPackage's own files, which cgo's translations of them are not in, or "" when it has
// none.
func packageFolder(goPackage *packages.Package) string {
	for _, filename := range goPackage.GoFiles {
		return filepath.Dir(filepath.Clean(filename))
	}
	return ""
}

// skippedFolders answers which folders under root hold no Go file of the project's: git's own, what a package manager
// installs, and, at or below one whose name starts with a dot, which `./...` leaves out and a script may still be run
// from, one that git ignores or that is a repository of its own, as a tool's cache or another checkout is.
func skippedFolders(root string) func(folder string) bool {
	var matcher *gitignore.Matcher
	repository := gitignore.RepositoryOf(root)
	if repository != "" {
		// Where the ignore files can't be read nothing is known to be ignored, so every folder is read.
		if read, readError := gitignore.New(repository); readError == nil {
			matcher = read
		}
	}
	return func(folder string) bool {
		name := filepath.Base(folder)
		if name == ".git" || name == "node_modules" {
			return true
		}
		below, belowError := filepath.Rel(root, folder)
		if belowError != nil || !strings.Contains("/"+filepath.ToSlash(below), "/.") {
			return false
		}
		if _, statError := os.Lstat(filepath.Join(folder, ".git")); statError == nil {
			return true
		}
		if matcher == nil {
			return false
		}
		relative, relativeError := filepath.Rel(repository, folder)
		if relativeError != nil {
			return false
		}
		isIgnored, _, ignoreError := matcher.IgnoredPath(filepath.ToSlash(relative), true)
		return isIgnored && ignoreError == nil
	}
}

// scanOutside reads what the files the load does not type-check can name.
//
// Not seen: a Go file under node_modules, a `.syso` object, and a linkname in a dependency that names one of ours.
func (renaming *renaming) scanOutside() *outsideFiles {
	outside := newOutsideFiles()
	loaded, ignored := map[string]bool{}, map[string]bool{}
	for _, rootsPackage := range renaming.roots {
		for _, file := range rootsPackage.Syntax {
			filename := rootsPackage.Fset.PositionFor(file.Pos(), false).Filename
			outside.addDirectives(file, renaming.relative(filename), packageFolder(rootsPackage))
			outside.addExamples(file, filename)
		}
		for _, list := range [][]string{rootsPackage.GoFiles, rootsPackage.CompiledGoFiles, rootsPackage.OtherFiles} {
			for _, filename := range list {
				loaded[filepath.Clean(filename)] = true
			}
		}
		for _, filename := range rootsPackage.IgnoredFiles {
			ignored[filepath.Clean(filename)] = true
		}
	}
	// parse reads a file the load does not hold, or is nil for one it does and one that could not be read.
	parse := func(filename string, mode parser.Mode) *unreadSource {
		if loaded[filename] {
			return nil
		}
		file, parseError := parser.ParseFile(outside.fileSet, filename, nil, mode)
		if file == nil {
			outside.noteUnread(renaming.relative(filename), parseError)
			return nil
		}
		outside.scanned++
		imports, dotImports := importsOf(file)
		return &unreadSource{
			filename: filename, relative: renaming.relative(filename), file: file, imports: imports,
			dotImports: dotImports, isIgnored: ignored[filename], isBroken: parseError != nil,
		}
	}
	var sources []*unreadSource
	root := renaming.workspace.Root
	compiler := filepath.Join(root, filepath.FromSlash(typescript_submodule.Path))
	isSkipped := skippedFolders(root)
	walkError := filepath.WalkDir(root, func(path string, entry fs.DirEntry, pathError error) error {
		if pathError != nil {
			outside.noteUnread(renaming.relative(path), pathError)
			return nil
		}
		if entry.IsDir() {
			if path != root && (path == compiler || isSkipped(path)) {
				return filepath.SkipDir
			}
			return nil
		}
		if isAssembly(path) {
			outside.addAssembly(path, renaming.relative(path))
			return nil
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			if target, resolveError := filepath.EvalSymlinks(path); resolveError == nil {
				outside.links[target] = append(outside.links[target], renaming.relative(path))
			}
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		// Object resolution tells a package name, which it leaves unresolved, from a local of the same name.
		if source := parse(filepath.Clean(path), parser.ParseComments); source != nil {
			outside.addDirectives(source.file, source.relative, filepath.Dir(source.filename))
			outside.addExamples(source.file, source.filename)
			sources = append(sources, source)
		}
		return nil
	})
	if walkError != nil {
		renaming.result.Notes = append(renaming.result.Notes, "walking the root: "+walkError.Error())
	}
	reached, reachedPaths := renaming.reaching(sources)
	for _, source := range reached {
		outside.files[source.relative] = renaming.describe(source, outside.fileSet, func(path string) bool {
			return renaming.workspacePaths[path] || reachedPaths[path]
		})
	}
	outside.index()

	// The TypeScript submodule, often a symbolic link, is too large to read whole: its imports are enough, since a
	// file there can reach a workspace package only by importing it.
	if _, statError := os.Stat(compiler); statError == nil {
		if resolved, resolveError := filepath.EvalSymlinks(compiler); resolveError == nil {
			readImport := func(path string, entry fs.DirEntry, pathError error) error {
				if pathError != nil {
					return nil
				}
				if entry.IsDir() {
					if path != resolved && (strings.HasPrefix(entry.Name(), ".") || entry.Name() == "node_modules") {
						return filepath.SkipDir
					}
					return nil
				}
				if !strings.HasSuffix(path, ".go") {
					return nil
				}
				source := parse(filepath.Clean(path), parser.ImportsOnly|parser.SkipObjectResolution)
				if source == nil {
					return nil
				}
				for imported := range source.imports {
					if _, recorded := outside.direct[imported]; !recorded && renaming.workspacePaths[imported] {
						outside.direct[imported] = source.relative
					}
				}
				return nil
			}
			if typeScriptWalkError := filepath.WalkDir(resolved, readImport); typeScriptWalkError != nil {
				renaming.result.Notes = append(
					renaming.result.Notes,
					"walking the TypeScript submodule: "+typeScriptWalkError.Error(),
				)
			}
		}
	}

	// A package imported from outside makes everything it imports visible there too.
	importsOf := map[string][]string{}
	for _, rootsPackage := range renaming.roots {
		for path := range rootsPackage.Imports {
			importsOf[rootsPackage.PkgPath] = append(importsOf[rootsPackage.PkgPath], path)
		}
	}
	paths := make([]string, 0, len(outside.direct))
	for path := range outside.direct {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, path := range paths {
		pending := []string{path}
		for len(pending) > 0 {
			current := pending[len(pending)-1]
			pending = pending[:len(pending)-1]
			if _, recorded := outside.seenFrom[current]; recorded || !renaming.workspacePaths[current] {
				continue
			}
			outside.seenFrom[current] = outside.direct[path]
			pending = append(pending, importsOf[current]...)
		}
	}
	renaming.result.Notes = append(renaming.result.Notes,
		"files outside the load read: "+
			strconv.Itoa(outside.scanned)+
			"; workspace packages imported from outside the load: "+
			strconv.Itoa(len(outside.seenFrom)))
	return outside
}
