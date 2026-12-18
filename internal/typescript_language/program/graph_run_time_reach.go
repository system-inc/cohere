package program

import (
	"fmt"
	"sort"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
)

// RunTimeReach is what a runtime loads at run time, starting from its roots (#zbed9xx): the files of this program it
// reaches along imports that load a module, and the dynamic imports on that way the compiler could not resolve.
type RunTimeReach struct {
	// Files is every reached file by its file name, the roots among them. A file of a library (node_modules) or a
	// bundled lib is never in it: the walk ends there, since its run time is the library's own.
	Files map[string]bool

	// UnresolvedDynamicImports are the `import()` calls and `require` calls in reached files whose module the
	// compiler did not resolve, a name it can't read included (`import(variable)`). What they load is unknown, so a
	// runtime that has one has not been read whole, and says so.
	UnresolvedDynamicImports []UnresolvedDynamicImport
}

// UnresolvedDynamicImport is one dynamic import whose module the compiler did not resolve: the file that holds it,
// where (one-based), and its argument's text as written.
type UnresolvedDynamicImport struct {
	File      string
	Line      int
	Column    int
	Specifier string
}

// RunTimeReach walks this program from roots, absolute file names it holds, along the imports that load their module
// at run time, and returns what it reached. It reads the program's resolved modules and its syntax, never the
// checker, which the tsconfig's verbatimModuleSyntax makes sound: under it an import is emitted exactly as written,
// so whether it loads its module is a fact of its syntax (Options.Roots refuses a tsconfig without it).
//
// A declaration marked `type` as a whole, `import type`, `export type { ... } from` and `export type * from`, is
// dropped from the output, so it reaches nothing. A declaration whose names are each marked `type` is not:
// `import { type A } from './a'` is emitted as `import {} from './a'` and still loads './a', and so does
// `export { type A } from './a'`. A side-effect import, `import x = require()`, an `import()` call and a `require`
// call load their module. A type's `import("./a")`, a `declare module` and a JSDoc import name types only.
//
// A root the program does not hold is refused, since a reach that silently started from fewer files would read as a
// runtime that loads less.
func (graph *Graph) RunTimeReach(roots []string) (RunTimeReach, error) {
	return graph.RunTimeReachStopping(roots, nil)
}

// RunTimeReachStopping is RunTimeReach, except that a file stops accepts is not entered, and so neither is what only it
// reaches: a bundler's server layer replaces such a module with a reference, so its body never runs there. A root is
// never stopped. A nil stops stops nothing.
func (graph *Graph) RunTimeReachStopping(roots []string, stops func(*ast.SourceFile) bool) (RunTimeReach, error) {
	reach := RunTimeReach{Files: map[string]bool{}}
	var queue []*ast.SourceFile
	for _, root := range roots {
		sourceFile := graph.Program.GetSourceFile(tspath.RootedFilePath(tspath.NormalizePath(root)))
		if sourceFile == nil {
			return RunTimeReach{}, fmt.Errorf("the run-time reach starts from %s, which the program does not hold",
				root)
		}
		queue = append(queue, sourceFile)
	}
	for len(queue) > 0 {
		sourceFile := queue[0]
		queue = queue[1:]
		fileName := sourceFile.FileName().AsString()
		if reach.Files[fileName] || graph.Program.IsSourceFileFromExternalLibrary(sourceFile) ||
			graph.Program.IsLibFile(sourceFile) {
			continue
		}
		reach.Files[fileName] = true
		for _, specifier := range sourceFile.Imports() {
			if !loadsAtRunTime(specifier) {
				continue
			}
			resolution := graph.Program.GetResolvedModuleFromModuleSpecifier(sourceFile, specifier)
			if resolution == nil || !resolution.IsResolved() {
				if ast.IsImportCall(specifier.Parent) || ast.IsRequireCall(specifier.Parent, true) {
					reach.UnresolvedDynamicImports = append(reach.UnresolvedDynamicImports,
						unresolvedDynamicImport(sourceFile, specifier.Parent, specifier.Text()))
				}
				continue
			}
			if target := graph.Program.GetSourceFile(resolution.ResolvedFileName); target != nil &&
				(stops == nil || !stops(target)) {
				queue = append(queue, target)
			}
		}
		reach.UnresolvedDynamicImports = append(reach.UnresolvedDynamicImports, unreadDynamicImports(sourceFile)...)
	}
	sort.Slice(reach.UnresolvedDynamicImports, func(left, right int) bool {
		leftImport, rightImport := reach.UnresolvedDynamicImports[left], reach.UnresolvedDynamicImports[right]
		if leftImport.File != rightImport.File {
			return leftImport.File < rightImport.File
		}
		if leftImport.Line != rightImport.Line {
			return leftImport.Line < rightImport.Line
		}
		return leftImport.Column < rightImport.Column
	})
	return reach, nil
}

