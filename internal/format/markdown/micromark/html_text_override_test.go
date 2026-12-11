package micromark

import "testing"

// htmlTextOverrideFixtures exercise the fork's html-text copy through the full extension set, the way
// Prettier parses. They avoid the same pending constructs htmlTextFixtures do (see there), and center on
// the one changed state: the whitespace after a line ending inside the construct, which core makes a
// linePrefix and the copy keeps in htmlTextData, after every state that can see a line ending.
//
// On `<` the copy is tried first, then autolink, then core htmlText. The copy and core accept the same
// inputs, so core never wins here: where the copy fails, core is tried and fails the same way (the "all
// fail" fixtures run that path). Core winning is covered by TestHtmlTextEvents, without the override.
// Cut to the rows the planted mutants need (#fje72wc; see oracle_test.go).
var htmlTextOverrideFixtures = []string{
	// Which construct wins on `<`: autolink, the copy, or none of the three.
	"a <ab:c> d",
	"a <b@c> d",
	"a <b@c d> e",
	"a <b-c@d> e",

	// tagOpenAttributeNameAfter, tagOpenAttributeValueBefore.
	"a <b c\n  =d> e",
	"a <b c\n\t=d> e",
	// A `.` in the name, so the line ending after it is the copy's to keep: core, which takes the name too, would
	// make it a linePrefix (#gnejse1).
	"a <b c.d\n  =e> f",

	// tagOpenAttributeValueQuoted, the case the fork's header names.
	"a <b c=\"\n  \"> d",

	// The other return states: comment, `CDATA`, declaration, instruction, tagCloseBetween.
	"a <!b\n  c> d",
	"a </b\n\t> c",

	// Inside other blocks: a block quote's continuation, a heading's single line, a setext heading.
	"> a <b c=\"d\n>   e\"> f",
	"> a <b\n>\tc> d",
	"# a <b c=\"d\"> e",
}

// TestHtmlTextOverrideEvents runs htmlTextOverrideFixtures through the full extension set. htmlTextFixtures are
// not run again here: of 46 mutants planted in the tokenizer, they caught nothing through the override that
// these fixtures, TestHtmlTextEvents or another construct's test did not (#1mcvp3r).
func TestHtmlTextOverrideEvents(test *testing.T) {
	test.Parallel()
	compareEvents(test, htmlTextOverrideFixtures)
}

// TestHtmlTextOverrideOrder checks the combined text constructs on `<`: the copy, then autolink, then core.
// mergeConstructs puts every construct not marked "after" before the existing ones, so `add: "before"`
// holds the copy ahead of the defaults.
func TestHtmlTextOverrideOrder(test *testing.T) {
	test.Parallel()
	constructs := MarkdownConstructs().Text.ByCode[CodeLessThan]
	want := []*Construct{htmlTextOverride, autolink, htmlText}
	if len(constructs) != len(want) {
		test.Fatalf("%d constructs on `<`, want %d", len(constructs), len(want))
	}
	for index := range want {
		if constructs[index] != want[index] {
			test.Errorf("construct %d on `<` is %q, not the expected one", index, constructs[index].Name)
		}
	}
}
