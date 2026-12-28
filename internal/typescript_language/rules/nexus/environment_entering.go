package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
)

// environmentEntering tells which of a program's imports enter a Worker's environment.
type environmentEntering struct {
	program rule.Program
	// enterPaths are where the program's `paths` map the Enter module's name.
	enterPaths []string
	// verbatim is the program's `verbatimModuleSyntax`, under which fewer imports are erased.
	verbatim bool
}

// environmentEnteringOf is program's.
func environmentEnteringOf(program rule.Program) environmentEntering {
	return environmentEntering{
		program: program,
		enterPaths: mapped_module.Paths(program.Options(), program.GetCurrentDirectory(),
			enterCloudflareWorkerEnvironmentModule),
		verbatim: program.Options().VerbatimModuleSyntax.IsTrue(),
	}
}

// enters says whether statement, one of file's, is a side-effect import that enters: of the Enter module, or of a
// module that itself enters first.
func (entering environmentEntering) enters(file *ast.SourceFile, statement *ast.Node) bool {
	loaded := entering.loadedBare(file, statement)
	return loaded != nil && (entering.isEnterModule(loaded) || entering.entersFirst(loaded))
}

// entersFirst says whether the first statement of file that loads a module is a side-effect import of the Enter module
// itself.
func (entering environmentEntering) entersFirst(file *ast.SourceFile) bool {
	first := entering.firstModuleLoad(file)
	if first == nil {
		return false
	}
	loaded := entering.loadedBare(file, first)
	return loaded != nil && entering.isEnterModule(loaded)
}

// isEnterModule says whether file is one the Enter module's name maps to.
func (entering environmentEntering) isEnterModule(file *ast.SourceFile) bool {
	return mapped_module.IsFile(entering.enterPaths, entering.program.UseCaseSensitiveFileNames(),
		file.FileName().AsString())
}

// loadedBare is the program's file a side-effect import loads, `import './x'`, and nil for any other statement or one
// that resolves to no file of the program.
func (entering environmentEntering) loadedBare(file *ast.SourceFile, statement *ast.Node) *ast.SourceFile {
	if !noLoadTimeWorkIsBareImport(statement) {
		return nil
	}
	resolved := entering.program.ResolveModule(file, statement.AsImportDeclaration().ModuleSpecifier)
	if !resolved.IsResolved() {
		return nil
	}
	return entering.program.GetSourceFileForResolvedModule(resolved.ResolvedFileName)
}

// moduleToImport is the name a main is told to import: Base's preload where the program has one that enters first, and
// the Enter module otherwise.
func (entering environmentEntering) moduleToImport() string {
	for _, module := range workerPreloadModules {
		preloads := mapped_module.Files(entering.program, mapped_module.Paths(entering.program.Options(),
			entering.program.GetCurrentDirectory(), module))
		if len(preloads) > 0 && entering.entersFirst(preloads[0]) {
			return module
		}
	}
	return enterCloudflareWorkerEnvironmentModule
}

// firstModuleLoad is the file's first top-level statement that loads a module, in the order a module's requests are
// evaluated: an import declaration, a re-export from a module, or an `import x = require(...)`, each but one the
// compiler erases (noLoadTimeWorkErases). Nil for a file that loads none.
func (entering environmentEntering) firstModuleLoad(sourceFile *ast.SourceFile) *ast.Node {
	for _, statement := range sourceFile.Statements.Nodes {
		switch statement.Kind {
		case ast.KindImportDeclaration:
			if !noLoadTimeWorkErases(statement, entering.verbatim) {
				return statement
			}
		case ast.KindExportDeclaration:
			if statement.AsExportDeclaration().ModuleSpecifier != nil &&
				!noLoadTimeWorkErases(statement, entering.verbatim) {
				return statement
			}
		case ast.KindImportEqualsDeclaration:
			if statement.AsImportEqualsDeclaration().ModuleReference.Kind == ast.KindExternalModuleReference &&
				!statement.IsTypeOnly() {
				return statement
			}
		}
	}
	return nil
}
