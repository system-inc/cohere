package markdown

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/format/differential"
	"github.com/system-inc/cohere/internal/format/format_options"
	"github.com/system-inc/cohere/internal/format/markdown/markdown_testing"
)

// spacingAsWritten are texts whose prose holds a run of spaces or a tab within a line, each of which formats to itself
// under the house options: the printer keeps the run as written (#jpejr6y), where Prettier prints one space. Prose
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

// TestProseKeepsItsSpacing holds the printer to prose spacing as written (#jpejr6y): every text in spacingAsWritten
// formats to itself under the house options, and under every option set and proseWrap keeps its prose as written
// (markdown_testing.ProseAsWritten), a run that holds a line break aside, and formats to itself a second time.
func TestProseKeepsItsSpacing(test *testing.T) {
	test.Parallel()
	for _, input := range spacingAsWritten {
		if !strings.Contains(input, "  ") && !strings.Contains(input, "\t") {
			test.Errorf("%q holds no run of spaces and no tab, so it proves nothing", input)
		}
		formatted, formatError := Format(input, format_options.Default(), nil)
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
