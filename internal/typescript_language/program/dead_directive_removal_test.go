package program_test

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"unicode"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/format/javascript"
	"github.com/system-inc/cohere/internal/testing/format_testing"
	"github.com/system-inc/cohere/internal/text"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// deadRemoval is one file of a removal test: what the fix leaves of it, and what the formatter makes of that where it
// changes it, as it does where a line stays blank or what is left fits on one line.
type deadRemoval struct{ name, source, fixed, formatted string }

// deadRemovalFile is the file name a source is linted under, one that may hold JSX only where the source does.
func deadRemovalFile(source string) string {
	if strings.Contains(source, "/>") || strings.Contains(source, "</") {
		return "View.tsx"
	}
	return "main.ts"
}

// deadRemovalGraph is the program of source alone.
func deadRemovalGraph(test *testing.T, root string, source string) *program.Graph {
	test.Helper()
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: "tsconfig.json", CurrentDirectory: root,
		FileSystem: program.NewMemoryFileSystem(map[string]string{
			filepath.Join(root, "tsconfig.json"): `{"compilerOptions":{"lib":["ES2022"],` +
				`"strict":true,"jsx":"preserve"}}`,
			filepath.Join(root, deadRemovalFile(source)): source,
		}),
	})
	if buildError != nil {
		test.Fatal(buildError)
	}
	return graph
}

// typeErrorsOf is how many errors TypeScript reports in source.
func typeErrorsOf(test *testing.T, root string, source string) int {
	test.Helper()
	graph := deadRemovalGraph(test, root, source)
	count := 0
	for _, sourceFile := range graph.ProjectFiles() {
		count += len(graph.Diagnostics(context.Background(), sourceFile))
	}
	return count
}

// lintDeadRemoval lints source under deadDirectiveRules and test-words, which reports each `TODO`, wherever it is
// written, so a directive can silence a line that holds only a comment.
func lintDeadRemoval(test *testing.T, root string, source string) []rule.Diagnostic {
	test.Helper()
	words := rule.Rule[rule.NoOptions]{
		Name: "test-words",
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			return rule.Listeners{ast.KindSourceFile: func(node *ast.Node) {
				for offset := 0; ; offset++ {
					next := strings.Index(source[offset:], "TODO")
					if next < 0 {
						return
					}
					offset += next
					ruleContext.ReportRange(core.NewTextRange(offset, offset+len("TODO")),
						rule.Message{Id: "words", Description: "words"})
				}
			}}
		},
	}
	rules := rule_testing.EntriesOf(test, append(deadDirectiveRules(), words)...)
	return walkDeadDirectiveFixture(test, deadRemovalGraph(test, root, source), rules).Diagnostics
}

// reportedDebuggers is how many findings of test-live reach the reader.
func reportedDebuggers(findings []rule.Diagnostic) int {
	count := 0
	for _, finding := range findings {
		if finding.RuleName == "test-live" {
			count++
		}
	}
	return count
}

// expectDeadRemovals fixes each source and compares the whole text left. A second run finds nothing to fix, the
// formatter leaves it be but where the row says otherwise, and every `debugger` reported before is reported after,
// whether all the repairs land or any one of them alone, as one may when another is held.
func expectDeadRemovals(test *testing.T, removals []deadRemoval) {
	test.Helper()
	for _, removal := range removals {
		test.Run(removal.name, func(test *testing.T) {
			test.Parallel()
			root := test.TempDir()
			findings := lintDeadRemoval(test, root, removal.source)
			debuggers := reportedDebuggers(findings)
			for _, proposal := range edit.ProposalsFrom(findings) {
				alone, _ := edit.Apply(removal.source, []edit.Proposal{proposal})
				if after := lintDeadRemoval(test, root, alone); reportedDebuggers(after) != debuggers {
					test.Errorf("one repair alone leaves %q, where %d of %d debugger findings are reported", alone,
						reportedDebuggers(after), debuggers)
				}
			}
			fixed, fixTextError := edit.FixText(filepath.Join(root, deadRemovalFile(removal.source)), removal.source,
				func(_, text string) ([]edit.Proposal, error) {
					return edit.ProposalsFrom(lintDeadRemoval(test, root, text)), nil
				}, 0)
			if fixTextError != nil {
				test.Fatal(fixTextError)
			}
			if fixed.Text != removal.fixed {
				test.Fatalf("fixed text\n got %q\nwant %q", fixed.Text, removal.fixed)
			}
			if !fixed.Converged || len(fixed.Rejected) != 0 {
				test.Errorf("converged %t with %d refused, want true and none", fixed.Converged, len(fixed.Rejected))
			}
			if after := lintDeadRemoval(test, root, fixed.Text); reportedDebuggers(after) != debuggers {
				test.Errorf("%d debugger findings are reported after the fix, want %d", reportedDebuggers(after),
					debuggers)
			}
			formatted, formatError := javascript.Format(deadRemovalFile(removal.source), fixed.Text,
				format_testing.StandardForPrinterTests(), nil)
			if formatError != nil {
				test.Fatal(formatError)
			}
			want := removal.formatted
			if want == "" {
				want = removal.fixed
			}
			if formatted != want {
				test.Errorf("formatted text\n got %q\nwant %q", formatted, want)
			}
		})
	}
}

