//go:build unix

package main

import (
	"encoding/json"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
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
// the last job left in the runner's steward folder, never in the laid tree: the first job has no record; the second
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
		"example.com/fixture/internal/driver": "unexplained: its test binary is the last job's, and no path or " +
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
	want := regexp.MustCompile(`^its test binary is the last job's, so an input it reads changed: the last job's ` +
		`tests left 1 path\(s\) off the stamp, moved internal/driver/driver\.go `)
	if said := whySaid(second.errors, "example.com/fixture/internal/driver"); !want.MatchString(said) {
		test.Errorf("the second job says the command ran because %q, want %s:\n%s", said, want, second.errors)
	}
}

// A test package whose binary is the last job's, and whose own test log says it read a laid path whose object moved
// since the last job, is said to have rerun on that path by name (system_cohere's ask on #d49qcjg): a file it opened
// whose blob changed, named once though it opened it twice; its own directory, which it only stat'd, since it gained
// an entry and so its size on APFS; and a directory new since, which it opened after a chdir. A file it only stat'd
// that didn't change and a path outside the tree aren't named, and a log a killed job left in the work folder is
// never read, since the job empties it before its tests.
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
	want := "its test binary is the last job's, so an input it reads changed: it reads internal/driver/data.txt, " +
		"internal/driver, internal/driver/more, which changed since the last job"
	if said := whySaid(second.errors, "example.com/fixture/internal/driver"); said != want {
		test.Errorf("the second job says the command ran because %q, want %q:\n%s", said, want, second.errors)
	}
	if said := whySaid(second.errors, "example.com/fixture/alpha"); !strings.HasPrefix(said, "unexplained") {
		test.Errorf("alpha's rerun read a log a job before left: %q", said)
	}
	if _, statError := os.Stat(filepath.Join(fixture.home, integrateJobScratch, "test-work")); !errors.Is(statError,
		os.ErrNotExist) {
		test.Errorf("the tests' work directories were left behind: %v", statError)
	}
}

// What a rerun's log names, read alone: nothing against a record with no tree, as the first job after the tree joined
// the record has, or with no tree read this job; a directory's stat by the names in it, as the stamp times it, so one
// entry renamed moves it and an entry's content changed doesn't; a directory opened by its entries, a subdirectory by
// the names in it; a submodule's gitlink moved, which the stat of its checkout never reads; every log starting again
// from the package's directory, whatever a log before it chdir'd to; and past readsChangedShown paths, the rest
// counted.
func TestAReadIsNamedAsGoTestsKeyReadsIt(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	directory := filepath.Join(root, "package")
	last := map[string]string{
		"package":            "040000 tree a",
		"package/data.txt":   "100644 blob one",
		"package/renamed.go": "100644 blob same",
		"TypeScript":         "160000 commit pin-one",
	}
	now := map[string]string{
		"package":          "040000 tree b",
		"package/data.txt": "100644 blob two",
		"package/named.go": "100644 blob same",
		"TypeScript":       "160000 commit pin-two",
	}
	log := []string{testLogHeader, "chdir ..", testLogHeader, "open data.txt", "stat .", "stat ../TypeScript"}
	for _, row := range []struct {
		name string
		last *rerunRecord
		now  map[string]string
		log  []string
		want []string
	}{
		{"no record", nil, now, log, nil},
		{"a record with no tree", &rerunRecord{}, now, log, nil},
		{"no tree read this job", &rerunRecord{Tree: last}, nil, log, nil},
		{"a stat'd directory, one entry renamed", &rerunRecord{Tree: last}, now, log,
			[]string{"package/data.txt", "package"}},
		{"a stat'd directory, one entry's content changed", &rerunRecord{Tree: last}, map[string]string{
			"package": "040000 tree c", "package/data.txt": "100644 blob two", "package/renamed.go": "100644 blob same",
			"TypeScript": "160000 commit pin-one",
		}, []string{testLogHeader, "stat ."}, nil},
		{"a directory opened, a subdirectory's names moved", &rerunRecord{Tree: last}, now,
			[]string{testLogHeader, "open .."}, []string{"."}},
		{"the same directory opened", &rerunRecord{Tree: last}, now, []string{testLogHeader, "open ."},
			[]string{"package"}},
	} {
		if said := readsNamed(row.log, directory, root, row.last, row.now); !slices.Equal(said, row.want) {
			test.Errorf("%s: named %q, want %q", row.name, said, row.want)
		}
	}
	changed := []string{"a", "b", "c", "d", "e", "f", "g"}
	said := rerunCause("x", map[string]string{"x": "same"}, &rerunRecord{Binaries: map[string]string{"x": "same"}},
		nil, changed)
	if want := "it reads a, b, c, d, e and 2 more, which changed since the last job"; !strings.HasSuffix(said, want) {
		test.Errorf("seven changed paths read %q, want it to end %q", said, want)
	}
}

