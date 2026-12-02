package micromark

import (
	"strings"
	"testing"
)

// autolinkFixtures avoid the constructs still pending, outside a matched autolink (inside one, the autolink
// consumes the characters and nothing else is tried): attention (`*`, `_`), code text, character
// references, label ends, math, liquid, wiki links, strikethrough, html (text and flow: no `<` that opens
// a valid tag, comment, instruction, declaration or closing tag, and no `<` line that htmlFlow would take),
// and the GFM autolink literals: a `<` that fails to be an autolink never leaves behind `http://`,
// `https://`, `www.` or an `a@b.c` email that the literal extension would turn into a link upstream.
// That last rule is why a second domain label one past the 63 limit is not here (upstream links it as a
// literal email); the size reset at a dot is held by the 63.63 case succeeding instead. CommonMark examples
// 602 and 608 and the bare 611 and 612 are left out for the same reason.
// Cut to the rows the planted mutants need (#fje72wc; see oracle_test.go).
var autolinkFixtures = []string{
	// CommonMark examples, the ones that stay inside ported constructs.
	"<http://foo.bar.baz>\n",
	"<foo@bar.example.com>\n",

	// start and open: what may follow `<`.
	"a <@b.c> d",

	// schemeOrEmailAtext and schemeInsideOrEmailAtext: the scheme, its limit, and the fall back to atext.
	"a <a" + strings.Repeat("b", 32) + ":c> d",

	// urlInside: what ends it, what refuses it.
	"a <ab:c<1> e",

	// emailAtext, emailAtSignOrDot, emailLabel, emailValue.
	"a <b@c",
	"a <b@" + strings.Repeat("c", 64) + "> d",

	// Around it: line endings, non-ASCII and astral neighbours, escapes, headings, several in a row.
	"# <ab:c>",
	"# a <b@c> #",
	"<ab:c<d@e>",
	"    <ab:c>",
}

func TestAutolinkEvents(test *testing.T) {
	test.Parallel()
	compareEvents(test, autolinkFixtures)
}
