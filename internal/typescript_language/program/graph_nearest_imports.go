package program

import (
	"context"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
)

// NearestImported is the files wanted accepts that from imports by the fewest steps, a type's import and a re-export
// among them: those it imports itself when any is wanted, else those its imports import, and so on, in the order they
// are met. from is never one of them, and none is reached through a library's file or a bundled lib. Nil when from
// reaches none.
func (graph *Graph) NearestImported(from *ast.SourceFile, wanted func(*ast.SourceFile) bool) []*ast.SourceFile {
	seen := map[*ast.SourceFile]bool{from: true}
	step := []*ast.SourceFile{from}
	for len(step) > 0 {
		var found []*ast.SourceFile
		var next []*ast.SourceFile
		for _, sourceFile := range step {
			for _, specifier := range sourceFile.Imports() {
				resolution := graph.Program.GetResolvedModuleFromModuleSpecifier(sourceFile, specifier)
				if resolution == nil || !resolution.IsResolved() {
					continue
				}
				target := graph.Program.GetSourceFile(resolution.ResolvedFileName)
				if target == nil || seen[target] || graph.Program.IsSourceFileFromExternalLibrary(target) ||
					graph.Program.IsLibFile(target) {
					continue
				}
				seen[target] = true
				next = append(next, target)
				if wanted(target) {
					found = append(found, target)
				}
			}
		}
		if len(found) > 0 {
			return found
		}
		step = next
	}
	return nil
}

// DiagnosticsDespiteSyntax is every project file's syntax and semantic diagnostics, each file asked alone.
// AllDiagnosticParts stops at the syntax of a program in which any file doesn't parse, which says nothing of the types
// of the files that do.
func (graph *Graph) DiagnosticsDespiteSyntax(callerContext context.Context) []*ast.Diagnostic {
	diagnostics := append([]*ast.Diagnostic{}, graph.Program.GetSyntacticDiagnostics(callerContext, nil)...)
	for _, found := range graph.semanticDiagnosticsOf(callerContext, graph.ProjectFiles()) {
		diagnostics = append(diagnostics, found...)
	}
	return diagnostics
}
