package native

import (
	"testing"

	"github.com/system-inc/cohere/internal/format/format_options"
	"github.com/system-inc/cohere/internal/testing/format_testing"
)

// frontMatterQuotedValues are front matter values in each quote style, with what each holds that Prettier would
// requote: an apostrophe, a double quote, a backslash escape and a doubled single quote.
var frontMatterQuotedValues = []string{
	`a: "a"`,
	`b: 'b'`,
	`title: "Kirk's title"`,
	`say: 'say "hi"'`,
	`tab: "a\tb"`,
	`apostrophe: 'it''s'`,
}

// frontMatterQuoteOptions are the option sets the front matter quote tests run under: the standard options, whose
// singleQuote is true, and the same with singleQuote false, so each quote style is the one Prettier would change.
func frontMatterQuoteOptions() map[string]format_options.Options {
	doubleQuote := format_testing.StandardForPrinterTests()
	doubleQuote.SingleQuote = false
	return map[string]format_options.Options{
		"standard":          format_testing.StandardForPrinterTests(),
		"singleQuote false": doubleQuote,
	}
}

// TestFrontMatterKeepsQuotesAsWritten formats markdown and css whose yaml front matter holds a value in each quote
// style, and requires each file to format to itself, and so to format the same a second time (#ztfxyw0). Front matter
// is prose metadata a person wrote, so the formatter keeps the quote each value was written with, where Prettier
// picks one from singleQuote and the content.
func TestFrontMatterKeepsQuotesAsWritten(test *testing.T) {
	test.Parallel()
	for optionsName, options := range frontMatterQuoteOptions() {
		formatter := Formatter{Options: options}
		for _, value := range frontMatterQuotedValues {
			for fileName, text := range map[string]string{
				"Probe.md": "---\n" + value + "\n---\n\nBody.\n",
				// An empty rule, so the css around the front matter reads the same at every tab width.
				"Probe.css": "---\n" + value + "\n---\n\na {\n}\n",
			} {
				formatted, formatError := formatter.Format(fileName, text)
				if formatError != nil {
					test.Errorf("%s, %s, %s: %v", optionsName, fileName, value, formatError)
					continue
				}
				if formatted != text {
					test.Errorf("%s, %s, %s: front matter was rewritten:\n%s", optionsName, fileName, value, formatted)
					continue
				}
				again, againError := formatter.Format(fileName, formatted)
				if againError != nil || again != formatted {
					test.Errorf("%s, %s, %s: a second format gave %q, %v", optionsName, fileName, value, again,
						againError)
				}
			}
		}
	}
}

// TestYamlOutsideFrontMatterPicksQuotesAsPrettier pins that only front matter keeps its quotes: a .yaml file still
// has each quote picked as Prettier picks it, from singleQuote and the content. A fenced yaml block in markdown is
// not formatted at all, where Prettier formats it as yaml: a fence keeps its code as written (#jpejr6y).
func TestYamlOutsideFrontMatterPicksQuotesAsPrettier(test *testing.T) {
	test.Parallel()
	options := frontMatterQuoteOptions()["singleQuote false"]
	formatter := Formatter{Options: options}
	for _, each := range []struct {
		fileName string
		text     string
		expected string
	}{
		{fileName: "Probe.yaml", text: "tag: 'x'\n", expected: "tag: \"x\"\n"},
		{fileName: "Probe.yaml", text: "apostrophe: 'it''s'\n", expected: "apostrophe: \"it's\"\n"},
		{fileName: "Probe.md", text: "```yaml\ntag: 'x'\n```\n", expected: "```yaml\ntag: 'x'\n```\n"},
	} {
		formatted, formatError := formatter.Format(each.fileName, each.text)
		if formatError != nil {
			test.Errorf("%s, %q: %v", each.fileName, each.text, formatError)
			continue
		}
		if formatted != each.expected {
			test.Errorf("%s, %q: formatted to %q, where Prettier's quote is %q", each.fileName, each.text, formatted,
				each.expected)
		}
	}
}
