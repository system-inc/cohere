//go:build unix

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
	"github.com/system-inc/steward-go/source/gotest"
)

// fixtureBinaries is what the stand-in go answers a listing of the test binaries with (gotest.TestBinaries), alpha's
// own package built as alphaBuild and the command's test main as commandBuild: a line a package, its import path, its
// build ID, its directory and the packages it is built from. The command's directory is commandDirectory.
func fixtureBinaries(alphaBuild string, commandBuild string, commandDirectory string) string {
	alphaVariant := "example.com/fixture/alpha [example.com/fixture/alpha.test]"
	return "example.com/fixture/alpha.test\talpha-main\t\t" + alphaVariant + "\n" +
		alphaVariant + "\t" + alphaBuild + "\t\t\n" +
		"example.com/fixture/internal/driver.test\t" + commandBuild + "\t\t\n" +
		"example.com/fixture/internal/driver\tcommand-own\t" + commandDirectory + "\t\n"
}

// whySaid is the cause the account gives for ranPackage, one of the fixture's, after `why tests <package>: `.
func whySaid(errors string, ranPackage string) string {
	found := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(integrateJobAccount+"why tests "+ranPackage+": ") +
		`(.*)$`).FindStringSubmatch(errors)
	if found == nil {
		return ""
	}
	return found[1]
}

