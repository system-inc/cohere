package adamic

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
)

/*
 * packageNames says which bare names of one file may read a value an installed package declares, by a name's text
 * alone, so packageHandover asks the checker only for those. The checker looks a bare name up through every scope
 * around it and keeps no answer, and a file writes its own names far more often than a package's.
 *
 * Outside a namespace a bare name is declared in its file, imported by it or global. So a text may be a package's value
 * only where the file imports a package's value under it, through any file that exports it again, or where a package
 * declares a global of that name. Every name of such a text is still looked up where it stands, since a scope may
 * declare it again.
 *
 * A name in a namespace or an ambient module may be an export of another file's part of it, and a JavaScript file binds
 * names in ways of its own (`require`), so a file that holds one, or is one, may read a package's value by any name.
 */
type packageNames struct {
	handover *packageHandover
	isAnyOne bool
	// imports is the name of each import binding, by its text.
	imports map[string]*ast.Node
	// answers is each text asked about so far.
	answers map[string]bool
}

// newPackageNames is sourceFile's, with nothing asked yet.
func newPackageNames(handover *packageHandover, sourceFile *ast.SourceFile) *packageNames {
	names := &packageNames{
		handover: handover,
		isAnyOne: ast.IsSourceFileJS(sourceFile),
		imports:  map[string]*ast.Node{},
		answers:  map[string]bool{},
	}
	for _, statement := range sourceFile.Statements.Nodes {
		switch statement.Kind {
		case ast.KindModuleDeclaration:
			names.isAnyOne = true
		case ast.KindImportEqualsDeclaration:
			names.addImport(statement.Name())
		case ast.KindImportDeclaration:
			names.addImports(statement.AsImportDeclaration().ImportClause)
		}
	}
	return names
}

// addImports adds each name an import declaration's clause binds, none where it has no clause.
func (names *packageNames) addImports(clause *ast.Node) {
	if clause == nil {
		return
	}
	names.addImport(clause.Name())
	bindings := clause.AsImportClause().NamedBindings
	if bindings == nil {
		return
	}
	if bindings.Kind == ast.KindNamespaceImport {
		names.addImport(bindings.Name())
		return
	}
	for _, specifier := range bindings.AsNamedImports().Elements.Nodes {
		names.addImport(specifier.Name())
	}
}

func (names *packageNames) addImport(name *ast.Node) {
	if name != nil {
		names.imports[name.Text()] = name
	}
}

// mayRead is whether a bare name of this text may read a value a package declares.
func (names *packageNames) mayRead(text string) bool {
	if names.isAnyOne {
		return true
	}
	answer, asked := names.answers[text]
	if !asked {
		typeChecker := names.handover.names.typeChecker
		if name, imported := names.imports[text]; imported {
			answer = names.isPackageValue(typeChecker.GetSymbolAtLocation(name))
		}
		answer = answer || names.isPackageValue(checker.GlobalsOfChecker(typeChecker).Get(text))
		names.answers[text] = answer
	}
	return answer
}

// isPackageValue is whether symbol, or what it is an alias of, is a value a package declares.
func (names *packageNames) isPackageValue(symbol *ast.Symbol) bool {
	value := names.handover.aliased(symbol)
	return isReadValue(value) && slices.ContainsFunc(value.Declarations(), func(declaration *ast.Node) bool {
		_, installed := names.handover.packageOf(declaration)
		return installed
	})
}
