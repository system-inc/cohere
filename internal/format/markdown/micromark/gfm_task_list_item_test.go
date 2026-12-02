package micromark

import "testing"

// gfmTaskListItemFixtures hold no definition, html text, liquid, math, wiki-link, GFM table,
// strikethrough, footnote or autolink literal syntax: those constructs are still pending stubs, so a
// fixture leaning on them would differ for reasons that are not the task list item's. So no `[x]:`, no
// `<`, `{`, `$`, `|`, `~`, `[^` or `[[`, and no `www.`, `http` or `@` in text. The failing checks fall
// through to labelStartLink and labelEnd, which are ported.
// Cut to the rows the planted mutants need (#fje72wc; see oracle_test.go).
var gfmTaskListItemFixtures = []string{
	// GFM examples (5.3 Task list items).
	"- [ ] foo\n- [x] bar\n",

	// Values: space, `x`, `X`, other characters, none, two.
	"- [X] foo",

	// Line ending as the value (`[` at the end of the first line, `]` on a lazy line).
	"- [\n] foo",
	"- [\n  ] foo",

	// After the closing bracket: missing space, tab, several spaces, line endings, end of input.
	"- [x] ",
	"- [x]\t",
	"- [x]\nfoo",
	"- [x]\rfoo",
	"- [x]*a*",
	"- [x](y) foo",
	"- [x][y] foo",

	// End of input inside the check.
	"- [",

	// Other bullet markers, ordered items, wider prefixes.
	"123. [X] foo\n124. [ ] bar\n",
	"-     [x] foo",

	// Nested items and lists in block quotes.
	"> - [x] foo",

	// Not the first content of the list item.
	"- foo [x] bar",
	"- *a* [x] b",
	"- # [x] foo",
	"- \n  [x] foo",
	"-\n  [x] foo",

	// Outside lists.
	"> [x] foo",
	"# [x] foo",
}

func TestGfmTaskListItemEvents(test *testing.T) {
	test.Parallel()
	compareEvents(test, gfmTaskListItemFixtures)
}
