package driver

import (
	"strings"
	"testing"
)

// A comment is quoted on one line and a long one is cut, on a whole character, so the finding stays one line.
func TestAHeldFixQuotesItsComment(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		deleted []string
		want    string
	}{
		"none":       {nil, ""},
		"one":        {[]string{"/* why */"}, "the fix would delete the comment `/* why */`"},
		"several":    {[]string{"// first", "// second"}, "the fix would delete 2 comments, the first `// first`"},
		"over lines": {[]string{"/*\n * why\n */"}, "the fix would delete the comment `/* * why */`"},
		"sixty bytes": {
			[]string{"// " + strings.Repeat("a", 57)},
			"the fix would delete the comment `// " + strings.Repeat("a", 57) + "`",
		},
		"more": {
			[]string{"// " + strings.Repeat("long ", 20)},
			"the fix would delete the comment `// " + strings.Repeat("long ", 11) + "lo…`",
		},
		"more, in letters of two bytes": {
			[]string{"// " + strings.Repeat("é", 40)},
			"the fix would delete the comment `// " + strings.Repeat("é", 28) + "…`",
		},
	} {
		if got := heldForComments(row.deleted).Reason; got != row.want {
			test.Errorf("%s: the reason is %q, want %q", name, got, row.want)
		}
	}
}

// A suggestion that deletes a comment says so after its own words, whether or not they end in a period.
func TestASuggestionSaysItDeletesAComment(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		message string
		deleted []string
		want    string
	}{
		"none":        {"Use `[]`", nil, "Use `[]`"},
		"one":         {"Use `[]`.", []string{"/* why */"}, "Use `[]`. It also deletes a comment."},
		"no period":   {"Use `[]`", []string{"/* why */"}, "Use `[]`. It also deletes a comment."},
		"two of them": {"Use `[]`.", []string{"// first", "// second"}, "Use `[]`. It also deletes 2 comments."},
	} {
		if got := sayingItDeletes(row.message, row.deleted); got != row.want {
			test.Errorf("%s: it says %q, want %q", name, got, row.want)
		}
	}
}
