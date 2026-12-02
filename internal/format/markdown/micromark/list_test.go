package micromark

import "testing"

// listFixtures hold no block quote, fenced code, html, definition, setext, emphasis, code text, link,
// autolink, math, liquid, wiki-link or GFM (table, strikethrough, footnote, task list item, autolink
// literal) syntax: those constructs are still pending stubs, so a fixture leaning on them would differ for
// reasons that are not the list's. Asterisks appear only as markers or thematic breaks, never in text, and
// no lone `-` line follows a paragraph (that is a setext underline).
// Cut to the rows the planted mutants need (#fje72wc; see oracle_test.go).
var listFixtures = []string{
	// CommonMark examples, the ones that stay inside ported constructs (Tabs, List items, Lists).
	"  - foo\n\n\tbar\n",
	"-\n\n  foo\n",
	"The number of windows in my house is\n14.  The number of doors is 6.\n",

	// The 10-digit limit and one past it, with both markers.
	"9999999999) a",
	"0000000001. a",

	// The thematic break check: `*` and `-` are checked, `+` is not.
	"- - -",
	"* * *",

	// Interrupting a paragraph: only a non-empty item, and an ordered one only at 1.
	"a\n+",
	"a\n1. b",
	"a\n1.",
	"a\n10. b",
	"a\n1) b",

	// Whitespace after the marker: 1 to 4 columns, 5 and more, tabs.
	"-     a",
	"-\t\ta",

	// Blank-line starts and continuation.
	"-\n a",
	"-\n\n  a",
	"1.\n  a",

	// Lazy continuation.
	"- a\n# b",

	// Nesting.
	"- # a\n  b",
}

func TestListEvents(test *testing.T) {
	test.Parallel()
	compareEvents(test, listFixtures)
}
