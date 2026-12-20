package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// How a rule knows a name as the machine's global rather than something the program declares: by the name it is
// spelled with first, which asks the checker nothing, then by the symbol the checker resolves it to. The capability
// rules and nexus/correctness-require-json-decode share it.

// globalNameNode is the name an expression reads a global by, the expression itself or the property read off
// `globalThis`, when it is spelled as the global's name, and nil otherwise. It asks the checker nothing.
func globalNameNode(expression *ast.Node, name string) *ast.Node {
	var nameNode *ast.Node
	switch expression.Kind {
	case ast.KindIdentifier:
		nameNode = expression
	case ast.KindPropertyAccessExpression:
		nameNode = expression.Name()
	}
	if nameNode == nil || nameNode.Kind != ast.KindIdentifier || nameNode.Text() != name {
		return nil
	}
	return nameNode
}

// globalSymbols are the global symbols a file asked about so far, by name, nil for a name no global has, so the checker
// resolves each name once for the file.
type globalSymbols struct {
	symbols map[string]*ast.Symbol
}

// newGlobalSymbols is a file's record of global symbols, empty until a name is asked about.
func newGlobalSymbols() *globalSymbols {
	return &globalSymbols{symbols: map[string]*ast.Symbol{}}
}

// isGlobal says whether a name node resolves to the global of its name, declared only in declaration files.
func (globals *globalSymbols) isGlobal(ruleContext rule.Context, nameNode *ast.Node, name string) bool {
	global := globals.symbolOf(ruleContext, name)
	return global != nil && ruleContext.TypeChecker.GetSymbolAtLocation(nameNode) == global
}

// symbolOf is the global symbol of a name, the one the name resolves to with no scope around it, declared only in
// declaration files, and nil when no such global exists.
func (globals *globalSymbols) symbolOf(ruleContext rule.Context, name string) *ast.Symbol {
	global, asked := globals.symbols[name]
	if !asked {
		global = ruleContext.TypeChecker.ResolveName(name, nil, ast.SymbolFlagsValue, false)
		if !rule.IsDeclaredOnlyInDeclarationFiles(global) {
			// A global the program's own source declares is the program's, not the machine's.
			global = nil
		}
		globals.symbols[name] = global
	}
	return global
}
