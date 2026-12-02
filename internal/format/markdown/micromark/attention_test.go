package micromark

import "testing"

// attentionFixtures hold no autolink, block quote, code (fenced or text), definition, html, label end
// (so no brackets), list, setext, strikethrough (no `~`), math (no `$`), liquid (no `{`), wiki-link or
// table syntax, and no URLs or emails: those constructs are not ported yet, so a fixture leaning on them
// would differ for reasons that are not attention's. CommonMark examples 353 (a list), 354 (`$`), 367 (a
// list), 404, 419, 422, 433, 473 and 474 (links), 475 to 477 (html), 478 and 479 (code) and 480 and 481
// (autolinks) are left out for that reason. Unicode neighbours are long-assigned code points, so their
// classification is the same in the bundle's table and in Node's.
// Cut to the rows the planted mutants need (#fje72wc; see oracle_test.go).
var attentionFixtures = []string{
	// CommonMark examples 350 to 481, the ones that stay inside ported constructs.
	"*foo bar*\n",
	"foo-__(bar)__\n",
	"*foo**bar***\n",

	// start and inside: a lone sequence (a `*` or `* ` opening a line would be a list), end of input in the sequence,
	// every length up to past use.
	"**a*b**",
	"***a*",
	"*_a_*",

	// The replacement character is its own chunk, so moved points cross into it.
	"***\x00a*",

	// Inside other ported constructs.
	"# *a* #",
	"# **a**",
	"#*a*",
	"    *a*",
	"a\n\n_b_\n\nc",
}

func TestAttentionEvents(test *testing.T) {
	test.Parallel()
	compareEvents(test, attentionFixtures)
}
