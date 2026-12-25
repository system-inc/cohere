package program_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// partedCodeCase is one file whose comment and code may have shared a line once, and what one round of fixes makes of
// it. An empty fixed is the source as it was. held is the lines of the findings that lose their fix.
type partedCodeCase struct {
	name, source, fixed string
	held                []int
}

// partedCodeRules is deadDirectiveRules with test-marked, which turns each name `marked` into `fixed`, and test-other,
// which turns each `other` into `mended`.
func partedCodeRules() []rule.Rule[rule.NoOptions] {
	renames := func(ruleName string, from string, to string) rule.Rule[rule.NoOptions] {
		return rule.Rule[rule.NoOptions]{
			Name: ruleName,
			Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
				return rule.Listeners{ast.KindIdentifier: func(node *ast.Node) {
					if node.Text() == from {
						start := node.End() - len(from)
						ruleContext.ReportNodeWithFixes(node, rule.Message{Id: from, Description: "Write " + to + "."},
							rule.Fix{Range: node.Loc.WithPos(start), Text: to})
					}
				}}
			},
		}
	}
	return append(deadDirectiveRules(), renames("test-marked", "marked", "fixed"),
		renames("test-other", "other", "mended"))
}

// lintPartedCode is what partedCodeRules find in source.
func lintPartedCode(test *testing.T, root string, source string) []rule.Diagnostic {
	test.Helper()
	return walkDeadDirectiveFixture(test, deadRemovalGraph(test, root, source),
		rule_testing.EntriesOf(test, partedCodeRules()...)).Diagnostics
}

// fixedOnce is source with every fix of findings made in one round.
func fixedOnce(test *testing.T, root string, source string, findings []rule.Diagnostic) string {
	test.Helper()
	fixed, fixTextError := edit.FixText(filepath.Join(root, deadRemovalFile(source)), source,
		func(_, text string) ([]edit.Proposal, error) {
			if text != source {
				return nil, nil
			}
			return edit.ProposalsFrom(findings), nil
		}, 2)
	if fixTextError != nil {
		test.Fatal(fixTextError)
	}
	return fixed.Text
}

// expectPartedCode lints and fixes each source. A held finding says where its comment is, and the comment says where
// its code is.
func expectPartedCode(test *testing.T, cases []partedCodeCase) {
	test.Helper()
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			root := test.TempDir()
			findings := lintPartedCode(test, root, testCase.source)
			var held []int
			comments := 0
			for _, finding := range findings {
				line := strings.Count(testCase.source[:finding.Range.Pos()], "\n") + 1
				if strings.Contains(finding.Words(), "may be meant for this code") {
					held = append(held, line)
					if len(finding.Fixes) > 0 {
						test.Errorf("the finding on line %d says it isn't fixed and has a fix", line)
					}
				}
				if finding.RuleName == "unused-disable" && strings.Contains(finding.Words(), "It covers "+
					"only") {
					comments++
				}
			}
			slices.Sort(held)
			if !slices.Equal(held, testCase.held) {
				test.Errorf("held the findings on lines %v, want %v:\n%+v", held, testCase.held, findings)
			}
			if (comments > 0) != (len(testCase.held) > 0) {
				test.Errorf("%d comments say where their code is, and %d findings are "+
					"held", comments, len(testCase.held))
			}
			want := testCase.fixed
			if want == "" {
				want = testCase.source
			}
			if got := fixedOnce(test, root, testCase.source, findings); got != want {
				test.Errorf("fixed text\n got %q\nwant %q", got, want)
			}
		})
	}
}

// longCall is a call broken over two lines with columns of code in front of its second argument.
func longCall(columns int) string {
	opening, sign := "first('", "', "
	return opening + strings.Repeat("a", columns-len(opening)-len(sign)) + "',\n    marked,\n);\n"
}

