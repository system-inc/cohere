package next_configuration

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/next_js"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/property"
	"github.com/system-inc/cohere/internal/typescript_language/source_name"
)

// PageExtensionsOf is the `pageExtensions` the project at projectDirectory sets in its next.config, without the
// leading dot, read through readFile so the answer reaches whatever records what a run read. It reads the same way
// the React Compiler reader does, in a smaller form: next.config's default export, through parentheses, `as` and
// `satisfies`, and a `const` bound to an object literal in the same file, whose `pageExtensions` is an array of string
// literals. It does not follow an import, a call such as `withMdx({...})`, a spread, a computed key or any other value:
// the answer is then next_js.DefaultPageExtensions and unread says why, since the setting can't be told from the
// syntax. A next.config that sets none is the defaults with nothing unread. A project with no next.config is the
// defaults too.
func PageExtensionsOf(readFile func(path string) (string, bool), projectDirectory string) (
	extensions []string,
	unread string,
) {
	for _, name := range FileNames {
		fileName := tspath.NormalizePath(tspath.CombinePaths(projectDirectory, name))
		text, found := readFile(fileName)
		if !found {
			continue
		}
		configuration := parser.ParseSourceFile(ast.SourceFileParseOptions{
			FileName: tspath.RootedFilePath(fileName),
			PathKey:  tspath.PathKey(fileName),
		}, text, core.GetScriptKindFromFileName(tspath.RootedFilePath(source_name.TreatedAs(fileName))))
		settings, settingsReason := configurationObject(configuration)
		if settingsReason != "" {
			return next_js.DefaultPageExtensions, name + " " + settingsReason
		}
		return pageExtensionsIn(settings, name)
	}
	return next_js.DefaultPageExtensions, ""
}

// configurationObject is the object literal next.config exports by default.
func configurationObject(configuration *ast.SourceFile) (*ast.Node, string) {
	var exported *ast.Node
	for _, statement := range configuration.Statements.Nodes {
		switch statement.Kind {
		case ast.KindExportAssignment:
			exported = statement.Expression()
		case ast.KindExpressionStatement:
			if assigned := moduleExportsValue(statement.Expression()); assigned != nil {
				exported = assigned
			}
		}
	}
	if exported == nil {
		return nil, "exports no default"
	}
	for range maximumDepth {
		written := ast.SkipOuterExpressions(exported, ast.OEKAll)
		switch written.Kind {
		case ast.KindObjectLiteralExpression:
			return written, ""
		case ast.KindIdentifier:
			bound := constantInitializer(configuration, written.Text())
			if bound == nil {
				return nil, "exports " + written.Text() + ", which is no const of the file"
			}
			exported = bound
		default:
			return nil, "exports a value that is no object literal"
		}
	}
	return nil, "follows too many bindings to read"
}

// constantInitializer is the initializer of the module-scope `const` called name, or nil.
func constantInitializer(file *ast.SourceFile, name string) *ast.Node {
	for _, statement := range file.Statements.Nodes {
		if statement.Kind != ast.KindVariableStatement {
			continue
		}
		for _, declaration := range statement.AsVariableStatement().DeclarationList.AsVariableDeclarationList().
			Declarations.Nodes {
			declared := declaration.Name()
			if declared.Kind == ast.KindIdentifier && declared.Text() == name && ast.IsVarConst(declaration) {
				return declaration.Initializer()
			}
		}
	}
	return nil
}

// pageExtensionsIn reads `pageExtensions` from the configuration's object literal.
func pageExtensionsIn(settings *ast.Node, name string) ([]string, string) {
	var setting *ast.Node
	for _, member := range settings.Properties() {
		if member.Kind == ast.KindSpreadAssignment {
			return next_js.DefaultPageExtensions, name + " spreads a value into its configuration"
		}
		key, settled := property.Name(member.Name(), property.Static)
		if !settled {
			return next_js.DefaultPageExtensions, name + " has a computed key"
		}
		if key != "pageExtensions" {
			continue
		}
		if member.Kind != ast.KindPropertyAssignment {
			return next_js.DefaultPageExtensions, name + " sets pageExtensions as a method or a shorthand"
		}
		setting = member.Initializer()
	}
	if setting == nil {
		return next_js.DefaultPageExtensions, ""
	}
	written := ast.SkipOuterExpressions(setting, ast.OEKAll)
	if written.Kind != ast.KindArrayLiteralExpression {
		return next_js.DefaultPageExtensions, name + " sets pageExtensions to a value that is no array literal"
	}
	extensions := []string{}
	for _, element := range written.Elements() {
		text := ast.SkipOuterExpressions(element, ast.OEKAll)
		if text.Kind != ast.KindStringLiteral && text.Kind != ast.KindNoSubstitutionTemplateLiteral {
			return next_js.DefaultPageExtensions, name + " sets pageExtensions to an array of more than string literals"
		}
		extensions = append(extensions, text.Text())
	}
	return extensions, ""
}
