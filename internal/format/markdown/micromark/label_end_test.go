package micromark

import (
	"strings"
	"testing"
)

// labelEndFixtures hold no attention, autolink, autolink literal (URLs, www, emails), code, definition,
// html, list, block quote, setext, strikethrough, table, footnote (`[^`), math, liquid or wiki-link
// (`[[`) syntax: those constructs are not ported yet, so a fixture leaning on them would differ for
// reasons that are not labelEnd's. With definitions still a stub nothing is ever defined, so every
// reference here is an undefined one: the shortcut, full and collapsed forms all end in labelEndNok, and
// referenceCollapsed (reached only through a defined label) cannot be exercised yet. CommonMark examples
// with definitions, emphasis, code, html or autolinks are left out for the same reason, and so are 491
// and 494, whose failed resources fall back to html text (`<foo\nbar>`, `<b>`).
// Cut to the rows the planted mutants need (#fje72wc; see oracle_test.go).
var labelEndFixtures = []string{
	// CommonMark examples (Links, Images), the ones that stay inside ported constructs.
	"[link](/uri \"title\")\n",
	"[link](foo\nbar)\n",
	"[link](<foo\\>)\n",
	"[link](   /uri\n  \"title\"  )\n",

	// start: no opening, an inactive opening, a balanced one.
	"[a [b](c) d](e)",
	"[ [a](b)](c)",

	// after: shortcut, full and collapsed references, all undefined.
	"![a]",
	"[a][b]",
	"![a][]",
	"[a][",
	"[a][b]c",

	// The resource: each state, and the end of input in each.
	"[a](b (c))",
	"[a](b (c) )",
	"[a](" + strings.Repeat("(", 33) + strings.Repeat(")", 33) + ")",

	// Labels: line endings, escapes, references, breaks, non-ASCII and astral characters.
	"[a\\]](b)",

	// Around it: other flow.
	"# [a](b)",
	"# [a](b) #",
	"    [a](b)",
	"[a\n\nb](c)",
}

func TestLabelEndEvents(test *testing.T) {
	test.Parallel()
	compareEvents(test, labelEndFixtures)
}
