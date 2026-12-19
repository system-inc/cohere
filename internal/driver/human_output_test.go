package driver

import (
	"fmt"
	"os"
	"testing"
)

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
