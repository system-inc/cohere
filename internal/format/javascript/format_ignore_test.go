package javascript

import (
	"testing"

	"github.com/system-inc/cohere/internal/testing/format_testing"
)

// formatIgnoreCase is one source and what it formats to, which must format to itself again.
type formatIgnoreCase struct {
	name     string
	fileName string
	source   string
	want     string
}

// formatIgnoreCases are the node after a cohere-format-ignore printed byte for byte as written while its
// neighbours are formatted: a statement after the line and the block form, with and without a reason, a JSX
// child after `{/* cohere-format-ignore */}`, and the union member and mapped type the comment handlers move
// the ignore onto.
var formatIgnoreCases = []formatIgnoreCase{
	{
		name:     "a statement after the bare line directive",
		fileName: "Probe.ts",
		source:   "const formatted   =   [1,0,0];\n// cohere-format-ignore\nconst kept   =   [1,0,0];\nconst also   =   [1,0,0];\n",
		want:     "const formatted = [1, 0, 0];\n// cohere-format-ignore\nconst kept   =   [1,0,0];\nconst also = [1, 0, 0];\n",
	},
	{
		name:     "a statement after the line directive with its reason",
		fileName: "Probe.ts",
		source:   "// cohere-format-ignore: the letters laid out as an alphabet grid\nconst grid   =   ['a','b',\n    'c','d'];\n",
		want:     "// cohere-format-ignore: the letters laid out as an alphabet grid\nconst grid   =   ['a','b',\n    'c','d'];\n",
	},
	{
		name:     "a statement after the block directive with its reason",
		fileName: "Probe.ts",
		source:   "/* cohere-format-ignore: kept as typed */\nconst kept   =   [1,0,0];\nconst formatted   =   [1,0,0];\n",
		want:     "/* cohere-format-ignore: kept as typed */\nconst kept   =   [1,0,0];\nconst formatted = [1, 0, 0];\n",
	},
	{
		name:     "a JSX child after the directive in an expression container",
		fileName: "Probe.tsx",
		source: "const element = (\n    <div>\n        {/* cohere-format-ignore */}\n        <span   a = \"b\"   />\n" +
			"        <span   a = \"b\"   />\n    </div>\n);\n",
		want: "const element = (\n    <div>\n        {/* cohere-format-ignore */}\n        <span   a = \"b\"   />\n" +
			"        <span a=\"b\" />\n    </div>\n);\n",
	},
	{
		name:     "a union member after the directive with its reason",
		fileName: "Probe.ts",
		source:   "type Union =\n    | {  a:1 }\n    // cohere-format-ignore: kept as typed\n    | {  b:2 }\n    | {  c:3 };\n",
		want:     "type Union =\n    | { a: 1 }\n    // cohere-format-ignore: kept as typed\n    | {  b:2 }\n    | { c: 3 };\n",
	},
	{
		name:     "a mapped type whose key follows the directive",
		fileName: "Probe.ts",
		source:   "type Mapped = {\n    // cohere-format-ignore\n    [Key   in   Keys]  :  Value\n};\nconst formatted   =   1;\n",
		want:     "type Mapped = {\n    // cohere-format-ignore\n    [Key   in   Keys]  :  Value\n};\nconst formatted = 1;\n",
	},
}

// prettierIgnoreCases are prettier-ignore comments, which are ordinary comments: each prints as written and the
// node after it is formatted like any other, after the line and the block form, a JSX child after the expression
// container's, the union member and the mapped type a cohere-format-ignore would be moved onto, and after a range's
// start.
var prettierIgnoreCases = []formatIgnoreCase{
	{
		name:     "a line comment with text after it",
		fileName: "Probe.ts",
		source:   "// prettier-ignore keep\nconst kept   =   [1,0,0];\nconst formatted   =   [1,0,0];\n",
		want:     "// prettier-ignore keep\nconst kept = [1, 0, 0];\nconst formatted = [1, 0, 0];\n",
	},
	{
		name:     "a bare block comment",
		fileName: "Probe.ts",
		source:   "/* prettier-ignore */\nconst kept   =   [1,0,0];\nconst formatted   =   [1,0,0];\n",
		want:     "/* prettier-ignore */\nconst kept = [1, 0, 0];\nconst formatted = [1, 0, 0];\n",
	},
	{
		name:     "a JSX child after the comment in an expression container",
		fileName: "Probe.tsx",
		source: "const element = (\n    <div>\n        {/* prettier-ignore */}\n        <span   a = \"b\"   />\n" +
			"        <span   a = \"b\"   />\n    </div>\n);\n",
		want: "const element = (\n    <div>\n        {/* prettier-ignore */}\n        <span a=\"b\" />\n" +
			"        <span a=\"b\" />\n    </div>\n);\n",
	},
	{
		name:     "a union member after the comment with text after a colon",
		fileName: "Probe.ts",
		source:   "type Union =\n    | {  a:1 }\n    // prettier-ignore: kept as typed\n    | {  b:2 }\n    | {  c:3 };\n",
		want:     "type Union =\n    | { a: 1 }\n    // prettier-ignore: kept as typed\n    | { b: 2 }\n    | { c: 3 };\n",
	},
	{
		name:     "a mapped type whose key follows the comment",
		fileName: "Probe.ts",
		source:   "type Mapped = {\n    // prettier-ignore\n    [Key   in   Keys]  :  Value\n};\n",
		want:     "type Mapped = {\n    // prettier-ignore\n    [Key in Keys]: Value;\n};\n",
	},
	{
		name:     "a range start",
		fileName: "Probe.ts",
		source:   "// prettier-ignore-start\nconst formatted   =   [1,0,0];\n",
		want:     "// prettier-ignore-start\nconst formatted = [1, 0, 0];\n",
	},
}

func TestCohereFormatIgnoreKeepsTheNextNodeAsWritten(test *testing.T) {
	test.Parallel()
	checkFormatIgnoreCases(test, formatIgnoreCases)
}

func TestPrettierIgnoreIsAnOrdinaryComment(test *testing.T) {
	test.Parallel()
	checkFormatIgnoreCases(test, prettierIgnoreCases)
}

// checkFormatIgnoreCases formats each case's source to its want, and that again to itself.
func checkFormatIgnoreCases(test *testing.T, cases []formatIgnoreCase) {
	test.Helper()
	for _, testCase := range cases {
		formatted, formatError := Format(testCase.fileName, testCase.source,
			format_testing.StandardForPrinterTests(), nil)
		if formatError != nil || formatted != testCase.want {
			test.Errorf("%s: formatted to %q (%v), want %q", testCase.name, formatted, formatError, testCase.want)
			continue
		}
		again, againError := Format(testCase.fileName, formatted, format_testing.StandardForPrinterTests(), nil)
		if againError != nil || again != formatted {
			test.Errorf("%s: formatted again to %q (%v), want it unchanged", testCase.name, again, againError)
		}
	}
}
