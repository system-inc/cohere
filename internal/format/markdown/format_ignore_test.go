package markdown

import (
	"testing"

	"github.com/system-inc/cohere/internal/format/format_options"
)

// formatIgnoreCases are the block after a `<!-- cohere-format-ignore -->`, and the blocks between a
// cohere-format-ignore-start and its end, printed byte for byte as written while the blocks around them are
// formatted, each with and without a reason.
var formatIgnoreCases = []struct {
	name   string
	source string
	want   string
}{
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

func TestCohereFormatIgnoreKeepsBlocksAsWritten(test *testing.T) {
	test.Parallel()
	for _, testCase := range formatIgnoreCases {
		formatted, formatError := Format(testCase.source, format_options.Default(), nil)
		if formatError != nil || formatted != testCase.want {
			test.Errorf("%s: formatted to %q (%v), want %q", testCase.name, formatted, formatError, testCase.want)
			continue
		}
		again, againError := Format(formatted, format_options.Default(), nil)
		if againError != nil || again != formatted {
			test.Errorf("%s: formatted again to %q (%v), want it unchanged", testCase.name, again, againError)
		}
	}
}
