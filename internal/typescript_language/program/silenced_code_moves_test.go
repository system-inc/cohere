package program_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/suppression"
)

// replacedText is one edit of a row, by the text it replaces, the first of its kind. With nothing written before it, an
// insertion is the text it goes in front of, kept in what is written.
type replacedText struct{ old, written string }

// silencedMoveRow is findings with a fix each over one source, whose comment silences a rule on `marked`.
type silencedMoveRow struct {
	name, source string
	fixes        [][]replacedText
	// says is what each finding is held for, by the word `would` or `may`, or empty where its fix stands.
	says []string
}

// silencedMoveFindings is where the silenced finding of a row starts that isn't at `marked`.
var silencedMoveFindings = map[string]string{
	"a finding at a sign with no word behind it": "{}", "a finding on a line without a word": ");",
	"a declaration written anew around the pair":                    "marked]);",
	"a wrapper taken off, the pair indented less":                   "marked;",
	"a declaration written anew, no word on the code's line":        "[\n",
	"a statement over several lines made into two at its end":       "import",
	"a line written anew, a word of it in the lines below":          "{\n",
	"a statement made into two, a name of it spelled as its module": "import",
	"the same, and an edit elsewhere":                               "{\n",
}

const (
	silencedNext = "// cohere-disable-next-line test-marked -- kept\n"
	silencedLine = " // cohere-disable-line test-marked -- kept"
)

