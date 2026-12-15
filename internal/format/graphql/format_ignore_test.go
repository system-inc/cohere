package graphql

import (
	"testing"

	"github.com/system-inc/cohere/internal/format/format_options"
)

// formatIgnoreCases are the node after a cohere-format-ignore, a definition and a field, printed byte for byte
// as written while the definitions and fields around it are formatted.
var formatIgnoreCases = []struct {
	name   string
	source string
	want   string
}{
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

func TestCohereFormatIgnoreKeepsTheNextNodeAsWritten(test *testing.T) {
	test.Parallel()
	for _, testCase := range formatIgnoreCases {
		formatted, formatError := Format(testCase.source, format_options.Default())
		if formatError != nil || formatted != testCase.want {
			test.Errorf("%s: formatted to %q (%v), want %q", testCase.name, formatted, formatError, testCase.want)
			continue
		}
		again, againError := Format(formatted, format_options.Default())
		if againError != nil || again != formatted {
			test.Errorf("%s: formatted again to %q (%v), want it unchanged", testCase.name, again, againError)
		}
	}
}
