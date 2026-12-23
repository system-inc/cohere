package nexus

import (
	"slices"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/imports"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/source_name"
)

// moduleExportNames is every name a module exports, `default` for its default export, read from its source and from
// each module it writes `export *` from. The type checker can't be asked, since the module may be one no file of the
// program imports.
type moduleExportNames struct {
	names map[string]bool
	// isWhole is false where the module may export a name that names lacks: one with an `export =`, whose names are its
	// value's members, or an `export *` from a module that can't be read.
	isWhole bool
}

// moduleExportNamesCache holds what the modules one program was asked about export, by file name, since every import of
// one replacement asks the same module, and a package's declarations are long.
var moduleExportNamesCache struct {
	sync.Mutex
	program rule.ProgramIdentity
	modules map[string]moduleExportNames
}

// moduleExportNamesOf is what the module at fileName exports. It reads through the program's file system, which a run
// records, and nothing else keys it, so a rule asking holds what it decided from it in its ProgramFingerprint.
func moduleExportNamesOf(program rule.Program, fileName string) moduleExportNames {
	moduleExportNamesCache.Lock()
	defer moduleExportNamesCache.Unlock()
	if moduleExportNamesCache.modules == nil || moduleExportNamesCache.program != program.Identity() {
		moduleExportNamesCache.program = program.Identity()
		moduleExportNamesCache.modules = map[string]moduleExportNames{}
	}
	if exports, read := moduleExportNamesCache.modules[fileName]; read {
		return exports
	}
	exports := readModuleExportNames(program, fileName)
	moduleExportNamesCache.modules[fileName] = exports
	return exports
}

// readModuleExportNames reads the module at fileName and then each module an `export *` leads to, once each, since two
// can write one from each other. An `export *` carries every name but the default.
func readModuleExportNames(program rule.Program, fileName string) moduleExportNames {
	exports := moduleExportNames{names: map[string]bool{}, isWhole: true}
	modules := []string{fileName}
	for index := 0; index < len(modules); index++ {
		file := parsedModule(program, modules[index])
		if file == nil {
			exports.isWhole = false
			continue
		}
		exportsAll := exportsEveryDeclaration(file)
		for _, statement := range file.Statements.Nodes {
			if statement.Kind == ast.KindExportAssignment && statement.AsExportAssignment().IsExportEquals {
				exports.isWhole = false
				continue
			}
			if statement.Kind == ast.KindExportDeclaration && statement.AsExportDeclaration().ExportClause == nil {
				specifier := statement.AsExportDeclaration().ModuleSpecifier
				starred := program.ResolveModuleNameInPlaceOf(file, specifier, specifier.Text())
				if !starred.IsResolved() || !tspath.HasTSFileExtension(starred.ResolvedFileName) {
					exports.isWhole = false
				} else if !slices.Contains(modules, starred.ResolvedFileName) {
					modules = append(modules, starred.ResolvedFileName)
				}
				continue
			}
			for _, name := range namesExportedBy(statement, exportsAll) {
				if name != "default" || index == 0 {
					exports.names[name] = true
				}
			}
		}
	}
	return exports
}

// exportsEveryDeclaration says whether a module exports what it declares unmarked: a declaration file with no export
// declaration does.
func exportsEveryDeclaration(file *ast.SourceFile) bool {
	return file.IsDeclarationFile && ast.IsExternalModule(file) &&
		!slices.ContainsFunc(file.Statements.Nodes, func(statement *ast.Node) bool {
			return statement.Kind == ast.KindExportDeclaration || statement.Kind == ast.KindExportAssignment
		})
}

// namesExportedBy is each name a statement of a module exports by itself, where exportsAll says an unmarked
// declaration is exported too. An `export *` and an `export =` name none.
func namesExportedBy(statement *ast.Node, exportsAll bool) []string {
	switch {
	case statement.Kind == ast.KindExportAssignment || ast.HasSyntacticModifier(statement, ast.ModifierFlagsDefault):
		return []string{"default"}
	case statement.Kind == ast.KindExportDeclaration:
		clause := statement.AsExportDeclaration().ExportClause
		if clause.Kind != ast.KindNamedExports {
			return []string{clause.Name().Text()}
		}
		names := []string{}
		for _, element := range clause.AsNamedExports().Elements.Nodes {
			names = append(names, element.Name().Text())
		}
		return names
	case !exportsAll && !ast.HasSyntacticModifier(statement, ast.ModifierFlagsExport):
		return nil
	case statement.Kind == ast.KindVariableStatement:
		names := []string{}
		declarations := statement.AsVariableStatement().DeclarationList.AsVariableDeclarationList().Declarations
		for _, declaration := range declarations.Nodes {
			names = append(names, namesBoundBy(declaration.Name())...)
		}
		return names
	case statement.Name() != nil && ast.IsIdentifier(statement.Name()):
		return []string{statement.Name().Text()}
	}
	return nil
}

