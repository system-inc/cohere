package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"sort"

	"github.com/system-inc/cohere/internal/go_language/rename/local_rename"
	"github.com/system-inc/cohere/internal/go_language/rename/workspace"

	"golang.org/x/tools/go/packages"
)

// record is one identifier, in source order, with the declarations it defines and uses.
type record struct {
	Name string
	Key  string
}

// translation says how a fingerprint taken before the moves reads after them: where each file and package path
// lands, the identifiers that take a new name, and the locals renamed. A fingerprint taken after the moves uses
// the identity.
type translation struct {
	file           func(string) string
	packagePath    func(string) string
	names          map[local_rename.EditKey]string
	renamedObjects map[types.Object]string
}

func identity(value string) string { return value }

// fingerprint records each file of pkg, by its translated name: every identifier outside an import spec in source
// order, under its translated name, and what it defines and uses. A declaration of the package is keyed by its
// declaring identifier's ordinal in its file, a moved file keeping its ordinals since only names change and import
// specs are not counted; an import's name by the path it imports; anything else by its package path and its
// description. Import specs are compared on their own, by importsOf, since gofmt re-sorts them.
//
// The description names the declaring file only for a file under root. A declaration outside the workspace, in the
// standard library or the module cache, may be read from export data on one load and from source on the other, and
// a cgo package's source is cgo's translation in the build cache, named by a hash of the build's inputs: runtime/cgo's
// Incomplete read as `cgo.go` on one load and as that hash on the other (#6kv8azn). Its package path, kind, owner and
// name are the same on every load, and a move changes none of them, so they key it alone. The compiler submodule
// sits under root but is upstream's tree, which Patterns leaves out of every load, so its declarations are read from
// export data, whose positions a trimmed build names by import path, never under root: they are keyed alone too.
func fingerprint(goPackage *packages.Package, translate translation, root string) map[string][]record {
	fileKey := fileKeys(goPackage, translate, root)
	ordinals := map[token.Pos]string{}
	identifiersByFile := map[string][]*ast.Ident{}
	for _, file := range goPackage.Syntax {
		filename := goPackage.Fset.PositionFor(file.Pos(), false).Filename
		ordinal := 0
		ast.Inspect(file, func(node ast.Node) bool {
			if _, isImport := node.(*ast.ImportSpec); isImport {
				return false
			}
			if identifier, isIdentifier := node.(*ast.Ident); isIdentifier {
				ordinals[identifier.Pos()] = fmt.Sprintf("%s#%d", fileKey(filename), ordinal)
				identifiersByFile[filename] = append(identifiersByFile[filename], identifier)
				ordinal++
			}
			return true
		})
	}
	key := func(object types.Object) string {
		switch {
		case object == nil:
			return "-"
		case object.Pkg() == nil:
			return "universe:" + object.Name()
		}
		if packageName, isPackageName := object.(*types.PkgName); isPackageName {
			return "import:" + translate.packagePath(packageName.Imported().Path())
		}
		if object.Pkg() == goPackage.Types {
			if ordinal, found := ordinals[object.Pos()]; found {
				return "here:" + ordinal
			}
		}
		name := object.Name()
		if renamed, found := translate.renamedObjects[object]; found {
			name = renamed
		}
		owner := ""
		if function, isFunction := object.(*types.Func); isFunction {
			if signature, isSignature := function.Type().(*types.Signature); isSignature && signature.Recv() != nil {
				owner = types.TypeString(signature.Recv().Type(), func(*types.Package) string { return "" }) + "."
			}
		}
		declared := ""
		if position := goPackage.Fset.PositionFor(object.Pos(), false); declaredInWorkspace(root, position.Filename) {
			declared = " @" + filepath.Base(position.Filename)
		}
		return fmt.Sprintf(
			"there:%s:%T %s%s%s",
			translate.packagePath(object.Pkg().Path()),
			object,
			owner,
			name,
			declared,
		)
	}
	result := map[string][]record{}
	for filename, identifiers := range identifiersByFile {
		records := make([]record, 0, len(identifiers))
		for _, identifier := range identifiers {
			name := identifier.Name
			offset := goPackage.Fset.PositionFor(identifier.Pos(), false).Offset
			if newName, renamed := translate.names[local_rename.EditKey{Filename: filename, Offset: offset}]; renamed {
				name = newName
			}
			records = append(records, record{
				Name: name,
				Key:  key(goPackage.TypesInfo.Defs[identifier]) + "|" + key(goPackage.TypesInfo.Uses[identifier]),
			})
		}
		result[fileKey(filename)] = records
	}
	return result
}

