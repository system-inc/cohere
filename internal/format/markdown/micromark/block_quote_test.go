package micromark

import "testing"

// blockQuoteFixtures hold no list, fenced code, html, setext, definition, table, emphasis, code text,
// link, autolink, math, liquid or wiki-link syntax: those constructs are not ported yet, so a fixture
// leaning on them would differ for reasons that are not blockQuote's. CommonMark examples 235 (a list) and
// 237 (fenced code) are left out for that reason. Thematic breaks use `***` and `___`, never `---`, so a
// setext underline is never in play.
// Cut to the rows the planted mutants need (#fje72wc; see oracle_test.go).
var blockQuoteFixtures = []string{
	// CommonMark examples, the ones that stay inside ported constructs.
	">\t\tfoo\n",
	">     foo\n    bar\n",
	">     code\n\n>    not code\n",

	// Continuation: indentation before the marker, up to the limit and past it.
	"> a\n > b",
	"> a\n\t> b",
	">\n    > b",

	// Nesting.
	"> >\ta\n>  > b",

	// Lazy continuation and what ends it.
	"> a\n# b",
	"> # a\nb",
}

func TestBlockQuoteEvents(test *testing.T) {
	test.Parallel()
	compareEvents(test, blockQuoteFixtures)
}