// TestAStaleDisableCommentIsTakenOut: a comment that no formatting can have parted from the finding goes by itself, and
// the finding is fixed, as for any stale comment.
func TestAStaleDisableCommentIsTakenOut(test *testing.T) {
	test.Parallel()
	next := "// cohere-disable-next-line test-marked -- kept\n"
	line := "// cohere-disable-line test-marked -- kept\n"
	expectPartedCode(test, []partedCodeCase{
		{name: "over a function with a blank line before the finding",
			source: next + "function long(): void {\n    first();\n\n    marked();\n}\n",
			fixed:  "function long(): void {\n    first();\n\n    fixed();\n}\n"},
		{name: "over a function with a blank line that has spaces in it",
			source: next + "function long(): void {\n    first();\n   \t\n    marked();\n}\n",
			fixed:  "function long(): void {\n    first();\n   \t\n    fixed();\n}\n"},
		{name: "with a blank line and Windows line endings",
			source: "// cohere-disable-next-line test-marked\r\nif(first()) {\r\n    second();\r\n\r\n    " +
				"marked();\r\n}\r\n",
			fixed: "if(first()) {\r\n    second();\r\n\r\n    fixed();\r\n}\r\n"},
		{name: "over a function with a line comment before the finding",
			source: next + "function long(): void {\n    first(); // words\n    marked();\n}\n",
			fixed:  "function long(): void {\n    first(); // words\n    fixed();\n}\n"},
		{name: "with a comment over two lines before the finding",
			source: next + "function long(): void {\n    /* words\n    and more */\n    marked();\n}\n",
			fixed:  "function long(): void {\n    /* words\n    and more */\n    fixed();\n}\n"},
		{name: "above another comment, with the finding in the element before",
			source: "const view = (\n    <main>\n        <b title={marked}>one</b>\n        {/* " +
				"cohere-disable-next-line " +
				"test-marked -- kept */}\n        {/* words */}\n        <i>two</i>\n    </main>\n);\n",
			fixed: "const view = (\n    <main>\n        <b title={fixed}>one</b>\n        {/* words */}\n        " +
				"<i>two</i>\n    </main>\n);\n"},
		{name: "above another comment, with the finding in the opening tag",
			source: "const view = (\n    <main title={marked}>\n        {/* cohere-disable-next-line test-marked -- " +
				"kept */}\n" +
				"        {/* words */}\n        <i>two</i>\n    </main>\n);\n",
			fixed: "const view = (\n    <main title={fixed}>\n        {/* words */}\n        <i>two</i>\n    " +
				"</main>\n);\n"},
		{name: "behind another comment behind the code",
			source: "if(first()) {\n    second();\n} /* words */ " + line + "marked();\n",
			fixed:  "if(first()) {\n    second();\n} /* words */ \nfixed();\n"},
		{name: "behind another comment and a blank line in the code",
			source: "if(first()) {\n    marked();\n\n    second();\n} /* words */ " + line,
			fixed:  "if(first()) {\n    fixed();\n\n    second();\n} /* words */ \n"},
		{name: "in front of another comment behind the code",
			source: "second(); /* cohere-disable-line test-marked -- kept */ /* words */\nmarked();\n",
			fixed:  "second();   /* words */\nfixed();\n"},
		{name: "with more code than a line holds before the finding",
			source: next + longCall(241), fixed: strings.Replace(longCall(241), "marked", "fixed", 1)},
		{name: "under the statement with the finding",
			source: "if(first()) {\n    marked();\n}\n" + next + "second();\n",
			fixed:  "if(first()) {\n    fixed();\n}\nsecond();\n"},
		{name: "over another rule's finding",
			source: next + "if(first()) {\n    other();\n}\n", fixed: "if(first()) {\n    mended();\n}\n"},
		{name: "over the end of a block",
			source: "if(first()) {\n    second();\n    " + next + "}\nmarked();\n",
			fixed:  "if(first()) {\n    second();\n}\nfixed();\n"},
		{name: "over the end of an element before the one with the finding",
			source: "export const view = (\n    <div>\n        <b>\n            {/* cohere-disable-next-line " +
				"test-marked */}\n" +
				"        </b>\n        <i title={marked}></i>\n    </div>\n);\n",
			fixed: "export const view = (\n    <div>\n        <b>\n        </b>\n        <i title={fixed}></i>\n    " +
				"</div>\n);\n"},
		{name: "over the end of an element with no children",
			source: "export const view = (\n    <div>\n        <b\n            id=\"first\"\n            " + next +
				"        />\n        <i title={marked}></i>\n    </div>\n);\n",
			fixed: "export const view = (\n    <div>\n        <b\n            id=\"first\"\n        />\n" +
				"        <i title={fixed}></i>\n    </div>\n);\n"},
		{name: "over the end of the opening tag before the one with the finding",
			source: "export const view = (\n    <div>\n        <b\n            id=\"first\"\n            " + next +
				"        >\n            words\n        </b>\n        <i title={marked}></i>\n    </div>\n);\n",
			fixed: "export const view = (\n    <div>\n        <b\n            id=\"first\"\n        >\n            " +
				"words\n" +
				"        </b>\n        <i title={fixed}></i>\n    </div>\n);\n"},
		{name: "over the end of a class member before the one with the finding",
			source: "class Holder {\n    first(): void {\n        second();\n        " + next +
				"    }\n    third(): void {\n        marked();\n    }\n}\n",
			fixed: "class Holder {\n    first(): void {\n        second();\n    }\n    third(): void {\n        " +
				"fixed();\n" +
				"    }\n}\n"},
		{name: "that opens a range which ends before the finding",
			source: "other(); // cohere-disable-line test-other\n/* cohere-disable test-marked */ if(first()) {\n" +
				"    /* cohere-enable test-marked */\n    marked();\n}\n",
			fixed: "other(); // cohere-disable-line test-other\n  if(first()) {\n" +
				"    /* cohere-enable test-marked */\n    fixed();\n}\n"},
		{name: "after a property and not the one before it",
			source: "export const value = {\n    first: [\n        marked,\n    ],\n" +
				"    second: 2, // cohere-disable-line test-marked\n};\n",
			fixed: "export const value = {\n    first: [\n        fixed,\n    ],\n    second: 2, \n};\n"},
		{name: "over an empty line",
			source: next + "\nmarked();\n", fixed: "fixed();\n"},
		{name: "over a property before the one with the finding",
			source: "export const value = {\n    " + next + "    first: 1,\n    second: [\n        marked,\n    " +
				"],\n};\n",
			fixed: "export const value = {\n    first: 1,\n    second: [\n        fixed,\n    ],\n};\n"},
		{name: "after a statement and not the one before it",
			source: "marked();\nfirst(); // cohere-disable-line test-marked\n", fixed: "fixed();\nfirst(); \n"},
		{name: "after a brace, over the finding",
			source: "if(first()) { // cohere-disable-line test-marked\n    marked();\n}\n",
			fixed:  "if(first()) { \n    fixed();\n}\n"},
		{name: "after a function with a blank line behind the finding",
			source: "function long(): void {\n    marked();\n\n    first();\n} // cohere-disable-line test-marked\n",
			fixed:  "function long(): void {\n    fixed();\n\n    first();\n} \n"},
		{name: "in braces, with a blank line between it and the element before it",
			source: "export const view = (\n    <div>\n        <b title={marked}></b>\n\n" +
				"        {/* cohere-disable-line test-marked */}\n    </div>\n);\n",
			fixed: "export const view = (\n    <div>\n        <b title={fixed}></b>\n\n    </div>\n);\n"},
		{name: "in braces, past the element beside it",
			source: "export const view = (\n    <div>\n        <b title={marked}></b>\n        <i></i>\n" +
				"        {/* cohere-disable-line test-marked */}\n    </div>\n);\n",
			fixed: "export const view = (\n    <div>\n        <b title={fixed}></b>\n        <i></i>\n    " +
				"</div>\n);\n"},
		{name: "alone on its line in a block, but not first",
			source: "if(first(marked)) {\n    second();\n    " + line + "}\n",
			fixed:  "if(first(fixed)) {\n    second();\n}\n"},
		{name: "first in a block, over the finding",
			source: "if(first()) {\n    " + line + "    marked();\n}\n", fixed: "if(first()) {\n    fixed();\n}\n"},
		{name: "first in a block, below a blank line",
			source: "if(first(marked)) {\n\n    " + line + "    second();\n}\n",
			fixed:  "if(first(fixed)) {\n\n    second();\n}\n"},
		{name: "first in an `else`, and not the condition",
			source: "if(first(marked)) {\n    second();\n}\nelse {\n    " + line + "    second();\n}\n",
			fixed:  "if(first(fixed)) {\n    second();\n}\nelse {\n    second();\n}\n"},
		{name: "first in a property, and not the one before it",
			source: "export const value = {\n    first: marked,\n    second: {\n        " + line +
				"        size: 1,\n    },\n};\n",
			fixed: "export const value = {\n    first: fixed,\n    second: {\n        size: 1,\n    },\n};\n"},
		{name: "first in an array's element, and not the one before it",
			source: "export const values = [\n    marked,\n    {\n        " + line + "        size: 1,\n    },\n];\n",
			fixed:  "export const values = [\n    fixed,\n    {\n        size: 1,\n    },\n];\n"},
		{name: "first in a class member, and not the one before it",
			source: "class Holder {\n    first = marked;\n    constructor() {\n        " + line +
				"        third();\n    }\n}\n",
			fixed: "class Holder {\n    first = fixed;\n    constructor() {\n        third();\n    }\n}\n"},
		{name: "first in an element's handler, and not the attribute before it",
			source: "export const view = (\n    <b\n        title={marked}\n        onClick={() => {\n            " +
				"" + line +
				"            second();\n        }}\n    ></b>\n);\n",
			fixed: "export const view = (\n    <b\n        title={fixed}\n        onClick={() => {\n" +
				"            second();\n        }}\n    ></b>\n);\n"},
		{name: "first in an element, and not the element before it",
			source: "export const view = (\n    <div>\n        <i title={marked}></i>\n        <b>\n" +
				"            {/* cohere-disable-line test-marked */}\n            <u></u>\n        </b>\n    " +
				"</div>\n);\n",
			fixed: "export const view = (\n    <div>\n        <i title={fixed}></i>\n        <b>\n" +
				"            <u></u>\n        </b>\n    </div>\n);\n"},
		{name: "alone on its line, for its own line",
			source: "if(first()) {\n    marked();\n}\n// cohere-disable-line test-marked\n",
			fixed:  "if(first()) {\n    fixed();\n}\n"},
	})
}

