//go:build darwin

package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// A path in the kept files that can't be removed, here an ignored file a test made immutable, has the clean fail, so
// the copy doubts the kept files and copies the tree afresh, saying why (Loom's condition 4 on #qwm3wc2): what it can't
// remove it moves out of the copy's way whole, for the runner's wipe, said in words, and the tree the job judges is the
// merge's, the immutable file nowhere in it. The flag is a Mac's own (chflags uchg), which its owner may set.
func TestAKeptTreesUnremovablePathIsCopiedAfresh(test *testing.T) {
	test.Parallel()
	fixture := newKeptTreeFixture(test)
	fixture.keptJob(fixture.merged(), nil)
	stuck := filepath.Join(fixture.keptTree(), "alpha", "stuck.log")
	writeFixtureFile(test, stuck, "left by the last job, and immutable\n")
	if flagError := unix.Chflags(stuck, unix.UF_IMMUTABLE); flagError != nil {
		test.Fatal(flagError)
	}
	// Wherever the copy moved it, the flag goes before the test's directories are removed.
	test.Cleanup(func() {
		for _, root := range []string{fixture.home, fixture.kept} {
			// Ignored: a root that's gone has nothing flagged in it, and what isn't flagged needs nothing.
			_ = filepath.WalkDir(root, func(place string, entry fs.DirEntry, pathError error) error {
				if pathError == nil && entry.Type().IsRegular() {
					// Ignored: a file that isn't flagged takes no clearing.
					_ = unix.Chflags(place, 0)
				}
				return nil
			})
		}
	})
	next := fixture.nextMerge()
	ran := fixture.integrateJob(next, fixture.keptSettings...)
	if ran.exit != 0 {
		test.Fatalf("the integrate job exited %d:\n%s", ran.exit, ran.errors)
	}
	for _, want := range []string{integrateJobAccount + "copy afresh: its clean failed",
		"couldn't be removed", "so it is moved whole to " + filepath.Join(fixture.home, integrateJobScratch,
			keptTreeDiscarded)} {
		if !strings.Contains(ran.errors, want) {
			test.Errorf("the job didn't say %q as it copied its tree afresh:\n%s", want, ran.errors)
		}
	}
	checkTreeIsCommit(test, fixture.environment, fixture.keptTree(), fixture.repository, next)
	if _, statError := os.Lstat(filepath.Join(fixture.keptTree(), "alpha", "stuck.log")); statError == nil {
		test.Error("the immutable file is in the tree the job kept")
	}
}