// A dead directive alone on its line takes the line along, wherever it stands.
func TestADeadDirectiveTakesItsLineAlong(test *testing.T) {
	test.Parallel()
	const dead = "// eslint-disable-next-line test-quiet -- stale\n"
	expectDeadRemovals(test, []deadRemoval{
		{"in a function's body", "function read() {\n    a();\n    " + dead + "    b();\n}\n",
			"function read() {\n    a();\n    b();\n}\n", ""},
		{"in an object literal", "const a = {\n    b: 1,\n    " + dead + "    c: 2,\n};\n",
			"const a = {\n    b: 1,\n    c: 2,\n};\n", ""},
		{"in a call's arguments", "read(\n    " + dead + "    a,\n    b,\n);\n", "read(\n    a,\n    b,\n);\n",
			"read(a, b);\n"},
		{"on the first line", dead + "a();\n", "a();\n", ""},
		{"on the first line, a blank one after it", dead + "\na();\n", "a();\n", ""},
		{"on the last line", "a();\n" + dead, "a();\n", ""},
		{"on the last line, with no line ending", "a();\n" + strings.TrimSuffix(dead, "\n"), "a();\n", ""},
		{"between two blank lines", "a();\n\n" + dead + "\nb();\n", "a();\n\nb();\n", ""},
		{"with CRLF line endings", "a();\r\n// eslint-disable-next-line test-quiet\r\nb();\r\n", "a();\r\nb();\r\n",
			"a();\nb();\n"},
		{"a block over several lines", "a();\n/* eslint-disable\n * test-quiet\n * -- stale\n */\nb();\n",
			"a();\nb();\n", ""},
		{"one for the next line over several lines",
			"a();\n/* eslint-disable-next-line test-quiet --\n * stale\n */\nb();\n", "a();\nb();\n", ""},
		{"one for the next line over several lines, with CRLF line endings",
			"a();\r\n/* eslint-disable-next-line test-quiet --\r\n * stale */\r\nb();\r\n", "a();\r\nb();\r\n",
			"a();\nb();\n"},
		{"a block that names no rule", "a();\n/* eslint-disable */\nb();\n", "a();\nb();\n", ""},
		{"two apart", dead + "a();\n" + dead + "b();\n", "a();\nb();\n", ""},
		{"beside code that ends without a semicolon", "const a = b\n/* eslint-disable test-quiet */\nconst c = d;\n",
			"const a = b\nconst c = d;\n", "const a = b;\nconst c = d;\n"},
	})
}

