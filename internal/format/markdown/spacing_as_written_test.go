package markdown

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/format/differential"
	"github.com/system-inc/cohere/internal/format/markdown/markdown_testing"
	"github.com/system-inc/cohere/internal/testing/format_testing"
)

// spacingAsWritten are texts whose prose holds a run of spaces or a tab within a line, each of which formats to itself
// under the standard options: the printer keeps the run as written (#jpejr6y), where Prettier prints one space. Prose
// is read as raw text too, so a spaced arrangement of symbols, columns set with tabs and two spaces between sentences
// are part of what it says, in a paragraph, a block quote and every inline place prose sits.
var spacingAsWritten = []string{
	"◇     ◇\n◇   ◆   ◇\n◇     ◇\n",
	"> ◇     ◇\n> ◇   ◆   ◇\n> ◇     ◇\n",
	"Name\tAge\tCity\nAda\t36\tLondon\n",
	"One sentence.  Another one.\n",
	"# A  spaced heading\n",
	"- An  item\n- And\tanother\n",
	"*Spaced  emphasis* and **spaced  strong**\n",
	"[Link  text](target)\n",
	"| a  b |\n| ---- |\n| c  d |\n",
	"[Label  text]\n\n[label text]: target\n",
}

// indentationAsWritten are paragraphs whose continuation lines the source indented past the paragraph's own
// column, each of which formats to itself under the standard options: a line keeps that indentation (#jpejr6y), where
// Prettier starts every line at the paragraph's column. They sit at the left edge, with spaces and with tabs, in a
// block quote, in list items bulleted and numbered and checked, nested, and in a footnote, after a soft line break and
// after a hard one.
var indentationAsWritten = []string{
	"◇\n      ◇     ◇\n    ◇   ◆   ◇\n      ◇     ◇\n",
	"First line\n\tTabbed line\n  \tMixed line\n",
	"> ◇\n>       ◇     ◇\n>     ◇   ◆   ◇\n",
	"> > Nested quote\n> >    indented line\n",
	"- An item\n      indented in the item\n- Next\n",
	"1. An item\n      indented in the item\n2. Next\n",
	"- [ ] A task\n        indented in the task\n",
	"- Outer\n    - Inner\n          indented in the inner item\n",
	"- > Quoted in an item\n  >    indented in the quote\n",
	"A note[^1].\n\n[^1]:\n    The note\n        indented in the note\n",
	"After a hard break  \n    indented line\n",
	"After a backslash\\\n  indented line\n",
	"> Quoted with a break  \n>     indented line\n",
	"- An item with a break  \n     indented line\n",
}

// lazyIndentations are paragraphs with a lazy line, indented less than the column its paragraph's lines align to,
// each with what it formats to under the standard options: the printer aligns the line to its container, as upstream
// does, and the result formats to itself.
var lazyIndentations = []struct{ input, expected string }{
	{"- An item\n lazy line\n", "- An item\n  lazy line\n"},
	{"> Quoted\n lazy line\n", "> Quoted\n> lazy line\n"},
	{"1. An item\nlazy at the edge\n", "1. An item\n   lazy at the edge\n"},
}

// TestParagraphLinesKeepTheirIndentation holds the printer to a paragraph line's indentation as written
// (#jpejr6y): every text in indentationAsWritten formats to itself under the standard options, every lazy line
// aligns to its container, and each formats to itself a second time.
func TestParagraphLinesKeepTheirIndentation(test *testing.T) {
	test.Parallel()
	options := format_testing.StandardForPrinterTests()
	cases := []struct{ input, expected string }{}
	for _, input := range indentationAsWritten {
		cases = append(cases, struct{ input, expected string }{input, input})
	}
	for _, each := range append(cases, lazyIndentations...) {
		formatted, formatError := Format(each.input, options, nil)
		if formatError != nil {
			test.Errorf("%q: %v", each.input, formatError)
			continue
		}
		if formatted != each.expected {
			test.Errorf("%q formatted to %q: %s", each.input, formatted,
				differential.FirstDifference(each.expected, formatted))
		}
		again, againError := Format(formatted, options, nil)
		if againError != nil || again != formatted {
			test.Errorf("%q: formatted again (%v): %s", each.input, againError,
				differential.FirstDifference(formatted, again))
		}
		if proseError := markdown_testing.ProseAsWritten(each.input, formatted); proseError != nil {
			test.Errorf("%q formatted to %q: %v", each.input, formatted, proseError)
		}
	}
}

// TestProseKeepsItsSpacing holds the printer to prose spacing as written (#jpejr6y): every text in spacingAsWritten
// formats to itself under the standard options, and under every option set and proseWrap keeps its prose as written
// (markdown_testing.ProseAsWritten), a run that holds a line break aside, and formats to itself a second time.
func TestProseKeepsItsSpacing(test *testing.T) {
	test.Parallel()
	for _, input := range spacingAsWritten {
		if !strings.Contains(input, "  ") && !strings.Contains(input, "\t") {
			test.Errorf("%q holds no run of spaces and no tab, so it proves nothing", input)
		}
		formatted, formatError := Format(input, format_testing.StandardForPrinterTests(), nil)
		if formatError != nil {
			test.Errorf("%q: %v", input, formatError)
			continue
		}
		if formatted != input {
			test.Errorf("%q: %s", input, differential.FirstDifference(input, formatted))
		}
	}
	for variantIndex, options := range formatVariants {
		for _, proseWrap := range []string{"preserve", "always", "never"} {
			for _, input := range spacingAsWritten {
				formatted, formatError := formatWithProseWrap(input, options, proseWrap, nil)
				if formatError != nil {
					test.Errorf("variant %d, %s, %q: %v", variantIndex, proseWrap, input, formatError)
					continue
				}
				if proseError := markdown_testing.ProseAsWritten(input, formatted); proseError != nil {
					test.Errorf("variant %d, %s, %q formatted to %q: %v", variantIndex, proseWrap, input, formatted,
						proseError)
				}
				again, againError := formatWithProseWrap(formatted, options, proseWrap, nil)
				if againError != nil || again != formatted {
					test.Errorf("variant %d, %s, %q: formatted again (%v): %s", variantIndex, proseWrap, input,
						againError, differential.FirstDifference(formatted, again))
				}
			}
		}
	}
}