// ImportReach is every file of this program roots reach along any import, a type's among them, by file name, the
// roots too: the files a program built from those roots, under the same module resolution, holds as its own, which a
// caller can read before that program exists (#zbed9xx). A file of a library (node_modules) or a bundled lib ends the
// walk, as RunTimeReach's does. A `/// <reference>` directive is not followed, since what it names depends on options
// the two programs may not share; CarriesReferenceDirectives says when a reach holds one.
func (graph *Graph) ImportReach(roots []string) (map[string]bool, error) {
	return graph.ImportReachStopping(roots, nil)
}

// ImportReachStopping is ImportReach, except that a file stops accepts is not entered, as RunTimeReachStopping.
func (graph *Graph) ImportReachStopping(roots []string, stops func(*ast.SourceFile) bool) (map[string]bool, error) {
	reached := map[string]bool{}
	var queue []*ast.SourceFile
	for _, root := range roots {
		sourceFile := graph.Program.GetSourceFile(tspath.RootedFilePath(tspath.NormalizePath(root)))
		if sourceFile == nil {
			return nil, fmt.Errorf("the import reach starts from %s, which the program does not hold", root)
		}
		queue = append(queue, sourceFile)
	}
	for len(queue) > 0 {
		sourceFile := queue[0]
		queue = queue[1:]
		fileName := sourceFile.FileName().AsString()
		if reached[fileName] || graph.Program.IsSourceFileFromExternalLibrary(sourceFile) ||
			graph.Program.IsLibFile(sourceFile) {
			continue
		}
		reached[fileName] = true
		for _, specifier := range sourceFile.Imports() {
			resolution := graph.Program.GetResolvedModuleFromModuleSpecifier(sourceFile, specifier)
			if resolution == nil || !resolution.IsResolved() {
				continue
			}
			if target := graph.Program.GetSourceFile(resolution.ResolvedFileName); target != nil &&
				(stops == nil || !stops(target)) {
				queue = append(queue, target)
			}
		}
	}
	return reached, nil
}

// CarriesReferenceDirectives reports whether any of fileNames, files of this program, names another file by a
// `/// <reference path>` or `/// <reference types>` directive, which brings that file into a program though no import
// names it, and which ImportReach does not follow.
func (graph *Graph) CarriesReferenceDirectives(fileNames map[string]bool) bool {
	for fileName := range fileNames {
		sourceFile := graph.Program.GetSourceFile(tspath.RootedFilePath(fileName))
		if sourceFile != nil && (len(sourceFile.ReferencedFiles) > 0 || len(sourceFile.TypeReferenceDirectives) > 0) {
			return true
		}
	}
	return false
}

