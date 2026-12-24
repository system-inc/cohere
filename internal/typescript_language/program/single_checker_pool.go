package program

import (
	"context"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/microsoft/TypeScript/tsc/shim/compiler"
)

// singleCheckerPool is a program's one checker, for every file. It is handed out with no lock, since one worker walks
// such a program and nothing else asks it anything (Graph.Workers).
type singleCheckerPool struct {
	program *compiler.Program
	once    sync.Once
	checker *checker.Checker
}

func (pool *singleCheckerPool) GetChecker(context.Context, *ast.SourceFile) (*checker.Checker, func()) {
	pool.once.Do(func() { pool.checker, _ = checker.NewChecker(pool.program, nil) })
	return pool.checker, func() {
		// Nothing to release: it was handed out with no lock.
	}
}
