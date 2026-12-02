package micromark

import "testing"

// codeIndentedFixtures hold no container, setext, fenced code or html syntax: those constructs are not
// ported yet, so a fixture leaning on them would differ for reasons that are not codeIndented's. The
// lazy-line branch of furtherStart is only reachable inside a block quote or list item.
// Cut to the rows the planted mutants need (#fje72wc; see oracle_test.go).
var codeIndentedFixtures = []string{
	// CommonMark examples, the ones that stay inside ported constructs.
	"    a simple\n      indented code block",
	"    chunk1\n\n    chunk2\n  \n \n \n    chunk3",
	"# Heading\n    foo\n# Heading\n    foo\n***",

	// furtherStart: blank lines, short indents, tabs, and what ends the block.
	"    a\n   b",
	"    a\n  \n    b",
	"    a\n\n   b",
	"    a\n# b",
}

func TestCodeIndentedEvents(test *testing.T) {
	test.Parallel()
	compareEvents(test, codeIndentedFixtures)
}
