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

// The text is asked before a file is walked, so it must say yes wherever the parse has such a declaration, whatever
// stands between the word and what follows it. And no for the words as most files have them, in an import's path, or
// every one of those would be walked on each run.
func TestSpellsAnAmbientModuleWhereverTheParseHasOne(test *testing.T) {
	test.Parallel()
	pieces := []string{
		"", " ", "\t", "\v", "\f", "\n", "\r\n", "\u0085", "\u00a0", "\u200b", "\u2028", "\u3000", "\ufeff",
		"/* a */", "/* a\n */", "/* '{ */", "// a\n", "// '{\n", "/",
	}
	declared := map[string]int{}
	for _, first := range pieces {
		for _, second := range pieces {
			between := first + second
			for _, form := range [][2]string{
				{"module", "'*.svg' {}"}, {"module", "\"it's/*\" {}"}, {"module", "'*.\\\nsvg' {}"}, {"global", "{}"},
			} {
				text := "export function held() {\n  declare " + form[0] + between + form[1] + "\n}\n"
				sourceFile := parser.ParseSourceFile(
					ast.SourceFileParseOptions{FileName: "/held.ts", PathKey: "/held.ts"}, text, core.ScriptKindTS)
				if !eachNodeIn(sourceFile.AsNode(), ast.IsAmbientModule) {
					continue
				}
				declared[form[0]]++
				if !spellsAnAmbientModule(text) {
					test.Errorf("%q declares one, and its text is said to have none", text)
				}
			}
		}
	}
	// Most of what stands between them leaves a declaration, so a test that parsed none would show here. A line break
	// ends the statement after `module` and not after `global`.
	if declared["module"] < 200 || declared["global"] < 200 {
		test.Errorf("the parse has a declaration in %v of the texts, too few to hold anything", declared)
	}
	// The one it misses is an error where it stands, so no project has it and a clean run.
	escaped := parser.ParseSourceFile(ast.SourceFileParseOptions{FileName: "/held.ts", PathKey: "/held.ts"},
		"export function held() {\n  declare mod\\u0075le '*.svg' {}\n}\n", core.ScriptKindTS)
	if !eachNodeIn(escaped.AsNode(), ast.IsAmbientModule) || spellsAnAmbientModule(escaped.Text()) ||
		len(escaped.Diagnostics()) == 0 {
		test.Errorf("a module declared with an escape is no longer one the text misses and the parse reports")
	}
	for _, text := range []string{
		"import { held } from '../modules/held.ts';\n",
		"import { held } from '@structure/source/modules/commerce/Held.ts';\n",
		"import './held.module.css';\n",
		"export const module = 1;\nexport const global = 2;\n",
		"globalThis.held = {};\n",
		"// A module, or a global.\nexport {};\n",
		"// This module's one export, for \"held\".\nexport const held = 'held';\n",
		"export const held = module",
	} {
		if spellsAnAmbientModule(text) {
			test.Errorf("%q has no such declaration and would be walked", text)
		}
	}
}
