package program

import (
	"context"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/program_facts"
)

// OwnImports is how the types of a program's own files reach one another. A library's file and a bundled lib are left
// out on both sides, as is an import that resolves to nothing. It holds paths alone, so it outlives the program.
type OwnImports struct {
	// Of is what each file imports, a type's import and a re-export among them, in the order it names them.
	Of map[tspath.PathKey][]tspath.PathKey
	// Everywhere is the files that can change another's types without being imported
	// (program_facts.ReachesBeyondItsImports), as one that declares a global can.
	Everywhere []tspath.PathKey
}

// OwnImports reads how the graph's own files reach one another.
func (graph *Graph) OwnImports() *OwnImports {
	isOwn := func(sourceFile *ast.SourceFile) bool {
		return !graph.Program.IsSourceFileFromExternalLibrary(sourceFile) && !graph.Program.IsLibFile(sourceFile)
	}
	imports := &OwnImports{Of: map[tspath.PathKey][]tspath.PathKey{}}
	for _, sourceFile := range graph.Program.GetSourceFiles() {
		if !isOwn(sourceFile) {
			continue
		}
		if program_facts.ReachesBeyondItsImports(sourceFile) {
			imports.Everywhere = append(imports.Everywhere, sourceFile.PathKey())
		}
		for _, specifier := range sourceFile.Imports() {
			resolution := graph.Program.GetResolvedModuleFromModuleSpecifier(sourceFile, specifier)
			if resolution == nil || !resolution.IsResolved() {
				continue
			}
			if target := graph.Program.GetSourceFile(resolution.ResolvedFileName); target != nil && isOwn(target) {
				imports.Of[sourceFile.PathKey()] = append(imports.Of[sourceFile.PathKey()], target.PathKey())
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
