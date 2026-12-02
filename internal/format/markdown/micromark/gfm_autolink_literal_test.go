package micromark

import "testing"

// gfmAutolinkLiteralFixtures avoid the constructs still pending: no `~` (strikethrough), no `[^`
// (footnotes), no `|` rows (tables), no `[ ]` after a list marker (task list items), no `[a]: b`
// (definitions), no `$` (math), no `[[` (wiki links), no `{{`/`{%` (liquid), and no `<` that would open
// html text. Spec examples 628, whose `<lp` html text fails on both sides, and 633 to 635, whose
// `mailto:`/`xmpp:` are not prefixes in this version, are kept because they stay inside ported behavior.
// Cut to the rows the planted mutants need (#fje72wc; see oracle_test.go).
var gfmAutolinkLiteralFixtures = []string{
	// GFM spec examples 620 to 635.
	"http://example.com\n",
	"Visit www.commonmark.org.\n\nVisit www.commonmark.org/a.b.\n",
	"www.google.com/search?q=commonmark&hl=en\n\nwww.google.com/search?q=commonmark&hl;\n",
	"www.commonmark.org/he<lp\n",
	"http://commonmark.org\n\n(Visit https://encrypted.google.com/search?q=Markup+(business))\n",
	"a.b-c_d@a.b\n\na.b-c_d@a.b.\n\na.b-c_d@a.b-\n\na.b-c_d@a.b_\n",
	"mailto:foo@bar.baz\n\nmailto:a.b-c_d@a.b\n\nmailto:a.b-c_d@a.b.\n\nmailto:a.b-c_d@a.b/\n\nmailto:a.b-c_d@a.b-\n\nmailto:a.b-c_d@a.b_\n\nxmpp:foo@bar.baz\n\nxmpp:foo@bar.baz.\n",
	// CommonMark autolinks next to literals.
	"<foo@bar.example.com>",

	// www: the prefix, its length, its case, and what must follow it.
	"www.a_b.c",
	"www.a_.b",

	// The previous-character gates.
	"*www.a.b*",
	"**www.a.b**",

	// Protocols: case, length, slashes, and what follows them.
	"Https://a.b",

	// Paths: parentheses, trailing punctuation, character-reference-like trails, brackets.
	"www.a.b/c)",
	"www.a.b/c&amp;",
	"www.a.b/c](d)",
	"www.a.b/c<d",

	// Labels: unbalanced brackets before gate a literal, balanced ones do not.
	"[a](www.a.b)",
	"[www.a.b](c)",
	"![a www.a.b",

	// Email: atext, the domain, the dot trail, the end.
	"a@b",
	"a@b.",
	"a@b.c1",
	"a@b.1",
}

func TestGfmAutolinkLiteralEvents(test *testing.T) {
	test.Parallel()
	compareEvents(test, gfmAutolinkLiteralFixtures)
}
