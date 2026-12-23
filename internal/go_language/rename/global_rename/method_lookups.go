package global_rename

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"go/ast"
	"go/constant"
	"go/parser"
	"go/token"
	"go/types"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"
)

// standardMethodLookups are the standard library's packages that look an exported method up by its name through
// reflect: a template calls the name its text spells, and net/rpc the name a client sends. A test reads the
// installation's own source for them, so a release that adds one turns it red.
var standardMethodLookups = map[string]bool{
	"crypto/internal/cryptotest": true, "net/rpc": true, "text/template": true,
}

// looksUp is what every reason that names a lookup says of it.
const looksUp = "can look a method up by its name"

// methodLookups finds what in a workspace and in all it imports can look a method up by its name as the program runs:
//   - any use of the Method, MethodByName or Methods of a reflect.Type or a reflect.Value, called or handed on, which
//     may read every name (any). A MethodByName of a constant in the workspace reads the one name it holds (named);
//   - an interface a dependency writes, the standard library's among them, whose methods an assertion there finds by
//     their names (named). The plan itself holds the workspace's own to the types that satisfy them.
//
// Without one, nothing reads a method's name, whatever holds a value of its type.
//
// Not seen: what reads a type's methods through unsafe or a linkname into the runtime, with nothing named Method.
type methodLookups struct {
	renaming *renaming
	// dependencies is every package the workspace's own import, by path.
	dependencies map[string]*packages.Package
	fileSet      *token.FileSet
	// declared holds each dependency type-checked for its declarations alone, by path, nil while it is being checked.
	declared map[string]*types.Package
	// any says what may look any method up, or is "" where nothing does, and named says what looks one name up.
	any   string
	named map[string]string
}

// of says what can look candidate up, as a clause, or "" where nothing does: by the name it has, or by the one it
// would take, since what looked for that and found nothing would find this.
func (lookups *methodLookups) of(candidate *candidate) string {
	if clause := cmp.Or(lookups.any, lookups.named[candidate.OldName]); clause != "" {
		return clause
	}
	if clause := lookups.named[candidate.NewName]; clause != "" {
		return clause + ", which this one would become"
	}
	return ""
}

// find fills any, and named, which is whole only where any is "". What can't be read or resolved may look one up.
func (lookups *methodLookups) find() {
	paths := slices.Sorted(maps.Keys(lookups.dependencies))
	outside := slices.DeleteFunc(paths, func(path string) bool { return lookups.renaming.workspacePaths[path] })
	for _, path := range outside {
		if standardMethodLookups[path] {
			lookups.any = path + ", which this workspace uses, " + looksUp
			return
		}
	}
	if lookups.any = lookups.inWorkspace(); lookups.any != "" {
		return
	}
	if lookups.any = lookups.inFilesOutside(); lookups.any != "" {
		return
	}
	wanted := lookups.wantedNames()
	for _, path := range outside {
		dependency := lookups.dependencies[path]
		// The list above is every use of reflect's lookups the standard library holds.
		if !isStandard(dependency) {
			if lookups.any = lookups.inDependency(dependency); lookups.any != "" {
				return
			}
		}
		if problem := lookups.readInterfaces(dependency, wanted); problem != nil {
			lookups.any = unreadDependency(dependency, problem)
			return
		}
	}
}

// inFilesOutside says what in the files no load holds may look any method up, or "": one that spells a lookup's name,
// or imports what the load holds nothing of. An interface one writes spells its methods' names, which outsideRefusal
// keeps.
func (lookups *methodLookups) inFilesOutside() string {
	outside := lookups.renaming.outside
	if outside == nil {
		return ""
	}
	for _, relative := range slices.Sorted(maps.Keys(outside.unparsed)) {
		return relative + ", " + outside.unparsed[relative] + ", may look a method up by its name"
	}
	for _, relative := range slices.Sorted(maps.Keys(outside.files)) {
		file := outside.files[relative]
		for _, name := range []string{"Method", "MethodByName", "Methods"} {
			if file.spellings[name] > 0 {
				return relative + ", " + file.why + ", spells " + name + " and may look a method up by its name"
			}
		}
		for _, path := range slices.Sorted(maps.Keys(file.imports)) {
			held := lookups.renaming.workspacePaths[path] || lookups.dependencies[path] != nil
			if held || path == "C" || path == "unsafe" {
				continue
			}
			return relative + ", " + file.why + ", imports " + path + ", which this load does not hold and may look " +
				"a method up by its name"
		}
	}
	return ""
}

// isStandard is whether dependency is the standard library's, which is in no module and has no dot in the first element
// of its path, as every module one can require has.
func isStandard(dependency *packages.Package) bool {
	first, _, _ := strings.Cut(dependency.PkgPath, "/")
	return dependency.Module == nil && !strings.Contains(first, ".")
}

