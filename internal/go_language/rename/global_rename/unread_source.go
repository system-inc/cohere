package global_rename

import (
	"go/ast"
	"strconv"
)

// unreadSource is a Go file under the root that the load does not hold, before it is known whether it can reach what
// the load does.
type unreadSource struct {
	filename string
	relative string
	file     *ast.File
	// imports holds each path it imports, and dotImports those it imports by a dot.
	imports    map[string]bool
	dotImports map[string]bool
	// isIgnored is whether it is in the folder of a package the load holds.
	isIgnored bool
	// isBroken is whether it does not parse.
	isBroken bool
}

// importsOf is each path file imports, and those it imports by a dot.
func importsOf(file *ast.File) (map[string]bool, map[string]bool) {
	imports, dotImports := map[string]bool{}, map[string]bool{}
	for _, spec := range file.Imports {
		if path, unquoteError := strconv.Unquote(spec.Path.Value); unquoteError == nil {
			imports[path] = true
			dotImports[path] = dotImports[path] || spec.Name != nil && spec.Name.Name == "."
		}
	}
	return imports, dotImports
}
