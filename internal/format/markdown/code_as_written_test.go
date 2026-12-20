package markdown

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/format/differential"
	"github.com/system-inc/cohere/internal/format/markdown/markdown_testing"
	"github.com/system-inc/cohere/internal/testing/format_testing"
)

// linesEndingInWhitespace are texts holding code, math, an html comment or a liquid tag with a line that ends in
// spaces or a tab, each of which formats to itself under the standard options: the printer keeps those lines as written
// (#jpejr6y), where Prettier trims them. They sit at the end of a file, before another block, in a list item and in a
// block quote, beside empty lines and lines of whitespace alone, because the break after a line is what trimmed it.
// An html block outside a comment, which Prettier keeps too, stands beside them so the change cannot lose it.
var linesEndingInWhitespace = []string{
	"```\nfirst line  \nsecond line\n```\n",
	"```\nlast line  \n```\n",
	"```sh\nwith a tab\t\nand a space \n```\n\nAfter.\n",
	"```\nabove an empty line  \n\nbelow it\n```\n",
	"```\nbefore a line of spaces\n    \nafter it\n```\n",
	"Text.\n\n    first  \n\n    second\n\nMore.\n",
	"Text.\n\n    last line  \n\nMore.\n",
	"Text.\n\n    last in the file  \n",
	"- item\n\n    ```\n    code  \n\n    more\n    ```\n\n- next\n",
	"- item\n\n          indented in an item  \n\n- next\n",
	"> ```\n> code  \n>\n> more\n> ```\n",
	"> Quote.\n>\n>     indented in a quote  \n\nAfter.\n",
	"$$\nx = 1  \n$$\n",
	"$$\nx = 1\ny = 2  \n$$\n",
	"<!-- a note  \nmore -->\n",
	"<div>\nhtml  \n</div>\n\nAfter.\n",
	"{% liquid  \ntag %}\n",
}

// inlineCodeAsWritten are texts holding inline code opened with more backticks than its code needs, each of which
// formats to itself under the standard options: a span keeps the backticks it was written with (#jpejr6y), where
// Prettier prints the fewest the code does not hold. With a lone backtick before the span, Prettier's fewer would
// pair with it and move the code onto other text.
var inlineCodeAsWritten = []string{
	"A stray ` backtick, then ``code`` here.\n",
	"Triple ```fenced``` inline.\n",
	"Two ``code`` spans and ```more``` here.\n",
	"``a`b`` and `` `c` ``\n",
	"# A ``heading`` span\n",
	"[A ``link`` text](target)\n",
	"| a     |\n| ----- |\n| ``b`` |\n",
	"- A ``list`` item\n",
}

// TestInlineCodeKeepsItsBackticks holds the printer to inline code as written (#jpejr6y): every text in
// inlineCodeAsWritten formats to itself under the standard options, and under every option set and proseWrap keeps
// every span's code and backticks (markdown_testing.CodeAsWritten) and formats to itself a second time.
func TestInlineCodeKeepsItsBackticks(test *testing.T) {
	test.Parallel()
	for _, input := range inlineCodeAsWritten {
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
			for _, input := range inlineCodeAsWritten {
				formatted, formatError := formatWithProseWrap(input, options, proseWrap, nil)
				if formatError != nil {
					test.Errorf("variant %d, %s, %q: %v", variantIndex, proseWrap, input, formatError)
					continue
				}
				if _, writtenError := markdown_testing.CodeAsWritten(input, input, formatted); writtenError != nil {
					test.Errorf("variant %d, %s, %q formatted to %q: %v", variantIndex, proseWrap, input, formatted,
						writtenError)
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

// TestCodeKeepsLinesEndingInWhitespace holds the printer to code as written (#jpejr6y): every text in
// linesEndingInWhitespace formats to itself under the standard options, and under every option set and proseWrap keeps
// every code node's text (markdown_testing.CodeAsWritten) and formats to itself a second time.
func TestCodeKeepsLinesEndingInWhitespace(test *testing.T) {
	test.Parallel()
	for _, input := range linesEndingInWhitespace {
		if !strings.Contains(input, " \n") && !strings.Contains(input, "\t\n") {
			test.Errorf("%q has no line ending in whitespace, so it proves nothing", input)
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
			for _, input := range linesEndingInWhitespace {
				formatted, formatError := formatWithProseWrap(input, options, proseWrap, nil)
				if formatError != nil {
					test.Errorf("variant %d, %s, %q: %v", variantIndex, proseWrap, input, formatError)
					continue
				}
				if _, writtenError := markdown_testing.CodeAsWritten(input, input, formatted); writtenError != nil {
					test.Errorf("variant %d, %s, %q formatted to %q: %v", variantIndex, proseWrap, input, formatted,
						writtenError)
				}
				// Formatted output formats to itself, or every run rewrites what the last one wrote.
				again, againError := formatWithProseWrap(formatted, options, proseWrap, nil)
				if againError != nil || again != formatted {
					test.Errorf("variant %d, %s, %q: formatted again (%v): %s", variantIndex, proseWrap, input,
						againError, differential.FirstDifference(formatted, again))
				}
			}
		}
	}
}
