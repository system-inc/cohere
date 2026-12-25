package structure

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
)

// themeExports is what a theme file is found to export while its statements are read.
type themeExports struct {
	sets []themeSet
	// empty are the interfaces with no keys, and types the names of exported types, which count only for what the
	// rest of the file says.
	empty []themeSet
	types []string

	// lists are the file's variables with the names each gives, interfaces its interfaces, and typeNames its other
	// types and enumerations, exported or not.
	lists      map[string][]string
	interfaces map[string][]*ast.InterfaceDeclaration
	typeNames  map[string]bool
}

// add adds the set that declaredAs names, if it names one.
func (exports *themeExports) add(declaredAs string, names []string) {
	exports.sets = append(exports.sets, setsNamed(declaredAs, names)...)
}

// addInterface adds the set an interface exported as declaredAs gives, if that names one.
func (exports *themeExports) addInterface(declaredAs string, declaration *ast.InterfaceDeclaration) {
	if declaration.HeritageClauses == nil && declaration.Members != nil && len(declaration.Members.Nodes) == 0 {
		exports.empty = append(exports.empty, setsNamed(declaredAs, nil)...)
		return
	}
	exports.add(declaredAs, interfacePropertyNames(declaration))
}

// gives reports whether the file gives set's names somewhere else too, in a set that counts.
func (exports *themeExports) gives(set themeSet, counts func(other themeSet) bool) bool {
	return slices.ContainsFunc(exports.sets, func(other themeSet) bool {
		return other.component == set.component && other.suffix == set.suffix && counts(other)
	})
}

// addClause adds what each name in an `export { ButtonVariants }` or an `export type { ButtonVariantsInterface }`
// leads to in the file. A value from another file is a set that can't be read, and any other type counts as an exported
// one does.
func (exports *themeExports) addClause(declaration *ast.ExportDeclaration) {
	if declaration.ExportClause == nil || declaration.ExportClause.Kind != ast.KindNamedExports {
		return
	}
	for _, element := range declaration.ExportClause.AsNamedExports().Elements.Nodes {
		exportedAs := element.Name().Text()
		local := element.PropertyNameOrName().Text()
		names, isList := exports.lists[local]
		interfaces := exports.interfaces[local]
		isType := declaration.IsTypeOnly || element.AsExportSpecifier().IsTypeOnly ||
			declaration.ModuleSpecifier == nil && exports.typeNames[local]
		switch {
		case declaration.ModuleSpecifier == nil && (isList || len(interfaces) > 0):
			if isList {
				exports.add(exportedAs, names)
			}
			for _, held := range interfaces {
				exports.addInterface(exportedAs, held)
			}
		case isType:
			exports.types = append(exports.types, exportedAs)
		default:
			exports.add(exportedAs, nil)
		}
	}
}
