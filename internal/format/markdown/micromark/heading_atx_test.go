package micromark

import "testing"

// headingAtxFixtures hold no container, emphasis, code, html, link or setext syntax: those constructs
// are not ported yet, so a fixture leaning on them would differ for reasons that are not headingAtx's.
// Cut to the rows the planted mutants need (#fje72wc; see oracle_test.go).
var headingAtxFixtures = []string{
	// CommonMark examples, the ones that stay inside ported constructs.
	"# foo\n## foo\n### foo\n#### foo\n##### foo\n###### foo",
	"### foo \\###\n## foo #\\##\n# foo \\#",

	// The opening sequence: the limit, one past, and what may follow it.
	"#######",
	"####### a",

	// The resolver: whitespace and sequences at either end.
	"## #a#",

	// Around it: indentation, paragraphs, other flow.
	" \t# a",
	"\t# a",
	"a\n#b",
}

func TestHeadingAtxEvents(test *testing.T) {
	test.Parallel()
	compareEvents(test, headingAtxFixtures)
}
