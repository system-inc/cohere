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

// A `.git` the last job planted in a tracked directory that the proof can't remove, here alpha/.git holding a file a
// test made immutable, has the copy doubt the kept files and copy the tree afresh, naming it (#4ve2x0b): what it can't
// remove it moves out of the copy's way whole, for the runner's wipe, and the tree the job judges is the merge's, no
// alpha/.git in it. The flag is a Mac's own (chflags uchg), which its owner may set; Linux's immutable flag needs root,
// and every directory beneath a planted `.git` is given its owner's search and write before the proof's second try
// (removeKeptGit), so no mode alone can hold one there.
func TestAKeptTreesUnremovableNestedGitIsCopiedAfresh(test *testing.T) {
	test.Parallel()
	fixture := newKeptTreeFixture(test)
	fixture.keptJob(fixture.merged(), nil)
	stuck := filepath.Join(fixture.keptTree(), "alpha", ".git", "stuck")
	writeFixtureFile(test, stuck, "planted by the last job, and immutable\n")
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
	for _, want := range []string{integrateJobAccount + "copy afresh: its index failed: the .git planted at " +
		"alpha/.git couldn't be removed", "so it is moved whole to " + filepath.Join(fixture.home,
		integrateJobScratch, keptTreeDiscarded)} {
		if !strings.Contains(ran.errors, want) {
			test.Errorf("the job didn't say %q as it copied its tree afresh:\n%s", want, ran.errors)
		}
	}
	checkTreeIsCommit(test, fixture.environment, fixture.keptTree(), fixture.repository, next)
	if _, statError := os.Lstat(filepath.Join(fixture.keptTree(), "alpha", ".git")); statError == nil {
		test.Error("the planted alpha/.git is in the tree the job kept")
	}
}
