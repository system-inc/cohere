package micromark

import "testing"

// setextUnderlineFixtures hold no container (block quote, list), emphasis, code, html, character
// reference, definition, link, table, autolink literal, strikethrough, math, liquid or wiki-link syntax:
// those constructs are not ported yet, so a fixture leaning on them would differ for reasons that are not
// setextUnderline's. That leaves two parts of the port unexercised here: the resolver's definition branch
// (definitions are pending) and the lazy-line refusal (lazy lines need a container).
// Cut to the rows the planted mutants need (#fje72wc; see oracle_test.go).
var setextUnderlineFixtures = []string{
	// CommonMark examples, the ones that stay inside ported constructs. 80 to 82 use emphasis, so they
	// appear with it removed.
	"Foo bar\n=========\n\nFoo bar\n---------\n",
	"Foo\n   ----      \n",
	"Foo\nbar\n* * *\nbaz\n",

	// start: what comes before decides. A paragraph, a blank line, other flow, nothing.
	"# a\n===",
	"# a\n--",

	// before and inside: each marker, a run of either length, a marker switch.
	"Foo\n-",

	// after: trailing whitespace, then end of input, a line ending, or something else.
	"Foo\n===\t\nbar",

	// Indentation of the underline and the text.
	"Foo\n ===",
	"\tFoo\n---",
	" \tFoo\n---",
}

func TestSetextUnderlineEvents(test *testing.T) {
	test.Parallel()
	compareEvents(test, setextUnderlineFixtures)
}
