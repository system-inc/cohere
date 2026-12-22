//go:build unix

package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// The readers' build folder is emptied before each build whatever a reader left in it (#5ym5e6a): a reader stopped at
// another's red, before its test removes the fixtures it copied, leaves them there write-protected (fixture_copy), a
// folder no plain removal can empty. Built over such a leftover, the folder holds nothing of it. The script stands in
// for the gate's, holding the two lines a build sets and building nothing.
func TestTheReadersBuildFolderIsEmptiedOfAStoppedReadersCopies(test *testing.T) {
	test.Parallel()
	needsTools(test, "bash")
	job := newWholeTreeJobFixture(test).job(test)
	copied := filepath.Join(job.readers.wholeTreeBinaries(), "reader.race.test"+wholeTreeTemporaryName, "testdata")
	writeFixtureFile(test, filepath.Join(copied, "fixture.go"), "package fixture\n")
	if protectError := os.Chmod(copied, 0o500); protectError != nil {
		test.Fatal(protectError)
	}
	// The test's own cleanup can't empty a write-protected folder either, should the build leave it.
	test.Cleanup(func() {
		if restoreError := os.Chmod(copied, 0o700); restoreError != nil && !errors.Is(restoreError, fs.ErrNotExist) {
			test.Errorf("giving the copy its write back: %v", restoreError)
		}
	})
	script := "#!/bin/bash\n" + macBoxBesideLine + "\n" + macBoxWholeTreeLine + "\n"
	if _, buildError := job.readers.buildWholeTreeReaders(script, "", "", nil, nil, discarded()); buildError != nil {
		test.Fatalf("the readers weren't built over a stopped reader's copies: %v", buildError)
	}
	left, readError := os.ReadDir(job.readers.wholeTreeBinaries())
	if readError != nil || len(left) != 0 {
		test.Errorf("the build folder holds %v (%v), want it empty", left, readError)
	}
}