// The account says why each test package that ran rather than replayed ran (Kirk's ask on #d49qcjg), against the record
// the last job left in the runner's steward folder, never in the copied tree: the first job has no record; the second
// finds alpha's binary changed, since a package it's built from has another build ID, and says the command's ran
// unexplained, since its binary is the last job's and nothing named moved.
func TestAnIntegrateJobSaysWhyEachTestPackageRan(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	cache := filepath.Join(test.TempDir(), "kept")
	kept := keptSettings(cache)
	merge := fixture.merged()
	fixture.reply("binaries", fixtureBinaries("alpha-1", "command-1", ""))
	first := fixture.integrateJob(merge, kept...)
	if first.exit != 0 {
		test.Fatalf("the first integrate job exited %d:\n%s", first.exit, first.errors)
	}
	if said := whySaid(first.errors, "example.com/fixture/alpha"); !strings.HasPrefix(said, "no record of the last") {
		test.Errorf("the first job says alpha ran because %q, want that no record was read:\n%s", said, first.errors)
	}
	if _, statError := os.Stat(filepath.Join(cache, rerunRecordName)); statError != nil {
		test.Errorf("the first job kept no record in the steward folder: %v", statError)
	}
	tree := filepath.Join(fixture.home, integrateJobScratch, "tree")
	if _, statError := os.Lstat(filepath.Join(tree, rerunRecordName)); !errors.Is(statError, os.ErrNotExist) {
		test.Errorf("the record is in the copied tree: %v", statError)
	}
	fixture.reply("binaries", fixtureBinaries("alpha-2", "command-1", ""))
	second := fixture.integrateJob(merge, kept...)
	if second.exit != 0 {
		test.Fatalf("the second integrate job exited %d:\n%s", second.exit, second.errors)
	}
	for ranPackage, want := range map[string]string{
		"example.com/fixture/alpha": "its test binary changed: its own code or a package it imports",
		"example.com/fixture/internal/driver": "unexplained: its test binary is the last run's, and no path or " +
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
	kept := keptSettings(filepath.Join(test.TempDir(), "kept"))
	merge := fixture.merged()
	fixture.reply("binaries", fixtureBinaries("alpha-1", "command-1", ""))
	tree := filepath.Join(fixture.home, integrateJobScratch, "tree")
	fixture.reply("tests.grows", filepath.Join(tree, "internal", "driver", "driver.go"))
	// Refused, since its tests moved the tree, and its record kept all the same.
	if first := fixture.integrateJob(merge, kept...); first.exit == 0 {
		test.Fatalf("the first integrate job, whose tests rewrote a tracked file, integrated:\n%s", first.errors)
	}
	if removeError := os.Remove(filepath.Join(fixture.replies, "tests.grows")); removeError != nil {
		test.Fatal(removeError)
	}
	second := fixture.integrateJob(merge, kept...)
	if second.exit != 0 {
		test.Fatalf("the second integrate job exited %d:\n%s", second.exit, second.errors)
	}
	want := regexp.MustCompile(`^its test binary is the last run's, so an input it reads changed: the last run's ` +
		`tests left 1 path\(s\) off the stamp, moved internal/driver/driver\.go `)
	if said := whySaid(second.errors, "example.com/fixture/internal/driver"); !want.MatchString(said) {
		test.Errorf("the second job says the command ran because %q, want %s:\n%s", said, want, second.errors)
	}
}

// A test package whose binary is the last job's, and whose own test log says it read a copied path whose object moved
// since the last job, is said to have rerun on that path by name (system_cohere's ask on #d49qcjg): a file it opened
// whose blob changed, named once though it opened it twice; its own directory, which it only stat'd, since it gained
// an entry and so its size on Apple's file system; and a directory new since, which it opened after a chdir. A file
// it only stat'd that didn't change and a path outside the tree aren't named, and a log a killed job left in the
// work folder is never read, since the job empties it before its tests.
func TestAnIntegrateJobNamesThePathARerunRead(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	kept := keptSettings(filepath.Join(test.TempDir(), "kept"))
	worktree := fixture.worktree("a")
	writeFixtureFile(test, filepath.Join(worktree, "internal", "driver", "data.txt"), "one\n")
	fixture.git(worktree, "add", ".")
	fixture.git(worktree, "commit", "-q", "-m", fixtureSubject("the command's data"))
	tree := filepath.Join(fixture.home, integrateJobScratch, "tree")
	fixture.reply("binaries", fixtureBinaries("alpha-1", "command-1", filepath.Join(tree, "internal", "driver")))
	if first := fixture.integrateJob(fixture.merged(), kept...); first.exit != 0 {
		test.Fatalf("the first integrate job exited %d:\n%s", first.exit, first.errors)
	}
	writeFixtureFile(test, filepath.Join(worktree, "internal", "driver", "data.txt"), "two\n")
	writeFixtureFile(test, filepath.Join(worktree, "internal", "driver", "more", "added.txt"), "added\n")
	fixture.git(worktree, "add", ".")
	fixture.git(worktree, "commit", "-q", "-m", fixtureSubject("the command's data changed"))
	work := filepath.Join(fixture.replies, "tests.work", "go-build1", "b001")
	writeFixtureFile(test, filepath.Join(work, "importcfg.link"),
		"packagefile example.com/fixture/internal/driver.test=/cache/x-d\npackagefile os=/cache/y-d\n")
	writeFixtureFile(test, filepath.Join(work, "testlog.txt"), "# test log\nopen data.txt\nstat main.go\nstat .\n"+
		"getenv HOME\nopen /etc/hosts\nchdir ..\nopen driver/more\nopen driver/data.txt\n")
	stale := filepath.Join(fixture.home, integrateJobScratch, "test-work", "go-build9", "b001")
	writeFixtureFile(test, filepath.Join(stale, "importcfg.link"), "packagefile example.com/fixture/alpha.test=/x\n")
	writeFixtureFile(test, filepath.Join(stale, "testlog.txt"), "# test log\nopen "+
		filepath.Join(tree, "internal", "driver", "data.txt")+"\n")
	merge := fixture.mergedOntoMain()
	fixture.historyHolds(merge)
	second := fixture.integrateJob(merge, kept...)
	if second.exit != 0 {
		test.Fatalf("the second integrate job exited %d:\n%s", second.exit, second.errors)
	}
	want := "its test binary is the last run's, so an input it reads changed: it reads internal/driver/data.txt, " +
		"internal/driver, internal/driver/more, which changed since the last run"
	if said := whySaid(second.errors, "example.com/fixture/internal/driver"); said != want {
		test.Errorf("the second job says the command ran because %q, want %q:\n%s", said, want, second.errors)
	}
	// The read the why-line names is said with its test log around it, found from the package's directory (#ed15d0h).
	if context := "why tests example.com/fixture/internal/driver: its test log reads internal/driver/data.txt at " +
		"line 2 of "; !strings.Contains(second.errors, context) {
		test.Errorf("the second job doesn't say the read with its test log around it, %q:\n%s", context, second.errors)
	}
	if said := whySaid(second.errors, "example.com/fixture/alpha"); !strings.HasPrefix(said, "unexplained") {
		test.Errorf("alpha's rerun read a log a job before left: %q", said)
	}
	if _, statError := os.Stat(filepath.Join(fixture.home, integrateJobScratch, "test-work")); !errors.Is(statError,
		os.ErrNotExist) {
		test.Errorf("the tests' work directories were left behind: %v", statError)
	}
}

// A keyed whole tree reader that ran apart is said to have run on its own key's miss, never read as go's cache's: go
// saves no result of a run through the wrapper, so a reader its key finds due always runs, and read as go's miss, one
// whose binary was the last job's and whose walk read nothing that moved said unexplained (J-wtaf7fz, whose change
// touched only `.github`, which seven readers' walks skip). Here a document no reader reads is added, which moves the
// reader's key by its names part alone: its plain rerun names that miss, and a path its log read that moved after it,
// while its -race run, which never ran apart, and a package left in the module's go test are read as go's miss still.
func TestAWholeTreeReaderThatRanApartSaysItsKeyMissed(test *testing.T) {
	test.Parallel()
	fixture := newWholeTreeJobFixture(test)
	first := fixture.job(test)
	_, firstDue, _, firstError := first.readers.plan(fixture.readers, fixture.packages(), nil, fixture.build)
	if firstError != nil || len(firstDue) != 1 {
		test.Fatalf("the first job ran %v apart (%v), want the corpus", firstDue, firstError)
	}
	if proveError := first.proveWholeTree(fixture.readers, firstDue,
		wholeTreeRunsRead{reads: fixture.walked(), ends: passedEnds(firstDue)}); proveError != nil {
		test.Fatal(proveError)
	}
	first.readers.keepWholeTreePasses()
	writeFixtureFile(test, filepath.Join(fixture.root, "documentation", "added.md"), "# added\n")
	for _, arguments := range [][]string{{"add", "-A"}, {"commit", "-q", "-m", "a document"}} {
		command := exec.Command("git", arguments...)
		command.Dir = fixture.root
		command.Env = append(os.Environ(), "GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.com", "GIT_CONFIG_GLOBAL=/dev/null",
			"GIT_CONFIG_NOSYSTEM=1")
		if output, runError := command.CombinedOutput(); runError != nil {
			test.Fatalf("git %s: %v\n%s", strings.Join(arguments, " "), runError, output)
		}
	}
	second := fixture.job(test)
	_, due, _, wholeTreeError := second.readers.plan(fixture.readers, fixture.packages(), nil, fixture.build)
	if wholeTreeError != nil || len(due) != 1 {
		test.Fatalf("the second job ran %v apart (%v), want the corpus again", due, wholeTreeError)
	}
	// goMiss is the cause gotest.ExplainReruns read of go's cache's miss, which a run that never ran apart keeps.
	goMiss := "unexplained: its test binary is the last run's, and no path or variable the record names moved"
	reader := gotest.Rerun{Package: fixture.corpus, Cause: goMiss}
	want := "its whole tree key missed, and go never replays a whole tree reader's run: no pass at key " +
		due[0].key[:12] + "; moved since its last pass (key " + firstDue[0].key[:12] + ", " +
		shortCommit(first.merge) + "): names"
	if said := second.rerunCauseOf(reader, false, true); said != want {
		test.Errorf("the reader that ran apart says it ran because %q, want %q", said, want)
	}
	readerThatRead := gotest.Rerun{Package: fixture.corpus, Cause: goMiss, Changed: []string{"documentation"}}
	if said := second.rerunCauseOf(readerThatRead, false, true); said !=
		want+"; it reads documentation, which changed since the last run" {
		test.Errorf("the reader whose log read a path that moved says it ran because %q, want the path after the miss",
			said)
	}
	for _, row := range []struct {
		name       string
		ranPackage string
		race       bool
	}{
		{"the reader's -race run, which never ran apart", fixture.corpus, true},
		{"a package in the module's go test", fixture.other, false},
	} {
		rerun := gotest.Rerun{Package: row.ranPackage, Cause: goMiss}
		if said := second.rerunCauseOf(rerun, row.race, false); said != goMiss {
			test.Errorf("%s says it ran because %q, want go's miss, %q", row.name, said, goMiss)
		}
	}
	// A gated reader's package runs in Tests too, under go's own key (#unexpl1): its run there is go's miss, and only
	// its run in the whole tree readers' own job is its key's.
	second.readers.gating.keyed = map[string]whole_tree_readers.Reader{
		fixture.corpus: {Gate: "COHERE_FIXTURE_TREE_TESTS"},
	}
	if said := second.rerunCauseOf(reader, false, false); said != goMiss {
		test.Errorf("a gated reader's run in Tests says it ran because %q, want go's miss, %q", said, goMiss)
	}
	if said := second.rerunCauseOf(reader, false, true); said != want {
		test.Errorf("a gated reader's own run says it ran because %q, want its key's miss %q", said, want)
	}
}
