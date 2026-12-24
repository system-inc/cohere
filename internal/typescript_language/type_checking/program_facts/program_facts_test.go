package program_facts

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
)

// Whether a file declares something for everyone is of its declarations, at any depth, and no comment or string moves
// it, so a rule keyed on shapes may come to it for any file: each file answers alike with a comment that has the words.
func TestDeclaresBeyondItsImportsReadsCodeAndNoComment(test *testing.T) {
	test.Parallel()
	const comment = "/* declare global {} and declare module '*.svg' {} */\n"
	for text, want := range map[string]bool{
		"export const held = 1;\n":                               false,
		"export const held = \"declare module '*.svg' {}\";\n":   false,
		"export const module = 1;\nexport const global = 2;\n":   false,
		"export namespace Held {}\n":                             false,
		"const held = 1;\n":                                      true,
		"export {};\ndeclare global {}\n":                        true,
		"export {};\ndeclare module './lib' {}\n":                true,
		"export function held() {\n  declare global {}\n}\n":     true,
		"export function held() {\n  declare module '*' {}\n}\n": true,
		"export namespace Held {\n  declare module '*' {}\n}\n":  true,
		"export {};\n{\n  declare /* */ module '*' {}\n}\n":      true,
		"export {};\n{\n  module '*' {}\n}\n":                    true,
	} {
		for _, written := range []string{text, comment + text, text + comment} {
			sourceFile := parser.ParseSourceFile(
				ast.SourceFileParseOptions{FileName: "/held.ts", PathKey: "/held.ts"}, written, core.ScriptKindTS)
			if got := DeclaresBeyondItsImports(sourceFile); got != want {
				test.Errorf("%q declares something for everyone: %t, want %t", written, got, want)
			}
		}
	}
}

// A declaration below the top level is told from one at it, inside another of its kind too, since a file that only
// adds to a module may still hold a wildcard's module for everyone.
func TestNestsAnAmbientModuleLooksInsideOne(test *testing.T) {
	test.Parallel()
	for text, want := range map[string]bool{
		"export {};\ndeclare module './lib' {}\n":                                   false,
		"export {};\ndeclare module './lib' { interface Box {} }\n":                 false,
		"export {};\ndeclare global { namespace Held {} }\n":                        false,
		"export {};\ndeclare module './lib' { module '*' {} }\n":                    true,
		"export {};\ndeclare global { module '*' {} }\n":                            true,
		"export {};\ndeclare module './lib' { namespace Held { module '*' {} } }\n": true,
		"export function held() {\n  declare module '*' {}\n}\n":                    true,
	} {
		sourceFile := parser.ParseSourceFile(
			ast.SourceFileParseOptions{FileName: "/held.ts", PathKey: "/held.ts"}, text, core.ScriptKindTS)
		if got := nestsAnAmbientModule(sourceFile); got != want {
			test.Errorf("%q holds one below its top level: %t, want %t", text, got, want)
		}
	}
}
