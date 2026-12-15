package yaml

import (
	"testing"

	"github.com/system-inc/cohere/internal/format/format_options"
)

// formatIgnoreCases are the node after a cohere-format-ignore printed byte for byte as written while its
// neighbours are formatted: a mapping entry, one nested in a mapping, and a document body after the directive
// as the document head's last comment.
var formatIgnoreCases = []struct {
	name   string
	source string
	want   string
}{
	{
		name:   "a mapping entry after the bare directive",
		source: "a:   [1,   2]\n# cohere-format-ignore\nb:   [1,  2]\nc:   [1,  2]\n",
		want:   "a: [1, 2]\n# cohere-format-ignore\nb:   [1,  2]\nc: [1, 2]\n",
	},
	{
		name:   "a nested entry after the directive with its reason",
		source: "a:\n    b:   {c:   d}\n    # cohere-format-ignore: kept as typed\n    e:   {f:   g}\n",
		want:   "a:\n    b: { c: d }\n    # cohere-format-ignore: kept as typed\n    e:   {f:   g}\n",
	},
	{
		name:   "a document body after the directive in the document head",
		source: "# cohere-format-ignore: generated\n---\na:   [b,   c]\n",
		want:   "# cohere-format-ignore: generated\n---\na:   [b,   c]\n",
	},
}

func TestCohereFormatIgnoreKeepsTheNextNodeAsWritten(test *testing.T) {
	test.Parallel()
	for _, testCase := range formatIgnoreCases {
		formatted, formatError := Format("fixture.yaml", testCase.source, format_options.Default(), nil)
		if formatError != nil || formatted != testCase.want {
			test.Errorf("%s: formatted to %q (%v), want %q", testCase.name, formatted, formatError, testCase.want)
			continue
		}
		again, againError := Format("fixture.yaml", formatted, format_options.Default(), nil)
		if againError != nil || again != formatted {
			test.Errorf("%s: formatted again to %q (%v), want it unchanged", testCase.name, again, againError)
		}
	}
}
