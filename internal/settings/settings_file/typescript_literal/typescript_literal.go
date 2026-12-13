// Package typescript_literal reads a Cohere.ts settings file as data.
//
// The file's whole body is one object literal, so a project's own type check catches a typo'd rule name where it is
// typed. cohere never runs the file and never type-checks it: it parses the text and turns the literal into JSON,
// which today's settings validation already takes. Anything that would need running or type-checking to know its
// value is refused with the position and what to write instead.
package typescript_literal

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
)

// Read is the settings a Cohere.ts holds, as compact JSON with object keys in source order, so the same text always
// gives the same bytes.
//
// A refusal is an error reading `line <line>, column <column>: <why>`, with a one-based position and a reason that
// says what was found and what to write instead. It names no file: the caller, which knows the path, puts it in front.
func Read(text string) ([]byte, error) {
	sourceFile := parseText(text)
	literalReader := &reader{sourceFile: sourceFile}

	diagnostics := sourceFile.Diagnostics()
	if len(diagnostics) > 0 {
		// The parser's own English words, through String rather than Localize: Localize takes a locale, and the
		// locale package would be one more thing steward's build reads on a runner (integrate_copy_paths), for no
		// words but these. A refusal test holds the words, so a change to them upstream is seen.
		return nil, literalReader.refuseAt(diagnostics[0].Pos(), diagnostics[0].String())
	}

	json, readError := literalReader.readFile()
	if readError != nil {
		return nil, readError
	}
	return []byte(json), nil
}

// parsedName is the name every Cohere.ts is parsed under.
const parsedName = "/Cohere.ts"

// parseText parses text as TypeScript under one fixed rooted name, since typescript-go keeps the name as an identity
// and panics on a relative path, and no error names it.
func parseText(text string) *ast.SourceFile {
	return parser.ParseSourceFile(ast.SourceFileParseOptions{
		FileName: tspath.RootedFilePath(parsedName),
		PathKey:  tspath.PathKey(parsedName),
	}, text, core.ScriptKindTS)
}
