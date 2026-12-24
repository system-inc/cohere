package program

import (
	"fmt"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/program_facts"
)

// seenByHeard is whether a file of asking that the project hears of can see another's types: it reaches it by an
// import, or the other is one whose declarations every file sees, a script or a module that declares a global say, or
// is reached from one of those. No rule is stopped in a file nobody hears of, so where one is seen by none that is
// heard, it stops no rule whatever it holds.
func (graph *Graph) seenByHeard(asking []*ast.SourceFile) (func(sourceFile *ast.SourceFile) bool, error) {
	var roots []string
	for _, sourceFile := range asking {
		if !isUnheard(graph, sourceFile) {
			roots = append(roots, sourceFile.FileName().AsString())
		}
	}
	if len(roots) == 0 {
		return func(*ast.SourceFile) bool { return false }, nil
	}
	for _, sourceFile := range graph.Program.GetSourceFiles() {
		if graph.isOwn(sourceFile) && program_facts.DeclaresBeyondItsImports(sourceFile) {
			roots = append(roots, sourceFile.FileName().AsString())
		}
	}
	reach, reachError := graph.ImportReach(roots)
	if reachError != nil {
		return nil, fmt.Errorf("finding what the files the project hears of reach: %w", reachError)
	}
	return func(sourceFile *ast.SourceFile) bool { return reach[sourceFile.FileName().AsString()] }, nil
}
