package javascript

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/format_testing"
)

// commentLines are texts whose comments stand on lines of their own, with `~` for a blank, each written as the
// formatter writes it but for that blank.
var commentLines = []string{
	"'use client';\n~// About this file.\nexport const a = 1;\n",
	"/* cohere-disable-next-line x */~\nexport const a = 1;\n",
	"export const b = 1;~\n~/* one */~\n~// two\nexport const a = 1;\n",
	"first(\n    a,\n    ~// words\n    b,\n);\n",
	"export const a = {\n    b: 1,\n    ~/* words */~\n    c: 2,\n};\n",
	"first();\n~\n// words\n~\nsecond();\n",
}

// A comment stays on its line behind any blank JavaScript or TypeScript reads as one, as it does behind a plain space
// (#yshjwpg). The fork moves it up beside the code before it, or pulls the code after it up beside the comment.
func TestACommentBehindAnyBlankStaysOnItsLine(test *testing.T) {
	test.Parallel()
	options := format_testing.StandardForPrinterTests()
	for _, blank := range []string{
		"\u00a0", "\u0085", "\u200b", "\u1680", "\u2000", "\u200a", "\u202f", "\u205f", "\u3000", "\ufeff", "\v", "\f",
	} {
		for _, text := range commentLines {
			input := strings.ReplaceAll(text, "~", blank)
			want := strings.ReplaceAll(text, "~", "")
			formatted, formatError := Format("a.ts", input, options, nil)
			if formatError != nil || formatted != want {
				test.Errorf("%q formats to\n%s(%v), want\n%s", input, formatted, formatError, want)
			}
		}
	}
}