// Of the ranges on one line, only one that silences nothing goes. One that opens after another was closed is needed
// for the code behind it.
func TestADeadRangeLeavesTheOthersOnItsLine(test *testing.T) {
	test.Parallel()
	const disable = "/* eslint-disable test-live */"
	const enable = "/* eslint-enable test-live */"
	expectDeadRemovals(test, []deadRemoval{
		{"both needed", disable + " debugger; " + enable + " a(); " + disable + " debugger;\n",
			disable + " debugger; " + enable + " a(); " + disable + " debugger;\n",
			disable + " debugger;\n" + enable + " a();\n" + disable + " debugger;\n"},
		{"the first needless", disable + " a(); " + enable + " b(); " + disable + " debugger;\n",
			"  a(); " + enable + " b(); " + disable + " debugger;\n",
			"a();\n" + enable + " b();\n" + disable + " debugger;\n"},
		{"the second needless", disable + " debugger; " + enable + " a(); " + disable + " b();\n",
			disable + " debugger; " + enable + " a();   b();\n",
			disable + " debugger;\n" + enable + " a();\nb();\n"},
		{"needless for the code before it alone", "debugger; " + disable + " a();\n", "debugger;   a();\n",
			"debugger;\na();\n"},
	})
}

// A dead directive that shares its line with code gives up its own bytes and no more.
func TestADeadDirectiveBesideCodeLeavesTheLine(test *testing.T) {
	test.Parallel()
	expectDeadRemovals(test, []deadRemoval{
		{"after code", "a(); // eslint-disable-line test-quiet\nb();\n", "a(); \nb();\n", "a();\nb();\n"},
		{"before code", "/* eslint-disable test-quiet */ a();\n", "  a();\n", "a();\n"},
		{"between two tokens", "const/* eslint-disable test-quiet */a = 1;\n", "const a = 1;\n", ""},
		{"its line break ends a statement", "const a = b /* eslint-disable\ntest-quiet */ const c = d;\n",
			"const a = b \n const c = d;\n", "const a = b;\nconst c = d;\n"},
	})
}

// A `disable-next-line` right above a dead directive silences that directive's line, and never comes to silence the
// code below: it goes first, or its line stays between them.
func TestADeadDirectiveLeavesTheOneAboveItsLine(test *testing.T) {
	test.Parallel()
	const dead = "// eslint-disable-next-line test-quiet\n"
	const words = "// eslint-disable-next-line test-quiet -- TODO\n"
	const every = "// eslint-disable-next-line\n"
	const unjudged = "// eslint-disable-next-line plugin/not-selected\n"
	const longEvery = "/* eslint-disable-next-line --\n * why */\n"
	const longUnjudged = "/* eslint-disable-next-line plugin/not-selected --\n * why\n */\n"
	const longDead = "/* eslint-disable-next-line test-quiet --\n * stale */\n"
	expectDeadRemovals(test, []deadRemoval{
		{"two dead", "a();\n" + dead + dead + "b();\n", "a();\nb();\n", ""},
		{"three dead", "a();\n" + dead + dead + dead + "b();\n", "a();\nb();\n", ""},
		{"two dead between blank lines", "a();\n\n" + dead + dead + "\nb();\n", "a();\n\nb();\n", ""},
		{"a dead one that names no rule over a dead one", "a();\n" + every + dead + "debugger;\n", "a();\ndebugger;\n",
			""},
		{"a live one that names no rule", "a();\n" + every + words + "debugger;\n", "a();\n\ndebugger;\n", ""},
		{"a live one over two dead", "a();\n" + every + words + dead + "debugger;\n", "a();\n\n\ndebugger;\n",
			"a();\n\ndebugger;\n"},
		{"one whose rule didn't run", "a();\n" + unjudged + dead + "b();\n", "a();\n" + unjudged + "\nb();\n", ""},
		{"one whose rule didn't run over two dead", "a();\n" + unjudged + dead + dead + "b();\n",
			"a();\n" + unjudged + "\n\nb();\n", "a();\n" + unjudged + "\nb();\n"},
		{"one that keeps a name", "a();\n// eslint-disable-next-line test-quiet, plugin/not-selected\n" + dead +
			"b();\n", "a();\n" + unjudged + "\nb();\n", ""},
		{"a live one over a blank line", "a();\n" + unjudged + "\n" + dead + "b();\n",
			"a();\n" + unjudged + "\nb();\n", ""},
		{"a live one two lines above", unjudged + "a();\n" + dead + "b();\n", unjudged + "a();\nb();\n", ""},
		{"one for its own line above", "a(); // eslint-disable-line plugin/not-selected\n" + dead + "b();\n",
			"a(); // eslint-disable-line plugin/not-selected\nb();\n", ""},
		{"a dead one after code", "a(); " + dead + dead + "b();\n", "a(); \n\nb();\n", "a();\n\nb();\n"},
		{"a live one over several lines", "a();\n" + longEvery + words + "debugger;\n", "a();\n\ndebugger;\n", ""},
		{"a live one over several lines, over two dead", "a();\n" + longEvery + words + dead + "debugger;\n",
			"a();\n\n\ndebugger;\n", "a();\n\ndebugger;\n"},
		{"one over several lines whose rule didn't run", "a();\n" + longUnjudged + dead + "b();\n",
			"a();\n" + longUnjudged + "\nb();\n", ""},
		{"a dead one over several lines that names no rule", "a();\n" + longEvery + dead + "debugger;\n",
			"a();\ndebugger;\n", ""},
		{"one that stays over a dead one over several lines", "a();\n" + unjudged + longDead + "b();\n",
			"a();\n" + unjudged + "\n\nb();\n", "a();\n" + unjudged + "\nb();\n"},
		{"one over several lines over a blank line", "a();\n" + longUnjudged + "\n" + dead + "b();\n",
			"a();\n" + longUnjudged + "\nb();\n", ""},
		{"a live one below", dead + "// eslint-disable-next-line test-live\ndebugger;\n",
			"// eslint-disable-next-line test-live\ndebugger;\n", ""},
	})
}