// A change of the stamp's scheme between jobs is named as the cause, since every directory's time moved with it and
// no path's object did (#jcvkzkf, J-3ftea7k); a record that names no scheme, from before the scheme was kept, claims
// nothing, so a rerun it can't explain stays unexplained rather than blamed on a change it can't see.
func TestAChangeOfTheStampIsNamedAsTheCause(test *testing.T) {
	test.Parallel()
	binaries := map[string]string{"x": "same"}
	for _, row := range []struct {
		name  string
		stamp string
		want  string
	}{
		{"another scheme", "every directory at one time", "the copied tree's stamp changed since the last job, from " +
			`"every directory at one time" to "` + treeStampScheme + `"`},
		{"the same scheme", treeStampScheme, "unexplained"},
		{"no scheme recorded", "", "unexplained"},
	} {
		said := rerunCause("x", binaries, &rerunRecord{Binaries: binaries, Stamp: row.stamp}, nil, nil)
		if !strings.Contains(said, row.want) {
			test.Errorf("%s: the cause reads %q, want it to say %q", row.name, said, row.want)
		}
	}
}

// Each go test's logs are read by the work directory it kept, each by the package its main names, a -race binary's as
// a plain one's, so two runs of one package, a shard and another or the plain run and the -race run, are two logs;
// and a work directory whose tests all replayed is there, holding none.
func TestTheTestLogsAreReadByTheirWorkDirectory(test *testing.T) {
	test.Parallel()
	work := test.TempDir()
	for directory, configuration := range map[string]string{
		"go-build1/b001": "packagefile example.com/m/a.test=/x\npackagefile os=/y\n",
		"go-build2/b001": "packagefile example.com/m/a.test=/x\npackagefile runtime/race=/z\n",
	} {
		writeFixtureFile(test, filepath.Join(work, directory, "importcfg.link"), configuration)
		writeFixtureFile(test, filepath.Join(work, directory, "testlog.txt"), "# test log\nopen "+directory+"\n")
	}
	writeFixtureFile(test, filepath.Join(work, "go-build3", "b001", "importcfg.link"),
		"packagefile example.com/m/a.test=/x\n")
	reads, readsError := testReads(work)
	if readsError != nil {
		test.Fatal(readsError)
	}
	for directory, want := range map[string][]string{
		"go-build1": {testLogHeader, "open go-build1/b001"},
		"go-build2": {testLogHeader, "open go-build2/b001"},
	} {
		if said := reads[directory]["example.com/m/a"]; len(reads[directory]) != 1 || !slices.Equal(said, want) {
			test.Errorf("%s's reads are %q, want a's log alone, %q", directory, reads[directory], want)
		}
	}
	if held, there := reads["go-build3"]; !there || len(held) != 0 {
		test.Errorf("a work directory with no log reads as %q, there %t, want it there and empty", held, there)
	}
	if missing, missingError := testReads(filepath.Join(work, "missing")); missingError != nil || len(missing) != 0 {
		test.Errorf("a work folder that isn't there reads as %q (%v), want none", missing, missingError)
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
	_, firstDue, _, firstError := first.wholeTree(fixture.readers, fixture.packages(), nil, fixture.build)
	if firstError != nil || len(firstDue) != 1 {
		test.Fatalf("the first job ran %v apart (%v), want the corpus", firstDue, firstError)
	}
	if proveError := first.proveWholeTree(fixture.readers, firstDue, fixture.walked(),
		func(string) bool { return false }); proveError != nil {
		test.Fatal(proveError)
	}
	first.keepWholeTreePasses()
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
	_, due, _, wholeTreeError := second.wholeTree(fixture.readers, fixture.packages(), nil, fixture.build)
	if wholeTreeError != nil || len(due) != 1 {
		test.Fatalf("the second job ran %v apart (%v), want the corpus again", due, wholeTreeError)
	}
	binaries := map[string]string{fixture.corpus: "same", fixture.other: "same"}
	last := &rerunRecord{Binaries: binaries, Stamp: treeStampScheme}
	want := "its whole tree key missed, and go never replays a whole tree reader's run: no pass at key " +
		due[0].key[:12] + "; moved since its last pass (key " + firstDue[0].key[:12] + ", " +
		shortCommit(first.merge) + "): names"
	if said := second.rerunCauseOf(fixture.corpus, false, true, binaries, last, nil, nil); said != want {
		test.Errorf("the reader that ran apart says it ran because %q, want %q", said, want)
	}
	if said := second.rerunCauseOf(fixture.corpus, false, true, binaries, last, nil, []string{"documentation"}); said !=
		want+"; it reads documentation, which changed since the last job" {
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
		if said := second.rerunCauseOf(row.ranPackage, row.race, false, binaries, last, nil, nil); !strings.HasPrefix(
			said, "unexplained") {
			test.Errorf("%s says it ran because %q, want go's miss, unexplained", row.name, said)
		}
	}
	// A gated reader's package runs in Tests too, under go's own key (#unexpl1): its run there is go's miss, and only
	// its run in the whole tree readers' own job is its key's.
	second.wholeTreeGating.keyed = map[string]wholeTreeReader{fixture.corpus: {gate: "COHERE_FIXTURE_TREE_TESTS"}}
	if said := second.rerunCauseOf(fixture.corpus, false, false, binaries, last, nil, nil); !strings.HasPrefix(said,
		"unexplained") {
		test.Errorf("a gated reader's run in Tests says it ran because %q, want go's miss, unexplained", said)
	}
	if said := second.rerunCauseOf(fixture.corpus, false, true, binaries, last, nil, nil); said != want {
		test.Errorf("a gated reader's own run says it ran because %q, want its key's miss %q", said, want)
	}
}

// The record keeps the directories each test package's test opened, for the next job's forecast (#83fbr26): every
// part's log of a package read together, each path from the package's directory and each chdir, a file opened, a
// directory only stat'd and a path outside the tree left out; a package whose log opened none recorded as none; a
// package go replayed, so with no log, carried from the last record unchanged, and one the last record never held, or
// that is no longer listed, left out. With no laid tree read nothing says which path is a directory, so nothing is
// kept, and the field reads back as written, an empty list held.
func TestTheRecordKeepsTheDirectoriesEachTestOpened(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	tree := map[string]string{"alpha": "040000 tree 1", "alpha/data.txt": "100644 blob 2", "beta": "040000 tree 3",
		"beta/data.txt": "100644 blob 4", "docs": "040000 tree 5", "internal": "040000 tree 6",
		"internal/b": "040000 tree 7"}
	reads := map[string]map[string][]string{
		"go-build1": {"example.com/m/alpha": {testLogHeader, "open .", "open ../internal/b", "open data.txt",
			"stat ../docs", "open /etc"}, "example.com/m/beta": {testLogHeader, "open data.txt"}},
		"go-build2": {"example.com/m/alpha": {testLogHeader, "chdir ..", "open .", "open internal", "open internal"}},
		"go-build3": {},
	}
	directories := map[string]string{"example.com/m/alpha": filepath.Join(root, "alpha"),
		"example.com/m/beta": filepath.Join(root, "beta")}
	last := &rerunRecord{OpenedDirectories: map[string][]string{"example.com/m/beta": {"stale"},
		"example.com/m/gamma": {"docs"}, "example.com/m/unlisted": {"docs"}}}
	packages := []string{"example.com/m/alpha", "example.com/m/beta", "example.com/m/gamma", "example.com/m/delta"}
	recorded := openedDirectories(reads, directories, root, tree, last, packages)
	want := map[string][]string{"example.com/m/alpha": {".", "alpha", "internal", "internal/b"},
		"example.com/m/beta": {}, "example.com/m/gamma": {"docs"}}
	if !maps.EqualFunc(recorded, want, slices.Equal) {
		test.Errorf("the record keeps %q, want %q", recorded, want)
	}
	if fresh := openedDirectories(reads, directories, root, tree, nil, packages); len(fresh) != 2 {
		test.Errorf("with no last record the record keeps %q, want alpha's and beta's alone", fresh)
	}
	if none := openedDirectories(reads, directories, root, nil, last, packages); none != nil {
		test.Errorf("with no copied tree read the record keeps %q, want nothing", none)
	}
	encoded, encodeError := json.Marshal(rerunRecord{OpenedDirectories: recorded})
	if encodeError != nil {
		test.Fatal(encodeError)
	}
	read := rerunRecord{}
	if decodeError := json.Unmarshal(encoded, &read); decodeError != nil ||
		!maps.EqualFunc(read.OpenedDirectories, want, slices.Equal) {
		test.Errorf(
			"the record reads back %q (%v) from %s, want %q",
			read.OpenedDirectories,
			decodeError,
			encoded,
			want,
		)
	}
	if older := (rerunRecord{}); json.Unmarshal([]byte(`{"binaries": {}}`), &older) != nil ||
		older.OpenedDirectories != nil {
		test.Errorf("a record from before the field reads %q, want nil", older.OpenedDirectories)
	}
}