// unreadDependency says that dependency may look a method up, since problem kept it from being read.
func unreadDependency(dependency *packages.Package, problem error) string {
	return fmt.Sprintf("%s, which cohere could not read (%v), may look a method up by its name", dependency.PkgPath,
		problem)
}

// wantedNames is each exported name a method up for renaming has or would take, the only ones an interface elsewhere
// can find. A rename never changes whether a name is exported.
func (lookups *methodLookups) wantedNames() [][]byte {
	names := map[string]bool{}
	for _, candidate := range lookups.renaming.candidates {
		if candidate.Kind == KindMethod && token.IsExported(candidate.OldName) {
			names[candidate.OldName], names[candidate.NewName] = true, true
		}
	}
	wanted := make([][]byte, 0, len(names))
	for _, name := range slices.Sorted(maps.Keys(names)) {
		wanted = append(wanted, []byte(name))
	}
	return wanted
}

// readInterfaces records each wanted name an interface of dependency's gives a method, wherever it is written: an
// assertion to one finds the method by that name, and one that finds none takes the other branch, saying nothing. Only
// a file whose text holds a wanted name is parsed.
func (lookups *methodLookups) readInterfaces(dependency *packages.Package, wanted [][]byte) error {
	for _, filename := range dependency.GoFiles {
		contents, readError := os.ReadFile(filename)
		if readError != nil {
			return readError
		}
		if !slices.ContainsFunc(wanted, func(name []byte) bool { return bytes.Contains(contents, name) }) {
			continue
		}
		file, parseError := parser.ParseFile(lookups.fileSet, filename, contents, parser.SkipObjectResolution)
		if parseError != nil {
			return parseError
		}
		ast.Inspect(file, func(node ast.Node) bool {
			written, isInterface := node.(*ast.InterfaceType)
			if !isInterface {
				return true
			}
			for _, field := range written.Methods.List {
				for _, name := range field.Names {
					if lookups.named[name.Name] == "" {
						where := lookups.where(dependency, name)
						lookups.named[name.Name] = "an interface at " + where + " names " + name.Name
					}
				}
			}
			return true
		})
	}
	return nil
}

// where is identifier's place in dependency, by its package, its file and its line.
func (lookups *methodLookups) where(dependency *packages.Package, identifier *ast.Ident) string {
	position := lookups.fileSet.PositionFor(identifier.Pos(), false)
	return fmt.Sprintf("%s/%s:%d", dependency.PkgPath, filepath.Base(position.Filename), position.Line)
}

// inWorkspace says what in the workspace's own files looks any method up, by the first use of one, or "". A
// MethodByName of a constant gives the method of that name and no other, whatever spells the constant, so it is
// recorded in named for that name alone.
func (lookups *methodLookups) inWorkspace() string {
	first := ""
	for _, rootsPackage := range lookups.renaming.roots {
		where := func(node ast.Node) string {
			return lookups.renaming.relativePosition(positionString(rootsPackage.Fset.PositionFor(node.Pos(), false)))
		}
		held := map[*ast.Ident]string{}
		for _, file := range rootsPackage.Syntax {
			ast.Inspect(file, func(node ast.Node) bool {
				call, isCall := node.(*ast.CallExpr)
				if !isCall || len(call.Args) != 1 {
					return true
				}
				selector, isSelector := ast.Unparen(call.Fun).(*ast.SelectorExpr)
				name := rootsPackage.TypesInfo.Types[call.Args[0]].Value
				if isSelector && selector.Sel.Name == "MethodByName" && name != nil && name.Kind() == constant.String {
					held[selector.Sel] = constant.StringVal(name)
				}
				return true
			})
		}
		for identifier, object := range rootsPackage.TypesInfo.Uses {
			if !isMethodLookup(object) {
				continue
			}
			place := where(identifier)
			if name, isConstant := held[identifier]; isConstant {
				clause := "reflect, at " + place + ", looks " + name + " up"
				if known := lookups.named[name]; known == "" || clause < known {
					lookups.named[name] = clause
				}
			} else if first == "" || place < first {
				first = place
			}
		}
	}
	if first == "" {
		return ""
	}
	return "reflect, at " + first + ", " + looksUp
}

