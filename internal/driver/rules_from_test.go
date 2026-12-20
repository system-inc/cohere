package driver

import (
	"strings"
	"testing"
)

// An override's `rulesFrom` end to end (#xm60qr6), on Adamic's shape: a project extending cohere:typescript whose
// fixed measurement set, bench/holdout's `.a` files, is linted by cohere:adamic's rules alone. A file there reports
// the language's own violation and not cohere:typescript's; the same text outside the narrowing reports both, which is
// what shows cohere:typescript's rule is on; and the run counts the narrowed files as checked by the rules that ran, in
// the footer and in `--json`, never as fully linted and never as a gap.

// A narrowed file is no gap: the footer says the narrowing beside the counts, no marker of what went unchecked
// names it, and a summary with nothing else to say passes.
func TestRulesFromIsNeverAGap(test *testing.T) {
	test.Parallel()
	summary := runSummary{
		Rules:             12,
		FilesInScope:      3,
		FilesChecked:      3,
		LintedByRulesFrom: []rulesFromFiles{{RulesFrom: []string{"cohere:adamic", "cohere:style"}, Files: 1}},
	}
	line := footer(summary, textStyle{}, footerOptions{})
	if !strings.HasSuffix(line, "(12 rules • 3 checked) • 1 file linted by cohere:adamic, cohere:style alone "+
		"(overrides rulesFrom)") {
		test.Errorf("the footer reads %q", line)
	}
	if markers := uncheckedMarkers(summary); len(markers) > 0 || summary.failed() {
		test.Errorf("a narrowing read as a gap: markers %v, failed %v", markers, summary.failed())
	}
}
