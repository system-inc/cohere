package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/imports"
)

// consistencyRequireAssertReasonNames are the names in a file a receiver of Nexus's Assert can start with, read so a
// call is matched by its text before any checker question: bare are bindings that may be Assert itself, so a receiver
// of the name alone is asked, and holding are bindings that may hold it, a namespace import, so a receiver reaching
// into one is asked. The checker still decides each receiver that starts with one.
type consistencyRequireAssertReasonNames struct {
	bare    map[string]bool
	holding map[string]bool
}

// consistencyRequireAssertReasonNamesOf reads a file's imports from Assert's own module, by their syntax, as
// rule.ExportNameIn's first step reads them: `{ Assert }` and `{ Assert as Check }` are Assert, and a namespace
// import of the module holds it. The module has no default export, so a default import of it holds nothing. A
// type-only import binds no value, so it is skipped. Its top-level const aliases of those follow.
//
// An import from any other module is never taken, so Assert re-exported through a barrel is not followed. Asking
// every binding of every file where it resolves cost about 430 ms of rule CPU on ahra, which imports Assert from its
// own module in every file, and the house keeps no barrels.
func consistencyRequireAssertReasonNamesOf(sourceFile *ast.SourceFile) consistencyRequireAssertReasonNames {
	names := consistencyRequireAssertReasonNames{bare: map[string]bool{}, holding: map[string]bool{}}
	statements := sourceFile.Statements.Nodes
	for _, statement := range statements {
		if statement.Kind != ast.KindImportDeclaration {
			continue
		}
		declaration := statement.AsImportDeclaration()
		clause := declaration.ImportClause
		if clause == nil || ast.IsTypeOnlyImportDeclaration(clause) ||
			!ast.IsStringLiteralLike(declaration.ModuleSpecifier) ||
			declaration.ModuleSpecifier.Text() != consistencyRequireAssertReasonModule {
			continue
		}
		bindings := imports.BindingsOf(statement)
		if bindings.Namespace != nil {
			names.holding[bindings.Namespace.Name().Text()] = true
		}
		for _, specifier := range bindings.Named {
			if !ast.IsTypeOnlyImportDeclaration(specifier) && specifier.PropertyNameOrName().Text() == "Assert" {
				names.bare[specifier.Name().Text()] = true
			}
		}
	}
	if len(names.bare) == 0 && len(names.holding) == 0 {
		return names
	}
	// The top-level aliases are read before the walk, since a function declared above one can call through it.
	for _, statement := range statements {
		if statement.Kind == ast.KindVariableStatement {
			for _, declaration := range statement.AsVariableStatement().DeclarationList.AsVariableDeclarationList().
				Declarations.Nodes {
				names.addAlias(declaration)
			}
		}
	}
	return names
}

// addAlias takes a const whose initializer starts with a name already taken: `const Claim = Assert` may be Assert
// as its initializer may, and `const Claim = Errors.Assert` may be Assert or hold it.
func (names consistencyRequireAssertReasonNames) addAlias(declaration *ast.Node) {
	if declaration.Parent == nil || declaration.Parent.Kind != ast.KindVariableDeclarationList ||
		declaration.Parent.Flags&ast.NodeFlagsConst == 0 {
		return
	}
	name := declaration.Name()
	initializer := declaration.AsVariableDeclaration().Initializer
	if name == nil || name.Kind != ast.KindIdentifier || initializer == nil {
		return
	}
	start, reaches := consistencyRequireAssertReasonStart(initializer)
	if start == "" {
		return
	}
	switch {
	case !reaches:
		if names.bare[start] {
			names.bare[name.Text()] = true
		}
		if names.holding[start] {
			names.holding[name.Text()] = true
		}
	case names.bare[start] || names.holding[start]:
		names.bare[name.Text()] = true
		names.holding[name.Text()] = true
	}
}

// mayBeAssert reports whether a receiver starts with a name that may be Assert: the name alone, or a reach into a
// name that may hold it.
func (names consistencyRequireAssertReasonNames) mayBeAssert(receiver *ast.Node) bool {
	start, reaches := consistencyRequireAssertReasonStart(receiver)
	if reaches {
		return names.holding[start]
	}
	return names.bare[start]
}

// consistencyRequireAssertReasonStart is the name an expression starts with, through parentheses, casts and
// property or element reaches, and whether it reaches into that name; "" when it starts with anything else.
func consistencyRequireAssertReasonStart(expression *ast.Node) (string, bool) {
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
