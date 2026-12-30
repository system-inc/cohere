package native

import (
	"fmt"
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/testing/format_testing"
)

// ignoreFindingCase is a source, formatted first as the format phase formats it, and the findings its
// directives give, each `<kind> <line>:<column>`, in the order of the text.
type ignoreFindingCase struct {
	name     string
	fileName string
	source   string
	want     []string
}

// ignoreFindingCases are each language's directive without a reason over a node it keeps as written, one with a
// reason over a node the formatter prints the same, one with neither, and one with a reason over a node it keeps,
// which is no finding at all; and markdown's range, kept and not.
var ignoreFindingCases = []ignoreFindingCase{
	{
		name:     "typescript, without a reason over a kept node",
		fileName: "Probe.ts",
		source:   "// cohere-format-ignore\nconst kept   =   [1,0,0];\n",
		want:     []string{"WithoutReason 1:1"},
	},
	{
		name:     "typescript, with a reason over a node printed the same",
		fileName: "Probe.ts",
		source:   "const a = 1;\n// cohere-format-ignore: kept as typed\nconst b = [1, 0, 0];\n",
		want:     []string{"OverFormattedNode 2:1"},
	},
	{
		name:     "typescript, a trailing directive with neither",
		fileName: "Probe.ts",
		source:   "const b = [1, 0, 0]; // cohere-format-ignore\n",
		want:     []string{"WithoutReason 1:22", "OverFormattedNode 1:22"},
	},
	{
		name:     "typescript, with a reason over a kept node",
		fileName: "Probe.ts",
		source: "// cohere-format-ignore: the letters laid out as a grid\n" +
			"const grid   =   ['a','b',\n    'c','d'];\n",
	},
	{
		name:     "typescript, a directive inside a node another keeps is part of what it keeps",
		fileName: "Probe.ts",
		source:   "// cohere-format-ignore: a grid\nconst grid = [\n    // cohere-format-ignore\n    1,0,0,\n    0,1,0,\n];\n",
	},
	{
		name:     "typescript, a directive inside the mapped type it keeps is judged as its own",
		fileName: "Probe.ts",
		source:   "type Mapped = {\n    // cohere-format-ignore\n    [Key in Keys]: Value;\n};\n",
		want:     []string{"WithoutReason 2:5", "OverFormattedNode 2:5"},
	},
	{
		name:     "tsx, a JSX child's directive over an element printed the same",
		fileName: "Probe.tsx",
		source: "const element = (\n    <div>\n        {/* cohere-format-ignore: kept */}\n        <span a=\"b\" />\n" +
			"    </div>\n);\n",
		want: []string{"OverFormattedNode 3:10"},
	},
	{
		name:     "tsx, a JSX child's directive over a kept element",
		fileName: "Probe.tsx",
		source: "const element = (\n    <div>\n        {/* cohere-format-ignore: kept */}\n" +
			"        <span   a = \"b\"   />\n    </div>\n);\n",
	},
	{
		name:     "jsonc, without a reason over a node printed the same",
		fileName: "settings.jsonc",
		source:   "{\n    // cohere-format-ignore\n    \"a\": [1, 2]\n}\n",
		want:     []string{"WithoutReason 2:5", "OverFormattedNode 2:5"},
	},
	{
		name:     "css, without a reason over a kept rule",
		fileName: "probe.css",
		source:   "/* cohere-format-ignore */\nb{color:RED;   margin:0 0 0 0}\n",
		want:     []string{"WithoutReason 1:1"},
	},
	{
		name:     "css, with a reason over a rule printed the same",
		fileName: "probe.css",
		source:   "/* cohere-format-ignore: kept */\nb {\n    color: red;\n}\n",
		want:     []string{"OverFormattedNode 1:1"},
	},
	{
		name:     "graphql, with a reason over a kept definition",
		fileName: "probe.graphql",
		source:   "# cohere-format-ignore: kept\ntype   Kept{a:Int}\n",
	},
	{
		name:     "graphql, without a reason over a definition printed the same",
		fileName: "probe.graphql",
		source:   "# cohere-format-ignore\ntype Kept {\n    a: Int\n}\n",
		want:     []string{"WithoutReason 1:1", "OverFormattedNode 1:1"},
	},
	{
		name:     "css, behind an emoji on its line, whose column counts UTF-16 units",
		fileName: "probe.css",
		source:   "/* 😀 */ /* cohere-format-ignore */\nb{color:RED;   margin:0 0 0 0}\n",
		want:     []string{"WithoutReason 1:10"},
	},
	{
		name:     "yaml, without a reason over a kept entry",
		fileName: "probe.yaml",
		source:   "a: [1, 2]\n# cohere-format-ignore\nb:   [1,  2]\n",
		want:     []string{"WithoutReason 2:1"},
	},
	{
		name:     "yaml, with a reason over an entry printed the same",
		fileName: "probe.yaml",
		source:   "a: [1, 2]\n# cohere-format-ignore: kept\nb: [1, 2]\n",
		want:     []string{"OverFormattedNode 2:1"},
	},
	{
		name:     "markdown, without a reason over a kept table",
		fileName: "probe.md",
		source:   "# Title\n\n<!-- cohere-format-ignore -->\n| a |  b |\n|-|-|\n",
		want:     []string{"WithoutReason 3:1"},
	},
	{
		name:     "markdown, with a reason over a list printed the same",
		fileName: "probe.md",
		source:   "# Title\n\n<!-- cohere-format-ignore: kept -->\n\n- a\n- b\n",
		want:     []string{"OverFormattedNode 3:1"},
	},
	{
		name:     "markdown, a range with a reason over content printed the same",
		fileName: "probe.md",
		source:   "# Title\n\n<!-- cohere-format-ignore-start: generated -->\n\n- a\n\n<!-- cohere-format-ignore-end -->\n",
		want:     []string{"OverFormattedNode 3:1"},
	},
	{
		name:     "markdown, a range's start inside another range is part of what that range keeps",
		fileName: "probe.md",
		source: "# Title\n\n<!-- cohere-format-ignore-start: generated -->\n*  a\n" +
			"<!-- cohere-format-ignore-start -->\n*  b\n<!-- cohere-format-ignore-end -->\n",
	},
	{
		name:     "markdown, a range without a reason over kept content",
		fileName: "probe.md",
		source:   "# Title\n\n<!-- cohere-format-ignore-start -->\n*  a\n*  b\n<!-- cohere-format-ignore-end -->\n",
		want:     []string{"WithoutReason 3:1"},
	},
}

