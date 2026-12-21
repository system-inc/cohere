//go:build unix

package main

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// The fixture's two packages, as the stand-in go lists them.
const (
	partsAlpha   = "example.com/fixture/alpha"
	partsCommand = "example.com/fixture/internal/driver"
)

// partsWork is the line a go test -json -work prints first, naming name, a work directory under the tests' `TMPDIR`.
func partsWork(name string) string {
	return `{"ImportPath":"","Action":"build-output","Output":"WORK=/stand-in/` + name + `\n"}`
}

// partsPassed is a go test's JSON of importPath's test binary passing, its top-level tests passing before it, and
// replayed `(cached)` when cached.
func partsPassed(importPath string, cached bool, tests ...string) string {
	lines := []string{}
	for _, name := range tests {
		lines = append(lines, `{"Action":"pass","Package":"`+importPath+`","Test":"`+name+`"}`)
	}
	if cached {
		lines = append(lines, `{"Action":"output","Package":"`+importPath+`","Output":"ok  \t`+importPath+
			`\t(cached)\n"}`)
	}
	return strings.Join(append(lines, `{"Action":"pass","Package":"`+importPath+`","Elapsed":1}`), "\n")
}

// partsSharded is what the box prints of the command's two shards, after its listing: shard 1 replayed in the work
// directory first names, shard 2 run in the one second names, each naming none when its name is empty, then the
// job's step.
func partsSharded(first string, second string) string {
	lines := []string{boxShardListingMarker + partsCommand + " TestOne TestTwo",
		boxShardMarker + "1 of 2 " + partsCommand + " 1s TestOne"}
	if first != "" {
		lines = append(lines, partsWork(first))
	}
	lines = append(lines, partsPassed(partsCommand, true, "TestOne"), boxShardMarker+"2 of 2 "+partsCommand+
		" 38s TestTwo")
	if second != "" {
		lines = append(lines, partsWork(second))
	}
	return strings.Join(append(lines, partsPassed(partsCommand, false, "TestTwo"),
		boxStepMarker+"sharded:"+partsCommand+" 38"), "\n")
}

// partsRun is the tests' whole output, as the stand-in bash prints it from tests.run: the box's marker, alpha's plain
// run in go-build1, the plain section's rest, then the race marker and the -race section.
func partsRun(plain string, race string) string {
	return strings.Join([]string{boxMarker + "COMMIT on " + runtime.GOOS + "/" + runtime.GOARCH, partsWork("go-build1"),
		partsPassed(partsAlpha, false), boxStepMarker + "tests 1", plain, boxRaceMarker, race}, "\n") + "\n"
}

// partSaid is the cause the account gives for ranPackage's rerun in part, after `why tests <package> <part>: `, and
// whether it gave one.
func partSaid(errors string, ranPackage string, part string) (string, bool) {
	found := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(integrateJobAccount+"why tests "+ranPackage+" "+part+": ") +
		`(.*)$`).FindStringSubmatch(errors)
	if found == nil {
		return "", false
	}
	return found[1], true
}

// plantLog plants, in the stand-in's tests.work, a test log of importPath in work's b001, its lines lines.
func (fixture *integrateJobFixture) plantLog(work string, importPath string, lines string) {
	fixture.test.Helper()
	directory := filepath.Join(fixture.replies, "tests.work", work, "b001")
	writeFixtureFile(fixture.test, filepath.Join(directory, "importcfg.link"), "packagefile "+importPath+
		".test=/cache/x-d\npackagefile os=/cache/y-d\n")
	writeFixtureFile(fixture.test, filepath.Join(directory, "testlog.txt"), "# test log\n"+lines)
}

// rerunAfterChange runs the integrate job once on the fixture's head, then commits changes, each path from the
// worktree's root to its new contents, and runs it again on that, returning the second job's account.
func (fixture *integrateJobFixture) rerunAfterChange(kept []string, changes map[string]string) string {
	fixture.test.Helper()
	if first := fixture.integrateJob(fixture.merged(), kept...); first.exit != 0 {
		fixture.test.Fatalf("the first integrate job exited %d:\n%s", first.exit, first.errors)
	}
	worktree := fixture.worktree("a")
	for path, contents := range changes {
		writeFixtureFile(fixture.test, filepath.Join(worktree, path), contents)
	}
	fixture.git(worktree, "add", ".")
	fixture.git(worktree, "commit", "-q", "-m", fixtureSubject("the data changed"))
	merge := fixture.mergedOntoMain()
	fixture.historyHolds(merge)
	second := fixture.integrateJob(merge, kept...)
	if second.exit != 0 {
		fixture.test.Fatalf("the second integrate job exited %d:\n%s", second.exit, second.errors)
	}
	return second.errors
}

