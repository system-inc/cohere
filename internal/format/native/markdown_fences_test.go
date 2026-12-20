package native

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/format_testing"
)

// markdownFences are fenced code blocks in languages with a native printer, each code written as no printer writes
// it, with the file name its code formats as on its own. Prettier formats such a fence as its language; ours keeps
// it as written (#jpejr6y), since a code block's characters are what the document says.
var markdownFences = []struct {
	language string
	fileName string
	code     string
}{
	{"json", "probe.json", "{\"a\": 1,\n  \"b\":[1,2]}\n"},
	{"jsonc", "probe.jsonc", "{\"a\":1, // why\n}\n"},
	{"ts", "probe.ts", "const   value : number=1\n"},
	{"tsx", "probe.tsx", "const element = <div   className=\"a\">{ value }</div>\n"},
	{"js", "probe.js", "let list = [1,2,3].map(x=>x*2)\n"},
	{"css", "probe.css", "a{color:red;font-family:\"SF Mono\"}\n"},
	{"yaml", "probe.yaml", "key:   'value'\n"},
	{"graphql", "probe.graphql", "query { user(id:1){ name } }\n"},
}

// TestMarkdownFencesKeepTheirCode formats each fence on its own, in a list item and in a block quote, and requires
// the markdown to format to itself. Its control formats the same code as a file of its language and requires that to
// change, so a fence that kept its code only because the code was already formatted could not pass.
func TestMarkdownFencesKeepTheirCode(test *testing.T) {
	test.Parallel()
	formatter := Formatter{Options: format_testing.StandardForPrinterTests()}
	for _, fence := range markdownFences {
		formattedAlone, formatError := formatter.Format(fence.fileName, fence.code)
		if formatError != nil {
			test.Errorf("%s: %v", fence.fileName, formatError)
			continue
		}
		if formattedAlone == fence.code {
			test.Errorf("%s: %q is already formatted, so its fence proves nothing", fence.fileName, fence.code)
		}
		fenced := "```" + fence.language + "\n" + fence.code + "```\n"
		for _, markdown := range []string{
			fenced,
			"- item\n\n" + indentLines(fenced, "    "),
			"> Quoted:\n>\n" + indentLines(fenced, "> "),
		} {
			formatted, markdownError := formatter.Format("Probe.md", markdown)
			if markdownError != nil {
				test.Errorf("%s: %v", fence.language, markdownError)
				continue
			}
			if formatted != markdown {
				test.Errorf("%s: %q formatted to %q", fence.language, markdown, formatted)
			}
		}
	}
}

// TestMarkdownFrontMatterIsStillFormatted: front matter is the file's metadata, not code the document quotes, so it
// is still formatted as yaml beside a fence kept as written.
func TestMarkdownFrontMatterIsStillFormatted(test *testing.T) {
	test.Parallel()
	source := "---\ntitle:   Probe\ntags: [ a,  b ]\n---\n\n```json\n{\"a\":1}\n```\n"
	expected := "---\ntitle: Probe\ntags: [a, b]\n---\n\n```json\n{\"a\":1}\n```\n"
	formatted, formatError := Formatter{Options: format_testing.StandardForPrinterTests()}.Format("Probe.md", source)
	if formatError != nil {
		test.Fatal(formatError)
	}
	if formatted != expected {
		test.Errorf("formatted to %q, where the front matter is formatted and the fence kept: %q", formatted, expected)
	}
}

// indentLines is text with prefix before each line that holds anything.
func indentLines(text string, prefix string) string {
	lines := strings.Split(text, "\n")
	for index, line := range lines {
		if line != "" {
			lines[index] = prefix + line
		}
	}
	return strings.Join(lines, "\n")
}
