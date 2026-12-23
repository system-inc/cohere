package settings_file

import (
	"strings"
	"testing"
)

// TestTruncateCutsAtAWholeCharacter: a settings value quoted in part ends before the character its limit falls in.
func TestTruncateCutsAtAWholeCharacter(test *testing.T) {
	test.Parallel()
	start := strings.Repeat("a", 59)
	if got := Truncate(start + "語"); got != start+"..." {
		test.Errorf("got %q", got)
	}
}
