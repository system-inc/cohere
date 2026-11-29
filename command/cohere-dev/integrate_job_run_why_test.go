//go:build unix

package main

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// fixtureBinaries is what the stand-in go answers a listing of the test binaries with (testBinaries), alpha's own
// package built as alphaBuild and the command's test main as commandBuild: a line a package, its import path, its
// build ID, its directory and the packages it is built from. The command's directory is commandDirectory.
func fixtureBinaries(alphaBuild string, commandBuild string, commandDirectory string) string {
	alphaVariant := "example.com/fixture/alpha [example.com/fixture/alpha.test]"
	return "example.com/fixture/alpha.test\talpha-main\t\t" + alphaVariant + "\n" +
		alphaVariant + "\t" + alphaBuild + "\t\t\n" +
		"example.com/fixture/command/cohere.test\t" + commandBuild + "\t\t\n" +
		"example.com/fixture/command/cohere\tcommand-own\t" + commandDirectory + "\t\n"
}

// whySaid is the cause the account gives for ranPackage, one of the fixture's, after `why tests <package>: `.
func whySaid(errors string, ranPackage string) string {
	found := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(integrateJobMarker+"why tests "+ranPackage+": ") +
		`(.*)$`).FindStringSubmatch(errors)
	if found == nil {
		return ""
	}
	return found[1]
}

// The account says why each test package that ran rather than replayed ran (Kirk's ask on #d49qcjg), against the
// record the last job left in the kept cache, never in the laid tree: the first job has no record; the second finds
// alpha's binary changed, since a package it's built from has another build ID, and says the command's ran
// unexplained, since its binary is the last job's and nothing named moved.
func TestAnIntegrateJobSaysWhyEachTestPackageRan(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	cache := filepath.Join(test.TempDir(), "kept")
	kept := integrateJobCacheVariable + "=" + cache
	merge := fixture.merged()
	fixture.reply("binaries", fixtureBinaries("alpha-1", "command-1", ""))
	first := fixture.integrateJob(merge, kept)
	if first.exit != 0 {
		test.Fatalf("the first integrate job exited %d:\n%s", first.exit, first.errors)
	}
	if said := whySaid(first.errors, "example.com/fixture/alpha"); !strings.HasPrefix(said, "no record of the last") {
		test.Errorf("the first job says alpha ran because %q, want that no record was read:\n%s", said, first.errors)
	}
	if _, statError := os.Stat(filepath.Join(cache, rerunRecordName)); statError != nil {
		test.Errorf("the first job kept no record in its kept cache: %v", statError)
	}
	tree := filepath.Join(fixture.home, integrateJobScratch, "tree")
	if _, statError := os.Lstat(filepath.Join(tree, rerunRecordName)); !errors.Is(statError, os.ErrNotExist) {
		test.Errorf("the record is in the laid tree: %v", statError)
	}
	fixture.reply("binaries", fixtureBinaries("alpha-2", "command-1", ""))
	second := fixture.integrateJob(merge, kept)
	if second.exit != 0 {
		test.Fatalf("the second integrate job exited %d:\n%s", second.exit, second.errors)
	}
	for ranPackage, want := range map[string]string{
		"example.com/fixture/alpha": "its test binary changed: its own code or a package it imports",
		"example.com/fixture/command/cohere": "unexplained: its test binary is the last job's, and no path or " +
			"variable the record names moved",
	} {
		if said := whySaid(second.errors, ranPackage); said != want {
			test.Errorf("the second job says %s ran because %q, want %q:\n%s", ranPackage, said, want, second.errors)
		}
	}
}

