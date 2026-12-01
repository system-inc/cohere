package module

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
)

// AllDeclaredTypeNames returns every name a file declares as a type, anywhere in it.
//
// For a caller that collects rather than tests, such as one refusing to rename onto a name that is
// already taken. Whether a reference names a global type or a shadow of it is a question of scope,
// which scope.IsGlobalName answers through the checker; this walk answers only which names the file
// has taken, and a name taken in a block or a namespace is taken all the same.
//
// # An enum counts, and that was measured rather than assumed
//
// An enum declares a value and a type of the same name, so it takes a type name exactly as an
// interface does. Established with the checker rather than by reading the specification: in `enum
// Number { A } let value: Number;` the annotation resolves to a declaration in the linted file, while
// in `let value: Number;` alone it resolves into a library declaration file.
//
// A variable or function of the same name does not count, because neither declares a type.
func AllDeclaredTypeNames(sourceFile *ast.SourceFile) map[string]bool {
	declared := map[string]bool{}
	if sourceFile == nil {
		return declared
	}
	forEachDeclaredTypeName(sourceFile.AsNode(), func(name string) {
		declared[name] = true
	})
	return declared
}

// forEachDeclaredTypeName walks a file, calling back with each declared type name.
func forEachDeclaredTypeName(node *ast.Node, callback func(name string)) {
	var visit func(*ast.Node)
	visit = func(current *ast.Node) {
		if current == nil {
			return
		}

		var name *ast.Node
		switch current.Kind {
		case ast.KindInterfaceDeclaration:
			name = current.AsInterfaceDeclaration().Name()
		case ast.KindTypeAliasDeclaration:
			name = current.AsTypeAliasDeclaration().Name()
		case ast.KindClassDeclaration:
			name = current.AsClassDeclaration().Name()
		case ast.KindEnumDeclaration:
			// See the enum note on AllDeclaredTypeNames: an enum declares a type as well as a value,
			// measured with the checker rather than assumed.
			name = current.AsEnumDeclaration().Name()
		}
		if name != nil && name.Kind == ast.KindIdentifier {
			callback(name.Text())
		}

		current.ForEachChild(func(child *ast.Node) bool {
			visit(child)
			return false
		})
	}
	visit(node)
}
