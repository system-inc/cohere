package nexus

import (
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

const longCommentFile = "/repository/source/Thing.ts"

// lineCommentRun builds a run of count line comments followed by a statement.
func lineCommentRun(count int) string {
	var builder strings.Builder
	for index := 0; index < count; index++ {
		builder.WriteString("// line ")
		builder.WriteString(string(rune('a' + index)))
		builder.WriteString("\n")
	}
	builder.WriteString("export const value = 1;\n")
	return builder.String()
}

func TestConsistencyNoLongLineCommentFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
	}{
		{"five lines", lineCommentRun(5)},
		{"nine lines", lineCommentRun(9)},
		{
			"indented run inside a body",
			"export function thing() {\n" +
				"    // one\n    // two\n    // three\n    // four\n    // five\n" +
				"    return 1;\n}\n",
		},
		{
			"a blank comment line does not break the run",
			"// one\n// two\n//\n// four\n// five\nexport const value = 1;\n",
		},
		// cohere's formatter reads a prettier-ignore as an ordinary comment, so it is a fifth line of the run.
		{
			"a prettier-ignore is a line of the run",
			"// one\n// two\n// three\n// four\n// prettier-ignore\nexport const value = 1;\n",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ConsistencyNoLongLineComment, longCommentFile, testCase.sourceText)
			rule_testing.ExpectFindings(test, result, "longLineComment")
		})
	}
}

func TestConsistencyNoLongLineCommentStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		fileName   string
		sourceText string
	}{
		{"four lines is the threshold", longCommentFile, lineCommentRun(4)},
		{"one line", longCommentFile, lineCommentRun(1)},
		{"no comments", longCommentFile, "export const value = 1;\n"},

		// A block comment is already the shape this rule is asking for.
		{
			"a long block comment",
			longCommentFile,
			"/*\n * one\n * two\n * three\n * four\n * five\n * six\n */\nexport const value = 1;\n",
		},

		// A gap breaks the run, so neither half reaches five.
		{
			"blank source line splits the run",
			longCommentFile,
			"// one\n// two\n// three\n\n// four\n// five\n// six\nexport const value = 1;\n",
		},

		// Columns must match. A trailing comment must never join the passage above it.
		{
			"trailing comments do not stack",
			longCommentFile,
			"const a = 1; // one\nconst b = 2; // two\nconst c = 3; // three\nconst d = 4; // four\nconst e = 5; // five\n",
		},

		// The column check in isolation. Every one of these is alone on its line, so the
		// own-line test passes them all and only the differing indentation keeps them apart. The
		// case above cannot prove this: those comments are excluded for sharing a line with code,
		// so the column check never runs and could be deleted without the fixture noticing.
		{
			"a change in indentation breaks the run",
			longCommentFile,
			"// one\n// two\n  // three\n// four\n// five\nexport const value = 1;\n",
		},

		// Folding a directive into a block silently disables it.
		{
			"directives are never folded",
			longCommentFile,
			"// eslint-disable-next-line no-console\n// eslint-disable-next-line no-alert\n" +
				"// @ts-expect-error one\n// @ts-expect-error two\n// cohere-format-ignore\nexport const value = 1;\n",
		},
		// A run of four lines of prose ends at the format ignore under it, bare or with its reason, which a
		// fifth line of prose would have made too long.
		{
			"a format ignore is a directive, never a fifth line of the run",
			longCommentFile,
			"// one\n// two\n// three\n// four\n// cohere-format-ignore\nexport const kept   =   1;\n" +
				"// one\n// two\n// three\n// four\n// cohere-format-ignore: laid out by hand\nexport const also   =   1;\n",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ConsistencyNoLongLineComment, testCase.fileName, testCase.sourceText)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// TestConsistencyNoLongLineCommentFixes pins the rewrite, because a fix that lands wrong destroys
// the comment it was repairing and the finding disappears with it.
// Generated code is held to the rule like hand-written code (#c076xbg):
// the generator writes a block comment, so a finding here is a defect in the generator.
func TestConsistencyNoLongLineCommentHoldsGeneratedFilesToTheRule(test *testing.T) {
	test.Parallel()
	for _, fileName := range []string{
		"/repository/source/generated/Thing.ts",
		"/repository/source/Thing.Generated.ts",
	} {
		result := rule_testing.Run(test, ConsistencyNoLongLineComment, fileName, lineCommentRun(9))
		rule_testing.ExpectFindings(test, result, "longLineComment")
	}
}

func TestConsistencyNoLongLineCommentFixes(test *testing.T) {
	test.Parallel()

	sourceText := "// one\n// two\n// three\n// four\n// five\nexport const value = 1;\n"
	result := rule_testing.Run(test, ConsistencyNoLongLineComment, longCommentFile, sourceText)
	rule_testing.ExpectFindings(test, result, "longLineComment")

	fixes := result.Diagnostics[0].Fixes
	if len(fixes) != 1 {
		test.Fatalf("expected 1 fix, got %d", len(fixes))
	}

	wantText := "/*\n * one\n * two\n * three\n * four\n * five\n */"
	if fixes[0].Text != wantText {
		test.Fatalf("expected:\n%s\ngot:\n%s", wantText, fixes[0].Text)
	}

	// The fix must replace exactly the run and nothing else, or it eats the code after it.
	replaced := sourceText[fixes[0].Range.Pos():fixes[0].Range.End()]
	wantReplaced := "// one\n// two\n// three\n// four\n// five"
	if replaced != wantReplaced {
		test.Fatalf("fix replaces %q, expected %q", replaced, wantReplaced)
	}
}

// TestConsistencyNoLongLineCommentFixPreservesIndentation checks the indented case separately,
// since a fix that resets indentation reformats code it was not asked to touch.
func TestConsistencyNoLongLineCommentFixPreservesIndentation(test *testing.T) {
	test.Parallel()

	sourceText := "export function thing() {\n" +
		"    // one\n    // two\n    // three\n    // four\n    // five\n" +
		"    return 1;\n}\n"
	result := rule_testing.Run(test, ConsistencyNoLongLineComment, longCommentFile, sourceText)
	rule_testing.ExpectFindings(test, result, "longLineComment")

	wantText := "/*\n     * one\n     * two\n     * three\n     * four\n     * five\n     */"
	if result.Diagnostics[0].Fixes[0].Text != wantText {
		test.Fatalf("expected:\n%s\ngot:\n%s", wantText, result.Diagnostics[0].Fixes[0].Text)
	}
}

// proseLines is count line comments of plain words, and proseBlock the block the fix makes of them.
func proseLines(count int) string {
	return strings.Repeat("// words\n", count)
}

func proseBlock(count int) string {
	return "/*\n" + strings.Repeat(" * words\n", count) + " */\n"
}

// commentsAToolReads are line comments that work only as line comments, in every spelling with a reader.
var commentsAToolReads = []string{
	"// cohere-disable-next-line no-eval -- why",
	"// verify-disable-next-line no-eval -- why",
	"// oxlint-disable-next-line no-eval -- why",
	"// eslint-disable-next-line no-eval -- why",
	"//cohere-disable-next-line",
	"// cohere-disable-line no-eval -- why",
	"// cohere-disable no-eval -- why",
	"// oxlint-disable no-eval",
	"// verify-enable no-eval",
	"// eslint-enable",
	"// @ts-ignore why",
	"// @ts-expect-error why",
	"///@ts-ignore",
	"// @ts-nocheck",
	"// @ts-check",
	`/// <reference path="./Globals.d.ts" />`,
	`/// <reference lib="dom" />`,
	"// cohere-format-ignore",
	"// cohere-format-ignore: laid out by hand",
	"// istanbul ignore next",
	"// c8 ignore next",
	"// #region Words",
	"// #endregion",
	"// tslint:disable-next-line:no-eval",
	"//! Name 1.0",
	"// region Words",
	"// endregion",
	"// region names are sorted",
	"//# sourceMappingURL=Thing.js.map",
	`/// <amd-module name="Thing" />`,
	`/// <amd-dependency path="Thing" />`,
	"// deno-lint-ignore no-explicit-any",
	"// deno-lint-ignore-file",
}

// headersOfImports are line comments the import rule writes, or takes for one of its own.
var headersOfImports = []string{"// Dependencies - Local", "// Dependencies", "// Dependency - Nexus"}

// A comment a tool reads stays a line comment wherever it stands in a stack, right above what it stood above, and the
// words over it fold by themselves (#s0ywd50). So does the header of a group of imports (#nhsgb9r).
func TestConsistencyNoLongLineCommentFoldsAroundADirective(test *testing.T) {
	test.Parallel()
	const code = "export const value = 1;\n"
	for _, comment := range slices.Concat(commentsAToolReads, headersOfImports) {
		reachesDown := strings.Contains(comment, "@ts-ignore") || strings.Contains(comment, "@ts-expect-error")
		below := proseBlock(5)
		if reachesDown {
			below = proseLines(5)
		}
		places := []struct{ name, source, fixed string }{
			{"last of five", proseLines(4) + comment + "\n" + code, ""},
			{"first of five", comment + "\n" + proseLines(4) + code, ""},
			{"between two and two", proseLines(2) + comment + "\n" + proseLines(2) + code, ""},
			{"under five", proseLines(5) + comment + "\n" + code, proseBlock(5) + comment + "\n" + code},
			{"over five", comment + "\n" + proseLines(5) + code, comment + "\n" + below + code},
			{"between five and five", proseLines(5) + comment + "\n" + proseLines(5) + code,
				proseBlock(5) + comment + "\n" + below + code},
		}
		for _, place := range places {
			test.Run(place.name+", "+comment, func(test *testing.T) {
				test.Parallel()
				result := rule_testing.Run(test, ConsistencyNoLongLineComment, longCommentFile, place.source)
				if place.fixed == "" {
					rule_testing.ExpectClean(test, result)
					return
				}
				if len(result.Diagnostics) == 0 {
					test.Fatal("the run of five is not reported")
				}
				if place.fixed == place.source {
					expectReportedWithoutAFix(test, result)
					return
				}
				rule_testing.ExpectFixedSource(test, result, place.fixed)
			})
		}
	}
}

// TypeScript looks for a `@ts-ignore` upward from an error, over blank lines and line comments and no further, so a
// block between the two would switch it off (#s0ywd50).
func TestConsistencyNoLongLineCommentLeavesARunATypeScriptDirectiveReachesOver(test *testing.T) {
	test.Parallel()
	const code = "export const value = 1;\n"
	cases := []struct {
		name, above string
		isFixed     bool
	}{
		{"over a blank line", "// @ts-ignore\n\n", false},
		{"over a blank line of spaces", "// @ts-expect-error\n  \n", false},
		{"over a comment in another column", "// @ts-ignore\n  // words\n", false},
		{"from a block", "/* @ts-ignore */\n", false},
		{"from a block's last line", "/*\n * words\n * @ts-ignore */\n", false},
		{"from the end of a line of code", "export const other = 2; // @ts-ignore\n", false},
		{"not over code", "// @ts-ignore\n" + code, true},
		{"not over a block", "// @ts-ignore\n/* words */\n", true},
		{"not from nowhere", "\n\n", true},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			source := testCase.above + proseLines(5) + code
			result := rule_testing.Run(test, ConsistencyNoLongLineComment, longCommentFile, source)
			if testCase.isFixed {
				rule_testing.ExpectFixedSource(test, result, testCase.above+proseBlock(5)+code)
				return
			}
			expectReportedWithoutAFix(test, result)
		})
	}
}

