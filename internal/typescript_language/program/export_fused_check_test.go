package program

import "github.com/microsoft/TypeScript/tsc/shim/ast"

// HasChecked is whether the walk has checked sourceFile, on whichever checker.
func (check *FusedCheck) HasChecked(sourceFile *ast.SourceFile) bool {
	check.mutex.Lock()
	defer check.mutex.Unlock()
	_, checked := check.checked[sourceFile]
	return checked
}
