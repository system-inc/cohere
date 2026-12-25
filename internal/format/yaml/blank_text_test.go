package yaml

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/format_testing"
)

// blankTextFixtures are texts whose string ends in a line that holds `~` alone, a blank that is text in YAML, with a
// comment below the string, and what each formats to, which is what the fork prints.
var blankTextFixtures = []struct {
	input  string
	output string
}{
	{input: "a:\n  b: |\n    x\n    ~\n  # end\nc: d\n",
		output: "a:\n    b: |\n        x\n        ~\n    # end\nc: d\n"},
	{input: "a:\n  b: >\n    x\n    ~\n  # end\nc: d\n",
		output: "a:\n    b: >\n        x\n        ~\n    # end\nc: d\n"},
	{input: "a:\n  - |\n    x\n    ~\n  # end\nd: e\n",
		output: "a:\n    - |\n        x\n        ~\n    # end\nd: e\n"},
	{input: "a: b\n  \u200b\n# end\n", output: "a: b\n    \u200b\n# end\n"},
	// The printer loses a no-break space itself here, as the fork does (#41hqs43).
	{input: "a: b\n  \u00a0\n# end\n", output: "a: b\n\n# end\n"},
}

// A line that holds a no-break space, or any blank but a space and a tab, is a line of text in YAML, never an empty one
// to keep above the comment below it.
func TestALineOfTextThatLooksBlankIsNoEmptyLine(test *testing.T) {
	test.Parallel()
	for _, blank := range []string{"\u00a0", "\u3000", "\u200b", "\u0085"} {
		for _, fixture := range blankTextFixtures {
			input := strings.ReplaceAll(fixture.input, "~", blank)
			want := strings.ReplaceAll(fixture.output, "~", blank)
			formatted, formatError := Format("a.yaml", input, format_testing.StandardForPrinterTests(), nil)
			if formatError != nil || formatted != want {
				test.Errorf("%q formats to\n%q (%v), want\n%q", input, formatted, formatError, want)
			}
		}
	}
}