// In JSX a directive goes with the braces that hold it, where nothing on the page changes for it.
func TestADeadDirectiveInJsxTakesItsBracesAlong(test *testing.T) {
	test.Parallel()
	const dead = "        {/* eslint-disable-next-line test-quiet */}\n"
	const open = "const view = (\n    <p>\n"
	const end = "    </p>\n);\n"
	expectDeadRemovals(test, []deadRemoval{
		{"an element on both sides", open + "        <i />\n" + dead + "        <b />\n" + end,
			open + "        <i />\n        <b />\n" + end, ""},
		{"text before it", open + "        one\n" + dead + "        <b />\n" + end,
			open + "        one\n        <b />\n" + end, ""},
		{"text after it", open + "        <b />\n" + dead + "        two\n" + end,
			open + "        <b />\n        two\n" + end, ""},
		{"text on both sides", open + "        one\n" + dead + "        two\n" + end,
			open + "        one\n        { }\n        two\n" + end,
			open + "        one\n        {}\n        two\n" + end},
		{"two between texts", open + "        one\n" + dead + dead + "        two\n" + end,
			open + "        one\n        { }\n        { }\n        two\n" + end,
			open + "        one\n        {}\n        {}\n        two\n" + end},
		{"braces over several lines that share one with an element", open + "        <i /> {\n" +
			"            // eslint-disable-next-line test-quiet\n        }\n        <b />\n" + end,
			open + "        <i /> {\n        }\n        <b />\n" + end,
			open + "        <i /> {}\n        <b />\n" + end},
		{"a no-break space before the braces",
			open + "        <i />\n        \u00a0{/* eslint-disable test-quiet */}\n        <b />\n" + end,
			open + "        <i />\n        \u00a0{ }\n        <b />\n" + end,
			open + "        <i />\u00a0{}\n        <b />\n" + end},
		{"a no-break space after the braces",
			open + "        <i />\n        {/* eslint-disable test-quiet */}\u00a0\n        <b />\n" + end,
			open + "        <i />\n        { }\u00a0\n        <b />\n" + end,
			open + "        <i />\n        {}\u00a0\n        <b />\n" + end},
		{"the only child", open + dead + end, open + end, "const view = <p></p>;\n"},
		{"in a fragment", "const view = (\n    <>\n" + dead + "        <b />\n        <i />\n    </>\n);\n",
			"const view = (\n    <>\n        <b />\n        <i />\n    </>\n);\n", ""},
		{"braces on lines of their own", open + "        <i />\n        {\n            // eslint-disable-next-line " +
			"test-quiet\n        }\n        <b />\n" + end, open + "        <i />\n        <b />\n" + end, ""},
		{"after another comment", open + "        <i />\n        {/* words */ /* eslint-disable test-quiet */}\n" +
			"        <b />\n" + end, open + "        <i />\n        {/* words */  }\n        <b />\n" + end,
			open + "        <i />\n        {/* words */}\n        <b />\n" + end},
		{"before another comment", open + "        <i />\n        {/* eslint-disable test-quiet */ /* words */}\n" +
			"        <b />\n" + end, open + "        <i />\n        {  /* words */}\n        <b />\n" + end,
			open + "        <i />\n        {/* words */}\n        <b />\n" + end},
		{"on the line after another comment", open + "        <i />\n        {\n            /* words */\n" +
			"            /* eslint-disable test-quiet */\n        }\n        <b />\n" + end,
			open + "        <i />\n        {\n            /* words */\n        }\n        <b />\n" + end,
			open + "        <i />\n        {/* words */}\n        <b />\n" + end},
		{"on the line before another comment", open + "        <i />\n        {\n" +
			"            /* eslint-disable test-quiet */\n            /* words */\n        }\n        <b />\n" + end,
			open + "        <i />\n        {\n            /* words */\n        }\n        <b />\n" + end,
			open + "        <i />\n        {/* words */}\n        <b />\n" + end},
		{"a dead one above", open + dead + dead + "        <b />\n        <i />\n" + end,
			open + "        <b />\n        <i />\n" + end, ""},
		{"one that stays above", open + "        {/* eslint-disable-next-line plugin/not-selected */}\n" + dead +
			"        <b />\n" + end,
			open + "        {/* eslint-disable-next-line plugin/not-selected */}\n        { }\n        <b />\n" + end,
			open + "        {/* eslint-disable-next-line plugin/not-selected */}\n" +
				"        {}\n        <b />\n" + end},
		{"one over several lines that stays above",
			open + "        {/* eslint-disable-next-line plugin/not-selected --\n            why */}\n" + dead +
				"        <b />\n" + end,
			open + "        {/* eslint-disable-next-line plugin/not-selected --\n            why */}\n        { }\n" +
				"        <b />\n" + end,
			open + "        {/* eslint-disable-next-line plugin/not-selected --\n            why */}\n        {}\n" +
				"        <b />\n" + end},
		{"braces that are an attribute's value", "const view = (\n    <p\n        id=\n        " +
			"{/* eslint-disable test-quiet */}\n    />\n);\n", "const view = (\n    <p\n        id=\n        { }\n" +
			"    />\n);\n", "const view = <p id={} />;\n"},
		{"braces that are an object", "const view = <p />;\nconst empty =\n{/* eslint-disable test-quiet */}\n;\n",
			"const view = <p />;\nconst empty =\n{ }\n;\n", "const view = <p />;\nconst empty = {};\n"},
	})
}

