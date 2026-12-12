package suppression

import (
	"strings"
	"testing"
)

// A range directive written as a line comment is read to be reported, in every honored spelling, and never
// as a directive (#4yvrfnk). Each line that is not one follows one that is and differs from it in one
// respect: a scope suffix that makes it a line directive, a block comment, a longer word, a word that does
// not open the comment, a name holding whitespace that makes it prose, a string literal.
func TestLineCommentRangesAreReadAndSilenceNothing(test *testing.T) {
	test.Parallel()
	lines := []string{
		"// cohere-disable consistency-no-enum",
		"// cohere-disable-next-line consistency-no-enum -- a line directive",
		"// eslint-disable consistency-no-enum, no-var -- the range meant",
		"/* eslint-disable no-var */",
		"// oxlint-disable",
		"// eslint-disabled,consistency-no-enum",
		"// verify-disable consistency-no-enum",
		"// see cohere-disable in the readme",
		"// cohere-enable",
		"// eslint-disable + generated banner keep the linter and future readers out.",
		"// eslint-enable consistency-no-enum",
		"const text = '// cohere-disable consistency-no-enum';",
		"enum Reported {}",
	}
	source := strings.Join(lines, "\n")
	index := Build(source)

	got := []string{}
	for _, lineRange := range index.LineCommentRanges() {
		got = append(got, lineRange.Word+"|"+strings.Join(lineRange.Rules, ",")+"|"+
			map[bool]string{true: "enable", false: "disable"}[lineRange.Enable]+"|"+
			source[lineRange.Position:lineRange.End])
	}
	want := []string{
		"cohere-disable|consistency-no-enum|disable|" + lines[0],
		"eslint-disable|consistency-no-enum,no-var|disable|" + lines[2],
		"oxlint-disable||disable|" + lines[4],
		"verify-disable|consistency-no-enum|disable|" + lines[6],
		"cohere-enable||enable|" + lines[8],
		"eslint-enable|consistency-no-enum|enable|" + lines[10],
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		test.Fatalf("line-comment ranges\n got: %q\nwant: %q", got, want)
	}

	// None of them is a directive: the two directives here are the next-line one and the block one.
	if len(index.Directives()) != 2 {
		test.Fatalf("read %d directives, want the next-line and the block one", len(index.Directives()))
	}
	if index.Suppresses("consistency-no-enum", offsetOfLine(source, 12)) {
		test.Fatal("a line-comment range silenced the enum below it")
	}
}
