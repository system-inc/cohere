package javascript

import "testing"

// Text of a JSX element that reads as a format-ignore comment is words on a page, and one in braces is a directive
// whatever the text beside it holds. Both parsers read them alike.
func TestIgnoreCommentsLeavesJsxTextAlone(test *testing.T) {
	test.Parallel()
	for _, parser := range []string{"typescript", "babel"} {
		fileName := map[string]string{"typescript": "View.tsx", "babel": "View.jsx"}[parser]
		for source, want := range map[string]int{
			"const a = <p>// cohere-format-ignore</p>;\n":                                          0,
			"const a = (\n    <p>\n        // cohere-format-ignore\n        <b />\n    </p>\n);\n": 0,
			"const a = <p>/* cohere-format-ignore */</p>;\n":                                       0,
			"const a = <p><b />// cohere-format-ignore</p>;\n":                                     0,
			"const a = <p>{b}/* cohere-format-ignore */</p>;\n":                                    0,
			"const a = <p>Don't ` {/* cohere-format-ignore */}<b /></p>;\n":                        1,
			"const a = <p><i>x</i>{/* cohere-format-ignore */}<b /></p>;\n":                        1,
		} {
			ignores, parseError := IgnoreComments(fileName, source, parser)
			if parseError != nil || len(ignores) != want {
				test.Errorf("%s: %q holds %d directives (%v), want %d", parser, source, len(ignores), parseError, want)
			}
		}
	}
}
