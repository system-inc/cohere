package rule_testing

import (
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// The sweep tries every gap of what a fix changes, each marked `|` here: none inside a text, a name or a run of spaces,
// and none in what the fix writes back at its start and its end. The two sides of a page's text are tried, and are no
// gap.
func TestTheSweepTriesEveryGap(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct{ marked, old, new string }{
		"between tokens":         {"|use|(|one|,| 2|)|;|\n", "use(one, 2);", ""},
		"not in a string":        {"|use|(|'a b'|)|;|\n", "use('a b');", ""},
		"not in a template":      {"|`a b${|one|}c d`|;\n", "`a b${one}c d`", ""},
		"not in a pattern":       {"|/a b/|.|test|(|one|)|;\n", "/a b/.test(one)", ""},
		"not in a page's text":   {"|<|p|>|a b|<|/|p|>|;\n", "<p>a b</p>", ""},
		"not in what stays":      {"use(|one|, 2);\n", "use(one, 2)", "use(two, 2)"},
		"once for two like ones": {"|a|;\n", "a", ""},
	} {
		source := strings.ReplaceAll(row.marked, "|", "")
		sourceFile := parser.ParseSourceFile(ast.SourceFileParseOptions{
			FileName: "/repository/source/Thing.tsx",
			PathKey:  "/repository/source/Thing.tsx",
		}, source, core.ScriptKindTSX)
		start := strings.Index(source, row.old)
		fix := rule.Fix{Range: core.NewTextRange(start, start+len(row.old)), Text: row.new}
		marked := source
		for _, place := range slices.Backward(placesIn(sourceFile, []rule.Fix{fix, fix})) {
			marked = marked[:place] + "|" + marked[place:]
		}
		if marked != row.marked {
			test.Errorf("%s: the sweep tries %q, want %q", name, marked, row.marked)
		}
	}
}
