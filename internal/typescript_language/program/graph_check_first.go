package program

import (
	"context"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
)

// CheckFirst checks sourceFile on typeChecker, which the caller holds, before it asks rules about the file outside a
// walk, as a walk does (checkedFirst).
func (graph *Graph) CheckFirst(
	callerContext context.Context,
	typeChecker *checker.Checker,
	sourceFile *ast.SourceFile,
) {
	newCheckedFirst(callerContext, graph).before(typeChecker, sourceFile)
}
