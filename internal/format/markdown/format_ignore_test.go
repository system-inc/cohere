package markdown

import (
	"testing"

	"github.com/system-inc/cohere/internal/testing/format_testing"
)

// formatIgnoreCase is one source and what it formats to, which must format to itself again.
type formatIgnoreCase struct {
	name   string
	source string
	want   string
}

// formatIgnoreCases are the block after a `<!-- cohere-format-ignore -->`, and the blocks between a
// cohere-format-ignore-start and its end, printed byte for byte as written while the blocks around them are
// formatted, each with and without a reason.
var formatIgnoreCases = []formatIgnoreCase{
	{
		name:   "a table after the bare directive",
		source: "<!-- cohere-format-ignore -->\n| a |  b |\n|-|-|\n|  c | d |\n\n*  e\n",
		want:   "<!-- cohere-format-ignore -->\n| a |  b |\n|-|-|\n|  c | d |\n\n- e\n",
	},
	{
		name:   "a list after the directive with its reason",
		source: "<!-- cohere-format-ignore: laid out by hand -->\n*  a\n*  b\n\n#   Formatted\n",
		want:   "<!-- cohere-format-ignore: laid out by hand -->\n*  a\n*  b\n\n# Formatted\n",
	},
	{
		name:   "a range between the bare start and end",
		source: "<!-- cohere-format-ignore-start -->\n*  a\n\n*  b\n<!-- cohere-format-ignore-end -->\n\n*  c\n",
		want:   "<!-- cohere-format-ignore-start -->\n*  a\n\n*  b\n<!-- cohere-format-ignore-end -->\n\n- c\n",
	},
	{
		name: "a range between a start and an end with their reasons",
		source: "*  a\n\n<!-- cohere-format-ignore-start: generated -->\n| a |  b |\n|-|-|\n\n*  b\n" +
			"<!-- cohere-format-ignore-end: generated -->\n",
		want: "- a\n\n<!-- cohere-format-ignore-start: generated -->\n| a |  b |\n|-|-|\n\n*  b\n" +
			"<!-- cohere-format-ignore-end: generated -->\n",
	},
}

// prettierIgnoreCases are prettier-ignore comments, which are ordinary html: each prints as written and the blocks
// after it are formatted like any other, a table after a bare one, a list after one with text after it, the lists
// between a range's start and end, and a start with no end.
var prettierIgnoreCases = []formatIgnoreCase{
	{
		name:   "a bare comment before a table",
		source: "<!-- prettier-ignore -->\n| a |  b |\n|-|-|\n\n*  e\n",
		want:   "<!-- prettier-ignore -->\n\n| a   | b   |\n| --- | --- |\n\n- e\n",
	},
	{
		name:   "a comment with text after it before a list",
		source: "<!-- prettier-ignore laid out by hand -->\n*  a\n*  b\n\n#   Formatted\n",
		want:   "<!-- prettier-ignore laid out by hand -->\n\n- a\n- b\n\n# Formatted\n",
	},
	{
		name:   "a range's start and end",
		source: "<!-- prettier-ignore-start -->\n*  a\n*  b\n<!-- prettier-ignore-end -->\n\n*  c\n",
		want:   "<!-- prettier-ignore-start -->\n\n- a\n- b\n\n<!-- prettier-ignore-end -->\n\n- c\n",
	},
	{
		name:   "a start with no end",
		source: "<!-- prettier-ignore-start: generated -->\n\n*  a\n",
		want:   "<!-- prettier-ignore-start: generated -->\n\n- a\n",
	},
}

func TestCohereFormatIgnoreKeepsBlocksAsWritten(test *testing.T) {
	test.Parallel()
	checkFormatIgnoreCases(test, formatIgnoreCases)
}

func TestPrettierIgnoreIsAnOrdinaryComment(test *testing.T) {
	test.Parallel()
	checkFormatIgnoreCases(test, prettierIgnoreCases)
}

// checkFormatIgnoreCases formats each case's source to its want, and that again to itself.
func checkFormatIgnoreCases(test *testing.T, cases []formatIgnoreCase) {
	test.Helper()
	for _, testCase := range cases {
		formatted, formatError := Format(testCase.source, format_testing.StandardForPrinterTests(), nil)
		if formatError != nil || formatted != testCase.want {
			test.Errorf("%s: formatted to %q (%v), want %q", testCase.name, formatted, formatError, testCase.want)
			continue
		}
		again, againError := Format(formatted, format_testing.StandardForPrinterTests(), nil)
		if againError != nil || again != formatted {
			test.Errorf("%s: formatted again to %q (%v), want it unchanged", testCase.name, again, againError)
		}
	}
}
