package global_rename

import (
	"go/ast"
	"go/build/constraint"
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

// outsideFile is what one file outside the load holds, enough to tell whether it can see a package-level name
// and whether its only spellings of that name are declarations of its own.
type outsideFile struct {
	filename    string
	directory   string
	packageName string
	imports     map[string]bool
	// dotImports holds each package whose exported names are among the file's own.
	dotImports map[string]bool
	// declarations maps a name to the identifiers of the file's top-level declarations of it, by kind.
	declarations map[string][]outsideDeclaration
	// spellings counts each name's identifiers in the file, declarations included.
	spellings map[string]int
	// wanted holds each name an interface written in the file gives a method.
	wanted map[string]bool
	// isJoining is whether a struct in the file embeds more than one type, and so gives the nearest of their methods.
	isJoining bool
	// why is what keeps the file out of the load, as a clause.
	why string
	// isBroken is whether it does not parse, so nothing says what it spells or imports.
	isBroken bool
}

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
		direct:    map[string]string{},
		assembly:  map[string][]*assemblyFile{},
		directed:  map[string]string{},
		generated: map[string]string{},
		symbols:   map[string][]symbolUse{},
		links:     map[string][]string{},
	}
	loaded := map[string]bool{}
	ignored := map[string]bool{}
	for _, rootsPackage := range renaming.roots {
		for _, file := range rootsPackage.Syntax {
			filename := rootsPackage.Fset.PositionFor(file.Pos(), false).Filename
			outside.addDirectives(file, renaming.relative(filename), filepath.Dir(filename))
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
				outside.noteUnread(renaming.relative(filename), parseError)
				renaming.result.Notes = append(
					renaming.result.Notes,
					"outside the load, unparsable: "+renaming.relative(filename),
				)
				return
			}
		}
		outside.scanned++
		outside.addDirectives(file, renaming.relative(filename), filepath.Dir(filename))
		importsWorkspace := false
		for _, spec := range file.Imports {
			path, unquoteError := strconv.Unquote(spec.Path.Value)
			if unquoteError == nil && renaming.workspacePaths[path] {
				importsWorkspace = true
				if !identifiers {
					if _, recorded := outside.direct[path]; !recorded {
						outside.direct[path] = renaming.relative(filename)
					}
				}
			}
		}
		// A file in no package's folder that imports none of ours reaches nothing here. A compiler's own tests keep
		// many broken ones there.
		if !identifiers || (!importsWorkspace && !ignored[filename]) {
			return
		}
		relative := renaming.relative(filename)
		described := &outsideFile{
			filename: filename, directory: filepath.Dir(filename), packageName: file.Name.Name,
			imports: map[string]bool{}, declarations: map[string][]outsideDeclaration{}, spellings: map[string]int{},
			why: whyOutside(file, ignored[filename]), wanted: map[string]bool{}, dotImports: map[string]bool{},
			isBroken: parseError != nil,
		}
		if described.isBroken {
			described.why = "which does not parse"
		}
		outside.files[relative] = described
		foreignPackageNames := map[string]bool{}
		for _, spec := range file.Imports {
			path, unquoteError := strconv.Unquote(spec.Path.Value)
			if unquoteError != nil {
				continue
			}
			described.imports[path] = true
			described.dotImports[path] = spec.Name != nil && spec.Name.Name == "."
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
			if structure, isStruct := node.(*ast.StructType); isStruct {
				embedded := 0
				for _, field := range structure.Fields.List {
					if len(field.Names) == 0 {
						embedded++
					}
				}
				described.isJoining = described.isJoining || embedded > 1
			}
			if written, isInterface := node.(*ast.InterfaceType); isInterface {
				for _, field := range written.Methods.List {
					for _, name := range field.Names {
						described.wanted[name.Name] = true
					}
				}
			}
			return true
		})
		ast.Inspect(file, func(node ast.Node) bool {
			identifier, isIdentifier := node.(*ast.Ident)
			if !isIdentifier || foreignSelections[identifier] {
				return true
			}
			if described.spellings[identifier.Name] == 0 {
				outside.names[identifier.Name] = append(outside.names[identifier.Name], relative)
			}
			described.spellings[identifier.Name]++
			return true
		})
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
			for _, symbol := range assembly.symbols {
				outside.addSymbol(symbol, "named in "+assembly.relative+", and nothing type-checks assembly")
			}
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