// TestADisableCommentPartedFromItsCodeKeepsIt: a comment whose code moved to another line when its statement was broken
// up stays, and so does the code.
func TestADisableCommentPartedFromItsCodeKeepsIt(test *testing.T) {
	test.Parallel()
	next := "// cohere-disable-next-line test-marked -- kept\n"
	line := "// cohere-disable-line test-marked -- kept\n"
	expectPartedCode(test, []partedCodeCase{
		{name: "in the second element of the line",
			source: "const view = (\n    <main>\n        {/* cohere-disable-next-line test-marked -- kept */}\n     " +
				"   " +
				"<b>one</b> <i title={first(\n            marked,\n        )}>two</i>\n    </main>\n);\n",
			held: []int{5}},
		{name: "in a block", source: next + "if(first()) {\n    marked();\n}\n", held: []int{3}},
		{name: "in a block with Windows line endings",
			source: "// cohere-disable-next-line test-marked\r\nif(first()) {\r\n    marked();\r\n}\r\n",
			held:   []int{3}},
		{name: "under a block comment",
			source: "/* cohere-disable-next-line test-marked */\nif(first()) {\n    marked();\n}\n", held: []int{3}},
		{name: "past a comment on one line",
			source: next + "if(first()) {\n    /* words */ marked();\n}\n", held: []int{3}},
		{name: "in a chain", source: next + "first()\n    .second()\n    .third(marked);\n", held: []int{4}},
		{name: "in an argument",
			source: "first(\n    " + next + "    second(\n        marked,\n    ),\n);\n", held: []int{4}},
		{name: "in a property",
			source: "export const value = {\n    " + next + "    first: [\n        marked,\n    ],\n};\n",
			held:   []int{4}},
		{name: "in a class member",
			source: "class Holder {\n    " + next + "    first(): void {\n        marked();\n    }\n}\n",
			held:   []int{4}},
		{name: "after a word in the middle of a statement",
			source: "if(first()) {\n    second();\n}\n" + next + "else {\n    marked();\n}\n", held: []int{6}},
		{name: "after the end of a block in the middle of a statement",
			source: "if(first()) {\n    second();\n    " + next + "} else {\n    marked();\n}\n", held: []int{5}},
		{name: "after a sign in the middle of a chain",
			source: "first()\n    " + next + "    .second()\n    .third(marked);\n", held: []int{4}},
		{name: "with as much code as a line holds", source: next + longCall(240), held: []int{3}},
		{name: "twice", source: next + "if(first()) {\n    marked();\n}\nelse {\n    marked();\n}\n",
			held: []int{3, 6}},
		{name: "in an element",
			source: "export const view = (\n    <div>\n        {/* cohere-disable-next-line test-marked */}\n" +
				"        <section>\n            <b title={marked}></b>\n        </section>\n    </div>\n);\n",
			held: []int{5}},
		{name: "in an element before the comment",
			source: "export const view = (\n    <div>\n        <section>\n            <b title={marked}></b>\n" +
				"        </section>{/* cohere-disable-line test-marked */}\n    </div>\n);\n", held: []int{4}},
		{name: "in an element before the comment, each on a line of its own",
			source: "export const view = (\n    <div>\n        <section>\n            <b title={marked}></b>\n" +
				"        </section>{' '}\n        {/* cohere-disable-line test-marked */}\n    </div>\n);\n",
			held: []int{4}},
		{name: "in an element after the comment, each on a line of its own",
			source: "export const view = (\n    <div>\n        {/* cohere-disable-line test-marked */}{' '}\n" +
				"        <section>\n            <b title={marked}></b>\n        </section>\n    </div>\n);\n",
			held: []int{5}},
		{name: "in the opening tag before the comment",
			source: "export const view = (\n    <div\n        title={marked}\n    >{/* cohere-disable-line " +
				"test-marked */}\n" +
				"        <b></b>\n    </div>\n);\n", held: []int{3}},
		{name: "in a block after the comment",
			source: "/* cohere-disable-line test-marked */ if(first()) {\n    marked();\n}\n", held: []int{2}},
		{name: "on both sides of the comment",
			source: "first(\n    marked,\n).second(/* cohere-disable-line test-marked */ third(\n    marked,\n));\n",
			held:   []int{2, 4}},
		{name: "in a block before the comment",
			source: "if(first()) {\n    marked();\n} // cohere-disable-line test-marked\n", held: []int{2}},
		{name: "in a property before the comment",
			source: "export const value = {\n    first: [\n        marked,\n    ], // cohere-disable-line " +
				"test-marked\n};\n",
			held: []int{3}},
		{name: "in the condition before a comment after the brace",
			source: "if(\n    marked\n) { // cohere-disable-line test-marked\n    first();\n}\n", held: []int{2}},
		{name: "in the condition of the block the comment is first in",
			source: "if(first(marked)) {\n    " + line + "    second();\n}\n", held: []int{1}},
		{name: "in the condition of an `else if`, in front of the block's first code",
			source: "if(first()) {\n    second();\n}\nelse if(first(marked)) {\n" +
				"    /* cohere-disable-line test-marked */ second();\n}\n", held: []int{4}},
		{name: "in the head of a loop", source: "while(first(marked)) {\n    " + line + "    second();\n}\n",
			held: []int{1}},
		{name: "in the head of a function, over several lines",
			source: "function first(\n    one: number,\n    two = marked,\n): void {\n    " + line + "    " +
				"second();\n}\n",
			held: []int{3}},
		{name: "in the head of a method",
			source: "class Holder {\n    first(one = marked): void {\n        " + line + "        second();\n    " +
				"}\n}\n",
			held: []int{2}},
		{name: "in the head of an arrow function",
			source: "export const first = (one = marked) => {\n    " + line + "    second(one);\n};\n", held: []int{1}},
		{name: "in a call whose function the comment is first in",
			source: "first(marked, () => {\n    " + line + "    second();\n});\n", held: []int{1}},
		{name: "in a call whose object the comment is first in",
			source: "first(marked, {\n    " + line + "    size: 1,\n});\n", held: []int{1}},
		{name: "in a call whose array the comment is first in",
			source: "first(marked, [\n    " + line + "    1,\n]);\n", held: []int{1}},
		{name: "in a call whose arguments the comment is first in",
			source: "first(marked).second(\n    " + line + "    1,\n);\n", held: []int{1}},
		{name: "in the opening tag, where the comment is the first child",
			source: "export const view = (\n    <div title={marked}>\n        {/* cohere-disable-line test-marked " +
				"*/}\n" +
				"        <b></b>\n    </div>\n);\n", held: []int{2}},
		{name: "between two comments that may each be for it",
			source: next + "if(first()) {\n    marked();\n} // cohere-disable-line test-marked\n", held: []int{3}},
		{name: "from a comment that names no rule",
			source: "// cohere-disable-next-line\nif(first()) {\n    marked(other);\n}\n", held: []int{3, 3}},
		{name: "from a comment that still silences another rule",
			source: "// cohere-disable-next-line test-marked, test-other\nif(other()) {\n    marked();\n}\n",
			held:   []int{3}},
		{name: "from a comment with another name that is stale",
			source: "// cohere-disable-next-line test-quiet, test-marked\nif(first()) {\n    marked();\n}\n",
			fixed:  "// cohere-disable-next-line test-marked\nif(first()) {\n    marked();\n}\n", held: []int{3}},
		{name: "beside another rule's finding, which is fixed",
			source: next + "if(first()) {\n    marked(other);\n}\n",
			fixed:  next + "if(first()) {\n    marked(mended);\n}\n", held: []int{3}},
		{name: "beside a finding out of the comment's reach, which is fixed",
			source: next + "if(first()) {\n    marked();\n\n    marked();\n}\n",
			fixed:  next + "if(first()) {\n    marked();\n\n    fixed();\n}\n", held: []int{3}},
	})
}

