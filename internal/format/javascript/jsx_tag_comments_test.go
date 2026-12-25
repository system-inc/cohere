package javascript

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/format/estree"
	"github.com/system-inc/cohere/internal/format/format_options"
	"github.com/system-inc/cohere/internal/testing/format_testing"
)

// jsxTagComments are comments inside a JSX tag, and what each formats to (#rp7bh3g). The fork writes the first six out
// as words on the page, and the next four with the comment against the `<`, where `</` opens a closing tag instead.
var jsxTagComments = []struct {
	input  string
	output string
}{
	{input: "export const a = <p><b>one</b // a plain note\n> two</p>;\n",
		output: "export const a = (\n    <p>\n        <b>\n            one\n" +
			"        </b // a plain note\n        >{' '}\n        two\n    </p>\n);\n"},
	{input: "export const a = <p><b>one</b // <p>\n> two</p>;\n",
		output: "export const a = (\n    <p>\n        <b>\n            one\n" +
			"        </b // <p>\n        >{' '}\n        two\n    </p>\n);\n"},
	{input: "export const a = <a. // note\nb>one</a.b>;\n",
		output: "export const a = (\n    <a.b // note\n    >\n        one\n    </a.b>\n);\n"},
	{input: "export const a = <p><a. // note\nb /> two</p>;\n",
		output: "export const a = (\n    <p>\n        <a.b // note\n        />{' '}\n        two\n    </p>\n);\n"},
	{input: "export const a = <p><a // note\n.b.c /> two</p>;\n",
		output: "export const a = (\n    <p>\n        <a.b.c // note\n        />{' '}\n        two\n    </p>\n);\n"},
	// No blank between the tag and the text after it.
	{input: "export const a = <p><b>one</b // <p>\n></p>;\n",
		output: "export const a = (\n    <p>\n        <b>\n            one\n" +
			"        </b // <p>\n        >\n    </p>\n);\n"},
	{input: "export const a = < /* a */ b>one</b>;\n", output: "export const a = < /* a */ b>one</b>;\n"},
	{input: "export const a = < /* a */ b />;\n", output: "export const a = < /* a */ b />;\n"},
	{input: "export const a = < /* a */>one</>;\n", output: "export const a = < /* a */>one</>;\n"},
	{input: "export const a = <\n// note\nb>one</b>;\n",
		output: "export const a = (\n    <\n        // note\n        b\n    >\n        one\n    </b>\n);\n"},
	// Code follows the closing tag, not the page's text, so the comment goes after the statement, as the fork has it.
	{input: "export const a = <b>one</b // note\n>;\n", output: "export const a = <b>one</b>; // note\n"},
}

func TestACommentInsideAJsxTagStaysAComment(test *testing.T) {
	test.Parallel()
	for _, fixture := range jsxTagComments {
		formatted, formatError := Format("a.tsx", fixture.input, format_testing.StandardForPrinterTests(), nil)
		if formatError != nil || formatted != fixture.output {
			test.Errorf("%q formats to\n%s(%v), want\n%s", fixture.input, formatted, formatError, fixture.output)
		}
	}
}

// jsxTagTokens are elements cut between every two tokens, so a comment can stand in each gap.
var jsxTagTokens = map[string][]string{
	"pair":      {"<", "b", ">", "one", "<", "/", "b", ">"},
	"empty":     {"<", "b", ">", "<", "/", "b", ">"},
	"self":      {"<", "b", "/", ">"},
	"dotted":    {"<", "a", ".", "b", "/", ">"},
	"member":    {"<", "a", ".", "b", ">", "one", "<", "/", "a", ".", "b", ">"},
	"namespace": {"<", "a", ":", "b", ">", "one", "<", "/", "a", ":", "b", ">"},
	"fragment":  {"<", ">", "one", "<", "/", ">"},
	"generic":   {"<", "b", "<", "string", ">", " c", ">", "one", "<", "/", "b", ">"},
	"deep":      {"<", "a", ".", "b", ".", "c", ">", "one", "<", "/", "a", ".", "b", ".", "c", ">"},
	"typed":     {"<", "b", "<", "string", ">", "/", ">"},
	"prefixed":  {"<", "b", " x", ":", "y", ">", "one", "<", "/", "b", ">"},
	"nested":    {"<", "b", " c", "=", "<", "i", ">", "<", "/", "i", ">", ">", "one", "<", "/", "b", ">"},
	"string":    {"<", "b", " c", "=", "'d'", ">", "one", "<", "/", "b", ">"},
	"attributes": {"<", "b", " c", "=", "'d'", " e", "=", "{", "f", "}", " {", "...", "g", "}", ">", "one", "<", "/",
		"b", ">"},
}

