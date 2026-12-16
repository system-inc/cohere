package type_checking

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
)

// SymbolWrittenUnder reports whether anything under node writes symbol's binding: an assignment of any kind to a name
// that resolves to it, a destructuring one among them, an increment, or a loop binding it.
//
// A shorthand property's name in a destructuring write, `({ isLiteral } = other)` or with a default,
// `({ isLiteral = fallback } = other)`, is the property's to the checker,
// so GetSymbolAtLocation names the property and never the binding it writes. There the written binding is read as the
// shorthand's value symbol. Every rule asking whether a binding is written asks here, so the shorthand case can't be
// missed by one copy and not another.
func SymbolWrittenUnder(typeChecker *checker.Checker, node *ast.Node, symbol *ast.Symbol) bool {
	if symbol == nil {
		return false
	}
	written := false
	var visit ast.Visitor
	visit = func(current *ast.Node) bool {
		if written {
			return true
		}
		if current.Kind == ast.KindIdentifier && ast.IsAssignmentTarget(current) {
			named := typeChecker.GetSymbolAtLocation(current)
			if parent := current.Parent; parent != nil && parent.Kind == ast.KindShorthandPropertyAssignment {
				named = typeChecker.GetShorthandAssignmentValueSymbol(parent)
			}
			if named == symbol {
				written = true
				return true
			}
		}
		return current.ForEachChild(visit)
	}
	node.ForEachChild(visit)
	return written
}
