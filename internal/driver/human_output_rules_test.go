//go:build cohere_rules

package driver

import (
	"strings"
	"testing"
)

// The lines are the output's visual design, the glyph slots and the path column filled as a run fills them.
func TestChangedFileLinesAlignMixedGlyphs(test *testing.T) {
	test.Parallel()
	files := []changedFile{
		{Path: "modules/shelves/StockCount.ts", Formatted: true},
		{Path: "app/shop/OrderRow.tsx", Fixed: true, Formatted: true,
			FixedBy: map[string]int{"prefer-const": 2, "prefer-nullish-coalescing": 1}},
		{Path: "modules/orders/OrderSync.ts", Fixed: true, FixedBy: map[string]int{"no-useless-default-assignment": 1}},
	}
	want := []string{
		"🪄💅 app/shop/OrderRow.tsx         prefer-const ×2, prefer-nullish-coalescing",
		"🪄   modules/orders/OrderSync.ts   no-useless-default-assignment",
		"  💅 modules/shelves/StockCount.ts",
	}
	got := changedFileLines(files, plain)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		test.Errorf("changed files:\n got\n%s\n want\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	// The rules are dim on a terminal, and nothing else on the line is styled.
	colored := changedFileLines(files[2:], textStyle{color: true})
	if want := "🪄   modules/orders/OrderSync.ts \x1b[2mno-useless-default-assignment\x1b[22m"; colored[0] != want {
		test.Errorf("colored changed file:\n got  %q\n want %q", colored[0], want)
	}
}

func TestFindingLine(test *testing.T) {
	test.Parallel()
	finding := runFinding{
		Path: "app/shop/Order.ts", Line: 12, Column: 5, Severity: "error",
		Rule: "nexus/consistency-no-abbreviated-identifier", MessageId: "abbreviated",
		Message: "`ctx` is an abbreviation.\nWrite `context`.",
	}
	want := "app/shop/Order.ts:12:5 error nexus/consistency-no-abbreviated-identifier `ctx` is an abbreviation. Write `context`."
	if got := findingLine(finding, plain); got != want {
		test.Errorf("finding line:\n got  %s\n want %s", got, want)
	}

	want = "app/shop/Order.ts:12:5 \x1b[31merror\x1b[39m \x1b[2mnexus/consistency-no-abbreviated-identifier\x1b[22m `ctx` is an abbreviation. Write `context`."
	if got := findingLine(finding, colored); got != want {
		test.Errorf("colored finding line:\n got  %q\n want %q", got, want)
	}

	finding.Severity = "warn"
	want = "app/shop/Order.ts:12:5 \x1b[2mwarn\x1b[22m \x1b[2mnexus/consistency-no-abbreviated-identifier\x1b[22m `ctx` is an abbreviation. Write `context`."
	if got := findingLine(finding, colored); got != want {
		test.Errorf("colored warning line:\n got  %q\n want %q", got, want)
	}
}
