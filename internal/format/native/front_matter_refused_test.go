package native_test

import (
	"testing"

	"github.com/system-inc/cohere/internal/format/native"
	"github.com/system-inc/cohere/internal/format/printing"
	"github.com/system-inc/cohere/internal/testing/format_testing"
)

// Front matter that isn't yaml refuses its file at the file's own line and column, wherever in the front matter the
// yaml parser stopped (#5cpafvg). Upstream prints it as written and says nothing, so the file read as formatted.
func TestBrokenFrontMatterRefusesItsFileWhereItBreaks(test *testing.T) {
	test.Parallel()
	for _, fixture := range []struct {
		fileName string
		text     string
		line     int
		column   int
	}{
		{fileName: "a.md", text: "---\nhint: [one] [two]\n---\n\nText.\n", line: 2, column: 13},
		{fileName: "a.md", text: "---\r\ntitle: Whole\r\ntags: [1, 2\r\nmore: 3\r\n---\r\n\r\nText.\r\n",
			line: 4, column: 1},
		// Indented, so the first line of what the yaml parser is handed doesn't start its line of the file.
		{fileName: "a.md", text: "---\n  hint: [one] [two]\n---\n", line: 2, column: 15},
		{fileName: "a.css", text: "---\ntitle: [1, 2\nmore: 3\n---\n\n.a {\n}\n", line: 3, column: 1},
	} {
		_, formatError := native.Formatter{Options: format_testing.StandardForPrinterTests()}.Format(
			fixture.fileName, fixture.text)
		failure, isSyntax := printing.SyntaxFailureOf(formatError)
		if !isSyntax || failure.Line != fixture.line || failure.Column != fixture.column {
			test.Errorf("%s %q is refused with %+v (marked %t), want line %d, column %d",
				fixture.fileName, fixture.text, failure, isSyntax, fixture.line, fixture.column)
		}
	}
}

// Prose between two horizontal rules is no front matter, though the printer reads it as some, and neither is toml,
// which no parser of cohere's reads.
func TestWhatIsNoYamlFrontMatterRefusesNothing(test *testing.T) {
	test.Parallel()
	for _, text := range []string{
		"---\n\n# A Title\n\nProse with a colon: \"and a quote.\n\n---\n\nMore.\n",
		"+++\ntitle = [1\n+++\n\nText.\n",
	} {
		formatted, formatError := native.Formatter{Options: format_testing.StandardForPrinterTests()}.Format(
			"a.md", text)
		if formatError != nil || formatted != text {
			test.Errorf("%q formats to %q, %v, want itself", text, formatted, formatError)
		}
	}
}
