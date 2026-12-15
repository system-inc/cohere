package adamic

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
)

// sourceIndexTypesKey reports whether source, a source's apparent type, has an index signature that applies to
// property's name and whose value type property's type accepts: the source's own type already says what it holds
// under that key (no-optional-widening's "A key the source's index signature types", #wpgc9jy). The name is asked as
// the checker asks it, a symbol-named key as a symbol.
func sourceIndexTypesKey(typeChecker *checker.Checker, source *checker.Type, property *ast.Symbol) bool {
	keyType := typeChecker.GetStringLiteralType(property.Name())
	if strings.HasPrefix(property.Name(), ast.InternalSymbolNamePrefix+"@") {
		keyType = typeChecker.GetESSymbolType()
	}
	index := checker.CheckerGetApplicableIndexInfo(typeChecker, source, keyType)
	return index != nil && checker.CheckerIsTypeAssignableTo(typeChecker, index.ValueType(),
		checker.CheckerGetTypeOfSymbol(typeChecker, property))
}
