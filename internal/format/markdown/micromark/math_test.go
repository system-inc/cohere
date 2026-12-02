package micromark

import "testing"

// mathFixtures cover math flow and math text. They hold no attention (`*`, `_`), label end (`]`), html
// (`<`), definition, list, liquid (`{{`, `{%`), wiki-link (`[[`), strikethrough (`~`), table (`|`),
// footnote or GFM autolink literal (`www.`, `http`, `@`) syntax: those constructs are still pending, so a
// fixture leaning on them would differ for reasons that are not math's. Neither CommonMark nor GFM has
// spec examples for math, so the first group is micromark-extension-math's readme and test examples
// that stay inside ported constructs.
// Cut to the rows the planted mutants need (#fje72wc; see oracle_test.go).
var mathFixtures = []string{
	// The extension's own examples.
	"$$\n\\frac{1}{2}\n$$\n",
	"a \\$$b$$\n",

	// mathText sequenceOpen: one, two, many, and the end of input inside the opening.
	"$$a$$",
	"$$$$$$$$$$a$$$$$$$$$",
	"x $a$$ y",

	// mathText between and data: end of input after spaces and line endings, each line ending kind.
	"x $a b$",
	"x $a  b$",
	"x $a\n\nb$",

	// Previous: a dollar after an escape, after a dollar, and non-ASCII and astral neighbors.
	"\\$$a$",

	// mathFlow opening: too short, meta, meta with a dollar, whitespace, and end of input.
	"$$\na\n$$$$",

	// mathFlow closing: indentation up to the limit and one past, trailing whitespace, trailing junk.
	"$$\na\n    $$",
	"$$\na\n\t$$",

	// initialSize: an indented opening strips up to that much indentation from content.
	"   $$\n    a\n   $$",
	"    $$\n    a\n    $$",

	// Containers: block quotes, lazy lines, and a closing fence outside the quote.
	"> $$\na\n$$",
	"> $$\n> a\n$$",
	"> $$",
	">  $$\n>  a\n>   b\n>  $$",
}

func TestMathEvents(test *testing.T) {
	test.Parallel()
	compareEvents(test, mathFixtures)
}
