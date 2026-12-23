package program

import (
	"context"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
)

// OwnImports is what each file of the program imports, a type's import and a re-export among them, in the order it
// names them. A library's file and a bundled lib are left out on both sides, as is an import that resolves to nothing.
// It holds paths alone, so it outlives the program.
func (graph *Graph) OwnImports() map[tspath.PathKey][]tspath.PathKey {
	isOwn := func(sourceFile *ast.SourceFile) bool {
		return !graph.Program.IsSourceFileFromExternalLibrary(sourceFile) && !graph.Program.IsLibFile(sourceFile)
	}
	imports := map[tspath.PathKey][]tspath.PathKey{}
	for _, sourceFile := range graph.Program.GetSourceFiles() {
		if !isOwn(sourceFile) {
			continue
		}
		for _, specifier := range sourceFile.Imports() {
			resolution := graph.Program.GetResolvedModuleFromModuleSpecifier(sourceFile, specifier)
			if resolution == nil || !resolution.IsResolved() {
				continue
			}
			if target := graph.Program.GetSourceFile(resolution.ResolvedFileName); target != nil && isOwn(target) {
				imports[sourceFile.PathKey()] = append(imports[sourceFile.PathKey()], target.PathKey())
			}
		}
	}
	return imports
}

// DiagnosticsOf is the syntax and semantic diagnostics of files, each asked alone. AllDiagnosticParts stops at the
// syntax of a program in which any file doesn't parse, which says nothing of the types of the files that do, and
// checks every file, where a caller may want the word of a few.
func (graph *Graph) DiagnosticsOf(callerContext context.Context, files []*ast.SourceFile) []*ast.Diagnostic {
	graph.requireUnaskedCheckers()
	var diagnostics []*ast.Diagnostic
	for _, sourceFile := range files {
		diagnostics = append(diagnostics, graph.Program.GetSyntacticDiagnostics(callerContext, sourceFile)...)
	}
	for _, found := range graph.semanticDiagnosticsOf(callerContext, files) {
		diagnostics = append(diagnostics, found...)
	}
	return diagnostics
}