// namesBoundBy is the name a declaration binds, or each one its pattern does.
func namesBoundBy(name *ast.Node) []string {
	if !ast.IsBindingPattern(name) {
		return []string{name.Text()}
	}
	names := []string{}
	for _, element := range name.AsBindingPattern().Elements.Nodes {
		// A hole in an array pattern binds nothing.
		if element.Name() != nil {
			names = append(names, namesBoundBy(element.Name())...)
		}
	}
	return names
}

// parsedModule is the program's own tree of the file where it has one, and one parsed from its text where no file of
// the program imports it yet. Nil where the file can't be read.
func parsedModule(program rule.Program, fileName string) *ast.SourceFile {
	if file := program.GetSourceFile(fileName); file != nil {
		return file
	}
	rooted, isRooted := tspath.TryRootedFilePathFromAbsolute(fileName)
	if !isRooted {
		return nil
	}
	text, isRead := program.FileSystem().ReadFile(rooted)
	if !isRead {
		return nil
	}
	return parser.ParseSourceFile(ast.SourceFileParseOptions{
		FileName: rooted,
		PathKey:  tspath.PathKey(fileName),
	}, text, core.GetScriptKindFromFileName(
		tspath.RootedFilePath(source_name.TreatedAs(tspath.GetBaseFileName(fileName))),
	))
}

// namesTakenByImport is each name an import declaration, a `require` or an `import()` takes from its module, `default`
// for the default, and false where they can't be seen: a namespace import, or a call whose module goes anywhere but
// straight into a member's name or a pattern of plain names.
func namesTakenByImport(node *ast.Node) ([]string, bool) {
	if node.Kind == ast.KindImportDeclaration {
		bindings := imports.BindingsOf(node)
		names := []string{}
		if bindings.Default != nil {
			names = append(names, "default")
		}
		for _, specifier := range bindings.Named {
			names = append(names, specifier.PropertyNameOrName().Text())
		}
		return names, bindings.Namespace == nil
	}
	taker := ast.WalkUpParenthesizedExpressions(node.Parent)
	if ast.IsImportCall(node) && taker.Kind != ast.KindExpressionStatement {
		// What an `import()` is before it's awaited is a promise, whose members aren't the module's.
		if taker.Kind != ast.KindAwaitExpression {
			return nil, false
		}
		taker = ast.WalkUpParenthesizedExpressions(taker.Parent)
	}
	switch taker.Kind {
	case ast.KindExpressionStatement:
		return nil, true
	case ast.KindPropertyAccessExpression:
		return []string{taker.Name().Text()}, true
	case ast.KindElementAccessExpression:
		if key := taker.AsElementAccessExpression().ArgumentExpression; ast.IsStringLiteralLike(key) {
			return []string{key.Text()}, true
		}
	case ast.KindVariableDeclaration:
		if taker.Name().Kind == ast.KindObjectBindingPattern {
			return namesTakenByPattern(taker.Name())
		}
	}
	return nil, false
}

// namesTakenByPattern is each member an object pattern takes, and false for one with a rest or a computed key, which
// takes what it doesn't name.
func namesTakenByPattern(pattern *ast.Node) ([]string, bool) {
	names := []string{}
	for _, node := range pattern.AsBindingPattern().Elements.Nodes {
		element := node.AsBindingElement()
		key := element.PropertyName
		if key == nil {
			key = node.Name()
		}
		if element.DotDotDotToken != nil || !ast.IsIdentifier(key) && !ast.IsStringLiteralLike(key) {
			return nil, false
		}
		names = append(names, key.Text())
	}
	return names, true
}