func TestIgnoreFindingsJudgeEachDirectiveByItsReasonAndItsNode(test *testing.T) {
	test.Parallel()
	formatter := Formatter{Options: format_testing.StandardForPrinterTests()}
	for _, testCase := range ignoreFindingCases {
		formatted, formatError := formatter.Format(testCase.fileName, testCase.source)
		if formatError != nil {
			test.Errorf("%s: %v", testCase.name, formatError)
			continue
		}
		findings, findingsError := formatter.IgnoreFindings(testCase.fileName, formatted)
		if findingsError != nil {
			test.Errorf("%s: %v", testCase.name, findingsError)
			continue
		}
		var got []string
		for _, finding := range findings {
			got = append(got, fmt.Sprintf("%s %d:%d", finding.Kind, finding.Line, finding.Column))
		}
		if !slices.Equal(got, testCase.want) {
			test.Errorf("%s: %q gives %q, want %q", testCase.name, formatted, got, testCase.want)
		}
	}
}

// TestWithoutDeadIgnoresRemovesEachDeadDirectiveAndFormatsToItself takes out the directives over nodes the
// formatter prints the same, the comment and its line, a JSX child's braces, a trailing comment's blanks and a
// range's start and end, and leaves a live one; the result formats to itself.
func TestWithoutDeadIgnoresRemovesEachDeadDirectiveAndFormatsToItself(test *testing.T) {
	test.Parallel()
	formatter := Formatter{Options: format_testing.StandardForPrinterTests()}
	removals := []struct {
		fileName string
		source   string
		want     string
	}{
		{
			fileName: "Probe.ts",
			source: "const a = 1;\n// cohere-format-ignore: kept\nconst b = [1, 0, 0];\n" +
				"const c = [1, 0, 0]; // cohere-format-ignore\n// cohere-format-ignore: a grid\nconst d   =   [1,0];\n",
			want: "const a = 1;\nconst b = [1, 0, 0];\nconst c = [1, 0, 0];\n" +
				"// cohere-format-ignore: a grid\nconst d   =   [1,0];\n",
		},
		{
			fileName: "Probe.tsx",
			source: "const element = (\n    <div>\n        {/* cohere-format-ignore */}\n        <span a=\"b\" />\n" +
				"    </div>\n);\n",
			want: "const element = (\n    <div>\n        <span a=\"b\" />\n    </div>\n);\n",
		},
		{
			fileName: "probe.md",
			source:   "# Title\n\n<!-- cohere-format-ignore-start -->\n\n- a\n\n<!-- cohere-format-ignore-end -->\n",
			want:     "# Title\n\n- a\n",
		},
		{
			fileName: "probe.yaml",
			source:   "a: [1, 2]\n# cohere-format-ignore\nb: [1, 2]\n",
			want:     "a: [1, 2]\nb: [1, 2]\n",
		},
		{
			// The inner directive is part of what the outer keeps as written, so it stays, though taking it out
			// would leave the bytes the outer keeps printing the same.
			fileName: "Probe.ts",
			source:   "// cohere-format-ignore: a grid\nconst grid = [\n    // cohere-format-ignore\n    1,0,0,\n];\n",
			want:     "// cohere-format-ignore: a grid\nconst grid = [\n    // cohere-format-ignore\n    1,0,0,\n];\n",
		},
	}
	for _, removal := range removals {
		removed, removeError := formatter.WithoutDeadIgnores(removal.fileName, removal.source)
		if removeError != nil || removed != removal.want {
			test.Errorf("%s: %q became %q (%v), want %q", removal.fileName, removal.source, removed, removeError,
				removal.want)
			continue
		}
		again, againError := formatter.Format(removal.fileName, removed)
		if againError != nil || again != removed {
			test.Errorf("%s: %q formats to %q (%v), and it should format to itself", removal.fileName, removed, again,
				againError)
		}
	}
}

