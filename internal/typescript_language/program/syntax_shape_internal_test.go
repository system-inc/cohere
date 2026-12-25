package program

import (
	"fmt"
	"iter"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
)

// syntaxOf parses text as lib.ts in a fresh project and returns its syntax hash.
func syntaxOf(test *testing.T, text string) string {
	test.Helper()
	return syntaxVersion(parsedLibrary(test, text))
}

// parsedLibrary is text parsed as lib.ts in a fresh project.
func parsedLibrary(test *testing.T, text string) *ast.SourceFile {
	test.Helper()
	return parsedFile(test, "lib.ts", text)
}

// parsedFile is text parsed as the one file of a fresh project, by name.
func parsedFile(test *testing.T, name string, text string) *ast.SourceFile {
	test.Helper()
	root := test.TempDir()
	for file, contents := range map[string]string{
		"tsconfig.json": `{"compilerOptions": {"lib": ["ES2022"], "target": "ES2022", "module": "esnext",
			"moduleResolution": "bundler", "strict": true, "noEmit": true, "allowJs": true, "checkJs": true}}`,
		name: text,
	} {
		if writeError := os.WriteFile(filepath.Join(root, file), []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	graph, buildError := Build(Options{
		ConfigurationFileName: filepath.Join(root, "tsconfig.json"),
		CurrentDirectory:      root,
	})
	if buildError != nil {
		test.Fatal(buildError)
	}
	for _, sourceFile := range graph.ProjectFiles() {
		if filepath.Base(sourceFile.FileName().AsString()) == name {
			return sourceFile
		}
	}
	test.Fatalf("%s is not in the program", name)
	return nil
}

// A shape leaves out what no rule can read off an imported declaration without reading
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
		"comments of every kind": "#!/usr/bin/env node\n// plain\n/* @jsx h */ /** Doc. */ " +
			"export const a = 1; // tail\n\n" +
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
		// Padded with a plain comment it is longer, and has the same text once reduced.
		padded := PaddedSyntaxText(parsedLibrary(test, text), "/* plain */")
		if again := SyntaxText(parsedLibrary(test, padded)); again != reduced {
			test.Errorf("%s: padded\n%q\nreduces to\n%q, want\n%q", name, padded, again, reduced)
		}
	}
}

// The compiler reads the same from a reduced stretch of trivia as from the stretch: whether a line breaks before the
// next token, which can end a statement, and which of the comments something reads trail the token before and lead the
// token after, as a doc comment leads its declaration. Every stretch of up to four parts is tried, between two tokens
// and at the start of a file, against the compiler's own scanner.
func TestTheScannerReadsTheSameFromReducedTrivia(test *testing.T) {
	test.Parallel()
	parts := []string{
		" ", "\n", "\r\n", "\u2028", "/* a */", "/* a\n*/", "/* a\u2029*/", "// a\n", "// a\u2028",
		"/** Doc. */", "/** Doc.\n */", "// @kept\n",
	}
	factory := ast.NewNodeFactory(ast.NodeFactoryHooks{})
	read := func(text string, position int) string {
		ranges := func(kind string, found iter.Seq[ast.CommentRange]) string {
			comments := []string{}
			for comment := range found {
				if written := text[comment.Pos():comment.End()]; isReadableComment(written) {
					comments = append(comments, written)
				}
			}
			return fmt.Sprintf("%s %q", kind, comments)
		}
		trivia := text[position:scanner.SkipTrivia(text, position)]
		answer := ranges("leading", scanner.GetLeadingCommentRanges(factory, text, position))
		if position > 0 {
			answer += ranges(", trailing", scanner.GetTrailingCommentRanges(factory, text, position)) +
				fmt.Sprintf(", breaks a line %v", strings.ContainsFunc(trivia, isLineBreak))
		}
		return answer
	}
	tried := 0
	var try func(stretch string, left int)
	try = func(stretch string, left int) {
		for _, before := range []string{"", "a"} {
			whole := before + stretch + "b"
			kept, _ := keptTrivia(whole, len(before), len(whole)-1, "")
			reduced := before + kept + "b"
			if want, got := read(whole, len(before)), read(reduced, len(before)); want != got {
				test.Fatalf("%q reduced to %q\nwhole:   %s\nreduced: %s", whole, reduced, want, got)
			}
			padding, _ := keptTrivia(whole, len(before), len(whole)-1, "/* plain */")
			if again, _ := keptTrivia(before+padding+"b", len(before), len(before+padding), ""); again != kept {
				test.Fatalf("%q padded to %q reduces to %q, want %q", whole, padding, again, kept)
			}
			tried++
		}
		if left == 0 {
			return
		}
		for _, part := range parts {
			try(stretch+part, left-1)
		}
	}
	try("", 4)
	if tried < 40_000 {
		test.Fatalf("only %d stretches were tried", tried)
	}
}

