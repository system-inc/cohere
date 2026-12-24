package structure

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/module"
)

// themeSet is what one theme file says of one component's names for one property: Button's variants, say.
type themeSet struct {
	// declaredAs is the exported name that says it, `ButtonVariants` or `ButtonVariantsInterface`.
	declaredAs string
	component  string
	suffix     string
	// names are the values in the order they're written, and none when they can't all be read from the text. Half
	// of a set is never kept, since a value the other half holds would be reported.
	names []string
}

// themeSetsOf is every set of names a theme file exports.
//
// The library keeps a set as a list, `export const ButtonVariants = ['Ghost', 'Outline'] as const`. An older library
// keeps it as an interface's keys, `ButtonVariantsInterface`, and both are read, exported where they're declared or in
// a clause of their own. A file may hold one set twice.
//
// An interface with no keys beside names the file does give is one a project adds its own to. It adds none here and
// takes none away. Alone it's a set with nothing to read.
func themeSetsOf(sourceFile *ast.SourceFile) []themeSet {
	exports := themeExports{
		lists:      map[string][]string{},
		interfaces: map[string][]*ast.InterfaceDeclaration{},
		typeNames:  map[string]bool{},
	}
	for _, statement := range sourceFile.Statements.Nodes {
		switch statement.Kind {
		case ast.KindVariableStatement:
			isExported := module.IsExportedByName(statement.Modifiers())
			declarationList := statement.AsVariableStatement().DeclarationList
			isConst := declarationList.Flags&ast.NodeFlagsConst != 0
			for _, declaration := range declarationList.AsVariableDeclarationList().Declarations.Nodes {
				if declaration.Name().Kind != ast.KindIdentifier {
					continue
				}
				name := declaration.Name().Text()
				exports.lists[name] = nil
				if isConst {
					exports.lists[name] = constListValues(declaration.Initializer())
				}
				if isExported {
					exports.add(name, exports.lists[name])
				}
			}
		case ast.KindInterfaceDeclaration:
			// Exported only: an interface the file keeps to itself is not the library's published surface.
			name, declaration := statement.Name().Text(), statement.AsInterfaceDeclaration()
			if module.IsExportedByName(statement.Modifiers()) {
				exports.addInterface(name, declaration)
			}
			exports.interfaces[name] = append(exports.interfaces[name], declaration)
		case ast.KindEnumDeclaration:
			if module.IsExportedByName(statement.Modifiers()) {
				exports.add(statement.Name().Text(), nil)
			}
			exports.typeNames[statement.Name().Text()] = true
		case ast.KindTypeAliasDeclaration:
			exports.typeNames[statement.Name().Text()] = true
			if module.IsExportedByName(statement.Modifiers()) {
				exports.types = append(exports.types, statement.Name().Text())
			}
		}
	}
	for _, statement := range sourceFile.Statements.Nodes {
		if statement.Kind == ast.KindExportDeclaration {
			exports.addClause(statement.AsExportDeclaration())
		}
	}

	for _, set := range exports.empty {
		if !exports.gives(set, func(other themeSet) bool { return len(other.names) > 0 }) {
			exports.sets = append(exports.sets, set)
		}
	}
	// A type beside a list is usually the list's own type, `(typeof ButtonVariants)[number]`, so it counts only where
	// nothing else in the file says the set.
	for _, declaredAs := range exports.types {
		for _, set := range setsNamed(declaredAs, nil) {
			if !exports.gives(set, func(themeSet) bool { return true }) {
				exports.sets = append(exports.sets, set)
			}
		}
	}
	return exports.sets
}

// setsNamed is the set the export declaredAs names, with names, and none for any other export.
func setsNamed(declaredAs string, names []string) []themeSet {
	for _, suffix := range themePropertySuffixes {
		if component, isNamed := componentOfThemeSet(declaredAs, suffix); isNamed {
			return []themeSet{{declaredAs, component, suffix, names}}
		}
	}
	return nil
}

// constListValues is the strings a list asserted `as const` holds, through parentheses and `satisfies`, and none when
// any entry is something other than a written string. Without `as const` the list's names aren't its type, so nothing
// holds a component's property to them.
func constListValues(initializer *ast.Node) []string {
	isAssertedConst := false
	for current := initializer; current != nil; current = current.Expression() {
		switch {
		case current.Kind == ast.KindParenthesizedExpression, ast.IsSatisfiesExpression(current):
		case ast.IsConstAssertion(current):
			isAssertedConst = true
		case current.Kind == ast.KindArrayLiteralExpression && isAssertedConst:
			var values []string
			for _, element := range current.AsArrayLiteralExpression().Elements.Nodes {
				if !ast.IsStringLiteralLike(element) {
					return nil
				}
				values = append(values, element.Text())
			}
			return values
		default:
			return nil
		}
	}
	return nil
}

// interfacePropertyNames is an interface's property names, in declaration order, and none when it takes names from
// another interface or holds a member whose name isn't written out.
func interfacePropertyNames(declaration *ast.InterfaceDeclaration) []string {
	if declaration.HeritageClauses != nil || declaration.Members == nil {
		return nil
	}
	var names []string
	for _, member := range declaration.Members.Nodes {
		if member.Kind != ast.KindPropertySignature {
			return nil
		}
		name := member.Name()
		if name == nil || name.Kind != ast.KindIdentifier && name.Kind != ast.KindStringLiteral {
			return nil
		}
		names = append(names, name.Text())
	}
	return names
}
