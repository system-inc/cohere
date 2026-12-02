package micromark

import (
	"strings"
	"testing"
)

// gfmFootnoteFixtures hold no link reference definition, raw html, table, strikethrough, task list item,
// autolink literal, math, liquid or wiki-link syntax (`[[`): those constructs are still pending stubs, so a
// fixture leaning on them would differ for reasons that are not the footnote extension's. Links with
// resources, images, lists, block quotes, code and emphasis are ported and appear beside footnotes. A
// refused definition at the start of a paragraph would fall to the pending link reference definition, so
// refusals sit on a paragraph's second line, where the document still tries containers.
// Cut to the rows the planted mutants need (#fje72wc; see oracle_test.go).
var gfmFootnoteFixtures = []string{
	// GFM's footnote example, and the shapes of micromark-extension-gfm-footnote's own tests that stay
	// inside ported constructs.
	"Here is a simple footnote[^1].\n\nA footnote can also have multiple lines[^2].\n\n[^1]: My reference.\n[^2]: To add line breaks within a footnote, prefix new lines with 2 spaces.\n  This is a second line.",
	"[^a]",

	// Calls: defined, undefined, before and after their definition, normalized.
	"[^a]: x\n\n*[^a]*",

	// `[^]`, `[^`, a bare caret, and labels at the end of input in every state.
	"[",

	// Escapes in labels: of brackets and backslashes, of other characters, and at the end.
	"[^a\\]b]: c\n\n[^a\\]b]",
	"[^\\]]: c\n\n[^\\]]",

	// The length limit: 999 is fine, one more is too long, for definitions and calls.
	"[^" + strings.Repeat("a", 999) + "]: b\n\n[^" + strings.Repeat("a", 999) + "]",

	// Definition prefix: no colon, no space after, tabs, indentation before.
	"    [^a]: b",
	"\t[^a]: b",

	// Continuation: indented, under-indented, lazy, blank lines, code inside.
	"[^a]: b\n\n\tc",
	"[^a]:\n\n    b",
	"[^a]: ```\n    x\n    ```",
	"[^a]: > b\n    > c",
	"[^a]: # b\nc",
	"> [^a]: b\n> c",

	// Adjacent to links and images: the potential call through labelEnd.
	"![^a]",
	"[^a]: x\n\n[b][^a]",
	"[^a]]: x\n\n![^a\\]]",
	"[^a]: x\n\n![x](y) ![^a]",
	"[^a]: x\n\n[x](y) ![^a]",
}

func TestGfmFootnoteEvents(test *testing.T) {
	test.Parallel()
	compareEvents(test, gfmFootnoteFixtures)
}