func silencedMoveRows() []silencedMoveRow {
	one := func(edits ...replacedText) [][]replacedText { return [][]replacedText{edits} }
	const moved = "first();\n" + silencedNext + "marked();\nlast();\n"
	return []silencedMoveRow{
		{"a line put above both", moved, one(replacedText{"first();\n", "first();\nsecond();\n"}), []string{""}},
		{"a line put between", moved, one(replacedText{"marked();", "second();\nmarked();"}), []string{"would"}},
		{"the code's line written anew", moved, one(replacedText{"marked();", "marked(1);"}), []string{""}},
		{"both moved", moved, one(replacedText{moved, "last();\n" + silencedNext + "marked();\nfirst();\n"}),
			[]string{""}},
		{"the comment left behind", moved, one(replacedText{moved, silencedNext + "first();\nmarked();\nlast();\n"}),
			[]string{"would"}},
		{"the comment written into another", moved, one(replacedText{silencedNext, "/* cohere-disable-next-line " +
			"test-marked -- kept */ /* and more */\n\n"}), []string{"may"}},
		{"the code deleted", moved, one(replacedText{"marked();\n", ""}), []string{""}},
		{"the code deleted and written elsewhere by the same fix", moved,
			one(replacedText{"marked();\n", ""}, replacedText{"last();", "last();\nmarked();"}), []string{"would"}},
		{"the code deleted and written far above by the same fix",
			"first();\nsecond();\n" + silencedNext + "marked();\n",
			one(replacedText{"first();", "marked();\nfirst();"}, replacedText{"marked();\n", ""}), []string{"may"}},
		{"the code deleted, and written elsewhere by another finding's fix", moved,
			[][]replacedText{{{"marked();\n", ""}}, {{"last();", "last();\nmarked();"}}}, []string{"may", ""}},
		{"the code deleted, and written again where it stood by another finding's fix",
			silencedNext + "marked();\nlast(() => { marked(); });\n",
			[][]replacedText{
				{{"marked();\n", ""}}, {{"last(() => { marked(); });", "last(function() { marked(); });"}},
			},
			[]string{"", ""}},
		{"two fixes that each put a line between", "marked(first, last);" + silencedLine + "\n",
			[][]replacedText{{{"first,", "\nfirst,"}}, {{"last)", "\nlast)"}}}, []string{"would", "would"}},
		{"two fixes on the code's line", "first();\n" + silencedNext + "let marked = first() + 1;\n",
			[][]replacedText{{{"let", "const"}}, {{"first() + 1;", "second();"}}}, []string{"", ""}},
		{"the comment behind its code, the two parted", "marked(first)," + silencedLine + "\nlast();\n",
			one(replacedText{"marked(first),", "marked(first)\n,"}), []string{"would"}},
		{"the comment behind its code, moved with it", "if(first) {\n    marked();" + silencedLine + "\n}\n",
			one(replacedText{"if(first) {\n    marked();" + silencedLine + "\n}\n", "marked();" + silencedLine + "\n"}),
			[]string{""}},
		{"words that stand twice", silencedNext + "marked(marked);\nlast();\n",
			one(replacedText{silencedNext + "marked(marked);\nlast();\n",
				silencedNext + "last();\nmarked(marked);\n"}), []string{"would"}},
		{"words that can't be told apart", silencedNext + "marked();\nmarked();\n",
			one(replacedText{"marked();\nmarked();\n", "marked(\n    1,\n);\nmarked();\nfirst();\n"}), []string{"may"}},
		{"none of the line's words left", silencedNext + "marked(first);\nlast();\n",
			one(replacedText{"marked(first);\nlast();\n", "second(\n);\n"}), []string{""}},
		{"one of the line's words on another line", silencedNext + "marked(first);\nlast();\n",
			one(replacedText{"marked(first);\nlast();\n", "second(\n    first,\n);\n"}), []string{"may"}},
		{"one of the line's words on its line, and one that was written on another",
			"marked.log(first);" + silencedLine + "\nlast();\n",
			one(replacedText{"marked.log(", "import log;\nsecond("}), []string{""}},
		{"a finding at a sign with no word behind it", silencedNext + "while(first) {}\nlast();\n",
			one(replacedText{"while(first) {}\nlast();\n", "last();\nwhile(first) {}\n"}), []string{"would"}},
		{"a finding on a line without a word", "first(\n" + silencedNext + ");\nlast();\n",
			one(replacedText{");\nlast();\n", "last(),\n);\n"}), []string{"may"}},
		{"the same comment above it, moved with its own line", silencedNext + "first();\n" + silencedNext +
			"marked();\n", one(replacedText{silencedNext + "first();\n" + silencedNext + "marked();\n",
			silencedNext + "second(1);\n" + silencedNext + "marked(2);\n"}), []string{""}},
		{"edits that overlap, which are refused where they are made", moved,
			one(replacedText{"marked();\n", "second();\n"}, replacedText{"();\nlast", "(1);\nlast"}), []string{""}},
		{"a declaration written anew around the pair", "const first = () => {\n    second(marked);\n" + silencedNext +
			"}, [marked]);\n", one(replacedText{"const first = () => {\n    second(marked);\n" + silencedNext +
			"}, [marked]);\n", "function first() {\n    second(marked);\n" + silencedNext +
			"}, [marked]);\nlast();\n"}), []string{""}},
		{"a wrapper taken off, the pair indented less", "if(first) {\n    second(marked);\n    " + silencedNext +
			"    marked;\n}\n", one(replacedText{"if(first) {\n    second(marked);\n    " + silencedNext +
			"    marked;\n}\n", "second(marked);\n" + silencedNext + "marked;\n"}), []string{""}},
		{"a declaration written anew, no word on the code's line", "const first = () => {\n" + silencedNext +
			"[\n    second,\n];\n};\n", one(replacedText{"const first = () => {\n" + silencedNext +
			"[\n    second,\n];\n};\n", "function first() {\n" + silencedNext + "[\n    second,\n];\n}\n"}),
			[]string{""}},
		{"a statement over several lines made into two at its end",
			silencedNext + "import {\n    first,\n    second,\n} from 'last';\n",
			one(replacedText{"import {\n    first,\n    second,\n} from 'last';",
				"import {\n    first,\n} from 'last';\nimport type {\n    second,\n} from 'last';"}), []string{"may"}},
		{"a line written anew, a word of it in the lines below", silencedNext + "first((last) => {\n    last;\n});\n",
			one(replacedText{"(last) => {\n    last;\n}", "function(last) {\n    last;\n}"}), []string{""}},
		{"the same, and an edit elsewhere", silencedNext + "first((last) => {\n    last;\n});\nsecond();\n",
			one(replacedText{"(last) => {\n    last;\n}", "function(last) {\n    last;\n}"},
				replacedText{"second();", "third();"}), []string{"may"}},
		{"the code taken to the line above", "first;\nmarked;" + silencedLine + "\n",
			one(replacedText{"first;\nmarked;" + silencedLine + "\n", "marked;\nfirst;" + silencedLine + "\n"}),
			[]string{"would"}},
		{"code taken to another place on its line, as another finding's fix does with the same code elsewhere",
			"let first: Set<marked> = new Set();" + silencedLine + "\nlet second: Set<marked> = new Map();\n",
			[][]replacedText{
				{{": Set<marked>", ""}, {"();" + silencedLine, "<marked>();" + silencedLine}},
				{{"second: Set<marked>", "second"}, {"new Map", "new Map<marked>"}},
			}, []string{"", ""}},
		{"the code moved, and a line that ends as its line did in its place", "marked;" + silencedLine + "\nlast;\n",
			one(replacedText{"marked;" + silencedLine + "\nlast;\n", "unmarked;" + silencedLine + "\nmarked;\n"}),
			[]string{"would"}},
		{"the same pair twice, the first taken apart", silencedNext + "marked;\n" + silencedNext + "marked;\n",
			one(replacedText{silencedNext + "marked;\n" + silencedNext + "marked;\n",
				silencedNext + "first;\nmarked;\n" + silencedNext + "marked;\n"}), []string{"may"}},
		{"the code moved under another comment that says the same",
			silencedNext + "marked;\n" + silencedNext + "first;\n",
			one(replacedText{silencedNext + "marked;\n" + silencedNext + "first;\n",
				silencedNext + "first;\n" + silencedNext + "marked;\n"}), []string{""}},
		{"the same line three times, the first taken apart", strings.Repeat("marked;"+silencedLine+"\n", 3),
			one(replacedText{strings.Repeat("marked;"+silencedLine+"\n", 3), "marked\n;" + silencedLine + "\nmarked;" +
				silencedLine + "\nlast();\nmarked;" + silencedLine + "\n"}), []string{"may"}},
		{"a statement made into two, a name of it spelled as its module", "import { marked, first } from 'marked';" +
			silencedLine + "\n", one(replacedText{"import { marked, first } from 'marked';",
			"import type { marked } from 'marked';\nimport { first } from 'marked';"}), []string{"may"}},
		{"Windows line endings", strings.ReplaceAll(moved, "\n", "\r\n"),
			one(replacedText{"marked();", "second();\r\nmarked();"}), []string{"would"}},
	}
}

