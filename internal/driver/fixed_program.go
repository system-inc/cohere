package driver

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// fixedProgram is the program a round of fixes works over, with the files of it in scope and the guard of its fixes.
type fixedProgram struct {
	graph *program.Graph
	files []*ast.SourceFile
	guard *typeGuard
	// justWritten is the files of the scope the round before wrote, for a round that walks only those. Nil for one
	// that walks the whole scope.
	justWritten []*ast.SourceFile
}

// toWalk is the files this round's rules are asked about.
func (over fixedProgram) toWalk() []*ast.SourceFile {
	if over.justWritten != nil {
		return over.justWritten
	}
	return over.files
}
