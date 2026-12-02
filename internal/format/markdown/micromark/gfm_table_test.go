package micromark

import (
	"fmt"
	"strings"
	"testing"
)

// gfmTableFixtures hold no definition, html text, strikethrough, autolink literal, footnote, task list
// item, math, liquid or wiki-link syntax: those constructs are still pending, so a fixture leaning on them
// would differ for reasons that are not the table's. That rules out `[`, `<`, `~`, `$`, `{`, `@` and
// `www.`/`http` in cells.
// Cut to the rows the planted mutants need (#fje72wc; see oracle_test.go).
var gfmTableFixtures = []string{
	// GFM spec examples (section 4.10, Tables).
	"| foo | bar |\n| --- | --- |\n| baz | bim |\n",
	"| abc | defghi |\n:-: | -----------:\nbar | baz\n",
	"| f\\|oo  |\n| ------ |\n| b `\\|` az |\n| b **\\|** im |\n",

	// Head row: pipes optional at either end, a single cell, a lone pipe, whitespace.
	"a\n-",
	"|\n-",
	"|\n|",
	"| \n|\n|",
	"a|b\n-|-|-",
	"a|b|c\n-|-",
	"    |a|\n|-|",
	"| *a* | **b** |\n| - | - |\n| _c_ | d |",

	// Delimiter row: alignments, whitespace, markers out of place.
	"|a|b|c|d|\n|:-|-:|:-:|-|",
	"|a|\n    |-|",
	"|a|\n\t|-|",
	"|a|\n|",
	"|a|\n| :--- |",

	// Body rows: missing and extra cells, empty rows, escapes, data runs.
	"|a|\n|-|\n|b\\|c|",
	"|a|\n|-|\n|b|\n|c|\n|d|",
	"|a|\n|-|\n|b|\n# c",
	"|a|\n|-|\n|b|\n    c",
	"|a|\n|-|\n|b|\n```\nc\n```",

	// Around it: paragraphs, interrupting, other tables, headings.
	"# h\n|a|\n|-|",

	// Inside containers, and lazy lines.
	"> |a|\n> |-|\n|b|",
	"> |a|\n|-|",
	"- |a|\n  |-|\n|b|",
	"> - |a|\n>   |-|\n>   |b|",
}

func TestGfmTableEvents(test *testing.T) {
	test.Parallel()
	compareEvents(test, gfmTableFixtures)
}

// TestGfmTableAlignMatchesUpstream compares every fixture's table alignments with upstream's recorded `_align`,
// which the event descriptions leave out and mdast-util-gfm-table reads.
func TestGfmTableAlignMatchesUpstream(test *testing.T) {
	test.Parallel()
	answers := readEventAnswers(test, "TableAlign", gfmTableFixtures)
	tables := 0
	for index, input := range gfmTableFixtures {
		var actual []string
		for _, event := range Parse(SourceUnits(input), MarkdownConstructs(), nil) {
			if event.Enter && event.Token.Type == typeTable {
				actual = append(actual, strings.Join(event.Token.Align, ","))
			}
		}
		tables += len(actual)
		if answers[index] == nil {
			test.Errorf("input %q: no recorded aligns, and the port's are %q", truncateInput(input), actual)
			continue
		}
		expected := answers[index].Aligns
		if fmt.Sprint(expected) != fmt.Sprint(actual) {
			test.Errorf("input %q: want aligns %q, got %q", truncateInput(input), expected, actual)
		}
	}
	if tables == 0 {
		test.Fatal("no fixture produced a table")
	}
	test.Logf("%d tables across %d fixtures", tables, len(gfmTableFixtures))
}
