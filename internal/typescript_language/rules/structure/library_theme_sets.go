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

// themeSetsOf is every set of names a theme file exports, in the order the file declares them.
//
// The library keeps a set as a list, `export const ButtonVariants = ['Ghost', 'Outline'] as const`. An older library
// keeps it as an interface's keys, `ButtonVariantsInterface`, and both are read. A file may hold one set twice.
func themeSetsOf(sourceFile *ast.SourceFile) []themeSet {
	var sets []themeSet
	said := map[string]bool{}
	add := func(declaredAs string, names []string) {
		for _, suffix := range themePropertySuffixes {
			if component, matched := componentOfThemeSet(declaredAs, suffix); matched {
				sets = append(sets, themeSet{declaredAs, component, suffix, names})
				said[component+suffix] = true
			}
		}
	}

	// lists are the file's variables with the names each gives, and declared its types, both for `export { }`.
	lists := map[string][]string{}
	declared := map[string]bool{}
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
				lists[name] = nil
				if isConst {
					lists[name] = constListValues(declaration.Initializer())
				}
				if isExported {
					add(name, lists[name])
				}
			}
		case ast.KindInterfaceDeclaration:
			// Exported only: an interface the file keeps to itself is not the library's published surface.
			if name := statement.Name(); module.IsExportedByName(statement.Modifiers()) {
				add(name.Text(), interfacePropertyNames(statement.AsInterfaceDeclaration()))
			}
			declared[statement.Name().Text()] = true
		case ast.KindEnumDeclaration:
			if module.IsExportedByName(statement.Modifiers()) {
				add(statement.Name().Text(), nil)
			}
			declared[statement.Name().Text()] = true
		case ast.KindTypeAliasDeclaration:
			declared[statement.Name().Text()] = true
		}
	}

	for _, statement := range sourceFile.Statements.Nodes {
		switch statement.Kind {
		case ast.KindExportDeclaration:
			addExportedLists(statement.AsExportDeclaration(), lists, declared, add)
		case ast.KindTypeAliasDeclaration:
			// A type beside a list is usually the list's own type, `(typeof ButtonVariants)[number]`, so it counts
			// only where nothing else in the file says the set.
			if !module.IsExportedByName(statement.Modifiers()) {
				continue
			}
			for _, suffix := range themePropertySuffixes {
				component, matched := componentOfThemeSet(statement.Name().Text(), suffix)
				if matched && !said[component+suffix] {
					add(statement.Name().Text(), nil)
				}
			}
		}
	}
	return sets
}

// addExportedLists adds each value an `export { ButtonVariants }` names: the file's own list where lists holds it, and
// a set that can't be read where the value comes from another file. A type, or a name the file declares as something
// other than a variable, adds nothing of its own.
func addExportedLists(
	declaration *ast.ExportDeclaration,
	lists map[string][]string,
	declared map[string]bool,
	add func(declaredAs string, names []string),
) {
	if declaration.IsTypeOnly || declaration.ExportClause == nil ||
		declaration.ExportClause.Kind != ast.KindNamedExports {
		return
	}
	for _, element := range declaration.ExportClause.AsNamedExports().Elements.Nodes {
		specifier := element.AsExportSpecifier()
		if specifier.IsTypeOnly {
			continue
		}
		local := element.PropertyNameOrName().Text()
		names, isList := lists[local]
		if declaration.ModuleSpecifier != nil {
			names = nil
		} else if !isList && declared[local] {
			continue
		}
		add(element.Name().Text(), names)
	}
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
