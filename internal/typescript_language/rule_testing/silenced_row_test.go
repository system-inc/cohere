package rule_testing

import (
	"strings"
	"testing"
)

// TestTheSweptCommentStandsWhereAPersonWritesIt: above and behind each line, in either line ending, and with no line
// ending at the end.
func TestTheSweptCommentStandsWhereAPersonWritesIt(test *testing.T) {
	test.Parallel()
	for _, ending := range []string{"\n", "\r\n"} {
		source := strings.ReplaceAll("first();\n    second();\nthird();", "\n", ending)
		for _, word := range []string{"first", "second", "third"} {
			for _, isAbove := range []bool{true, false} {
				swept := withSilencingComment(source, strings.Index(source, word), isAbove)
				if !isWhereAPersonWritesIt(swept, word, isAbove) ||
					strings.Count(swept, ending) != strings.Count(swept, "\n") {
					test.Errorf("for %s the comment stands in\n%q", word, swept)
				}
			}
		}
	}
}

// TestACommentNobodyCouldWriteFailsTheSweep: the sweep's own check says no to a comment behind a carriage return, in
// the middle of a line, or a line too far away.
func TestACommentNobodyCouldWriteFailsTheSweep(test *testing.T) {
	test.Parallel()
	const comment = "// cohere-disable-line nexus/swept-word -- put in by the sweep"
	for name, row := range map[string]struct {
		swept   string
		isAbove bool
	}{
		"behind a carriage return":    {"first();\r " + comment + "\nsecond();\r\n", false},
		"above, with a line between":  {comment + "\n\nfirst();\n", true},
		"above, before a lone return": {comment + "\r\rfirst();\n", true},
		"with code written behind it": {"first(); " + comment + " second();\n", false},
		"on the line below":           {"first();\n" + comment + "\n", false},
		"not there":                   {"first();\n", false},
	} {
		if isWhereAPersonWritesIt(row.swept, "first", row.isAbove) {
			test.Errorf("%s: the check takes %q", name, row.swept)
		}
	}
	if !hasLoneLineEnding("first();\rsecond();\n") || !hasLoneLineEnding("first();\u2028") ||
		hasLoneLineEnding("first();\r\nsecond();\n") {
		test.Error("a lone line ending is told wrongly")
	}
}