// inDependency says why dependency may look any method up, or "". Its text chooses whether it is asked, by the names
// alone, and its types answer, since go/types and a syntax tree have a Method and a Methods of their own.
func (lookups *methodLookups) inDependency(dependency *packages.Package) string {
	says := false
	for _, filename := range dependency.GoFiles {
		contents, readError := os.ReadFile(filename)
		if readError != nil {
			return unreadDependency(dependency, readError)
		}
		says = says || bytes.Contains(contents, []byte("Method"))
	}
	if !says {
		return ""
	}
	files, parseError := lookups.parse(dependency)
	if parseError != nil {
		return unreadDependency(dependency, parseError)
	}
	var chosen []*ast.Ident
	for _, file := range files {
		ast.Inspect(file, func(node ast.Node) bool {
			if selector, isSelector := node.(*ast.SelectorExpr); isSelector && methodLookupName(selector.Sel.Name) {
				chosen = append(chosen, selector.Sel)
			}
			return true
		})
	}
	if len(chosen) == 0 {
		return ""
	}
	information := &types.Info{Uses: map[*ast.Ident]types.Object{}}
	configuration := lookups.configuration(dependency)
	_, checkError := configuration.Check(dependency.PkgPath, lookups.fileSet, files, information)
	for _, identifier := range chosen {
		object := information.Uses[identifier]
		where := lookups.where(dependency, identifier)
		if object == nil {
			// The one error that matters here: any other leaves every chosen name resolved.
			return unreadDependency(dependency,
				fmt.Errorf("%s has no type at %s: %w", identifier.Name, where, checkError))
		}
		if isMethodLookup(object) {
			return "reflect, at " + where + ", " + looksUp
		}
	}
	return ""
}

// parse reads every file of dependency.
func (lookups *methodLookups) parse(dependency *packages.Package) ([]*ast.File, error) {
	files := make([]*ast.File, 0, len(dependency.GoFiles))
	for _, filename := range dependency.GoFiles {
		file, parseError := parser.ParseFile(lookups.fileSet, filename, nil, parser.SkipObjectResolution)
		if parseError != nil {
			return nil, parseError
		}
		files = append(files, file)
	}
	return files, nil
}

// configuration type-checks importer from source, past its errors, with each import checked for its declarations.
func (lookups *methodLookups) configuration(importer *packages.Package) *types.Config {
	return &types.Config{
		Importer:    dependencyImporter{lookups: lookups, importer: importer},
		FakeImportC: true,
		Sizes:       types.SizesFor("gc", runtime.GOARCH),
		Error: func(error) {
			// Told one by one so the check goes on past each, and answered by the names it leaves with no object.
		},
	}
}

// declarationsOf is dependency type-checked for its declarations alone. It is checked from source whatever the load
// holds of it, since a load need not keep the types of a package no root imports itself.
func (lookups *methodLookups) declarationsOf(dependency *packages.Package) (*types.Package, error) {
	if dependency.PkgPath == "unsafe" {
		return types.Unsafe, nil
	}
	if checked, isKnown := lookups.declared[dependency.PkgPath]; isKnown {
		if checked == nil {
			return nil, errors.New("import cycle through " + dependency.PkgPath)
		}
		return checked, nil
	}
	lookups.declared[dependency.PkgPath] = nil
	files, parseError := lookups.parse(dependency)
	if parseError != nil {
		return nil, parseError
	}
	configuration := lookups.configuration(dependency)
	configuration.IgnoreFuncBodies = true
	checked, checkError := configuration.Check(dependency.PkgPath, lookups.fileSet, files, nil)
	if checked == nil {
		return nil, checkError
	}
	lookups.declared[dependency.PkgPath] = checked
	return checked, nil
}

// methodLookupName is whether name is one of reflect's for a method looked up.
func methodLookupName(name string) bool {
	return name == "Method" || name == "MethodByName" || name == "Methods"
}

// isMethodLookup is whether object is a method that gives another by its name: one of reflect's, or one of an interface
// or a wrapper of somebody's own that gives what reflect's does.
func isMethodLookup(object types.Object) bool {
	function, isFunction := object.(*types.Func)
	if !isFunction || !methodLookupName(function.Name()) || function.Signature().Recv() == nil {
		return false
	}
	if function.Pkg() != nil && function.Pkg().Path() == "reflect" {
		return true
	}
	return givesReflected(function.Signature().Results())
}

// givesReflected is whether results hold a reflect.Method or a reflect.Value, by any alias and however deep, an
// iterator's own parameters among them, or a type parameter, which may stand for either.
func givesReflected(results *types.Tuple) bool {
	var pending []types.Type
	add := func(tuple *types.Tuple) {
		for index := range tuple.Len() {
			pending = append(pending, tuple.At(index).Type())
		}
	}
	add(results)
	visited := map[types.Type]bool{}
	for len(pending) > 0 {
		current := types.Unalias(pending[len(pending)-1])
		pending = pending[:len(pending)-1]
		if visited[current] {
			continue
		}
		visited[current] = true
		switch typed := current.(type) {
		case *types.TypeParam:
			return true
		case *types.Named:
			object := typed.Obj()
			if object.Pkg() != nil && object.Pkg().Path() == "reflect" &&
				(object.Name() == "Method" || object.Name() == "Value") {
				return true
			}
			for argument := range typed.TypeArgs().Types() {
				pending = append(pending, argument)
			}
		case *types.Signature:
			add(typed.Params())
			add(typed.Results())
		case *types.Pointer:
			pending = append(pending, typed.Elem())
		case *types.Slice:
			pending = append(pending, typed.Elem())
		}
	}
	return false
}