// TestIgnoreFindingsReadCrlfLineEndingsAsTheFormatterDoes judges a directive between CRLF blank lines as it judges one
// between LF ones: its line and one blank beside it go, and the rest formats to itself once its line endings are read
// as LF. The removal keeps the text's own line endings.
func TestIgnoreFindingsReadCrlfLineEndingsAsTheFormatterDoes(test *testing.T) {
	test.Parallel()
	formatter := Formatter{Options: format_testing.StandardForPrinterTests()}
	text := "const a = 1;\r\n\r\n// cohere-format-ignore: kept\r\n\r\nconst b = [1, 0, 0];\r\n"
	findings, findingsError := formatter.IgnoreFindings("Probe.ts", text)
	if findingsError != nil || len(findings) != 1 || findings[0].Kind != IgnoreOverFormattedNode ||
		findings[0].Line != 3 || findings[0].Column != 1 {
		test.Fatalf("%q gives %+v (%v), want one directive over a formatted node at 3:1", text, findings, findingsError)
	}
	removed, removeError := formatter.WithoutDeadIgnores("Probe.ts", text)
	if want := "const a = 1;\r\n\r\nconst b = [1, 0, 0];\r\n"; removeError != nil || removed != want {
		test.Fatalf("%q became %q (%v), want %q", text, removed, removeError, want)
	}
}

// TestPlacedInSourcePutsAFindingWhereTheTextTheFormatterWasHandedHoldsIt judges a CSS file's directive in the text
// the formatter returns, where it sits on line 5, and places it on line 3, where the file as written holds it.
func TestPlacedInSourcePutsAFindingWhereTheTextTheFormatterWasHandedHoldsIt(test *testing.T) {
	test.Parallel()
	formatter := Formatter{Options: format_testing.StandardForPrinterTests()}
	source := "a{color:red}\n\n/* cohere-format-ignore */\nb{color:RED;   margin:0 0 0 0}\n"
	formatted, formatError := formatter.Format("Style.css", source)
	if formatError != nil {
		test.Fatal(formatError)
	}
	findings, findingsError := formatter.IgnoreFindings("Style.css", formatted)
	if findingsError != nil || len(findings) != 1 || findings[0].Line != 5 {
		test.Fatalf("%q gives %+v (%v), want one finding on line 5", formatted, findings, findingsError)
	}
	placed := PlacedInSource("Style.css", source, formatted, findings)
	if len(placed) != 1 || placed[0].Kind != IgnoreWithoutReason || placed[0].Line != 3 || placed[0].Column != 1 {
		test.Fatalf("placed in %q as %+v, want the directive's own 3:1", source, placed)
	}
}
