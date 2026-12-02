package micromark

import "testing"

// wikiLinkFixtures are inputs where every `[` that reaches the text tokenizer opens a wiki link that
// closes, so labelStartLink and labelEnd never keep a token. They hold no list, emphasis, strikethrough,
// math, liquid, html, table, footnote or autolink-literal syntax, and no stray `[`: where those
// constructs are still pending a fixture leaning on them would differ for reasons that are not
// wikiLink's. The refusals, which leave their `[` to labelStartLink, are wikiLinkRefusalFixtures below.
// Cut to the rows the planted mutants need (#fje72wc; see oracle_test.go).
var wikiLinkFixtures = []string{
	// The plain link, and the alias divider the fork disables: `|` is an ordinary target character.
	"[[a]]",

	// Flow around it: headings, block quotes, indented and fenced code (no text, so no link).
	"# [[a]]",
	"# [[a]] #",
	"> a\n> [[b]]",
	"> [[a]]\nb",
	">\t[[a]]",
	"    [[a]]",
	"\t[[a]]",
	"```\n[[a]]\n```",
	"```[[a]]\n```",
}

// wikiLinkRefusalFixtures are the inputs where the attempt fails and the `[` falls to labelStartLink,
// whose leftover tokens labelEnd's resolveAll turns into data.
// Cut to the rows the planted mutants need (#fje72wc; see oracle_test.go).
var wikiLinkRefusalFixtures = []string{
	// End of input in each state.
	"[",
	"[[a]",

	// No data: empty, spaces and tabs only.
	"[[ ]]",
	"[[\t]]",

	// The end marker: one bracket, then something else.
	"[[a](b)]]",
	"[[a]\n]]",

	// Line endings in consumeData and consumeTarget.
	"> [[a\n> b]]",

	// A refusal beside a link, and the links inside other labels.
	"[[a\n[[b]]",
	"![[a]]",
	"[x [[a]]](b)",
}

func TestWikiLinkEvents(test *testing.T) {
	test.Parallel()
	compareEvents(test, wikiLinkFixtures)
}

func TestWikiLinkRefusalEvents(test *testing.T) {
	test.Parallel()
	compareEvents(test, wikiLinkRefusalFixtures)
}
