package global_rename

import (
	"bytes"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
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

// methodLookups finds what in a workspace's import graph can look an exported method up by its name as the program
// runs: any use of the Method, MethodByName or Methods of a reflect.Type or a reflect.Value, called or handed on.
// Without one, nothing reads a method's name, whatever holds a value of its type.
type methodLookups struct {
	renaming *renaming
	// dependencies is every package the workspace's own import, by path.
	dependencies map[string]*packages.Package
	fileSet      *token.FileSet
	// declared holds each dependency type-checked for its declarations alone, by path, nil while it is being checked.
	declared map[string]*types.Package
}

// find says what looks a method up by its name, as the subject of a sentence, or "" where nothing does. What can't be
// read or resolved is something that may.
func (lookups *methodLookups) find() string {
	var paths []string
	for path := range lookups.dependencies {
		if lookups.renaming.workspacePaths[path] {
			continue
		}
		if standardMethodLookups[path] {
			// By path below, so the reason is the same every run.
			paths = append(paths, path)
		}
	}
	if len(paths) > 0 {
		return slices.Min(paths) + ", which this workspace uses,"
	}
	if where := lookups.inWorkspace(); where != "" {
		return where
	}
	for path, dependency := range lookups.dependencies {
		// The standard library is in no module, and the list above is what it holds.
		if dependency.Module != nil && !lookups.renaming.workspacePaths[path] {
			paths = append(paths, path)
		}
	}
	slices.Sort(paths)
	for _, path := range paths {
		if reason := lookups.inDependency(lookups.dependencies[path]); reason != "" {
			return reason
		}
	}
	return ""
}

// inWorkspace is the first use of a lookup in the workspace's own files, or "". A MethodByName of a literal gives the
// method the literal spells and no other, and the string-literal guard keeps that one.
func (lookups *methodLookups) inWorkspace() string {
	first := ""
	for _, rootsPackage := range lookups.renaming.roots {
		literal := map[*ast.Ident]bool{}
		for _, file := range rootsPackage.Syntax {
			ast.Inspect(file, func(node ast.Node) bool {
				call, isCall := node.(*ast.CallExpr)
				if !isCall || len(call.Args) != 1 {
					return true
				}
				selector, isSelector := ast.Unparen(call.Fun).(*ast.SelectorExpr)
				_, isLiteral := ast.Unparen(call.Args[0]).(*ast.BasicLit)
				if isSelector && isLiteral && selector.Sel.Name == "MethodByName" {
					literal[selector.Sel] = true
				}
				return true
			})
		}
		for identifier, object := range rootsPackage.TypesInfo.Uses {
			if isMethodLookup(object) && !literal[identifier] {
				where := lookups.renaming.relativePosition(
					positionString(rootsPackage.Fset.PositionFor(identifier.Pos(), false)))
				if first == "" || where < first {
					first = where
				}
			}
		}
	}
	if first == "" {
		return ""
	}
	return "reflect, at " + first + ","
}

// inDependency is why dependency may look a method up, or "". Its text chooses whether it is asked, by the names alone,
// and its types answer, since go/types and a syntax tree have a Method and a Methods of their own.
func (lookups *methodLookups) inDependency(dependency *packages.Package) string {
	unread := func(problem error) string {
		return fmt.Sprintf("%s, which cohere could not read (%v),", dependency.PkgPath, problem)
	}
	says := false
	for _, filename := range dependency.GoFiles {
		contents, readError := os.ReadFile(filename)
		if readError != nil {
			return unread(readError)
		}
		says = says || bytes.Contains(contents, []byte("Method"))
	}
	if !says {
		return ""
	}
	files, parseError := lookups.parse(dependency)
	if parseError != nil {
		return unread(parseError)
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
		position := lookups.fileSet.PositionFor(identifier.Pos(), false)
		where := fmt.Sprintf("%s/%s:%d", dependency.PkgPath, filepath.Base(position.Filename), position.Line)
		if object == nil {
			// The one error that matters here: any other leaves every chosen name resolved.
			return unread(fmt.Errorf("%s has no type at %s: %w", identifier.Name, where, checkError))
		}
		if isMethodLookup(object) {
			return "reflect, at " + where + ","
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
	results := types.TypeString(function.Signature().Results(), nil)
	return strings.Contains(results, "reflect.Method") || strings.Contains(results, "reflect.Value")
}
