package core

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/reference"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// globalScopeInterfaces are the interfaces TypeScript's libraries describe the global object with: a page's in
// `lib.dom.d.ts` and a worker's in `lib.webworker.d.ts`. Every settable global of either library is a member of
// its interface.
var globalScopeInterfaces = []string{"Window", "DedicatedWorkerGlobalScope"}

// writesToReadonlyGlobal reports whether identifier writes to a global the program may not set. The no-global-assign
// and no-implicit-globals rules both ask it, so they agree on which globals those are.
//
// A global is a name whose first declaration is in a declaration file. A local of the same name is declared in
// source, whatever its kind, and is not one.
//
// A shorthand property in a destructuring target, `({Object} = {})`, resolves to the property, which source
// declares, so its value's own symbol is asked instead.
func writesToReadonlyGlobal(ruleContext rule.Context, identifier *ast.Node) bool {
	typeChecker := ruleContext.TypeChecker
	if typeChecker == nil || !reference.WritesToBinding(identifier) {
		return false
	}
	var symbol *ast.Symbol
	if identifier.Parent != nil && identifier.Parent.Kind == ast.KindShorthandPropertyAssignment {
		symbol = typeChecker.GetShorthandAssignmentValueSymbol(identifier.Parent)
	} else {
		symbol = typeChecker.GetSymbolAtLocation(identifier)
	}
	return rule.IsFirstDeclaredInDeclarationFile(symbol) && !isSettableGlobal(typeChecker, symbol)
}

// isSettableGlobal reports whether the program's own types say a global may be set, as a page sets `onload`.
//
// The libraries declare nearly every global with `var`, which says nothing. The global object's interface does:
// it marks `window` and `document` readonly, and leaves `onload` open. So a global is settable where that
// interface has a property of its name that is not readonly, or an accessor with a setter, as `location` has. A
// method is not one, and neither is a name the interface lacks, as it lacks every constructor.
//
// The global's own declaration is asked first, since a `const`, a function, a class or an enum cannot be set
// whatever the interface says. The DOM library declares `name` as `const name: void` for this, to catch a local
// whose declaration was forgotten.
//
// Against ESLint's table of a browser's globals (`globals` 16.5.0) this differs on two names of the 919 the
// library declares. ESLint calls `opener` and `status` read-only, and a page does set both: `opener = null` cuts
// a page off from the one that opened it. It differs on none of a worker's.
func isSettableGlobal(typeChecker *checker.Checker, global *ast.Symbol) bool {
	const unsettable = ast.SymbolFlagsFunction | ast.SymbolFlagsClass | ast.SymbolFlagsEnum
	if typeChecker.IsReadonlySymbol(global) || global.Flags()&unsettable != 0 {
		return false
	}
	for _, name := range globalScopeInterfaces {
		scope := typeChecker.GetGlobalSymbol(name, ast.SymbolFlagsInterface, nil)
		if scope == nil {
			continue
		}
		member := typeChecker.GetPropertyOfType(typeChecker.GetDeclaredTypeOfSymbol(scope), global.Name())
		if member != nil && member.Flags()&(ast.SymbolFlagsProperty|ast.SymbolFlagsAccessor) != 0 &&
			!typeChecker.IsReadonlySymbol(member) {
			return true
		}
	}
	return false
}
