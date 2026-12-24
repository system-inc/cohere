package markdown

import (
	"testing"

	"github.com/system-inc/cohere/internal/format/differential"
	"github.com/system-inc/cohere/internal/testing/format_testing"
)

// liquidOverLines are texts holding a liquid tag that runs over a line ending, each of which formats to itself under
// the standard options, as it does in the Prettier fork (#4cv2avk). The parser opens a tag's next piece of text right
// after a line ending, before it has read the line, and slicing that piece panicked, so no document holding one
// formatted.
var liquidOverLines = []string{
	"A {% liquid\ntag %} inline.\n",
	"A {{ value\n}} inline.\n",
	// The closing braces begin the line and the opening ones end theirs.
	"A {{\n}} b.\n",
	"{% liquid\ntag %} inline.\n",
	"A {{ value\n\tmore }} inline.\n",
	"A {{ é\né }} é\n",
	"A {{ a\nb\nc\nd }} e {{ f\ng }}.\n",
	"> A {{ value\n> more }} inline.\n",
	"- A {% liquid\n  tag\n  end %} inline.\n",
}

func TestALiquidTagRunsOverLines(test *testing.T) {
	test.Parallel()
	for _, input := range liquidOverLines {
		formatted, formatError := Format(input, format_testing.StandardForPrinterTests(), nil)
		if formatError != nil {
			test.Errorf("%q: %v", input, formatError)
			continue
		}
		if formatted != input {
			test.Errorf("%q: %s", input, differential.FirstDifference(input, formatted))
		}
	}
}
