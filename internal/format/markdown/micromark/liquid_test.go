package micromark

import "testing"

// liquidFixtures hold no attention (`*`, `_`), label end (`]`, so no `[` or `![` either), html or
// autolink (`<`), definition, list, table (`|`), strikethrough (`~`), math (`$`), wiki-link, footnote,
// task list or GFM autolink literal (`www.`, `http`, `@`) syntax: those constructs are still pending,
// so a fixture leaning on them would differ for reasons that are not liquid's. Liquid is the fork's own
// syntax, so there are no CommonMark or GFM spec examples for it.
// Cut to the rows the planted mutants need (#fje72wc; see oracle_test.go).
var liquidFixtures = []string{
	// Both forms, empty and filled.
	"{{ a }}",

	// start: what may follow the first brace, and end of input there.
	"{\n{ a }}",

	// inside and mayClose: unclosed, a closing code without its brace, the wrong closer.
	"{% a %%}",

	// Flow around it: what interrupts the paragraph cuts the span short.
	"# {{ a }}",
	"## {% a %} ##",
	"> {{ a\n> b }}",
	"> {{ a\nb }}",
	"    {{ a }}",
	"\t{{ a }}",
	"```\n{{ a }}\n```",
	"```{{ a }}\n```",

	// Other ported text constructs next to it and inside it.
	"`{{ a }}`",
	"`a {{ b` }}",
}

func TestLiquidEvents(test *testing.T) {
	test.Parallel()
	compareEvents(test, liquidFixtures)
}
