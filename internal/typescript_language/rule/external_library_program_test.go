package rule_test

import "github.com/microsoft/TypeScript/tsc/shim/ast"

// externalLibraryProgram is metadataLibraryProgram with one file the compiler found through node_modules.
type externalLibraryProgram struct {
	metadataLibraryProgram
	external *ast.SourceFile
}

func (program externalLibraryProgram) IsSourceFileFromExternalLibrary(file *ast.SourceFile) bool {
	return file == program.external
}