// TestPartedCodeStillOpen is the code that is lost today, so nobody takes it for covered. A row that turns red because
// its code is kept has been closed, and belongs in the test above.
func TestPartedCodeStillOpen(test *testing.T) {
	test.Parallel()
	next := "// cohere-disable-next-line test-marked -- kept\n"
	expectPartedCode(test, []partedCodeCase{
		{name: "open, two statements that stood on one line",
			source: next + "first();\nmarked();\n", fixed: "first();\nfixed();\n"},
		{name: "open, code from a line of more than 240 columns",
			source: next + longCall(300), fixed: strings.Replace(longCall(300), "marked", "fixed", 1)},
		{name: "open, a comment that still silences one finding of the rule",
			source: next + "if(marked()) {\n    marked();\n}\n", fixed: next + "if(marked()) {\n    fixed();\n}\n"},
		{name: "open, a comment that names no rule and still silences a finding",
			source: "// cohere-disable-next-line\nif(other()) {\n    marked();\n}\n",
			fixed:  "// cohere-disable-next-line\nif(other()) {\n    fixed();\n}\n"},
	})
}

// TestPartedCodeSaysWhatToDo is the words a person reads. The comment and each finding say what to do alike.
func TestPartedCodeSaysWhatToDo(test *testing.T) {
	test.Parallel()
	const stale = " If the comment is stale, delete it."
	const neither = " Until then, --fix changes neither."
	const none = " Until then, --fix changes none of them."
	view := func(children string) string {
		return "export const view = (\n    <div>\n" + children + "    </div>\n);\n"
	}
	for _, testCase := range []struct {
		name, source string
		// comment is what the comment's finding says of where the code is, code what a finding says of the comment, and
		// both what each of them ends with.
		comment, code, both string
	}{
		{name: "a comment above", source: "// cohere-disable-next-line test-marked\nif(first()) {\n    marked();\n}\n",
			comment: "It covers only line 2, and line 3 has a finding it may be meant for. ",
			code: "Write fixed. The disable comment on line 1 may be meant for this code, but it covers only " +
				"line 2. ",
			both: "To keep the code as it is, move the comment to the line above it." + stale + neither},
		{name: "a comment behind", source: "if(first()) {\n    marked();\n} // cohere-disable-line test-marked\n",
			comment: "It covers only line 3, and line 2 has a finding it may be meant for. ",
			code: "Write fixed. The disable comment on line 3 may be meant for this code, but it covers only " +
				"line 3. ",
			both: "To keep the code as it is, move the comment to the line above it, as a disable-next-line comment." +
				stale + neither},
		{name: "a message with no full stop",
			source:  "// cohere-disable-next-line test-live\nif(first()) {\n    debugger;\n}\n",
			comment: "It covers only line 2, and line 3 has a finding it may be meant for. ",
			code:    "debugger. The disable comment on line 1 may be meant for this code, but it covers only line 2. ",
			both:    "To keep the code as it is, move the comment to the line above it." + stale + neither},
		{name: "code on three lines",
			source: "// cohere-disable-next-line test-marked\nfirst(\n    marked,\n    marked,\n    second,\n    " +
				"marked,\n" +
				");\n",
			comment: "It covers only line 2, and lines 3, 4 and 6 have findings it may be meant for. ",
			code: "Write fixed. The disable comment on line 1 may be meant for this code, but it covers only " +
				"line 2. ",
			both: "To keep the code as it is, write the comment above each of lines 3, 4 and 6 instead." + stale +
				none},
		{name: "from code to an element",
			source: "// cohere-disable-next-line test-marked\n" +
				view("        <b title={marked}></b>\n"),
			comment: "It covers only line 2, and line 4 has a finding it may be meant for. ",
			code: "Write fixed. The disable comment on line 1 may be meant for this code, but it covers only " +
				"line 2. ",
			both: "To keep the code as it is, move the comment to the line above it, written as `{/* ... " +
				"*/}`." + stale +
				neither},
		{name: "from an element to code",
			source: view("        {/* cohere-disable-next-line test-marked */}\n        <b\n            " +
				"title={marked}\n" +
				"        ></b>\n"),
			comment: "It covers only line 4, and line 5 has a finding it may be meant for. ",
			code: "Write fixed. The disable comment on line 3 may be meant for this code, but it covers only " +
				"line 4. ",
			both: "To keep the code as it is, move the comment to the line above it, without " +
				"braces." + stale + neither},
		{name: "from behind an element to one",
			source: view("        <i>\n            <b title={marked}></b>\n        </i>\n" +
				"        {/* cohere-disable-line test-marked */}\n"),
			comment: "It covers only line 6, and line 4 has a finding it may be meant for. ",
			code: "Write fixed. The disable comment on line 6 may be meant for this code, but it covers only " +
				"line 6. ",
			both: "To keep the code as it is, move the comment to the line above it, as a disable-next-line comment." +
				stale + neither},
		{name: "from code to an element and code",
			source: "// cohere-disable-next-line test-marked\nexport const view = first(\n    marked,\n    <div>\n" +
				"        <b title={marked}></b>\n    </div>,\n);\n",
			comment: "It covers only line 2, and lines 3 and 5 have findings it may be meant for. ",
			code: "Write fixed. The disable comment on line 1 may be meant for this code, but it covers only " +
				"line 2. ",
			both: "To keep the code as it is, write the comment above each of lines 3 and 5 instead, written as " +
				"`{/* ... */}` where it stands among elements." + stale + none},
		{name: "from an element to an element and code",
			source: view("        {/* cohere-disable-next-line test-marked */}\n        <i\n            " +
				"title={marked}\n" +
				"        >\n            <b title={marked}></b>\n        </i>\n"),
			comment: "It covers only line 4, and lines 5 and 7 have findings it may be meant for. ",
			code: "Write fixed. The disable comment on line 3 may be meant for this code, but it covers only " +
				"line 4. ",
			both: "To keep the code as it is, write the comment above each of lines 5 and 7 instead, without braces " +
				"where it stands in code." + stale + none},
		{name: "a comment in use",
			source:  "// cohere-disable-next-line test-marked, test-other\nif(other()) {\n    marked();\n}\n",
			comment: "It covers only line 2, and line 3 has a finding it may be meant for. ",
			code: "Write fixed. The disable comment on line 1 may be meant for this code, but it covers only " +
				"line 2. ",
			both: "To keep the code as it is, write another for test-marked on the line above it. If the comment " +
				"isn't " +
				"meant for it, take test-marked out of the comment." + neither},
		{name: "a comment in use, for two rules on three lines",
			source: "// cohere-disable-next-line test-marked, test-other, test-live\nif(other()) {\n    marked();\n" +
				"    debugger;\n    marked();\n}\n",
			comment: "It covers only line 2, and lines 3, 4 and 5 have findings it may be meant for. ",
			code: "Write fixed. The disable comment on line 1 may be meant for this code, but it covers only " +
				"line 2. ",
			both: "To keep the code as it is, write another for test-marked, test-live above each of lines 3, 4 and " +
				"5. If " +
				"the comment isn't meant for it, take test-marked, test-live out of the comment." + none},
		{name: "code twice on one line",
			source:  "// cohere-disable-next-line test-marked\nif(first()) {\n    marked(marked);\n}\n",
			comment: "It covers only line 2, and line 3 has a finding it may be meant for. ",
			code: "Write fixed. The disable comment on line 1 may be meant for this code, but it covers only " +
				"line 2. ",
			both: "To keep the code as it is, move the comment to the line above it." + stale + neither},
		{name: "code in a later line of a template",
			source:  "// cohere-disable-next-line test-marked\nfirst(`one\n${marked}`);\n",
			comment: "It covers only line 2, and line 3 has a finding it may be meant for. ",
			code: "Write fixed. The disable comment on line 1 may be meant for this code, but it covers only " +
				"line 2. ",
			both: "To keep the code as it is, write `/* cohere-disable test-marked -- why */` on a line above the " +
				"whole statement it is in and its comments, and `/* cohere-enable test-marked -- why */` on a line " +
				"below " +
				"that statement, in place of the comment." + stale + neither},
		{name: "code in the first line of a template",
			source:  "// cohere-disable-next-line test-marked\nfirst(\n    `${marked}\n`,\n);\n",
			comment: "It covers only line 2, and line 3 has a finding it may be meant for. ",
			code: "Write fixed. The disable comment on line 1 may be meant for this code, but it covers only " +
				"line 2. ",
			both: "To keep the code as it is, move the comment to the line above it." + stale + neither},
		{name: "code behind an attribute of two lines",
			source: "// cohere-disable-next-line test-marked\n" + view("        <b id=\"one\ntwo\" "+
				"title={marked}></b>\n"),
			comment: "It covers only line 2, and line 5 has a finding it may be meant for. ",
			code: "Write fixed. The disable comment on line 1 may be meant for this code, but it covers only " +
				"line 2. ",
			both: "To keep the code as it is, write `/* cohere-disable test-marked -- why */` on a line above the " +
				"whole statement it is in and its comments, and `/* cohere-enable test-marked -- why */` on a line " +
				"below " +
				"that statement, in place of the comment." + stale + neither},
		{name: "code between two lines of words",
			source: "// cohere-disable-next-line test-marked\n" + view("        some words\n        and more <b "+
				"title={marked}></b>\n"),
			comment: "It covers only line 2, and line 5 has a finding it may be meant for. ",
			code: "Write fixed. The disable comment on line 1 may be meant for this code, but it covers only " +
				"line 2. ",
			both: "To keep the code as it is, write `/* cohere-disable test-marked -- why */` on a line above the " +
				"whole statement it is in and its comments, and `/* cohere-enable test-marked -- why */` on a line " +
				"below " +
				"that statement, in place of the comment." + stale + neither},
		{name: "code below words",
			source: "// cohere-disable-next-line test-marked\n" + view("        some words\n        <b "+
				"title={marked}></b>\n"),
			comment: "It covers only line 2, and line 5 has a finding it may be meant for. ",
			code: "Write fixed. The disable comment on line 1 may be meant for this code, but it covers only " +
				"line 2. ",
			both: "To keep the code as it is, move the comment to the line above it, written as `{/* ... " +
				"*/}`." + stale + neither},
		{name: "code behind the first words",
			source:  "// cohere-disable-next-line test-marked\n" + view("        some words <b title={marked}></b>\n"),
			comment: "It covers only line 2, and line 4 has a finding it may be meant for. ",
			code: "Write fixed. The disable comment on line 1 may be meant for this code, but it covers only " +
				"line 2. ",
			both: "To keep the code as it is, move the comment to the line above it, written as `{/* ... " +
				"*/}`." + stale + neither},
		{name: "code in a template and out of one",
			source: "// cohere-disable-next-line test-marked\nif(first()) {\n    marked();\n    " +
				"first(`one\n${marked}`);\n}\n",
			comment: "It covers only line 2, and lines 3 and 5 have findings it may be meant for. ",
			code: "Write fixed. The disable comment on line 1 may be meant for this code, but it covers only " +
				"line 2. ",
			both: "To keep the code as it is, write `/* cohere-disable test-marked -- why */` on a line above the " +
				"first of the statements they are in and its comments, and `/* cohere-enable test-marked -- why */` " +
				"on a " +
				"line below the last, in place of the comment." + stale + none},
		{name: "code in a template, below a comment in use",
			source: "// cohere-disable-next-line test-marked, test-other\nif(other()) {\n    " +
				"first(`one\n${marked}`);\n}\n",
			comment: "It covers only line 2, and line 4 has a finding it may be meant for. ",
			code: "Write fixed. The disable comment on line 1 may be meant for this code, but it covers only " +
				"line 2. ",
			both: "To keep the code as it is, write `/* cohere-disable test-marked -- why */` on a line above the " +
				"whole statement it is in and its comments, and `/* cohere-enable test-marked -- why */` on a line " +
				"below " +
				"that statement. If the comment isn't meant for it, take test-marked out of the comment." + neither},
		{name: "a line separator in a string",
			source:  "// cohere-disable-next-line test-marked\nfirst(\n    'one\u2028two',\n    marked,\n);\n",
			comment: "It covers only line 2, and line 5 has a finding it may be meant for. ",
			code: "Write fixed. The disable comment on line 1 may be meant for this code, but it covers only " +
				"line 2. ",
			both: "To keep the code as it is, move the comment to the line above it." + stale + neither},
		{name: "a line separator above the comment",
			source: "first('one\u2028two');\n// cohere-disable-next-line test-marked\nif(first()) {\n    " +
				"marked();\n}\n",
			comment: "It covers only line 4, and line 5 has a finding it may be meant for. ",
			code: "Write fixed. The disable comment on line 3 may be meant for this code, but it covers only " +
				"line 4. ",
			both: "To keep the code as it is, move the comment to the line above it." + stale + neither},
		{name: "code below a comment in use",
			source: "// cohere-disable-next-line test-other\nother(marked,\n    second,\n); // cohere-disable-line " +
				"test-marked\n",
			comment: "It covers only line 4, and line 2 has a finding it may be meant for. ",
			code: "Write fixed. The disable comment on line 4 may be meant for this code, but it covers only " +
				"line 4. ",
			both: "To keep the code as it is, move the comment to the line above it, as a disable-next-line " +
				"comment. Only one such comment can cover a line, so the one for line 2 has to name test-marked, " +
				"test-other." + stale + neither},
		{name: "code behind a template of two lines",
			source:  "// cohere-disable-next-line test-marked\nfirst(`one\ntwo`, marked);\n",
			comment: "It covers only line 2, and line 3 has a finding it may be meant for. ",
			code: "Write fixed. The disable comment on line 1 may be meant for this code, but it covers only " +
				"line 2. ",
			both: "To keep the code as it is, write `/* cohere-disable test-marked -- why */` on a line above the " +
				"whole statement it is in and its comments, and `/* cohere-enable test-marked -- why */` on a line " +
				"below " +
				"that statement, in place of the comment." + stale + neither},
		{name: "code behind the last part of a template",
			source:  "// cohere-disable-next-line test-marked\nfirst(`${second}\ntwo`, marked);\n",
			comment: "It covers only line 2, and line 3 has a finding it may be meant for. ",
			code: "Write fixed. The disable comment on line 1 may be meant for this code, but it covers only " +
				"line 2. ",
			both: "To keep the code as it is, write `/* cohere-disable test-marked -- why */` on a line above the " +
				"whole statement it is in and its comments, and `/* cohere-enable test-marked -- why */` on a line " +
				"below " +
				"that statement, in place of the comment." + stale + neither},
		{name: "code behind the middle of a template",
			source:  "// cohere-disable-next-line test-marked\nfirst(`${second}\n${marked}`);\n",
			comment: "It covers only line 2, and line 3 has a finding it may be meant for. ",
			code: "Write fixed. The disable comment on line 1 may be meant for this code, but it covers only " +
				"line 2. ",
			both: "To keep the code as it is, write `/* cohere-disable test-marked -- why */` on a line above the " +
				"whole statement it is in and its comments, and `/* cohere-enable test-marked -- why */` on a line " +
				"below " +
				"that statement, in place of the comment." + stale + neither},
		{name: "code beside a comment in use on its line",
			source: "// cohere-disable-next-line test-marked\nif(first()) {\n    other(marked); /* " +
				"cohere-disable-line test-other */\n}\n",
			comment: "It covers only line 2, and line 3 has a finding it may be meant for. ",
			code: "Write fixed. The disable comment on line 1 may be meant for this code, but it covers only " +
				"line 2. ",
			both: "To keep the code as it is, move the comment to the line above it." + stale + neither},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			var saysOfCode bool
			comments := 0
			for _, finding := range lintPartedCode(test, test.TempDir(), testCase.source) {
				if finding.RuleName == "unused-disable" {
					comments++
					if finding.Parted != testCase.comment+testCase.both {
						test.Errorf("the comment says\n got %q\nwant "+
							"%q", finding.Parted, testCase.comment+testCase.both)
					}
					continue
				}
				saysOfCode = saysOfCode || finding.Words() == testCase.code+testCase.both
				if !strings.HasSuffix(finding.Words(), testCase.both) {
					test.Errorf("a finding and its comment differ on what to do: %q", finding.Words())
				}
			}
			if comments != 1 || !saysOfCode {
				test.Errorf("%d comments reported, and it is %t that a finding says %q", comments, saysOfCode,
					testCase.code+testCase.both)
			}
		})
	}
}

