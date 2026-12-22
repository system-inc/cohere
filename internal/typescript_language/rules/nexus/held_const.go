package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/reference"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// heldConst is a const of the judged file that holds one value under a plain name, so a rule can follow the value from
// where it was made to where it is read.
type heldConst struct {
	name        *ast.Node
	symbol      *ast.Symbol
	declaration *ast.Node
	// initializer is what the const holds, through any parentheses.
	initializer *ast.Node
	// statement is the statement that declares it.
	statement *ast.Node
}

// heldConstNamed is the const an identifier reads, and nil for any other binding: a `let`, a parameter, a destructured
// name, an import, or one a loop declares.
func heldConstNamed(ruleContext rule.Context, identifier *ast.Node) *heldConst {
	if identifier.Kind != ast.KindIdentifier {
		return nil
	}
	symbol := reference.ReadSymbol(ruleContext.TypeChecker, identifier)
	if symbol == nil || symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		return nil
	}
	declaration := symbol.ValueDeclaration()
	if declaration == nil || ast.GetSourceFileOfNode(declaration) != ruleContext.SourceFile {
		return nil
	}
	return heldConstDeclaredBy(symbol, declaration)
}

// heldConstDeclaredBy is the const a variable declaration declares, and nil where it declares no such const.
func heldConstDeclaredBy(symbol *ast.Symbol, declaration *ast.Node) *heldConst {
	if symbol == nil || declaration.Kind != ast.KindVariableDeclaration || declaration.Initializer() == nil ||
		declaration.Name().Kind != ast.KindIdentifier || declaration.Parent == nil ||
		declaration.Parent.Flags&ast.NodeFlagsBlockScoped != ast.NodeFlagsConst ||
		declaration.Parent.Parent == nil || declaration.Parent.Parent.Kind != ast.KindVariableStatement {
		return nil
	}
	return &heldConst{
		name:        declaration.Name(),
		symbol:      symbol,
		declaration: declaration,
		initializer: ast.SkipParentheses(declaration.Initializer()),
		statement:   declaration.Parent.Parent,
	}
}

// uses are the identifiers that name the const anywhere in the file but its declaration, in source order. An exported
// const is used in files this can't see, which the caller asks after (isExported).
func (held *heldConst) uses(ruleContext rule.Context) []*ast.Node {
	var uses []*ast.Node
	for _, identifier := range reference.IdentifiersNamed(ruleContext, held.name.Text()) {
		if identifier != held.name && reference.ReadSymbol(ruleContext.TypeChecker, identifier) == held.symbol {
			uses = append(uses, identifier)
		}
	}
	return uses
}

// isExported says whether the const's own statement exports it.
func (held *heldConst) isExported() bool {
	return ast.HasSyntacticModifier(held.statement, ast.ModifierFlagsExport)
}

// isDeclaredAlone says whether the const is all its statement declares.
func (held *heldConst) isDeclaredAlone() bool {
	return len(held.declaration.Parent.AsVariableDeclarationList().Declarations.Nodes) == 1
}

// statementAfter is the statement that follows one in its block, file or case, and nil where none does.
func statementAfter(statement *ast.Node) *ast.Node {
	if statement.Parent == nil || !statement.Parent.CanHaveStatements() {
		return nil
	}
	statements := statement.Parent.Statements()
	for index, each := range statements {
		if each == statement && index+1 < len(statements) {
			return statements[index+1]
		}
	}
	return nil
}
