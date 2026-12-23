package differential

import (
	"strings"
	"testing"
)

// TestFirstDifferenceQuotesWhitespace pins why both lines are quoted: a trailing space must be visible.
func TestFirstDifferenceQuotesWhitespace(test *testing.T) {
	test.Parallel()
	got := FirstDifference("a\nb\n", "a\nb \n")
	if !strings.Contains(got, `"b"`) || !strings.Contains(got, `"b "`) || !strings.Contains(got, "line 2") {
		test.Fatalf("FirstDifference = %q", got)
	}
}

// TestALongLineIsCutAtAWholeCharacter: a line quoted in a difference ends before the character its limit falls in.
func TestALongLineIsCutAtAWholeCharacter(test *testing.T) {
	test.Parallel()
	start := strings.Repeat("a", 119)
	if got := truncate(start + "語"); got != start+"…" {
		test.Errorf("got %q", got)
	}
}
