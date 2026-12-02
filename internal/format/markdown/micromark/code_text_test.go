package micromark

import "testing"

// codeTextFixtures hold no attention, label end, autolink, html, character reference, strikethrough,
// math, liquid, wiki-link, fenced code (a bare "```" line), GFM autolink literal (`www.`, `http`, `@`)
// or container syntax: those constructs are still pending, so a fixture leaning on them would differ for
// reasons that are not codeText's. That leaves out CommonMark examples 341, 342, 344 and 346.
// Cut to the rows the planted mutants need (#fje72wc; see oracle_test.go).
var codeTextFixtures = []string{
	// CommonMark examples, the ones that stay inside ported constructs.
	"`foo`\n",
	"`  ``  `\n",
	"` a`\n",
	"``\nfoo\nbar  \nbaz\n``\n",
	"` foo `` bar `\n",
	"```foo``\n",

	// start and sequenceOpen: one, two, many, and end of input inside the opening.
	"``````````a`````````",

	// between: end of input after spaces and line endings, spaces, line endings of each kind.
	"`\na`",

	// previous: a backtick after a backtick, after an escape, after text.
	"\\``a`",
	"\\```a``",

	// Around it: headings, paragraphs, trailing whitespace, indented code.
	"# `a` #",
	"# `a #`",
	"`a\n\nb`",
	"    `a`",
}

func TestCodeTextEvents(test *testing.T) {
	test.Parallel()
	compareEvents(test, codeTextFixtures)
}
