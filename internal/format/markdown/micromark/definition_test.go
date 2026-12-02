package micromark

import "testing"

// definitionFixtures are definitions on their own, with no later reference, `[[` or `[^`: written while
// labelEnd, wiki-link and gfm-footnote were stubs, so nothing here leans on them. References to defined
// labels are definitionReferenceFixtures below.
// Cut to the rows the planted mutants need (#fje72wc; see oracle_test.go).
var definitionFixtures = []string{
	// CommonMark examples, the ones that stay inside ported constructs, with their trailing references
	// dropped.
	"[foo]: /url \"title\"\n",
	"    [foo]: /url \"title\"\n",
	"```\n[foo]: /url\n```\n",
	"[foo]: /url\nbar\n===\n",

	// The marker and the whitespace after it.
	"[a]:\n b",
	"[a]:\n\tb",

	// The destination: enclosed, raw, escapes, balance, references.
	"[a]: <b\\>c>",

	// The title: every marker, empty, escapes, on further lines, trailing whitespace.
	"[a]: b ()",
	"[a]: b\r(c)",

	// Around it: indentation, more definitions, paragraphs, other flow and containers.
	" \t[a]: b",
	"[a]: b\n# c",
	"[a]: b\n```\nc\n```",
	"[a]: b\nc\n---",
	"# a\n[b]: c",
	"> [a]: b\n> c",
	"> [a]:\nb",
	"> [a]: b\n> \"c\"",
	"> [a]: b\n\"c\"",
}

// definitionFailureFixtures are the paths where definition fails: each leaves a `[` in a paragraph, which
// labelEnd's resolveAll turns into data.
// Cut to the rows the planted mutants need (#fje72wc; see oracle_test.go).
var definitionFailureFixtures = []string{
	"[foo]: /url 'title\n\nwith blank line'\n",
	"[]: a",
	"[ ]: a",
	"> [a]:\n\nb",
}

// definitionReferenceFixtures are references to defined labels, which only the identifiers definition
// records let labelEnd resolve: shortcut, full and collapsed, before and after the definition, normalized.
// Cut to the rows the planted mutants need (#fje72wc; see oracle_test.go).
var definitionReferenceFixtures = []string{
	"[foo]: /url\n\n[foo]",
	"> [a]: b\n\n[a]",
}

func TestDefinitionEvents(test *testing.T) {
	test.Parallel()
	compareEvents(test, definitionFixtures)
}

func TestDefinitionFailureEvents(test *testing.T) {
	test.Parallel()
	compareEvents(test, definitionFailureFixtures)
}

func TestDefinitionReferenceEvents(test *testing.T) {
	test.Parallel()
	compareEvents(test, definitionReferenceFixtures)
}
