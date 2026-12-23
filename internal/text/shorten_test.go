package text

import "testing"

// TestShortenEndsOnAWholeCharacter: each cut that would fall inside 語 (three bytes) or 🎉 (four) ends before it, and
// one at its edge keeps it.
func TestShortenEndsOnAWholeCharacter(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		value string
		most  int
		want  string
	}{
		{"abcdef", 6, "abcdef"},
		{"abcdef", 4, "abcd"},
		{"ab語d", 6, "ab語d"},
		{"ab語d", 5, "ab語"},
		{"ab語d", 4, "ab"},
		{"ab語d", 3, "ab"},
		{"ab語d", 2, "ab"},
		{"🎉🎉", 7, "🎉"},
		{"🎉🎉", 3, ""},
		{"語", 0, ""},
		{"", 0, ""},
	} {
		if got := Shorten(row.value, row.most); got != row.want {
			test.Errorf("Shorten(%q, %d) = %q, want %q", row.value, row.most, got, row.want)
		}
	}
}