// A directive over several lines that silences the line below it is no finding, and the fix leaves every byte of the
// file, the code it keeps among them (#zwnbytr).
func TestALiveDirectiveOverSeveralLinesStaysWithItsCode(test *testing.T) {
	test.Parallel()
	const next = "eslint-disable-next-line test-live"
	for _, fixture := range []struct{ name, source string }{
		{"its reason runs on to a second line", "/* " + next + " --\n * the stop is wanted here */\ndebugger;\n"},
		{"it starts on the second line", "/*\n   " + next + " */\ndebugger;\n"},
		{"it starts on the second line, after a star", "/*\n * " + next + " */\ndebugger;\n"},
		{"over three lines", "/* " + next + " --\n * the stop\n * is wanted here */\ndebugger;\n"},
		{"with CRLF line endings", "/* " + next + " --\r\n * the stop is wanted here */\r\ndebugger;\r\n"},
		{"code after it on its last line", "/* " + next + " --\n * why */ a();\ndebugger;\n"},
		{"in JSX braces", "const view = (\n    <p>\n        {/* " + next + " --\n            why */}\n" +
			"        {(() => { debugger; })()}\n    </p>\n);\n"},
	} {
		test.Run(fixture.name, func(test *testing.T) {
			test.Parallel()
			root := test.TempDir()
			if findings := lintDeadRemoval(test, root, fixture.source); len(findings) != 0 {
				test.Errorf("%v reported, want none", diagnosticKeys(findings))
			}
			fixed, fixTextError := edit.FixText(filepath.Join(root, deadRemovalFile(fixture.source)), fixture.source,
				func(_, text string) ([]edit.Proposal, error) {
					return edit.ProposalsFrom(lintDeadRemoval(test, root, text)), nil
				}, 0)
			if fixTextError != nil {
				test.Fatal(fixTextError)
			}
			if fixed.Text != fixture.source {
				test.Errorf("fixed text\n got %q\nwant %q", fixed.Text, fixture.source)
			}
		})
	}
}

