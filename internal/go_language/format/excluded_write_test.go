package format

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/edit/write_root"
)

// The one step every write passes through refuses a file the run left out of what is its own, before anything is
// created beside it, so a writer that reached one, one added later included, writes nothing there (#en9z6vh). A file
// the run kept is written as before.
func TestAWriteToAFileTheRunExcludedIsRefused(test *testing.T) {
	test.Parallel()
	excludedFile := writeFile(test, unformattedSource)
	keptFile := writeFile(test, unformattedSource)
	writeRoot, newError := write_root.New(filepath.Dir(excludedFile))
	if newError != nil {
		test.Fatal(newError)
	}
	keptRoot, keptRootError := write_root.New(filepath.Dir(keptFile))
	if keptRootError != nil {
		test.Fatal(keptRootError)
	}
	reason := "excluded by ignorePatterns, ThirdParty"
	writeError := WriteAtomically(writeRoot.Excluding(map[string]string{excludedFile: reason}), excludedFile,
		Rewrite{From: []byte(unformattedSource), To: []byte(formattedSource)})
	var refused *write_root.ExcludedFileError
	if !errors.As(writeError, &refused) || refused.Reason != reason {
		test.Fatalf("want an ExcludedFileError naming %q, got %v", reason, writeError)
	}
	requireContents(test, excludedFile, unformattedSource)
	if keptError := WriteAtomically(keptRoot.Excluding(map[string]string{excludedFile: reason}), keptFile,
		Rewrite{From: []byte(unformattedSource), To: []byte(formattedSource)}); keptError != nil {
		test.Fatalf("a file the run kept was refused: %v", keptError)
	}
	requireContents(test, keptFile, formattedSource)
}
