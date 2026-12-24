package program

import (
	"fmt"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
)

// seenByHeard is whether a file of asking that the project hears of can see another's types: it reaches it by an
// import, or the other is no module, which any file may use. No rule is stopped in a file nobody hears of, so where one
// is seen by none that is heard, it stops no rule whatever it holds.
func (graph *Graph) seenByHeard(asking []*ast.SourceFile) (func(sourceFile *ast.SourceFile) bool, error) {
	var heard []string
	for _, sourceFile := range asking {
		if !isUnheard(graph, sourceFile) {
			heard = append(heard, sourceFile.FileName().AsString())
		}
	}
	reach, reachError := graph.ImportReach(heard)
	if reachError != nil {
		return nil, fmt.Errorf("finding what the files the project hears of reach: %w", reachError)
	}
	return func(sourceFile *ast.SourceFile) bool {
		return reach[sourceFile.FileName().AsString()] || len(heard) > 0 && !ast.IsExternalModule(sourceFile)
	}, nil
}