// newPartsFixture is an integrate job fixture whose tree holds the command's data.txt and alpha's fixture.txt, each
// reading `one`, its stand-in go listing the test binaries the same on every job, and the folder its jobs keep what
// they keep in (keptSettings).
func newPartsFixture(test *testing.T) (*integrateJobFixture, string) {
	test.Helper()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	worktree := fixture.worktree("a")
	writeFixtureFile(test, filepath.Join(worktree, "internal", "driver", "data.txt"), "one\n")
	writeFixtureFile(test, filepath.Join(worktree, "alpha", "fixture.txt"), "one\n")
	fixture.git(worktree, "add", ".")
	fixture.git(worktree, "commit", "-q", "-m", fixtureSubject("the packages' data"))
	tree := filepath.Join(fixture.home, integrateJobScratch, "tree")
	fixture.reply("binaries", fixtureBinaries("alpha-1", "command-1", filepath.Join(tree, "internal", "driver")))
	return fixture, filepath.Join(test.TempDir(), "kept")
}

// A shard that reran on a read is said by its package and its shard, naming the path its own log says it read, while
// the shard beside it replayed (#39hqrxk): the driver's internal/driver ran 37 to 40 s in shard 2 of 3 on every
// job with its other shards replayed, and no line said why, since one shard's `(cached)` read as the whole package's
// (#9pzhgen). The shard that replayed says nothing, and the package is no plain run's rerun.
func TestAShardThatRanOnAReadNamesIt(test *testing.T) {
	test.Parallel()
	fixture, kept := newPartsFixture(test)
	fixture.reply("tests.run", partsRun(partsSharded("go-build2", "go-build3"), partsWork("go-build4")+"\n"+
		partsPassed(partsCommand, true)))
	fixture.plantLog("go-build1", partsAlpha, "getenv HOME\n")
	fixture.plantLog("go-build3", partsCommand, "open data.txt\n")
	errors := fixture.rerunAfterChange(keptSettings(kept),
		map[string]string{filepath.Join("internal", "driver", "data.txt"): "two\n"})
	want := "its test binary is the last run's, so an input it reads changed: it reads internal/driver/data.txt, " +
		"which changed since the last run"
	if said, _ := partSaid(errors, partsCommand, "shard 2 of 2"); said != want {
		test.Errorf("the second job says shard 2 ran because %q, want %q:\n%s", said, want, errors)
	}
	// The read the shard's line names is said with its test log around it (#ed15d0h).
	if context := "why tests " + partsCommand + " shard 2 of 2: its test log reads internal/driver/data.txt at " +
		"line 2 of "; !strings.Contains(errors, context) {
		test.Errorf("the shard's read isn't said with its test log around it, %q:\n%s", context, errors)
	}
	if said, found := partSaid(errors, partsCommand, "shard 1 of 2"); found {
		test.Errorf("shard 1, which replayed, is said to have run because %q", said)
	}
	if said := whySaid(errors, partsCommand); said != "" {
		test.Errorf("the sharded command is said as a plain rerun, %q", said)
	}
	if said := whySaid(errors, partsAlpha); !strings.HasPrefix(said, "unexplained") {
		test.Errorf("alpha's plain rerun is said as %q, want it unexplained", said)
	}
}

// A -race part that reran on a read is said by its package and `-race`, or `-race shard <i> of <n>` for a shard of
// the -race run, each naming the path its own log says it read, read against the last job's -race binaries.
func TestARacePartThatRanOnAReadNamesIt(test *testing.T) {
	test.Parallel()
	fixture, kept := newPartsFixture(test)
	tree := filepath.Join(fixture.home, integrateJobScratch, "tree")
	fixture.reply("tests.run", partsRun(partsWork("go-build2")+"\n"+partsPassed(partsCommand, true),
		partsWork("go-build3")+"\n"+partsPassed(partsAlpha, false)+"\n"+boxStepMarker+"race 1\n"+
			partsSharded("go-build4", "go-build5")))
	fixture.plantLog("go-build1", partsAlpha, "open "+filepath.Join(tree, "alpha", "fixture.txt")+"\n")
	fixture.plantLog("go-build3", partsAlpha, "open "+filepath.Join(tree, "alpha", "fixture.txt")+"\n")
	fixture.plantLog("go-build5", partsCommand, "open data.txt\n")
	errors := fixture.rerunAfterChange(keptSettings(kept), map[string]string{
		filepath.Join("internal", "driver", "data.txt"): "two\n", filepath.Join("alpha", "fixture.txt"): "two\n",
	})
	for _, row := range []struct{ ranPackage, part, reads string }{
		{partsAlpha, "-race", "alpha/fixture.txt"},
		{partsCommand, "-race shard 2 of 2", "internal/driver/data.txt"},
	} {
		want := "its test binary is the last run's, so an input it reads changed: it reads " + row.reads +
			", which changed since the last run"
		if said, _ := partSaid(errors, row.ranPackage, row.part); said != want {
			test.Errorf("the second job says %s's %s part ran because %q, want %q:\n%s", row.ranPackage, row.part, said,
				want, errors)
		}
	}
}

