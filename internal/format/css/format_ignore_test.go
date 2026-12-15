package css

import (
	"testing"

	"github.com/system-inc/cohere/internal/format/format_options"
)

// formatIgnoreCase is one source, css or scss, and what it formats to, which must format to itself again.
type formatIgnoreCase struct {
	name   string
	scss   bool
	source string
	want   string
}

// formatIgnoreCases are the node after a cohere-format-ignore, a rule and a declaration, printed byte for byte
// as written while the rules and declarations around it are formatted, in css and in scss's line comment.
var formatIgnoreCases = []formatIgnoreCase{
	{
		name:   "a rule after the bare directive",
		source: "a{color:red}\n/* cohere-format-ignore */\nb{color:RED;   margin:0 0 0 0}\nc{color:red}\n",
		want:   "a {\n    color: red;\n}\n/* cohere-format-ignore */\nb{color:RED;   margin:0 0 0 0}\nc {\n    color: red;\n}\n",
	},
	{
		name:   "a declaration after the directive with its reason",
		source: "b{\n/* cohere-format-ignore: kept as typed */\ncolor  :  RED;\nmargin:0}\n",
		want:   "b {\n    /* cohere-format-ignore: kept as typed */\n    color  :  RED;\n    margin: 0;\n}\n",
	},
	{
		name:   "an scss rule after the line directive with its reason",
		scss:   true,
		source: "// cohere-format-ignore: laid out by hand\na{color:RED;   margin:0 0 0 0}\nb{color:red}\n",
		want:   "// cohere-format-ignore: laid out by hand\na{color:RED;   margin:0 0 0 0}\nb {\n    color: red;\n}\n",
	},
}

// prettierIgnoreCases are prettier-ignore comments printed in cohere's words, any text after the directive kept as
// its reason and the whitespace inside the comment as written, while the node after each still prints as written;
// and a prettier-ignore-start, which css gives no meaning, left in its words.
var prettierIgnoreCases = []formatIgnoreCase{
	{
		name:   "the bare block directive",
		source: "/* prettier-ignore */\nb{color:RED;   margin:0 0 0 0}\nc{color:red}\n",
		want:   "/* cohere-format-ignore */\nb{color:RED;   margin:0 0 0 0}\nc {\n    color: red;\n}\n",
	},
	{
		name:   "a block directive with text after it",
		source: "b{\n/*   prettier-ignore laid out by hand   */\ncolor  :  RED;\nmargin:0}\n",
		want:   "b {\n    /*   cohere-format-ignore: laid out by hand   */\n    color  :  RED;\n    margin: 0;\n}\n",
	},
	{
		name:   "an scss line directive with its reason after a colon",
		scss:   true,
		source: "// prettier-ignore: keep\na{color:RED;   margin:0 0 0 0}\nb{color:red}\n",
		want:   "// cohere-format-ignore: keep\na{color:RED;   margin:0 0 0 0}\nb {\n    color: red;\n}\n",
	},
	{
		name:   "a range start, which css does not honor",
		source: "/* prettier-ignore-start */\na{color:red}\n",
		want:   "/* prettier-ignore-start */\na {\n    color: red;\n}\n",
	},
}

func TestCohereFormatIgnoreKeepsTheNextNodeAsWritten(test *testing.T) {
	test.Parallel()
	checkFormatIgnoreCases(test, formatIgnoreCases)
}

func TestPrettierIgnoreIsRewrittenToCohereFormatIgnore(test *testing.T) {
	test.Parallel()
	checkFormatIgnoreCases(test, prettierIgnoreCases)
}

// checkFormatIgnoreCases formats each case's source to its want, and that again to itself.
func checkFormatIgnoreCases(test *testing.T, cases []formatIgnoreCase) {
	test.Helper()
	for _, testCase := range cases {
		format := Format
		if testCase.scss {
			format = FormatScss
		}
		formatted, formatError := format(testCase.source, format_options.Default(), nil)
		if formatError != nil || formatted != testCase.want {
			test.Errorf("%s: formatted to %q (%v), want %q", testCase.name, formatted, formatError, testCase.want)
			continue
		}
		again, againError := format(formatted, format_options.Default(), nil)
		if againError != nil || again != formatted {
			test.Errorf("%s: formatted again to %q (%v), want it unchanged", testCase.name, again, againError)
		}
	}
}