// TypeDirectivesReachProjectFiles reports whether a file this program holds through a type directive, one its `types`
// or type roots name or a `/// <reference types>` names, leads to one of its project files along any chain of
// imports, type directives and `/// <reference path>` directives, through libraries' files too, since a type package
// can be a workspace link back into the repository (#zbed9xx). A program from roots under the same type directives
// holds those project files though no root imports them, which ImportReach cannot say.
func (graph *Graph) TypeDirectivesReachProjectFiles() bool {
	projectFiles := map[tspath.PathKey]bool{}
	for _, sourceFile := range graph.ProjectFiles() {
		projectFiles[sourceFile.PathKey()] = true
	}
	var queue []*ast.SourceFile
	follow := func(fileName tspath.RootedFilePath) {
		if target := graph.Program.GetSourceFile(fileName); target != nil {
			queue = append(queue, target)
		}
	}
	for _, resolutions := range graph.Program.GetResolvedTypeReferenceDirectives() {
		for _, resolved := range resolutions {
			if resolved != nil && resolved.IsResolved() {
				follow(resolved.ResolvedFileName)
			}
		}
	}
	seen := map[tspath.PathKey]bool{}
	for len(queue) > 0 {
		sourceFile := queue[0]
		queue = queue[1:]
		if projectFiles[sourceFile.PathKey()] {
			return true
		}
		if seen[sourceFile.PathKey()] || graph.Program.IsLibFile(sourceFile) {
			continue
		}
		seen[sourceFile.PathKey()] = true
		for _, specifier := range sourceFile.Imports() {
			resolution := graph.Program.GetResolvedModuleFromModuleSpecifier(sourceFile, specifier)
			if resolution != nil && resolution.IsResolved() {
				follow(resolution.ResolvedFileName)
			}
		}
		for _, reference := range sourceFile.TypeReferenceDirectives {
			resolved := graph.Program.GetResolvedTypeReferenceDirectiveFromTypeReferenceDirective(reference, sourceFile)
			if resolved != nil && resolved.IsResolved() {
				follow(resolved.ResolvedFileName)
			}
		}
		directory := tspath.GetDirectoryPath(sourceFile.FileName().AsString())
		for _, reference := range sourceFile.ReferencedFiles {
			follow(tspath.RootedFilePath(tspath.ResolvePath(directory, reference.FileName)))
		}
	}
	return false
}

// loadsAtRunTime is whether the import or export that holds specifier loads its module when the file runs. See
// RunTimeReach. Every kind of reference the compiler collects is named; one it adds later reads as loading, so a
// new kind makes the reach larger, never quietly smaller.
func loadsAtRunTime(specifier *ast.Node) bool {
	holder := specifier.Parent
	switch holder.Kind {
	case ast.KindImportDeclaration, ast.KindJSImportDeclaration, ast.KindExportDeclaration:
		return !ast.IsExclusivelyTypeOnlyImportOrExport(holder)
	case ast.KindExternalModuleReference:
		return !holder.Parent.IsTypeOnly()
	case ast.KindLiteralType, ast.KindModuleDeclaration, ast.KindJSDocImportTag:
		return false
	}
	return true
}

// unreadDynamicImports is every `import()` or `require` call in sourceFile whose argument is no string the compiler
// could resolve as written: `import(variable)`, `import(\`./${name}\`)`. The compiler collects only literal
// arguments, so these are found by walking the file.
func unreadDynamicImports(sourceFile *ast.SourceFile) []UnresolvedDynamicImport {
	var found []UnresolvedDynamicImport
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if ast.IsImportCall(node) || ast.IsRequireCall(node, false) {
			if arguments := node.Arguments(); len(arguments) > 0 && !ast.IsStringLiteralLike(arguments[0]) {
				found = append(found, unresolvedDynamicImport(sourceFile, node,
					scanner.GetTextOfNode(arguments[0])))
			}
		}
		node.ForEachChild(visit)
		return false
	}
	sourceFile.AsNode().ForEachChild(visit)
	return found
}

// unresolvedDynamicImport names call, a dynamic import in sourceFile, with its argument's text.
func unresolvedDynamicImport(sourceFile *ast.SourceFile, call *ast.Node, specifier string) UnresolvedDynamicImport {
	line, character := scanner.GetECMALineAndByteOffsetOfPosition(
		sourceFile,
		scanner.SkipTrivia(sourceFile.Text(), call.Pos()),
	)
	return UnresolvedDynamicImport{
		File:      sourceFile.FileName().AsString(),
		Line:      line + 1,
		Column:    character + 1,
		Specifier: specifier,
	}
}
