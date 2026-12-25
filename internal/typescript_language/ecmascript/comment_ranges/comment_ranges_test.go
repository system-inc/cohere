package comment_ranges

import (
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
)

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
