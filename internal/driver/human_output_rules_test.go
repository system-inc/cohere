//go:build cohere_rules

package driver

import (
	"strings"
	"testing"
)

// The lines are Kirk's, from the visual spec of 2026-10-04, with the glyph slots and path column filled
// in as the spec describes them.
func TestChangedFileLinesAlignMixedGlyphs(test *testing.T) {
	test.Parallel()
	files := []changedFile{
		{Path: "modules/pensieve/Recall.ts", Formatted: true},
		{Path: "app/os/SessionRow.tsx", Fixed: true, Formatted: true,
			FixedBy: map[string]int{"prefer-const": 2, "prefer-nullish-coalescing": 1}},
		{Path: "modules/data/DataSync.ts", Fixed: true, FixedBy: map[string]int{"no-useless-default-assignment": 1}},
	}
	want := []string{
		"🪄💅 app/os/SessionRow.tsx      prefer-const ×2, prefer-nullish-coalescing",
		"🪄   modules/data/DataSync.ts   no-useless-default-assignment",
		"  💅 modules/pensieve/Recall.ts",
	}
	got := changedFileLines(files, plain)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		test.Errorf("changed files:\n got\n%s\n want\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	// The rules are dim on a terminal, and nothing else on the line is styled.
	colored := changedFileLines(files[2:], textStyle{color: true})
	if want := "🪄   modules/data/DataSync.ts \x1b[2mno-useless-default-assignment\x1b[22m"; colored[0] != want {
		test.Errorf("colored changed file:\n got  %q\n want %q", colored[0], want)
	}
}

func TestFindingLine(test *testing.T) {
	test.Parallel()
	finding := runFinding{
		Path: "app/os/Session.ts", Line: 12, Column: 5, Severity: "error",
		Rule: "nexus/consistency-no-abbreviated-identifier", MessageId: "abbreviated",
		Message: "`ctx` is an abbreviation.\nWrite `context`.",
	}
	want := "app/os/Session.ts:12:5 error nexus/consistency-no-abbreviated-identifier `ctx` is an abbreviation. Write `context`."
	if got := findingLine(finding, plain); got != want {
		test.Errorf("finding line:\n got  %s\n want %s", got, want)
	}

	want = "app/os/Session.ts:12:5 \x1b[31merror\x1b[39m \x1b[2mnexus/consistency-no-abbreviated-identifier\x1b[22m `ctx` is an abbreviation. Write `context`."
	if got := findingLine(finding, colored); got != want {
		test.Errorf("colored finding line:\n got  %q\n want %q", got, want)
	}

	finding.Severity = "warn"
	want = "app/os/Session.ts:12:5 \x1b[2mwarn\x1b[22m \x1b[2mnexus/consistency-no-abbreviated-identifier\x1b[22m `ctx` is an abbreviation. Write `context`."
	if got := findingLine(finding, colored); got != want {
		test.Errorf("colored warning line:\n got  %q\n want %q", got, want)
	}
}
