package comment_ranges

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
)

// A comment in front of a value is found behind every character TypeScript's scanner takes for a blank. The scanner is
// asked about each character there is, since a list written here could miss the one the finder misses.
func TestOfWalksPastEveryBlankTheScannerDoes(test *testing.T) {
	test.Parallel()
	blanks := []rune{}
	for character := range rune(utf8.MaxRune + 1) {
		if blank := string(character); scanner.SkipTrivia(blank+"a", 0) == len(blank) {
			blanks = append(blanks, character)
		}
	}
	for _, expected := range " \t\n\u0085\u00a0\u200b\u2028\u3000\ufeff" {
		if !slices.Contains(blanks, expected) {
			test.Errorf("the scanner stops at %U, so this row asks it the wrong way", expected)
		}
	}
	for _, blank := range blanks {
		for _, fileName := range []tspath.RootedFilePath{"/repository/Code.ts", "/repository/View.tsx"} {
			before := "const a =" + string(blank)
			sourceFile := parser.ParseSourceFile(ast.SourceFileParseOptions{
				FileName: fileName,
				PathKey:  tspath.PathKey(fileName),
			}, before+"/* b */ 1;\n", core.EnsureScriptKindFromFileName(fileName))
			if len(sourceFile.Diagnostics()) != 0 {
				test.Errorf("%U: the file doesn't parse: %v", blank, sourceFile.Diagnostics()[0].String())
			}
			want := []Range{{Start: len(before), End: len(before) + len("/* b */"), IsBlock: true}}
			if got := Of(sourceFile); !slices.Equal(got, want) {
				test.Errorf("%U in %s: comments at %v, want %v", blank, fileName, got, want)
			}
		}
	}
}

// Each comment comes once, in the order of the file, from its first byte to just past its last. The readers look
// through them in that order, and work out from a block's end which line is its last.
//
// The sources mark each comment they hold with `«` and `»`, which are taken out before they are parsed.
func TestOfGivesEachCommentOnceInOrder(test *testing.T) {
	test.Parallel()
	for _, fixture := range []struct{ name, fileName, marked string }{
		{"around code", "Code.ts",
			"«/* a */» «/* b\n */»«// c»\nd(«/* e */»); «// f»\n«// g»\r\n«/** h */»\ni; «// j»"},
		{"under a script's first line", "Code.ts", "#!/usr/bin/env node\n«// a»\n'use strict'; «// b»\nc();\n"},
		{"under a script's first line with slashes and a quote", "Code.ts",
			"#!/usr//bin/env -S node --title='a /* b */\n«/* c */» d(); «// e»\n"},
		{"on a script's first line alone", "Code.ts", "#!/usr/bin/env node // a"},
		{"in a pattern of every kind of list", "Code.ts",
			"class A<«/* a */»B> { «/* c */»d(«/* e */»f?: g, «/* h */») {} «/* i */» }\n" +
				"type J = { [K in «/* k */» L as «/* m */» N]?: «/* o */» P }; «// q»\n"},
		// The last byte of `į` is a slash with its high bit set.
		{"against a name outside ASCII at the start", "Code.ts",
			"į«/* a */»; été«/* b */»=é«/* c */»+𠮷«// d»\n"},
		// `while` and its bracket are no nodes, so they stand in one gap with the comment that touches both.
		{"against a word", "Code.ts", "while«/* a */»(b«/* c */»/d) e«/* f */»/ g/ «/* h */»i«// j»\n"},
		{"against a blank outside ASCII", "Code.ts", "a\u00a0«/* b */»;\u3000«/* c */»d\u2028«// e»\n"},
		{"at the start behind a byte order mark", "Code.ts", "\ufeff«// a»\nb«/* c */»;\n"},
		{"in the braces of a page", "View.tsx",
			"const a = <p>\n    {«/* b\n        c */»} it's /* d */ {e «/* f */»}{«/* g */»} // h\n" +
				"</p «/* i */»>; «// j»\n"},
		{"among a tag's attributes", "View.tsx",
			"const a = <b «/* c */» d='/* e */' «/* f\n */» {...g «/* h */»} i={«/* j */» k} «/* l */» />;\n"},
		{"in a template", "View.tsx",
			"const a = `/* b */ ${«/* c */» d «/* e */»} // f ${«/* g */» <p>`</p>}`; «// h»\n"},
	} {
		test.Run(fixture.name, func(test *testing.T) {
			test.Parallel()
			want := []Range{}
			source := strings.Builder{}
			for _, part := range strings.SplitAfter(fixture.marked, "»") {
				before, comment, isMarked := strings.Cut(part, "«")
				source.WriteString(before)
				if isMarked {
					start := source.Len()
					source.WriteString(strings.TrimSuffix(comment, "»"))
					want = append(want, Range{
						Start: start, End: source.Len(), IsBlock: strings.HasPrefix(comment, "/*"),
					})
				}
			}
			fileName := tspath.RootedFilePath("/repository/" + fixture.fileName)
			sourceFile := parser.ParseSourceFile(ast.SourceFileParseOptions{
				FileName: fileName,
				PathKey:  tspath.PathKey(fileName),
			}, source.String(), core.EnsureScriptKindFromFileName(fileName))
			if len(sourceFile.Diagnostics()) != 0 {
				test.Fatalf("%q doesn't parse: %v", source.String(), sourceFile.Diagnostics()[0].String())
			}
			if got := Of(sourceFile); !slices.Equal(got, want) {
				test.Errorf("%q holds comments at\n%v, want\n%v", source.String(), got, want)
			}
		})
	}
}
