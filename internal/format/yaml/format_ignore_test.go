package yaml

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

// formatIgnoreCases are the node after a cohere-format-ignore printed byte for byte as written while its
// neighbours are formatted: a mapping entry, one nested in a mapping, and a document body after the directive
// as the document head's last comment.
var formatIgnoreCases = []formatIgnoreCase{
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

// prettierIgnoreCases are prettier-ignore comments, which are ordinary comments: each prints as written and the
// node after it is formatted like any other, a mapping entry after one with text after it, a document body after
// one as the document head's last comment, and an entry after one spaced on both sides.
var prettierIgnoreCases = []formatIgnoreCase{
	{
		name:   "a comment with text after it before a mapping entry",
		source: "a:   [1,   2]\n# prettier-ignore keep\nb:   [1,  2]\nc:   [1,  2]\n",
		want:   "a: [1, 2]\n# prettier-ignore keep\nb: [1, 2]\nc: [1, 2]\n",
	},
	{
		name:   "a bare comment in the document head",
		source: "# prettier-ignore\n---\na:   [b,   c]\n",
		want:   "# prettier-ignore\n---\na: [b, c]\n",
	},
	{
		name:   "a comment spaced on both sides",
		source: "#  prettier-ignore  \nkey  :  value\n",
		want:   "#  prettier-ignore\nkey: value\n",
	},
}

func TestCohereFormatIgnoreKeepsTheNextNodeAsWritten(test *testing.T) {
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
		formatted, formatError := Format("fixture.yaml", testCase.source, format_testing.StandardForPrinterTests(), nil)
		if formatError != nil || formatted != testCase.want {
			test.Errorf("%s: formatted to %q (%v), want %q", testCase.name, formatted, formatError, testCase.want)
			continue
		}
		again, againError := Format("fixture.yaml", formatted, format_testing.StandardForPrinterTests(), nil)
		if againError != nil || again != formatted {
			test.Errorf("%s: formatted again to %q (%v), want it unchanged", testCase.name, again, againError)
		}
	}
}