// Words that do nothing in a line comment can do something in a block, and the fix must not begin it (#s0ywd50).
func TestConsistencyNoLongLineCommentNeverWritesADirective(test *testing.T) {
	test.Parallel()
	const code = "export const value = 1;\n"
	cases := []struct {
		name, source, fixed string
	}{
		{"a sentence that opens with a disable", "// eslint-disable no-eval, or so we thought\n" + proseLines(4), ""},
		{"the same under an empty line", "//\n// cohere-disable no-eval, or so we thought\n" + proseLines(3), ""},
		{"a @jsx among the words", proseLines(4) + "// @jsx h\n", ""},
		{"a @jsxImportSource first", "// @jsxImportSource preact\n" + proseLines(4), ""},
		{"the sentence further down", proseLines(4) + "// eslint-disable no-eval, or so we thought\n",
			"/*\n" + strings.Repeat(" * words\n", 4) + " * eslint-disable no-eval, or so we thought\n */\n"},
		{"a biome-ignore, which Biome reads on any line of a block",
			proseLines(4) + "// biome-ignore lint/security/noGlobalEval: why\n",
			"/*\n" + strings.Repeat(" * words\n", 4) + " * biome-ignore lint/security/noGlobalEval: why\n */\n"},
		{"words that are a little off what a tool reads",
			"// ! important\n// regional sales\n// deno-lint-ignored\n//# sourceMap\n/// <amd-modules />\n",
			"/*\n * ! important\n * regional sales\n * deno-lint-ignored\n * # sourceMap\n * / <amd-modules />\n */\n"},
		{"a sentence that opens as a header of imports does", "// Dependencies are listed here\n" + proseLines(4),
			"/*\n * Dependencies are listed here\n" + strings.Repeat(" * words\n", 4) + " */\n"},
		{"everyday notes with a word much like a header's",
			"// dependents hear of it first\n// dependence on order is fine\n// deficiencies - see below\n" +
				"// dependent - and never alone\n// descendants\n",
			"/*\n * dependents hear of it first\n * dependence on order is fine\n * deficiencies - see below\n" +
				" * dependent - and never alone\n * descendants\n */\n"},
		{"a word that is no directive", "// eslint-disabled\n" + proseLines(4),
			"/*\n * eslint-disabled\n" + strings.Repeat(" * words\n", 4) + " */\n"},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ConsistencyNoLongLineComment, longCommentFile, testCase.source+code)
			if testCase.fixed == "" {
				expectReportedWithoutAFix(test, result)
				return
			}
			rule_testing.ExpectFixedSource(test, result, testCase.fixed+code)
		})
	}
}

