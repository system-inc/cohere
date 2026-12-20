package graphql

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

// formatIgnoreCases are the node after a cohere-format-ignore, a definition and a field, printed byte for byte
// as written while the definitions and fields around it are formatted.
var formatIgnoreCases = []formatIgnoreCase{
	{
		name:   "a definition after the bare directive",
		source: "# cohere-format-ignore\ntype   Kept{a:Int}\ntype Formatted{a:Int}\n",
		want:   "# cohere-format-ignore\ntype   Kept{a:Int}\ntype Formatted {\n    a: Int\n}\n",
	},
	{
		name:   "a field after the directive with its reason",
		source: "type Formatted{\n  # cohere-format-ignore: kept as typed\n  kept  (a:Int)  :  Int\n  b:Int}\n",
		want:   "type Formatted {\n    # cohere-format-ignore: kept as typed\n    kept  (a:Int)  :  Int\n    b: Int\n}\n",
	},
}

// prettierIgnoreCases are prettier-ignore comments, which are ordinary comments: each prints as written and the
// node after it is formatted like any other, a definition after one with text after it and a field after a bare
// one with no space after the hash.
var prettierIgnoreCases = []formatIgnoreCase{
	{
		name:   "a comment with text after it",
		source: "# prettier-ignore keep\ntype   Kept{a:Int}\ntype Formatted{a:Int}\n",
		want:   "# prettier-ignore keep\ntype Kept {\n    a: Int\n}\ntype Formatted {\n    a: Int\n}\n",
	},
	{
		name:   "a bare comment with no space after the hash",
		source: "type Formatted{\n  #prettier-ignore\n  kept  (a:Int)  :  Int\n  b:Int}\n",
		want:   "type Formatted {\n    #prettier-ignore\n    kept(a: Int): Int\n    b: Int\n}\n",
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
		formatted, formatError := Format(testCase.source, format_testing.StandardForPrinterTests())
		if formatError != nil || formatted != testCase.want {
			test.Errorf("%s: formatted to %q (%v), want %q", testCase.name, formatted, formatError, testCase.want)
			continue
		}
		again, againError := Format(formatted, format_testing.StandardForPrinterTests())
		if againError != nil || again != formatted {
			test.Errorf("%s: formatted again to %q (%v), want it unchanged", testCase.name, again, againError)
		}
	}
}