// importsOf lists each file's imports by translated file, sorted, each as its name (empty when implicit) and
// translated path. An alias the moves drop is expected gone.
func importsOf(
	goPackage *packages.Package,
	translate translation,
	dropped map[local_rename.EditKey]bool,
	root string,
) map[string][]string {
	fileKey := fileKeys(goPackage, translate, root)
	result := map[string][]string{}
	for _, file := range goPackage.Syntax {
		filename := goPackage.Fset.PositionFor(file.Pos(), false).Filename
		var imports []string
		for _, spec := range file.Imports {
			name := ""
			if spec.Name != nil {
				name = spec.Name.Name
				if dropped[local_rename.EditKey{
					Filename: filename,
					Offset:   goPackage.Fset.PositionFor(spec.Name.Pos(), false).Offset,
				}] {
					name = ""
				}
			}
			path := spec.Path.Value
			if packageName := importedName(goPackage.TypesInfo, spec); packageName != nil {
				path = translate.packagePath(packageName.Imported().Path())
			}
			imports = append(imports, name+" "+path)
		}
		sort.Strings(imports)
		result[fileKey(filename)] = imports
	}
	return result
}

// expect takes a load's fingerprints before the moves and translates them. root is the workspace's, which a load
// after the moves is fingerprinted under too.
func expect(
	roots []*packages.Package,
	translate translation,
	dropped map[local_rename.EditKey]bool,
	mapping *mapping,
	root string,
) *expectation {
	result := &expectation{
		identifiers: map[string]map[string][]record{},
		imports:     map[string]map[string][]string{},
		root:        root,
	}
	for _, rootsPackage := range roots {
		id := mapping.NewPackageId(rootsPackage.ID)
		result.identifiers[id] = fingerprint(rootsPackage, translate, root)
		result.imports[id] = importsOf(rootsPackage, translate, dropped, root)
	}
	return result
}

// fileKeys returns how goPackage's fingerprints name each of its files: a file the proof reads from source by its
// translated path, and a compiled file outside the workspace, cgo's translation in the Go cache, by its place among
// the package's compiled files. The cache names that file by a hash of its output, which isn't the same on every
// load: a test beside another building the same cgo package into one cache found one of three translations under
// another name on its second load and read it as missing after the moves (J-s8hte11, #749's integration). A move
// changes neither the package's compiled files nor their order, so the place keys it on every load.
func fileKeys(goPackage *packages.Package, translate translation, root string) func(string) string {
	places := map[string]int{}
	for place, filename := range goPackage.CompiledGoFiles {
		if !declaredInWorkspace(root, filename) {
			places[filename] = place
		}
	}
	return func(filename string) string {
		if place, compiled := places[filename]; compiled {
			return fmt.Sprintf("compiled file %d", place)
		}
		return translate.file(filename)
	}
}

func sortedKeys[Value any](values map[string]Value) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// declaredInWorkspace reports whether filename is a file the proof reads from source on every load: under root and
// outside the compiler submodule, which no load reads whole (workspace.UnderCompiler).
func declaredInWorkspace(root string, filename string) bool {
	if !local_rename.Under(root, filename) {
		return false
	}
	relative, relativeError := filepath.Rel(root, filename)
	return relativeError == nil && !workspace.UnderCompiler(filepath.ToSlash(relative))
}