// TestPartedCodeIsKeptOnReplay: a run that replays a file's findings from the cache holds what the run that found them
// held, and the cache keeps the fix, which the finding gets back once its comment is gone from another rule's reach.
func TestPartedCodeIsKeptOnReplay(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	source := "// cohere-disable-next-line\nif(first()) {\n    marked();\n}\n"
	graph := deadRemovalGraph(test, root, source)
	rules := rule_testing.EntriesOf(test, partedCodeRules()...)
	key := program.HashRuleSet([]string{"parted-code"})
	recording := program.NewFindingsReuse(key, nil, program.PathAnchor{})
	graph.FindingsReuse = recording
	cold := walkDeadDirectiveFixture(test, graph, rules)
	graph.FindingsReuse = program.NewFindingsReuse(key, recording.Recorded(), program.PathAnchor{})
	warm := walkDeadDirectiveFixture(test, graph, rules)
	if warm.FilesReplayed != 1 {
		test.Fatalf("replayed %d files, want 1", warm.FilesReplayed)
	}
	for _, result := range []program.Result{cold, warm} {
		if len(result.Diagnostics) != 2 {
			test.Fatalf("want the comment and its code reported, got %+v", result.Diagnostics)
		}
		for _, finding := range result.Diagnostics {
			if len(finding.Fixes) > 0 || strings.Count(finding.Words(), "changes neither") != 1 {
				test.Errorf("want no fix and the words once, got %+v", finding)
			}
		}
	}
	for _, entry := range recording.Recorded().Entries {
		for _, finding := range entry.Findings {
			if finding.RuleName == "test-marked" && len(finding.Fixes) == 0 {
				test.Errorf("the cache holds the finding without its fix: %+v", finding)
			}
		}
	}
}

