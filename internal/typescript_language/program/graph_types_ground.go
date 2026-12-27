package program

import "github.com/microsoft/TypeScript/tsc/shim/ast"

// noteChecked keeps that files' types were checked, every file's when all is set.
func (graph *Graph) noteChecked(all bool, files ...*ast.SourceFile) {
	graph.checkedMutex.Lock()
	defer graph.checkedMutex.Unlock()
	graph.isAllChecked = graph.isAllChecked || all
	if graph.checkedFiles == nil {
		graph.checkedFiles = make(map[*ast.SourceFile]struct{}, len(files))
	}
	for _, sourceFile := range files {
		graph.checkedFiles[sourceFile] = struct{}{}
	}
}

// replaysAsClean reports whether the run took it from the last that sourceFile has no type error.
func (graph *Graph) replaysAsClean(sourceFile *ast.SourceFile) bool {
	if graph.typesPlan == nil {
		return false
	}
	name := sourceFile.FileName().AsString()
	_, isReplayed := graph.typesPlan.replayedFiles[name]
	return isReplayed && len(graph.typesPlan.entries[name].Diagnostics) == 0
}

// groundOf is what the walk under way finds of sourceFile's types. A walk that makes the check has made it of each file
// it wants before any rule runs.
func (graph *Graph) groundOf(sourceFile *ast.SourceFile) typesGround {
	if graph.FusedCheck != nil && graph.FusedCheck.wants(sourceFile) {
		return groundChecked
	}
	graph.checkedMutex.Lock()
	defer graph.checkedMutex.Unlock()
	if _, isChecked := graph.checkedFiles[sourceFile]; isChecked || graph.isAllChecked {
		return groundChecked
	}
	return groundUnchecked
}
