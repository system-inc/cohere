package micromark

import "testing"

// gfmStrikethroughFixtures hold no definition, footnote (no `[^`), html text (no `<`), table (no `|`),
// task list item, math (no `$`), liquid (no `{`) or wiki-link (no `[[`) syntax, and no URLs, `www.` or
// emails: those constructs are still pending stubs, so a fixture leaning on them would differ for reasons
// that are not strikethrough's. A `~~~` at the start of a line is a code fence, which is ported, so those
// stay in. Unicode neighbours are long-assigned code points, so their classification is the same in the
// bundle's table and in Node's.
// Cut to the rows the planted mutants need (#fje72wc; see oracle_test.go).
var gfmStrikethroughFixtures = []string{
	// GFM spec examples 491 to 493, and the readme's.
	"~~Hi~~ Hello, ~there~ world!",
	"This will ~~~not~~~ strike.",

	// One, two, three markers, and one past.
	"a ~~~",

	// Mismatched runs: sizes must be equal.
	"~a~~",
	"~~a~",

	// Flanking: whitespace, punctuation and letters on either side.
	"a~~.b~~",
	"\t~a~",

	// Escapes: an escaped tilde before a sequence does not stop it.
	"\\~~a~",
	"\\~~~a~~",

	// Line endings around and inside.
	"~a\nb~",
	"a\n~b~\nc",

	// Nesting with emphasis and with itself.
	"**~~a~~**",
	"~~**a**~~",
	"~_a_~",

	// Inside links, and links inside.
	"[~a](b)~",
	"~[a~](b)",

	// In flow containers and headings.
	"# ~a~",
	"> ~a~",
	"> ~a\n> b~",
	"~~~\na\n~~~",
}

func TestGfmStrikethroughEvents(test *testing.T) {
	test.Parallel()
	compareEvents(test, gfmStrikethroughFixtures)
}