// expectReportedWithoutAFix fails unless there is one finding and it carries no fix.
func expectReportedWithoutAFix(test *testing.T, result rule_testing.Result) {
	test.Helper()
	rule_testing.ExpectFindings(test, result, "longLineComment")
	if len(result.Diagnostics[0].Fixes) != 0 {
		test.Fatalf("expected no fix, got %q", result.Diagnostics[0].Fixes[0].Text)
	}
}

// TestConsistencyNoLongLineCommentWithholdsUnsafeFix covers the one case the fix must refuse: a
// star-slash in the text would close the block early and change what the rest of the run means.
func TestConsistencyNoLongLineCommentWithholdsUnsafeFix(test *testing.T) {
	test.Parallel()

	sourceText := "// one\n// two\n// a */ sequence\n// four\n// five\nexport const value = 1;\n"
	result := rule_testing.Run(test, ConsistencyNoLongLineComment, longCommentFile, sourceText)
	rule_testing.ExpectFindings(test, result, "longLineComment")

	if len(result.Diagnostics[0].Fixes) != 0 {
		test.Fatalf("expected no fix, got %d", len(result.Diagnostics[0].Fixes))
	}
}

// A run between two tokens where no node starts or ends is folded where it stands.
func TestConsistencyNoLongLineCommentFoldsARunBetweenTokensThatAreNoNodes(test *testing.T) {
	test.Parallel()
	source := "class Shelf<Book>\n// one\n// two\n// three\n// four\n// five\n{ size = 1; }\n"
	result := rule_testing.Run(test, ConsistencyNoLongLineComment, longCommentFile, source)
	rule_testing.ExpectFindings(test, result, "longLineComment")
	rule_testing.ExpectFixedSource(test, result,
		"class Shelf<Book>\n/*\n * one\n * two\n * three\n * four\n * five\n */\n{ size = 1; }\n")
}