// In a JavaScript file the parser makes nodes from a doc comment's tags and puts them inside the comment, so the code
// after the comment on its line must not be taken for more of it.
func TestTheSyntaxShapeKeepsTheCodeAfterAJavaScriptDocComment(test *testing.T) {
	test.Parallel()
	for name, comment := range map[string]string{
		"a callback":  "/** @callback // note */",
		"a typedef":   "/** @typedef Held // the options @property {string} // the name */",
		"a type":      "/** @type {any} // note */",
		"a parameter": "/** @param {string} // note */",
	} {
		one := SyntaxText(parsedFile(test, "lib.js", comment+" export const second = 1;\n"))
		other := SyntaxText(parsedFile(test, "lib.js", comment+" export const second = 'a';\n"))
		if one == other {
			test.Errorf("%s: an edit to the code after it left the syntax at %q", name, one)
		}
	}
}

// The compiler prints a declaration's name as its file spells it, so a comment or a space inside one is in the syntax:
// a computed name, a destructuring pattern, and the left side that declares a member by assigning it. Beside them a
// comment is a plain one.
func TestTheSyntaxShapeKeepsTheTextTheCompilerPrints(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		text  string
		moves bool
	}{
		"inside a computed name": {
			"export interface Held { readonly [NOTEkey]: number }\ndeclare const key: unique symbol;\n", true,
		},
		"before a computed name": {
			"export interface Held { readonly NOTE[key]: number }\ndeclare const key: unique symbol;\n", false,
		},
		"inside a variable's pattern": {
			"export const { NOTEone } = class { static one = 1; };\n", true,
		},
		"inside a pattern in a parameter's": {
			"export const read = ({ a: { NOTEone } = class { static one = 1; } } = {}) => one;\n", true,
		},
		"inside a member that is assigned": {
			"declare const key: unique symbol;\nexport function made() { return 1; }\nmade[NOTEkey] = 1;\n", true,
		},
		"after a member that is assigned": {
			"declare const key: unique symbol;\nexport function made() { return 1; }\nmade[key] = NOTE1;\n", false,
		},
		"inside a member that is read": {
			"declare const key: unique symbol;\ndeclare const held: { [key]: 1 };\nexport const one = held[NOTEkey];\n",
			false,
		},
		"beside a variable's pattern":   {"export const { one } = NOTE{ one: 1 };\n", false},
		"inside an object of the value": {"export const held = { NOTEone: 1 };\n", false},
	} {
		one := syntaxOf(test, strings.Replace(row.text, "NOTE", "/* one */ ", 1))
		other := syntaxOf(test, strings.Replace(row.text, "NOTE", "/* the other */  ", 1))
		if moved := one != other; moved != row.moves {
			test.Errorf("%s: the syntax moved %v, want %v", name, moved, row.moves)
		}
	}
}

// The compiler strips a doc comment's later lines by the column of its first when words follow the opening, so moving
// such a comment sideways moves the syntax. Any other comment may move freely.
func TestTheSyntaxShapeHoldsTheColumnADocCommentsWordsDependOn(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		comment string
		moves   bool
	}{
		"words on the opening line":           {"/** @deprecated use first\n                   then second */", true},
		"words before a lone carriage return": {"/** @deprecated use first\r                   then second */", true},
		"no words on the opening line":        {"/**\n     * @deprecated use first\n     */", false},
		"one line":                            {"/** @deprecated use first */", false},
		"a pragma":                            {"/* @jsx h\n   and more */", false},
	} {
		at := func(indent string) string {
			return syntaxOf(test, "export interface Held {\n    first: number;\n"+indent+row.comment+
				"\n    second: number;\n}\n")
		}
		if moved := at("    ") != at("            "); moved != row.moves {
			test.Errorf("%s: moving the comment sideways moved the syntax %v, want %v", name, moved, row.moves)
		}
	}
}
