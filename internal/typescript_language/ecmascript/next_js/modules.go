package next_js

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
)

// IsNextModuleSpecifier reports whether a module specifier is Next's own package: `next`, or a path into it
// (`next/navigation`, `next/server`). A package whose name only opens with `next`, `next-auth` or `nextra`, is
// another package.
func IsNextModuleSpecifier(module string) bool {
	return module == "next" || strings.HasPrefix(module, "next/")
}

// ImportsNext reports whether a source file imports Next's own package, by any of the module specifiers the parse
// collected for it.
func ImportsNext(sourceFile *ast.SourceFile) bool {
	for _, specifier := range sourceFile.Imports() {
		if IsNextModuleSpecifier(specifier.Text()) {
			return true
		}
	}
	return false
}