// TypeScript's own directives reach past blank lines and line comments, so they silence the same line whether one is
// blank or gone. A block comment stops them, so one above a dead block keeps the block from having a fix.
func TestADeadDirectiveLeavesTypeScriptsDirectivesTheirLine(test *testing.T) {
	test.Parallel()
	const bad = "export const a: number = 'a';\n"
	const deadLine = "// eslint-disable-next-line test-quiet\n"
	const deadBlock = "/* eslint-disable-next-line test-quiet */\n"
	for _, fixture := range []struct {
		name, source, fixed, blockedBy string
		typeErrors                     int
	}{
		{"an expected error over a dead line", "// @ts-expect-error\n" + deadLine + bad, "// @ts-expect-error\n" + bad,
			"", 0},
		{"an expected error over a blank line and a dead one", "// @ts-expect-error\n\n" + deadLine + bad,
			"// @ts-expect-error\n\n" + bad, "", 0},
		{"an ignored error under a dead line", deadBlock + "// @ts-ignore\n" + bad, "// @ts-ignore\n" + bad, "", 0},
		{"an unused ignore over a dead block", "// @ts-ignore\n" + deadBlock + bad, "", "@ts-ignore", 1},
		{"an unused expectation over a dead block", "// @ts-expect-error\n" + deadBlock + bad, "", "@ts-expect-error",
			2},
		{"an unused ignore past a blank line and a comment", "// @ts-ignore\n\n// words\n" + deadBlock + bad, "",
			"@ts-ignore", 1},
		{"an unused ignore over a dead block before a comment",
			"// @ts-ignore\n/* eslint-disable test-quiet */ // words\n" + bad, "", "@ts-ignore", 1},
		{"an unused ignore over a dead block whose last line has code",
			"// @ts-ignore\n/* eslint-disable\n test-quiet */ " + bad, "", "@ts-ignore", 1},
		{"an unused ignore over two dead blocks on one line",
			"// @ts-ignore\n/* eslint-disable test-quiet */ " + deadBlock + bad, "", "@ts-ignore", 1},
		{"an unused ignore over a dead block and one over several lines",
			"// @ts-ignore\n/* eslint-disable test-quiet */ /* eslint-disable\n test-quiet */\n" + bad, "",
			"@ts-ignore", 1},
		{"an ignored error beside a dead block and a comment",
			"// @ts-ignore\n/* eslint-disable test-quiet */ /* words */ " + bad,
			"// @ts-ignore\n  /* words */ " + bad, "", 0},
		{"an ignored error beside a dead block", "// @ts-ignore\n/* eslint-disable test-quiet */ " + bad,
			"// @ts-ignore\n  " + bad, "", 0},
		{"an unused ignore past code", "// @ts-ignore\nexport const b = 1;\n" + deadBlock + bad,
			"// @ts-ignore\nexport const b = 1;\n" + bad, "", 1},
		{"a dead block after code", "// @ts-ignore\nexport const b = 1; " + deadBlock + bad,
			"// @ts-ignore\nexport const b = 1;  \n" + bad, "", 1},
		{"a dead line behind a comment", "// @ts-ignore\n/* words */ " + deadLine + bad,
			"// @ts-ignore\n/* words */ \n" + bad, "", 1},
		{"a dead line over a dead block that stays", "// @ts-ignore\n" + deadBlock + deadLine + bad,
			"// @ts-ignore\n" + deadBlock + "\n" + bad, "@ts-ignore", 1},
	} {
		test.Run(fixture.name, func(test *testing.T) {
			test.Parallel()
			root := test.TempDir()
			fixed, fixTextError := edit.FixText(filepath.Join(root, "main.ts"), fixture.source,
				func(_, text string) ([]edit.Proposal, error) {
					return edit.ProposalsFrom(lintDeadRemoval(test, root, text)), nil
				}, 0)
			if fixTextError != nil {
				test.Fatal(fixTextError)
			}
			want := fixture.fixed
			if want == "" {
				want = fixture.source
			}
			if fixed.Text != want {
				test.Errorf("fixed text\n got %q\nwant %q", fixed.Text, want)
			}
			before, after := typeErrorsOf(test, root, fixture.source), typeErrorsOf(test, root, fixed.Text)
			if before != fixture.typeErrors || after != fixture.typeErrors {
				test.Errorf("%d type errors before the fix and %d after, want %d", before, after, fixture.typeErrors)
			}
			left := lintDeadRemoval(test, root, fixed.Text)
			if fixture.blockedBy == "" {
				if len(left) != 0 {
					test.Errorf("%v left after the fix, want none", diagnosticKeys(left))
				}
				return
			}
			says := "It has no fix, since without it the `" + fixture.blockedBy + "` above would silence type errors " +
				"in the code below."
			if len(left) == 0 {
				test.Error("nothing is left after the fix, want a finding with none")
			}
			for _, finding := range left {
				if len(finding.Fixes) != 0 || !strings.HasSuffix(finding.Message.Description, says) {
					test.Errorf("left after the fix: %+v, want a finding with no fix that says %q", finding, says)
				}
			}
		})
	}
}

