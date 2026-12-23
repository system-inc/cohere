package guard_overlay

import "github.com/microsoft/TypeScript/tsc/shim/ast"

// genericReader reads a file's text through a method of a generic type, which is another function at each type it is used
// at. No rule here calls it until a probe's overlay does.
type genericReader[Word any] struct {
	word Word
}

func (reader genericReader[Word]) isEmpty(sourceFile *ast.SourceFile) bool {
	return sourceFile.Text() == ""
}

// emptinessReader is an interface genericReader answers, so a call through it names no body.
type emptinessReader interface {
	isEmpty(sourceFile *ast.SourceFile) bool
}
