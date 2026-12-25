package comments

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
)

// The text of a JSX element is words on a page, never a comment, and a comment in braces beside it is one.
func TestAllCommentsLeavesJsxTextAlone(test *testing.T) {
	test.Parallel()
	for _, fixture := range []struct{ name, source, want string }{
		{"opening the text", "const a = <p>// one</p>;\n", ""},
		{"opening the text on its own line", "const a = (\n    <p>\n        // one\n    </p>\n);\n", ""},
		{"a block opening the text", "const a = <p>/* one */</p>;\n", ""},
		{"after an element", "const a = <p><b />// one</p>;\n", ""},
		{"after an element's closing tag", "const a = <p><b>x</b>/* one */</p>;\n", ""},
		{"after braces", "const a = <p>{b}// one</p>;\n", ""},
		{"inside the text", "const a = <p>one // two</p>;\n", ""},
		{"in a fragment", "const a = <>// one</>;\n", ""},
		{"in braces", "const a = <p>one{/* two */}</p>;\n", "/* two */"},
		{"in braces after an expression", "const a = <p>{b /* two */}// one</p>;\n", "/* two */"},
		{"in the tag", "const a = <p /* two */>// one</p>;\n", "/* two */"},
		{"after the element", "const a = <p>// one</p>; // two\n", "// two"},
	} {
		test.Run(fixture.name, func(test *testing.T) {
			test.Parallel()
			sourceFile := parser.ParseSourceFile(ast.SourceFileParseOptions{
				FileName: tspath.RootedFilePath("/repository/View.tsx"), PathKey: "/repository/View.tsx",
			}, fixture.source, core.ScriptKindTSX)
			got := ""
			for _, comment := range All(sourceFile) {
				got += comment.Text
			}
			if got != fixture.want {
				test.Errorf("%q holds the comments %q, want %q", fixture.source, got, fixture.want)
			}
			if len(sourceFile.CommentDirectives) != 0 {
				test.Errorf("TypeScript reads a directive in %q", fixture.source)
			}
		})
	}
}

// TypeScript reads none of its own directives in the text of an element.
func TestTypeScriptReadsNoDirectiveInJsxText(test *testing.T) {
	test.Parallel()
	for source, want := range map[string]int{
		"const a = <p>// @ts-ignore</p>;\n":                           0,
		"const a = (\n    <p>\n        // @ts-ignore\n    </p>\n);\n": 0,
		"const a = <p><b />// @ts-ignore</p>;\n":                      0,
		"const a = <p>{/* @ts-ignore */}</p>;\n":                      1,
	} {
		sourceFile := parser.ParseSourceFile(ast.SourceFileParseOptions{
			FileName: tspath.RootedFilePath("/repository/View.tsx"), PathKey: "/repository/View.tsx",
		}, source, core.ScriptKindTSX)
		if got := len(sourceFile.CommentDirectives); got != want {
			test.Errorf("%q holds %d of TypeScript's directives, want %d", source, got, want)
		}
	}
}
