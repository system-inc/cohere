package directives

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
)

// IsReadForTheWholeFile reports a comment, by its full source text, that TypeScript reads for the whole file when it
// stands above the first statement: `// @ts-check`, `// @ts-nocheck`, `/// <reference ... />`, and `@jsx`, `@jsxFrag`,
// `@jsxImportSource` and `@jsxRuntime` in a block. It asks the compiler, by giving it the comment as a file of its own.
// The file the comment is in says only which of its comments are read where they stand.
func IsReadForTheWholeFile(commentText string) bool {
	options := ast.SourceFileParseOptions{FileName: "/Comment.ts"}
	return len(parser.ParseSourceFile(options, commentText, core.ScriptKindTS).Pragmas) > 0
}