// TestAFixIsHeldWhereItWouldMoveSilencedCode judges each row's fixes together, as a file's findings are.
func TestAFixIsHeldWhereItWouldMoveSilencedCode(test *testing.T) {
	test.Parallel()
	const fileName = tspath.RootedFilePath("/repository/Code.ts")
	for _, row := range silencedMoveRows() {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			sourceFile := parser.ParseSourceFile(ast.SourceFileParseOptions{
				FileName: fileName, PathKey: tspath.PathKey(fileName),
			}, row.source, core.ScriptKindTS)
			index := suppression.Build(sourceFile)
			var findings []rule.Diagnostic
			for _, edits := range row.fixes {
				finding := rule.Diagnostic{RuleName: "test-moves", SourceFile: sourceFile}
				for _, edit := range edits {
					start, old, written := strings.Index(row.source, edit.old), edit.old, edit.written
					if start < 0 {
						test.Fatalf("the source has no %q", edit.old)
					}
					if inserted, isInFront := strings.CutSuffix(written, old); isInFront {
						old, written = "", inserted
					}
					finding.Fixes = append(finding.Fixes, rule.Fix{
						Range: core.NewTextRange(start, start+len(old)), Text: written,
					})
				}
				findings = append(findings, finding)
			}
			at, isNamed := silencedMoveFindings[row.name]
			if !isNamed {
				at = "marked"
			}
			position := strings.Index(strings.ReplaceAll(row.source, "test-marked", "test-??????"), at)
			var silenced []program.SilencedFinding
			for _, directive := range index.Directives() {
				if directive.Covers("test-marked", index.LineOf(position)) {
					silenced = append(silenced, program.SilencedFinding{
						RuleName: "test-marked", Position: position, Comment: directive.Position,
					})
				}
			}
			if len(silenced) != 1 {
				test.Fatalf("%d comments cover the finding", len(silenced))
			}
			program.HoldFixesThatMoveSilencedCode(sourceFile, index, silenced, findings)
			var says []string
			for _, finding := range findings {
				said := ""
				if words := strings.Fields(finding.WouldPart); len(words) > 2 {
					said = words[2]
				}
				if (said == "") != (len(finding.Fixes) > 0) {
					test.Errorf("a finding that says %q has %d edits", finding.WouldPart, len(finding.Fixes))
				}
				says = append(says, said)
			}
			if !slices.Equal(says, row.says) {
				test.Errorf("held for %q, want %q", says, row.says)
			}
		})
	}
}
