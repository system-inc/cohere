package micromark

import (
	"fmt"
	"testing"
)

// htmlTextFixtures exercise core html-text.js. Through the fork's extension set core htmlText is never
// what matches: the fork's copy is tried first on `<` and accepts the same inputs, so core only ever runs
// after it has already failed. TestHtmlTextEvents therefore compares against upstream's events recorded
// without the override (overrideHtmlTextSyntax() dropped from the recorder's options, htmlTextOverrideExtension
// dropped from the Go list), where core is the one that wins.
//
// They avoid the constructs still pending, outside a matched tag (inside one, htmlText consumes the
// characters and nothing else is tried): attention (`*`, `_`), label ends and so any `[` or `]` (an
// unmatched `[` needs labelEnd's resolveAll to fall back to data), definitions, lists (no line starts with
// `-`, `+`, `*` or a digit and a dot), math (`$`), liquid (`{`), wiki links, strikethrough (`~`), tables
// (`|`), footnotes, the GFM autolink literals (no `www.`, `http://` or `a@b.c` left over by a failure) and
// htmlFlow: every first line starts with text, and no later line starts with a `<` that a kind 1 to 6
// HTML block could open on (kind 7 cannot interrupt a paragraph). CommonMark examples 618, 619 (a failure
// leaves `_` or `*`) and 627 (`$` around a failure would be math) are left out for that reason.
// Cut to the rows the planted mutants need (#fje72wc; see oracle_test.go).
var htmlTextFixtures = []string{
	// CommonMark 0.31.2 "Raw HTML" examples, the ones that stay inside ported constructs.
	"<a><bab><c2c>\n",
	"<a/><b2/>\n",
	"<a foo=\"bar\" bam = 'baz <em>\"</em>'\n_boolean zoop:33=zoop:33 />\n",
	"foo <!--> foo -->\n\nfoo <!---> foo -->\n",

	// declarationOpen, commentOpenInside, comment, commentClose, commentEnd.
	"a <!---> b",

	// cdataOpenInside, cdata, cdataClose, cdataEnd.
	"a <![CDATA[b]]]> c",

	// tagOpen.
	"a <b/> c",

	// tagOpenAttributeValueBefore, the quoted and unquoted values, tagOpenAttributeValueQuotedAfter.
	"a <b c=d`e> f",
	"a <b c=\"d\"\ne> f",

	// lineEndingAfter: the next line's indent, a linePrefix of at most 3 columns here (factorySpace max 4).
	"a <b\n    c> d",
	"a <b\n     c> d",

	// Around it: other text, escapes, headings, block quotes, setext, several in a row.
	"# a <b> c",
	"# a <b c=\"d\"> #",
	"> a <b\n> c=\"d\"> e",
	"> a <b c=\"d\n> e\"> f",
}

func TestHtmlTextEvents(test *testing.T) {
	test.Parallel()
	compareEventsWithoutHtmlTextOverride(test, htmlTextFixtures)
}

// compareEventsWithoutHtmlTextOverride is compareEvents with the fork's html-text override left out of both
// sides, so core htmlText is the construct that runs on `<` after autolink.
func compareEventsWithoutHtmlTextOverride(test *testing.T, inputs []string) {
	test.Helper()
	answers := readEventAnswers(test, "EventsWithoutHtmlTextOverride", inputs)
	extensions := []*Extension{gfmExtension(), mathExtension(), wikiLinkExtension(), liquidExtension()}
	port := func(input string) []string {
		return htmlTextPortEvents(input, extensions)
	}
	compareEventAnswers(test, answers, inputs, port, func(index int) string {
		return fmt.Sprintf("input %q", truncateInput(inputs[index]))
	})
}

// htmlTextPortEvents is portEvents with the extensions as a parameter.
func htmlTextPortEvents(input string, extensions []*Extension) (described []string) {
	defer func() {
		if recovered := recover(); recovered != nil {
			described = []string{fmt.Sprintf("panic: %v", recovered)}
		}
	}()
	for _, event := range Parse(SourceUnits(input), Combine(extensions), nil) {
		kind := "exit"
		if event.Enter {
			kind = "enter"
		}
		start, end := event.Token.Start, event.Token.End
		described = append(described, fmt.Sprintf("%s %s %d:%d:%d-%d:%d:%d", kind, event.Token.Type,
			start.Line, start.Column, start.Offset, end.Line, end.Column, end.Offset))
	}
	return described
}
