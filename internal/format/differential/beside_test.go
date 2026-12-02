package differential

import (
	"strings"
	"testing"
)

// TestBesideShowsBothSidesAroundTheFirstDifference pins what a red holds: the first differing line on both sides,
// the lines around it marked and numbered, and each text whole with its length.
func TestBesideShowsBothSidesAroundTheFirstDifference(test *testing.T) {
	test.Parallel()
	expected := "{\n    \"a\": 1,\n    \"b\": 2,\n}\n"
	actual := "{\n    \"a\": 1,\n    \"b\": 2\n}\n"
	account := Beside("the fork's", expected, "ours", actual)
	for _, want := range []string{
		`line 3: want "    \"b\": 2,", got "    \"b\": 2"`,
		"the fork's, around line 3:\n       1 | {\n       2 |     \"a\": 1,\n  >    3 |     \"b\": 2,\n       4 | }",
		"ours, around line 3:\n       1 | {\n       2 |     \"a\": 1,\n  >    3 |     \"b\": 2\n       4 | }",
		"the fork's, whole, 28 bytes:\n" + expected + "ours, whole, 27 bytes:\n" + strings.TrimSuffix(actual, "\n"),
	} {
		if !strings.Contains(account, want) {
			test.Errorf("Beside holds no\n%s\nin\n%s", want, account)
		}
	}
}

// TestBesideSaysWhereASideEnded: a side with fewer lines says it has ended at the line the other still has, and a
// text with no line ending at its end still leaves the next heading a line of its own.
func TestBesideSaysWhereASideEnded(test *testing.T) {
	test.Parallel()
	account := Beside("the fork's", "a\nb\nc", "ours", "a\nb")
	for _, want := range []string{
		"ours, around line 3:\n       1 | a\n       2 | b\n  >    3   (it has ended)",
		"the fork's, whole, 5 bytes:\na\nb\nc\nours, whole, 3 bytes:\na\nb",
	} {
		if !strings.Contains(account, want) {
			test.Errorf("Beside holds no\n%s\nin\n%s", want, account)
		}
	}
}
