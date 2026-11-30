package front_door

import (
	"fmt"
	"os"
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

func TestChangedFileLinesAreCapped(test *testing.T) {
	test.Parallel()
	var files []changedFile
	for index := range changedFilesShown + 5 {
		files = append(files, changedFile{Path: fmt.Sprintf("file%02d.ts", index), Formatted: true})
	}
	got := changedFileLines(files, plain)
	if len(got) != changedFilesShown+1 {
		test.Fatalf(
			"%d files listed %d lines, want %d and a line saying how many more",
			len(files),
			len(got),
			changedFilesShown,
		)
	}
	if want := "… 5 more · --verbose for all"; got[len(got)-1] != want {
		test.Errorf("the last line is %q, want %q", got[len(got)-1], want)
	}
	if got := changedFileLines(files[:changedFilesShown], plain); len(got) != changedFilesShown {
		test.Errorf("exactly %d files listed %d lines, want them all and no more-line", changedFilesShown, len(got))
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

// TestStyleForHonorsNoColor is a run whose environment names NO_COLOR, empty included, which the convention counts as
// set.
func TestStyleForHonorsNoColor(test *testing.T) {
	test.Parallel()
	if style := styleFor(nil, true); style.color {
		test.Error("NO_COLOR is set and the style still colors")
	}
}

// TestStyleForAFileIsPlain is output going to a file, as a log or a pipe would take it: no color, with NO_COLOR
// unset in the run's environment.
func TestStyleForAFileIsPlain(test *testing.T) {
	test.Parallel()
	file, temporaryFileError := os.CreateTemp(test.TempDir(), "output")
	if temporaryFileError != nil {
		test.Fatal(temporaryFileError)
	}
	// Ignored: only asked whether it is a terminal, and never written.
	defer file.Close()
	if style := styleFor(file, false); style.color {
		test.Error("output to a file is styled for a terminal")
	}
}