// A part that ran a package whose log can't be found says so before its cause, never silence: a shard whose work
// directory was never moved into the work folder, a -race part whose go test named no work directory, and a -race
// shard whose work directory holds no log of its package; and the plain run, whose lines stay its packages and causes
// alone, says once that its work directory isn't there.
func TestAPartWhoseLogIsMissingSaysSo(test *testing.T) {
	test.Parallel()
	fixture, kept := newPartsFixture(test)
	fixture.reply("tests.run", partsRun(partsSharded("go-build2", "go-build3"), partsPassed(partsAlpha, false)+"\n"+
		boxStepMarker+"race 1\n"+partsSharded("go-build4", "go-build5")))
	fixture.plantLog("go-build5", partsAlpha, "getenv HOME\n")
	ran := fixture.integrateJob(fixture.merged(), keptSettings(kept)...)
	if ran.exit != 0 {
		test.Fatalf("the integrate job exited %d:\n%s", ran.exit, ran.errors)
	}
	for _, row := range []struct{ ranPackage, part, missing string }{
		{partsCommand, "shard 2 of 2", "its work directory go-build3 isn't in the work folder"},
		{partsAlpha, "-race", "its go test named no work directory"},
		{partsCommand, "-race shard 2 of 2", "its work directory go-build5 holds none of it"},
	} {
		want := "its test log wasn't found, so no read is named (" + row.missing + "); no record of the last run's"
		if said, _ := partSaid(ran.errors, row.ranPackage, row.part); !strings.HasPrefix(said, want) {
			test.Errorf("%s's %s part says %q, want it to open %q:\n%s", row.ranPackage, row.part, said, want,
				ran.errors)
		}
	}
	want := integrateJobAccount + "why tests the plain run's test logs weren't found, so no read of its reruns is " +
		"named: its work directory go-build1 isn't in the work folder\n"
	if !strings.Contains(ran.errors, want) {
		test.Errorf("the account doesn't say %q:\n%s", want, ran.errors)
	}
	if said := whySaid(ran.errors, partsAlpha); !strings.HasPrefix(said, "no record of the last") {
		test.Errorf("alpha's plain line reads %q, want its cause alone", said)
	}
}

// A record from before the -race binaries were kept still reads: the plain run's reruns are read against it, and a
// -race part's, with no -race binary of the last job's to read against, says no record was read, never a cause.
func TestARecordWithNoRaceBinariesStillReads(test *testing.T) {
	test.Parallel()
	fixture, kept := newPartsFixture(test)
	fixture.reply("tests.run", partsRun(partsWork("go-build2")+"\n"+partsPassed(partsCommand, true),
		partsWork("go-build3")+"\n"+partsPassed(partsAlpha, false)))
	fixture.plantLog("go-build3", partsAlpha, "getenv HOME\n")
	merge := fixture.merged()
	if first := fixture.integrateJob(merge, keptSettings(kept)...); first.exit != 0 {
		test.Fatalf("the first integrate job exited %d:\n%s", first.exit, first.errors)
	}
	place := filepath.Join(kept, rerunRecordName)
	record := map[string]json.RawMessage{}
	if decodeError := json.Unmarshal(readMaybeMissing(test, place), &record); decodeError != nil {
		test.Fatal(decodeError)
	}
	if _, held := record["raceBinaries"]; !held {
		test.Fatalf("the first job's record holds no -race binaries: %s", readMaybeMissing(test, place))
	}
	delete(record, "raceBinaries")
	older, encodeError := json.Marshal(record)
	if encodeError != nil {
		test.Fatal(encodeError)
	}
	writeFixtureFile(test, place, string(older))
	second := fixture.integrateJob(merge, keptSettings(kept)...)
	if second.exit != 0 {
		test.Fatalf("the second integrate job exited %d:\n%s", second.exit, second.errors)
	}
	if said := whySaid(second.errors, partsAlpha); !strings.HasPrefix(said, "unexplained") {
		test.Errorf("alpha's plain rerun against the older record is said as %q, want it unexplained", said)
	}
	if said, _ := partSaid(second.errors, partsAlpha, "-race"); !strings.HasPrefix(said, "no record of the last") {
		test.Errorf("alpha's -race rerun against the older record is said as %q, want no record read", said)
	}
}
