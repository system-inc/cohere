package program

import (
	"context"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/program_facts"
)

// OwnImports reads how the graph's own files reach one another.
func (graph *Graph) OwnImports() *OwnImports {
	imports := &OwnImports{Of: map[tspath.PathKey][]tspath.PathKey{}}
	for _, sourceFile := range graph.Program.GetSourceFiles() {
		if !graph.isOwn(sourceFile) {
			continue
		}
		if program_facts.DeclaresBeyondItsImports(sourceFile) {
			imports.Everywhere = append(imports.Everywhere, sourceFile.PathKey())
		}
		for _, specifier := range sourceFile.Imports() {
			resolution := graph.Program.GetResolvedModuleFromModuleSpecifier(sourceFile, specifier)
			if resolution == nil || !resolution.IsResolved() {
				continue
			}
			target := graph.Program.GetSourceFile(resolution.ResolvedFileName)
			if target != nil && graph.isOwn(target) {
				imports.Of[sourceFile.PathKey()] = append(imports.Of[sourceFile.PathKey()], target.PathKey())
			}
		}
	}
	return imports
}

// OutsideFiles is the program's own files that aren't among ProjectFiles: ones a project file imports that the tsconfig
// doesn't name, or that another tsconfig holds. The type check reports on those of them that are ImportedFiles, and a
// check that replays the types section asks no other.
func (graph *Graph) OutsideFiles() []*ast.SourceFile {
	inProject := map[*ast.SourceFile]bool{}
	for _, sourceFile := range graph.ProjectFiles() {
		inProject[sourceFile] = true
	}
	var outside []*ast.SourceFile
	for _, sourceFile := range graph.Program.GetSourceFiles() {
		if !inProject[sourceFile] && graph.isOwn(sourceFile) {
			outside = append(outside, sourceFile)
		}
	}
	return outside
}

// isOwn is whether sourceFile is neither an installed library's nor a bundled lib. The compiler counts a package linked
// into node_modules among the installed, and a workspace links its own there, whose files are the repository's.
func (graph *Graph) isOwn(sourceFile *ast.SourceFile) bool {
	isInstalled := graph.Program.IsSourceFileFromExternalLibrary(sourceFile) && graph.isInNodeModules(sourceFile)
	return !isInstalled && !graph.Program.IsLibFile(sourceFile)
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