// A blank TypeScript doesn't read past keeps an unused `@ts-ignore` from the code, until the formatter takes it out. So
// beside a dead directive or above one it counts for nothing, and the directive has no fix.
func TestABlankBesideADeadDirectiveHidesNoTypeError(test *testing.T) {
	test.Parallel()
	const bad = "export const a: number = 'a';\n"
	const line = "// eslint-disable-next-line test-quiet\n"
	const block = "/* eslint-disable-next-line test-quiet */"
	for _, blank := range []string{"\u00a0", "\u3000", "\f", "\ufeff", "\u200b", "\u0085", " \u00a0\t"} {
		for _, fixture := range []struct {
			name, between string
			// outlivesFormatting is whether the error is still reported once the formatter has been over the file. The
			// formatter alone can bring the ignore to the code in the other two, whatever stays here (#yshjwpg).
			outlivesFormatting bool
		}{
			{"before a block", blank + block + "\n", true},
			{"after a block", block + blank + "\n", false},
			{"before a block and a comment", blank + block + " // words\n", true},
			{"between a block and a comment", block + blank + "// words\n", true},
			{"on a line of its own above a block", blank + "\n" + block + "\n", true},
			{"before a comment above a block", blank + "// words\n" + block + "\n", true},
			{"before a line comment", blank + line, false},
		} {
			test.Run(fmt.Sprintf("%q %s", blank, fixture.name), func(test *testing.T) {
				test.Parallel()
				root := test.TempDir()
				source := "// @ts-ignore\n" + fixture.between + bad
				findings := lintDeadRemoval(test, root, source)
				const says = "It has no fix, since without it the `@ts-ignore`"
				if len(findings) != 1 || len(findings[0].Fixes) != 0 ||
					!strings.Contains(findings[0].Message.Description, says) {
					test.Errorf("%+v, want one finding with no fix that names the ignore", findings)
				}
				if count := typeErrorsOf(test, root, source); count != 1 {
					test.Errorf("%d type errors, want 1, or this shows nothing", count)
				}
				formatted, formatError := javascript.Format("main.ts", source,
					format_testing.StandardForPrinterTests(), nil)
				if formatError != nil {
					test.Fatal(formatError)
				}
				if fixture.outlivesFormatting && typeErrorsOf(test, root, formatted) != 1 {
					test.Errorf("the formatter leaves %q, and no type error is reported", formatted)
				}
			})
		}
	}
}

// What takes a directive's line out and what asks whether it may go agree on what a blank is.
func TestTypeScriptReadsPastEveryBlankAWholeLineMayHold(test *testing.T) {
	test.Parallel()
	for character := range unicode.MaxRune + 1 {
		blank := string(character)
		if text.IsWhitespace(character) && scanner.SkipTrivia(blank, 0) != len(blank) {
			test.Errorf("%q is whitespace to text.WholeLines and code to TypeScript's scanner", blank)
		}
	}
}
