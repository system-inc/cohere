package micromark

import "testing"

// htmlFlowFixtures hold no container, emphasis, code fence, code span, autolink, link end, table, math or
// liquid syntax outside the HTML itself: those constructs are not ported yet. Text that is not HTML (flow)
// also never forms HTML (text) or an autolink upstream, since html-text and autolink are still stubs, so
// a fixture that falls back to a paragraph only does so where upstream's inline `<` fails too. That rules
// out the lazy-line branches, which need a block quote or list, and a failed `<![` opening, whose `![`
// becomes a labelImage that only label-end's resolver turns back into data.
// Cut to the rows the planted mutants need (#fje72wc; see oracle_test.go).
var htmlFlowFixtures = []string{
	// CommonMark examples, the ones that stay inside ported constructs.
	"<table>\n  <tr>\n    <td>\n           hi\n    </td>\n  </tr>\n</table>\n\nokay.\n",
	"</ins>\n*bar*\n",

	// Kind 4, declaration.
	"<!a\nb>c\nd",

	// Kind 6, basic: names, the self-closing slash, blank lines ending it.
	"<div>\n\n# a",

	// Kind 7, complete: attributes, quotes, closing tags, and what may follow the `>`.
	"<a :b _c d.e-f:g>",
	"<a>\n\nb",

	// Interrupting a paragraph: every kind but 7.
	"a\n  <div>",
	// A kind 6 name is matched lowercased, so an upper-case one interrupts too, where kind 7 could not (#gnejse1).
	"a\n<DIV>",

	// Indentation, the line prefix the resolver folds in.
	"   <div>",
	"\t<div>",
	" \t<div>",

	// Around it: other flow.
	"# a\n<div>",
}

func TestHtmlFlowEvents(test *testing.T) {
	test.Parallel()
	compareEvents(test, htmlFlowFixtures)
}
