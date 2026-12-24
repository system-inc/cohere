package program

import (
	"context"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
)

// BeforeUnheardChecks has before called ahead of each check a walk of graph makes of a file whose type errors the
// project asks not to hear. The graph's own check, if it has one, is given first.
func BeforeUnheardChecks(graph *Graph, before func(sourceFile *ast.SourceFile)) {
	unheardFilesOf(graph).check = func(
		callerContext context.Context,
		typeChecker *checker.Checker,
		sourceFile *ast.SourceFile,
	) {
		before(sourceFile)
		graph.unheard.workOut(callerContext, typeChecker, sourceFile)
	}
}
