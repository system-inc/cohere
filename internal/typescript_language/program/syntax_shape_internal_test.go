package program

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
)

// syntaxOf parses text as lib.ts in a fresh project and returns its syntax hash.
func syntaxOf(test *testing.T, text string) string {
	test.Helper()
	return syntaxVersion(parsedLibrary(test, text))
}

// parsedLibrary is text parsed as lib.ts in a fresh project.
func parsedLibrary(test *testing.T, text string) *ast.SourceFile {
	test.Helper()
	root := test.TempDir()
	configuration := `{"compilerOptions": {"target": "ES2022", "module": "esnext", "moduleResolution": "bundler", "strict": true, "noEmit": true}}`
	if writeError := os.WriteFile(
		filepath.Join(root, "tsconfig.json"),
		[]byte(configuration),
		0o644,
	); writeError != nil {
		test.Fatal(writeError)
	}
	if writeError := os.WriteFile(filepath.Join(root, "lib.ts"), []byte(text), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	graph, buildError := Build(Options{
		ConfigurationFileName: filepath.Join(root, "tsconfig.json"),
		CurrentDirectory:      root,
	})
	if buildError != nil {
		test.Fatal(buildError)
	}
	for _, sourceFile := range graph.ProjectFiles() {
		if filepath.Base(sourceFile.FileName().AsString()) == "lib.ts" {
			return sourceFile
		}
	}
	test.Fatal("lib.ts is not in the program")
	return nil
}

// The syntax half of a shape leaves out what no rule can read off an imported declaration without reading
// the file's text, plain comments and whitespace, and keeps what a rule or the compiler reads without it:
// JSDoc, directives, pragmas, and every token, a regular expression or string holding "//" included
// (#zqsdzbq: a comment appended to a file moved every importer's shape key).
func TestTheSyntaxShapeIgnoresPlainCommentsAndKeepsWhatCanBeRead(test *testing.T) {
	test.Parallel()
	base := "/** The value. */\nexport function value(a: string): string {\n  return a;\n}\nexport const pattern = /a\\/\\/b/;\nexport const url = \"http://x\";\n"
	original := syntaxOf(test, base)

	same := map[string]string{
		"a comment appended":           base + "// bench edit 1\n",
		"a block comment appended":     base + "/* note */\n",
		"a comment between exports":    "/** The value. */\nexport function value(a: string): string {\n  return a;\n}\n// between\nexport const pattern = /a\\/\\/b/;\nexport const url = \"http://x\";\n",
		"a comment inside a parameter": "/** The value. */\nexport function value(a: /* the input */ string): string {\n  return a;\n}\nexport const pattern = /a\\/\\/b/;\nexport const url = \"http://x\";\n",
		"a comment that cites a task":  base + "// see (#qbqfw0w)\n",
		"a comment inside a body":      strings.Replace(base, "return a;", "/* a note */ return a;", 1),
		"blank lines and indentation":  "\n\n/** The value. */\nexport function value(a: string):  string {\n  return a;\n}\n\nexport const pattern = /a\\/\\/b/;\n  export const url = \"http://x\";\n",
	}
	for name, text := range same {
		if got := syntaxOf(test, text); got != original {
			test.Errorf("%s moved the syntax shape", name)
		}
	}

	lineSeparator, paragraphSeparator := "\u2028", "\u2029"
	moved := map[string]string{
		"a doc comment moved to the line above": strings.Replace(base, "*/\nexport function", "*/ export function", 1),
		"a comment a line separator ends": strings.Replace(
			base, "return a;", "return // a note"+lineSeparator+"a;", 1),
		"a comment that holds a paragraph separator": strings.Replace(
			base, "return a;", "return /*"+paragraphSeparator+"*/ a;", 1),
		"a pragma on a comment's later line": "/* a note\n * @jsx h */\n" + base,
		"a comment that ends a statement":    strings.Replace(base, "return a;", "return /*\n*/ a;", 1),
		"the JSDoc edited":                   "/** The old value. */\nexport function value(a: string): string {\n  return a;\n}\nexport const pattern = /a\\/\\/b/;\nexport const url = \"http://x\";\n",
		"a directive added":                  "/// <reference lib=\"dom\" />\n" + base,
		"a pragma added":                     "// @ts-nocheck\n" + base,
		"a regular expression edited":        "/** The value. */\nexport function value(a: string): string {\n  return a;\n}\nexport const pattern = /a\\/\\/c/;\nexport const url = \"http://x\";\n",
		"a string holding // edited":         "/** The value. */\nexport function value(a: string): string {\n  return a;\n}\nexport const pattern = /a\\/\\/b/;\nexport const url = \"http://y\";\n",
		"a parameter renamed":                "/** The value. */\nexport function value(b: string): string {\n  return b;\n}\nexport const pattern = /a\\/\\/b/;\nexport const url = \"http://x\";\n",
		"an edit inside a body":              "/** The value. */\nexport function value(a: string): string {\n  return a + \"\";\n}\nexport const pattern = /a\\/\\/b/;\nexport const url = \"http://x\";\n",
		// Trivia appearing where there was none is a change: the separator says the tokens were apart.
		"a comment where there was no space": "/** The value. */\nexport function value(/* the input */a: string): string {\n  return a;\n}\nexport const pattern = /a\\/\\/b/;\nexport const url = \"http://x\";\n",
		"two tokens a space apart joined":    "/** The value. */\nexport function value(a: string): string {\n  return a;\n}\nexport const pattern = /a\\/\\/b/;\nexport const url = \"http://x\";\nexport type T = typeof url;\n",
	}
	for name, text := range moved {
		if got := syntaxOf(test, text); got == original {
			test.Errorf("%s left the syntax shape unmoved", name)
		}
	}
}

// A doc comment belongs to the declaration after it when a line break comes before it, so where the breaks beside one
// fall is in the syntax: before it, after it, both or neither are four shapes.
func TestTheSyntaxShapeHoldsWhichSideOfADocCommentALineBreakIsOn(test *testing.T) {
	test.Parallel()
	seen := map[string]string{}
	for name, comment := range map[string]string{
		"before":  "\n/** Gone. */ ",
		"after":   " /** Gone. */\n",
		"both":    "\n/** Gone. */\n",
		"neither": " /** Gone. */ ",
	} {
		syntax := syntaxOf(test, "export interface Held { first: 1;"+comment+"second: 2 }\n")
		if other, found := seen[syntax]; found {
			test.Errorf("a line break %s the comment has the shape of one %s it", name, other)
		}
		seen[syntax] = name
	}
}

// A file that holds another's reduced text has the same one, so putting it in the other's place is an edit no shape
// sees.
func TestAFilesSyntaxTextIsItsOwnSyntaxText(test *testing.T) {
	test.Parallel()
	for name, text := range map[string]string{
		"comments of every kind": "#!/usr/bin/env node\n// plain\n/* @jsx h */ /** Doc. */ export const a = 1; // tail\n\n" +
			"/// <reference lib=\"dom\" />\nexport function f(/* in */ b: string /* after */) {\n  // body @tag\n" +
			"  return /* here\n */ b; // last\n  // before the brace\n}\n// end",
		"text that looks like comments": "export const url = \"http://x\"; export const pattern = /a\\/\\/b/g;\n" +
			"export const words = `one ${ /* in */ url } // two /* three */`;\n",
		"nothing but a comment": "// alone\n",
	} {
		reduced := SyntaxText(parsedLibrary(test, text))
		if again := SyntaxText(parsedLibrary(test, reduced)); again != reduced {
			test.Errorf("%s: reduced once\n%q\nand again\n%q", name, reduced, again)
		}
	}
}