// A comment in any gap of any element is still the same comment once formatted, and the page's text, its spaces
// included, is what it was, under options that lay tags out differently.
func TestACommentInAnyGapOfAnElementChangesNothingOnThePage(test *testing.T) {
	test.Parallel()
	standard := format_testing.StandardForPrinterTests()
	sameLine, narrow := standard, standard
	sameLine.BracketSameLine = true
	narrow.PrintWidth = 20
	checked := 0
	for element, tokens := range jsxTagTokens {
		for _, comment := range []string{"/* note */", " /* note */ ", " // note\n", "\n// note\n", " // <p>\n"} {
			for gap := 1; gap < len(tokens); gap++ {
				cut := strings.Join(tokens[:gap], "") + comment + strings.Join(tokens[gap:], "")
				for _, input := range []string{
					"export const page = " + cut + ";\n",
					"export const page = <p>zero " + cut + " two</p>;\n",
					// In braces no element holds the tag, and the braces keep the comment from the text after them.
					"export const page = <p>zero {" + cut + "} two</p>;\n",
				} {
					said, saidError := jsxPage(input)
					if saidError != nil || !strings.HasPrefix(said, "[") {
						// The gap was in the page's text, or no place for a comment, so there is nothing to keep.
						continue
					}
					for name, options := range map[string]format_options.Options{
						"standard": standard, "bracket on the same line": sameLine, "narrow": narrow,
					} {
						checked++
						requireSamePage(test, fmt.Sprintf("%s, %s", element, name), input, said, options)
					}
				}
			}
		}
	}
	if checked < 1000 {
		test.Errorf("only %d rows held a comment to keep, so the gaps are no longer being cut", checked)
	}
}

// requireSamePage requires input, which says said, to say the same formatted once and formatted again.
func requireSamePage(test *testing.T, name string, input string, said string, options format_options.Options) {
	test.Helper()
	text := input
	for range 2 {
		formatted, formatError := Format("a.tsx", text, options, nil)
		if formatError != nil {
			test.Errorf("%s: %q does not format: %v", name, text, formatError)
			return
		}
		if now, nowError := jsxPage(formatted); nowError != nil || now != said {
			test.Errorf("%s: %q formats to\n%swhich says %q (%v), want %q", name, text, formatted, now, nowError, said)
			return
		}
		text = formatted
	}
}

// jsxPage is what a file says: its comments, then its tags and the text React renders between them, where a line break
// and the blanks around it are no space, and `{' '}` is one.
func jsxPage(text string) (string, error) {
	root, comments, _, parseError := estree.ParseTypeScriptFrom("a.tsx", text, nil, nil)
	if parseError != nil {
		return "", parseError
	}
	var page strings.Builder
	for _, comment := range comments {
		fmt.Fprintf(&page, "[%s %s]", comment.Type(), strings.TrimSpace(comment.String("value")))
	}
	var visit func(node *estree.Node)
	visit = func(node *estree.Node) {
		switch {
		case node.Is("JSXText"):
			page.WriteString(renderedJsxText(node.String("value")))
		case node.Is("JSXExpressionContainer") && node.Child("expression").Is("Literal"):
			page.WriteString(node.Child("expression").String("value"))
			return
		case node.Is("JSXIdentifier"):
			fmt.Fprintf(&page, "<%s>", node.String("name"))
		}
		for _, key := range node.Keys() {
			for _, child := range append(slices.Clone(node.List(key)), node.Child(key)) {
				if child != nil {
					visit(child)
				}
			}
		}
	}
	visit(root)
	return page.String(), nil
}

// renderedJsxText is the text React renders for a JSXText: each line without the blanks at a line break, and the lines
// that hold anything joined by one space.
func renderedJsxText(text string) string {
	lines := strings.Split(text, "\n")
	var rendered []string
	for index, line := range lines {
		if index > 0 {
			line = strings.TrimLeft(line, " \t")
		}
		if index < len(lines)-1 {
			line = strings.TrimRight(line, " \t")
		}
		if line != "" {
			rendered = append(rendered, line)
		}
	}
	return strings.Join(rendered, " ")
}