// A test package whose binary is the last job's, after the last job's tests left a tracked file rewritten, is said to
// have rerun on an input it reads, naming that path: the next lookup misses on what the last job's keys were saved
// with (#d49qcjg).
func TestAnIntegrateJobSaysAPathTheLastJobMovedAsTheCause(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	kept := integrateJobCacheVariable + "=" + filepath.Join(test.TempDir(), "kept")
	merge := fixture.merged()
	fixture.reply("binaries", fixtureBinaries("alpha-1", "command-1", ""))
	tree := filepath.Join(fixture.home, integrateJobScratch, "tree")
	fixture.reply("tests.grows", filepath.Join(tree, "command", "cohere", "main.go"))
	// Refused, since its tests moved the tree, and its record kept all the same.
	if first := fixture.integrateJob(merge, kept); first.exit == 0 {
		test.Fatalf("the first integrate job, whose tests rewrote a tracked file, integrated:\n%s", first.errors)
	}
	if removeError := os.Remove(filepath.Join(fixture.replies, "tests.grows")); removeError != nil {
		test.Fatal(removeError)
	}
	second := fixture.integrateJob(merge, kept)
	if second.exit != 0 {
		test.Fatalf("the second integrate job exited %d:\n%s", second.exit, second.errors)
	}
	want := regexp.MustCompile(`^its test binary is the last job's, so an input it reads changed: the last job's ` +
		`tests left 1 path\(s\) off the stamp, moved command/cohere/main\.go `)
	if said := whySaid(second.errors, "example.com/fixture/command/cohere"); !want.MatchString(said) {
		test.Errorf("the second job says the command ran because %q, want %s:\n%s", said, want, second.errors)
	}
}

// A test package whose binary is the last job's, and whose own test log says it read a laid path whose object moved
// since the last job, is said to have rerun on that path by name (system_cohere's ask on #d49qcjg): a file it opened
// whose blob changed, named once though it opened it twice, and a directory new since, which it opened after a chdir.
// A file it only stat'd that didn't change, its own directory, which gained an entry but which it only stat'd, and a
// path outside the tree aren't named.
func TestAnIntegrateJobNamesThePathARerunRead(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	kept := integrateJobCacheVariable + "=" + filepath.Join(test.TempDir(), "kept")
	worktree := fixture.worktree("a")
	writeFixtureFile(test, filepath.Join(worktree, "command", "cohere", "data.txt"), "one\n")
	fixture.git(worktree, "add", ".")
	fixture.git(worktree, "commit", "-q", "-m", fixtureSubject("the command's data"))
	tree := filepath.Join(fixture.home, integrateJobScratch, "tree")
	fixture.reply("binaries", fixtureBinaries("alpha-1", "command-1", filepath.Join(tree, "command", "cohere")))
	if first := fixture.integrateJob(fixture.merged(), kept); first.exit != 0 {
		test.Fatalf("the first integrate job exited %d:\n%s", first.exit, first.errors)
	}
	writeFixtureFile(test, filepath.Join(worktree, "command", "cohere", "data.txt"), "two\n")
	writeFixtureFile(test, filepath.Join(worktree, "command", "cohere", "more", "added.txt"), "added\n")
	fixture.git(worktree, "add", ".")
	fixture.git(worktree, "commit", "-q", "-m", fixtureSubject("the command's data changed"))
	work := filepath.Join(fixture.replies, "tests.work", "go-build1", "b001")
	writeFixtureFile(test, filepath.Join(work, "importcfg.link"),
		"packagefile example.com/fixture/command/cohere.test=/cache/x-d\npackagefile os=/cache/y-d\n")
	writeFixtureFile(test, filepath.Join(work, "testlog.txt"), "# test log\nopen data.txt\nstat main.go\nstat .\n"+
		"getenv HOME\nopen /etc/hosts\nchdir ..\nopen cohere/more\nopen cohere/data.txt\n")
	merge := fixture.mergedOntoMain()
	fixture.historyHolds(merge)
	second := fixture.integrateJob(merge, kept)
	if second.exit != 0 {
		test.Fatalf("the second integrate job exited %d:\n%s", second.exit, second.errors)
	}
	want := "its test binary is the last job's, so an input it reads changed: it reads command/cohere/data.txt, " +
		"command/cohere/more, which changed since the last job"
	if said := whySaid(second.errors, "example.com/fixture/command/cohere"); said != want {
		test.Errorf("the second job says the command ran because %q, want %q:\n%s", said, want, second.errors)
	}
	if _, statError := os.Stat(filepath.Join(fixture.home, integrateJobScratch, "test-work")); !errors.Is(statError,
		os.ErrNotExist) {
		test.Errorf("the tests' work directories were left behind: %v", statError)
	}
}
