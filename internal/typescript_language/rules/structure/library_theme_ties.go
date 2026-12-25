package structure

import (
	"maps"
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// themeTiesOf is which of the library's components take the names of which theme, by the file that declares each and
// its name there, and whether the library declares any component under a theme's name at all. givenBy are the theme
// files that name each component.
//
// A component is `ButtonTheme`'s when it's declared at the top of a file under the name `Button`, and that file
// imports a theme file its names are in. It takes both. The folder can't say it, since a theme may sit in a folder of
// its own below its component's; the name can't alone, since a component may share a theme's name and take none of its
// values; and the import can't alone, since a `CopyButton` built on `Button` imports `ButtonTheme` too.
//
// An alias (componentAliases) goes by its own theme where it has one. Else its file has to import the other
// component's theme, or the file of that component itself.
//
// A component that reaches its theme only through a barrel isn't tied, and nor is one under a second name, `const
// SmallButton = Button`, so neither is judged.
func themeTiesOf(
	program rule.Program,
	libraryFiles []*ast.SourceFile,
	givenBy map[string]map[string]bool,
) (ties map[string]map[string]string, declaresThemed bool) {
	ties = map[string]map[string]string{}
	tie := func(fileName string, declaredAs string, component string) {
		if ties[fileName] == nil {
			ties[fileName] = map[string]string{}
		}
		ties[fileName][declaredAs] = component
	}

	// aliased are the aliases still to be tied, once every component's own file is known.
	type aliasedComponent struct {
		fileName   string
		declaredAs string
		imported   map[string]bool
	}
	var aliased []aliasedComponent
	homes := map[string]map[string]bool{}
	for _, sourceFile := range libraryFiles {
		// Read once for the file, and only where it declares a component that could be tied.
		var imported map[string]bool
		fileName := sourceFile.FileName().AsString()
		for _, declaredAs := range topLevelValueNames(sourceFile) {
			isThemed := givenBy[declaredAs] != nil
			if !isThemed && givenBy[componentAliases[declaredAs]] == nil {
				continue
			}
			if imported == nil {
				imported = filesImportedBy(program, sourceFile)
			}
			if !isThemed {
				aliased = append(aliased, aliasedComponent{fileName, declaredAs, imported})
				continue
			}
			declaresThemed = true
			if importsAnyOf(imported, givenBy[declaredAs]) {
				tie(fileName, declaredAs, declaredAs)
				if homes[declaredAs] == nil {
					homes[declaredAs] = map[string]bool{}
				}
				homes[declaredAs][fileName] = true
			}
		}
	}
	for _, alias := range aliased {
		component := componentAliases[alias.declaredAs]
		if importsAnyOf(alias.imported, givenBy[component]) || importsAnyOf(alias.imported, homes[component]) {
			tie(alias.fileName, alias.declaredAs, component)
		}
	}
	return ties, declaresThemed
}

// untakenThemesOf is the components each theme file names whose names no tie takes, sorted.
func untakenThemesOf(ties map[string]map[string]string, givenBy map[string]map[string]bool) map[string][]string {
	untaken := map[string][]string{}
	taken := map[string]bool{}
	for _, tied := range ties {
		for _, component := range tied {
			taken[component] = true
		}
	}
	for _, component := range slices.Sorted(maps.Keys(givenBy)) {
		if taken[component] {
			continue
		}
		for fileName := range givenBy[component] {
			untaken[fileName] = append(untaken[fileName], component)
		}
	}
	return untaken
}

// topLevelValueNames is the name of each function, class and variable a file declares at its top.
func topLevelValueNames(sourceFile *ast.SourceFile) []string {
	var names []string
	for _, statement := range sourceFile.Statements.Nodes {
		switch statement.Kind {
		case ast.KindFunctionDeclaration, ast.KindClassDeclaration:
			// An `export default function` may have no name.
			if name := statement.Name(); name != nil {
				names = append(names, name.Text())
			}
		case ast.KindVariableStatement:
			declarationList := statement.AsVariableStatement().DeclarationList.AsVariableDeclarationList()
			for _, declaration := range declarationList.Declarations.Nodes {
				if declaration.Name().Kind == ast.KindIdentifier {
					names = append(names, declaration.Name().Text())
				}
			}
		}
	}
	return names
}

// filesImportedBy is every file sourceFile imports, for its types or its values. A file it only exports from is none:
// nothing it declares takes that file's names.
func filesImportedBy(program rule.Program, sourceFile *ast.SourceFile) map[string]bool {
	imported := map[string]bool{}
	for _, specifier := range sourceFile.Imports() {
		if specifier == nil || !ast.IsStringLiteralLike(specifier) ||
			specifier.Parent != nil && specifier.Parent.Kind == ast.KindExportDeclaration {
			continue
		}
		resolved := program.ResolveModule(sourceFile, specifier)
		if !resolved.IsResolved() {
			continue
		}
		if target := program.GetSourceFileForResolvedModule(resolved.ResolvedFileName); target != nil {
			imported[target.FileName().AsString()] = true
		}
	}
	return imported
}

// importsAnyOf reports whether any of files is among imported.
func importsAnyOf(imported map[string]bool, files map[string]bool) bool {
	for fileName := range files {
		if imported[fileName] {
			return true
		}
	}
	return false
}

// themedComponentNamedBy is the component whose names bind the element tagName opens, by ties (themeTiesOf), and the
// symbol of the component the tag leads to, which is another where that one is an alias. Both are empty where the tag
// leads to no component tied to a theme, or can't be followed.
func themedComponentNamedBy(
	ties map[string]map[string]string,
	typeChecker *checker.Checker,
	tagName *ast.Node,
) (component string, symbol *ast.Symbol) {
	symbol = symbolNamedBy(typeChecker, tagName)
	if symbol == nil {
		return "", nil
	}
	// The value of the name, which a type or an interface may share.
	declaration := symbol.ValueDeclaration()
	if declaration == nil {
		return "", nil
	}
	var container *ast.Node
	switch declaration.Kind {
	case ast.KindFunctionDeclaration, ast.KindClassDeclaration:
		container = declaration.Parent
	case ast.KindVariableDeclaration:
		if statement := declaration.Parent.Parent; statement.Kind == ast.KindVariableStatement {
			container = statement.Parent
		}
	}
	// A property, a parameter or an inner scope's name is some other component's.
	if container == nil || container.Kind != ast.KindSourceFile || declaration.Name() == nil ||
		declaration.Name().Kind != ast.KindIdentifier {
		return "", nil
	}
	// A name two files declare together can't be told to be either's.
	for _, other := range symbol.Declarations() {
		if ast.GetSourceFileOfNode(other) != container.AsSourceFile() {
			return "", nil
		}
	}
	return ties[container.AsSourceFile().FileName().AsString()][declaration.Name().Text()], symbol
}

// symbolNamedBy is the symbol a tag names, followed through imports and re-exports to the end, and nil when it can't
// be.
//
// A dotted tag goes on from a name only where that leads to a whole module, `Tags` of `import * as Tags`, and then
// through that module's exports. The checker is never asked for the tag as a whole, since it answers a dotted name by
// the type of what stands before the dot. For `<slot.Tag>` that would settle the type of a callback's parameter before
// the call around it is resolved, and lose what another rule finds there.
func symbolNamedBy(typeChecker *checker.Checker, tagName *ast.Node) *ast.Symbol {
	var named *ast.Symbol
	switch tagName.Kind {
	case ast.KindIdentifier:
		named = typeChecker.GetSymbolAtLocation(tagName)
	case ast.KindPropertyAccessExpression:
		holder := symbolNamedBy(typeChecker, tagName.Expression())
		if holder == nil || !holder.IsExternalModule() {
			return nil
		}
		named = typeChecker.TryGetMemberInModuleExports(tagName.Name().Text(), holder)
	}
	if named == nil {
		return nil
	}
	return checker.SkipAlias(named, typeChecker)
}
