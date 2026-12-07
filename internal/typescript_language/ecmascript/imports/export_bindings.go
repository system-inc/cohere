package imports

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
)

// ExportBindings are the names in a file an expression reaching one export of one module can start with, read from
// the file's syntax so a rule matches a call by its text before it asks the checker anything. Bare are bindings that
// may be the export itself, so an expression of the name alone may reach it; Holding are bindings that may hold it, a
// namespace import, so an expression reaching into one may. They are candidates, not answers: a name can be bound
// again in a scope between, so the checker still decides each expression that starts with one.
type ExportBindings struct {
	Bare    map[string]bool
	Holding map[string]bool
}

// ExportBindingsOf reads a file's imports from module for export, by their syntax: `{ Export }` and
// `{ Export as Other }` bind it, and a namespace import of the module holds it. A default import binds the module's
// default export, never a named one, so it is never taken, and a type-only import binds no value, so it is skipped.
// The file's top-level const aliases of those follow (AddAlias), read before any walk, since a function declared above
// one can call through it.
//
// The module is compared by its specifier's text, so an import from any other module is never taken, and the export
// re-exported through a barrel is not followed. Reading one module's text is what lets a file without it cost a rule
// nothing, where asking where every binding of every file resolves costs hundreds of milliseconds on a large tree.
func ExportBindingsOf(sourceFile *ast.SourceFile, module string, export string) ExportBindings {
	bindings := ExportBindings{Bare: map[string]bool{}, Holding: map[string]bool{}}
	statements := sourceFile.Statements.Nodes
	for _, statement := range statements {
		if statement.Kind != ast.KindImportDeclaration {
			continue
		}
		declaration := statement.AsImportDeclaration()
		clause := declaration.ImportClause
		if clause == nil || ast.IsTypeOnlyImportDeclaration(clause) ||
			!ast.IsStringLiteralLike(declaration.ModuleSpecifier) || declaration.ModuleSpecifier.Text() != module {
			continue
		}
		imported := BindingsOf(statement)
		if imported.Namespace != nil {
			bindings.Holding[imported.Namespace.Name().Text()] = true
		}
		for _, specifier := range imported.Named {
			if !ast.IsTypeOnlyImportDeclaration(specifier) && specifier.PropertyNameOrName().Text() == export {
				bindings.Bare[specifier.Name().Text()] = true
			}
		}
	}
	if bindings.Empty() {
		return bindings
	}
	for _, statement := range statements {
		if statement.Kind != ast.KindVariableStatement {
			continue
		}
		for _, declaration := range statement.AsVariableStatement().DeclarationList.AsVariableDeclarationList().
			Declarations.Nodes {
			bindings.AddAlias(declaration)
		}
	}
	return bindings
}

// Empty reports whether the file binds no name that may be the export or hold it, so no expression in it can reach
// the export.
func (bindings ExportBindings) Empty() bool {
	return len(bindings.Bare) == 0 && len(bindings.Holding) == 0
}

// AddAlias takes a const whose initializer starts with a name already taken: `const Claim = Assert` may be the export
// as its initializer may, and `const Claim = Errors.Assert` may be the export or hold it. A `let` or `var` is passed
// over, since what it holds can change. It is called for the file's top-level consts by ExportBindingsOf, and a rule
// may call it for a const inside a function, as its walk reaches the declaration before the expressions after it.
func (bindings ExportBindings) AddAlias(declaration *ast.Node) {
	if declaration.Parent == nil || declaration.Parent.Kind != ast.KindVariableDeclarationList ||
		declaration.Parent.Flags&ast.NodeFlagsConst == 0 {
		return
	}
	name := declaration.Name()
	initializer := declaration.AsVariableDeclaration().Initializer
	if name == nil || name.Kind != ast.KindIdentifier || initializer == nil {
		return
	}
	start, reaches := expressionStart(initializer)
	if start == "" {
		return
	}
	switch {
	case !reaches:
		if bindings.Bare[start] {
			bindings.Bare[name.Text()] = true
		}
		if bindings.Holding[start] {
			bindings.Holding[name.Text()] = true
		}
	case bindings.Bare[start] || bindings.Holding[start]:
		bindings.Bare[name.Text()] = true
		bindings.Holding[name.Text()] = true
	}
}

// MayReach reports whether an expression starts with a name that may be the export: the name alone, or a reach into a
// name that may hold it.
func (bindings ExportBindings) MayReach(expression *ast.Node) bool {
	start, reaches := expressionStart(expression)
	if reaches {
		return bindings.Holding[start]
	}
	return bindings.Bare[start]
}

// expressionStart is the name an expression starts with, through parentheses, casts and property or element reaches,
// and whether it reaches into that name; "" when it starts with anything else.
func expressionStart(expression *ast.Node) (string, bool) {
	reaches := false
	start := ast.SkipOuterExpressions(expression, ast.OEKAll)
	for ast.IsAccessExpression(start) {
		reaches = true
		start = ast.SkipOuterExpressions(start.Expression(), ast.OEKAll)
	}
	if start.Kind != ast.KindIdentifier {
		return "", false
	}
	return start.Text(), reaches
}
