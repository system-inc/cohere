package global_rename

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/system-inc/cohere/internal/typescript_submodule"
)

// outsideDeclaration is one top-level declaration in a file outside the load.
type outsideDeclaration struct {
	kind   string
	offset int
	doc    *ast.CommentGroup
}

func (renaming *renaming) scanOutside() *outsideFiles {
	outside := &outsideFiles{
		names:     map[string][]string{},
		files:     map[string]*outsideFile{},
		seenFrom:  map[string]string{},
		assembly:  map[string][]*assemblyFile{},
		importsOf: map[string]map[string]bool{},
		closures:  map[string]map[string]bool{},
		links:     map[string][]string{},
	}
	modules := newModuleFolders(renaming)
	// read are the files whose identifiers were read, before it is known which can reach the workspace.
	var read []*outsideFile
	loaded := map[string]bool{}
	ignored := map[string]bool{}
	for _, rootsPackage := range renaming.roots {
		for _, list := range [][]string{rootsPackage.GoFiles, rootsPackage.CompiledGoFiles, rootsPackage.OtherFiles} {
			for _, filename := range list {
				loaded[filepath.Clean(filename)] = true
			}
		}
		for _, filename := range rootsPackage.IgnoredFiles {
			ignored[filepath.Clean(filename)] = true
		}
	}
	directImporters := map[string]string{}
	fileSet := token.NewFileSet()
	outside.fileSet = fileSet
	readFile := func(filename string, identifiers bool) {
		if loaded[filename] {
			return
		}
		mode := parser.ImportsOnly | parser.SkipObjectResolution
		if identifiers {
			// Object resolution tells a package name, which it leaves unresolved, from a local of the same name.
			mode = parser.ParseComments
		}
		file, parseError := parser.ParseFile(fileSet, filename, nil, mode)
		if parseError != nil {
			if file == nil {
				renaming.result.Notes = append(
					renaming.result.Notes,
					"outside the load, unparsable: "+renaming.relative(filename),
				)
				return
			}
		}
		outside.scanned++
		for _, spec := range file.Imports {
			path, unquoteError := strconv.Unquote(spec.Path.Value)
			if unquoteError == nil && renaming.workspacePaths[path] {
				if !identifiers {
					if _, recorded := directImporters[path]; !recorded {
						directImporters[path] = renaming.relative(filename)
					}
				}
			}
		}
		if !identifiers {
			return
		}
		relative := renaming.relative(filename)
		described := &outsideFile{
			filename: filename, relative: relative, directory: filepath.Dir(filename), packageName: file.Name.Name,
			imports: map[string]bool{}, declarations: map[string][]outsideDeclaration{}, spellings: map[string]int{},
			selected: map[string]bool{}, keyed: map[string]bool{}, names: map[string]bool{}, literals: map[string]bool{},
			linknames: map[string]bool{}, unpackaged: isUnpackaged(relative),
		}
		described.packagePath, described.module = modules.of(described.directory)
		read = append(read, described)
		foreignPackageNames := map[string]bool{}
		for _, spec := range file.Imports {
			path, unquoteError := strconv.Unquote(spec.Path.Value)
			if unquoteError != nil {
				continue
			}
			described.imports[path] = true
			if renaming.workspacePaths[path] {
				continue
			}
			name := filepath.Base(path)
			if spec.Name != nil {
				name = spec.Name.Name
			}
			foreignPackageNames[name] = true
		}
		for _, declaration := range file.Decls {
			record := func(identifier *ast.Ident, kind string, doc *ast.CommentGroup) {
				offset := fileSet.PositionFor(identifier.Pos(), false).Offset
				described.declarations[identifier.Name] = append(
					described.declarations[identifier.Name],
					outsideDeclaration{kind: kind, offset: offset, doc: doc},
				)
			}
			switch typed := declaration.(type) {
			case *ast.FuncDecl:
				if typed.Recv == nil {
					record(typed.Name, KindFunction, typed.Doc)
				}
			case *ast.GenDecl:
				kind := map[token.Token]string{
					token.VAR:   KindVariable,
					token.CONST: KindConst,
					token.TYPE:  KindType,
				}[typed.Tok]
				for _, spec := range typed.Specs {
					doc := typed.Doc
					switch spec := spec.(type) {
					case *ast.TypeSpec:
						if spec.Doc != nil || len(typed.Specs) > 1 {
							doc = spec.Doc
						}
						record(spec.Name, kind, doc)
					case *ast.ValueSpec:
						if spec.Doc != nil || len(typed.Specs) > 1 {
							doc = spec.Doc
						}
						for _, name := range spec.Names {
							record(name, kind, doc)
						}
					}
				}
			}
		}
		foreignSelections := map[*ast.Ident]bool{}
		ast.Inspect(file, func(node ast.Node) bool {
			if selector, isSelector := node.(*ast.SelectorExpr); isSelector {
				if qualifier, isIdentifier := selector.X.(*ast.Ident); isIdentifier &&
					qualifier.Obj == nil &&
					foreignPackageNames[qualifier.Name] {
					foreignSelections[selector.Sel] = true
				}
			}
			return true
		})
		ast.Inspect(file, func(node ast.Node) bool {
			identifier, isIdentifier := node.(*ast.Ident)
			if !isIdentifier || foreignSelections[identifier] {
				return true
			}
			described.spellings[identifier.Name]++
			return true
		})
		described.readText(file)
	}

	root := renaming.workspace.Root
	compiler := filepath.Join(root, filepath.FromSlash(typescript_submodule.Path))
	walkError := filepath.WalkDir(root, func(path string, entry fs.DirEntry, pathError error) error {
		if pathError != nil {
			outside.noteUnread(renaming.relative(path), pathError)
			return nil
		}
		if entry.IsDir() {
			name := entry.Name()
			if path != root && (strings.HasPrefix(name, ".") || name == "node_modules" || path == compiler) {
				return filepath.SkipDir
			}
			return nil
		}
		if isAssembly(path) {
			assembly, readError := readAssembly(path, renaming.relative(path))
			if readError != nil {
				outside.noteUnread(renaming.relative(path), readError)
				return nil
			}
			directory := filepath.Dir(path)
			outside.assembly[directory] = append(outside.assembly[directory], assembly)
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			if target, resolveError := filepath.EvalSymlinks(path); resolveError == nil {
				outside.links[target] = append(outside.links[target], renaming.relative(path))
			}
		}
		readFile(filepath.Clean(path), true)
		return nil
	})
	if walkError != nil {
		renaming.result.Notes = append(renaming.result.Notes, "walking the root: "+walkError.Error())
	}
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
				if strings.HasSuffix(path, ".go") {
					readFile(filepath.Clean(path), false)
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
	for _, rootsPackage := range renaming.roots {
		for path := range rootsPackage.Imports {
			outside.addImport(rootsPackage.PkgPath, path)
		}
	}
	for _, described := range read {
		for path := range described.imports {
			// A test's imports are its own: nothing that imports the package sees them.
			if described.packagePath != "" && !described.isTest() {
				outside.addImport(described.packagePath, path)
			}
		}
	}
	for _, described := range read {
		// A file of the workspace's own packages is kept whatever it imports, since a value reaches it as an interface
		// from code that names the type. One no package pattern matches, or in a module the workspace does not use, can
		// name what is ours only by importing it, directly or through a package of its own.
		if !ignored[described.filename] && (described.unpackaged || described.module != "") &&
			!outside.reachesAny(described, renaming.workspacePaths) {
			continue
		}
		outside.files[described.relative] = described
		for name := range described.spellings {
			outside.names[name] = append(outside.names[name], described.relative)
		}
	}
	paths := make([]string, 0, len(directImporters))
	for path := range directImporters {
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
			outside.seenFrom[current] = directImporters[path]
			pending = slices.AppendSeq(pending, maps.Keys(outside.importsOf[current]))
		}
	}
	for name := range outside.names {
		sort.Strings(outside.names[name])
	}
	renaming.result.Notes = append(renaming.result.Notes,
		"files outside the load read: "+
			strconv.Itoa(outside.scanned)+
			"; workspace packages imported from outside the load: "+
			strconv.Itoa(len(outside.seenFrom)))
	return outside
}