// TestAFindingAboutADisableCommentIsNotHeld: a range written as a line comment is reported by its own rule, which no
// comment silences, so the stale comment above it goes.
func TestAFindingAboutADisableCommentIsNotHeld(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	source := "// cohere-disable-next-line\nif(first()) {\n    // cohere-disable test-quiet\n    second();\n}\n"
	findings := lintPartedCode(test, root, source)
	want := "if(first()) {\n    // cohere-disable test-quiet\n    second();\n}\n"
	if got := fixedOnce(test, root, source, findings); len(findings) != 2 || got != want {
		test.Errorf("with %d findings, want 2, the fix leaves\n%s\nwant\n%s", len(findings), got, want)
	}
}

// TestPartedCodeIsFoundInEachFileOfAWalk: a worker walks many files, and holds the findings of each by that file alone.
// The files differ in the comment only, so in one without it the finding stands where another file's is held.
func TestPartedCodeIsFoundInEachFileOfAWalk(test *testing.T) {
	test.Parallel()
	const comment = "// cohere-disable-next-line test-marked"
	const code = "\nif(first()) {\n    marked();\n}\n"
	root := test.TempDir()
	files := map[string]string{filepath.Join(root, "tsconfig.json"): minimalConfiguration}
	for _, name := range []string{"a", "b", "c"} {
		files[filepath.Join(root, name+"-parted.ts")] = comment + code
		files[filepath.Join(root, name+"-plain.ts")] = "// " + strings.Repeat("w", len(comment)-len("// ")) + code
	}
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: "tsconfig.json", CurrentDirectory: root, SingleThreaded: true,
		FileSystem: program.NewMemoryFileSystem(files),
	})
	if buildError != nil {
		test.Fatal(buildError)
	}
	findings := walkDeadDirectiveFixture(test, graph, rule_testing.EntriesOf(test, partedCodeRules()...)).Diagnostics
	if len(findings) != 9 {
		test.Fatalf("want 2 findings in each of 3 parted files and 1 in each of 3 plain ones, got %+v", findings)
	}
	for _, finding := range findings {
		isParted := strings.HasSuffix(finding.SourceFile.FileName().AsString(), "-parted.ts")
		if isParted != (finding.Parted != "") || isParted != (len(finding.Fixes) == 0) {
			test.Errorf("want the finding held in a parted file alone, got %+v", finding)
		}
	}
}

// Of two comments for the next line, one above the other, the upper covers only the lower. So where the code of two
// comments is on one line, both say to write one comment that names the rules of both.
func TestTwoCommentsPartedFromOneLineAreToBecomeOne(test *testing.T) {
	test.Parallel()
	const one = "Only one such comment can cover a line, so the one for line 3 has to name test-marked, test-other."
	for name, source := range map[string]string{
		"one above and one behind": "// cohere-disable-next-line test-marked\nif(first()) {\n    other(marked, " +
			"marked);\n" +
			"} // cohere-disable-line test-other\n",
		"the same with a second line": "// cohere-disable-next-line test-marked\nif(first()) {\n    other(marked);\n" +
			"    marked();\n} // cohere-disable-line test-other\n",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			said := 0
			for _, finding := range lintPartedCode(test, test.TempDir(), source) {
				if strings.Count(finding.Words(), one) == 1 &&
					strings.Count(finding.Words(), "Only one such comment") == 1 {
					said++
					continue
				}
				test.Errorf("it doesn't say to write one comment, once: %q", finding.Words())
			}
			if said < 4 {
				test.Errorf("%d findings say to write one comment, want both comments and their code", said)
			}
		})
	}
}
