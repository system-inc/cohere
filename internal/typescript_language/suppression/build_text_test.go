package suppression

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
)

// buildText is Build of a TypeScript file holding a text.
func buildText(sourceText string) *Index {
	return Build(parseNamed("/repository/Source.ts", sourceText))
}

// parseNamed parses a text as the file a name says it is.
func parseNamed(fileName string, sourceText string) *ast.SourceFile {
	return parser.ParseSourceFile(ast.SourceFileParseOptions{
		FileName: tspath.RootedFilePath(fileName),
		PathKey:  tspath.PathKey(fileName),
	}, sourceText, core.EnsureScriptKindFromFileName(tspath.RootedFilePath(fileName)))
}
