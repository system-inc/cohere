//go:build unix

package main

import (
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The integrate job forecasts its test parts before they run, says which way they go and why, and hands the script
// that way on its own line (macBoxBesideLine, #ca09g8n): the first job, with no record of a last job's tree, runs them
// in series; the second, at the same merge on the same kept cache, finds nothing changed and runs them beside.
func TestAnIntegrateJobRunsItsTestPartsAsItsForecastSays(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	fixture.reply("binaries", fixtureBinaries("alpha-1", "command-1", ""))
	kept := integrateJobCacheVariable + "=" + filepath.Join(test.TempDir(), "kept")
	merge := fixture.merged()
	for _, row := range []struct {
		name    string
		says    string
		setting string
	}{
		{"the first job", integrateJobMarker + "test parts in series: no record of the last job's tree at ",
			"besideAsked=off"},
		{"the second job", integrateJobMarker + "test parts beside: 0 of 3 test packages and 0 of 1 -race runs are " +
			"forecast to rerun, from 0 paths changed", "besideAsked=on"},
	} {
		ran := fixture.integrateJob(merge, kept)
		if ran.exit != 0 {
			test.Fatalf("%s exited %d:\n%s", row.name, ran.exit, ran.errors)
		}
		if !strings.Contains(ran.errors, row.says) {
			test.Errorf("%s doesn't say %q:\n%s", row.name, row.says, ran.errors)
		}
		script := string(readMaybeMissing(test, filepath.Join(fixture.replies, "tests.script")))
		if !strings.Contains(script, "\n"+row.setting+"\n") || strings.Contains(script, "\n"+macBoxBesideLine+"\n") {
			test.Errorf("%s handed the tests' script no line %q", row.name, row.setting)
		}
	}
}

// What the forecast says reruns is handed to the tests first (#1j7qd09, lever 2): the second job, after a change to
// the package the first job handed last, hands it first, the rest after it in their order, and says so.
func TestAnIntegrateJobHandsWhatItsForecastSaysRerunsFirst(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	fixture.reply("binaries", fixtureBinaries("alpha-1", "command-1", ""))
	kept := integrateJobCacheVariable + "=" + filepath.Join(test.TempDir(), "kept")
	// The packages as the stand-in go lists them, every directory of the tree holding a Go file, sorted, which is the
	// order a job hands them when nothing says what reruns.
	directories := map[string]bool{}
	walkError := filepath.WalkDir(fixture.worktree("a"), func(walked string, entry fs.DirEntry, walkError error) error {
		if walkError != nil {
			return walkError
		}
		if entry.IsDir() && entry.Name() == ".git" {
			return filepath.SkipDir
		}
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".go") {
			relative, relativeError := filepath.Rel(fixture.worktree("a"), filepath.Dir(walked))
			directories[filepath.ToSlash(relative)] = relativeError == nil
		}
		return nil
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
	before := []string{}
	for _, directory := range slices.Sorted(maps.Keys(directories)) {
		before = append(before, "example.com/fixture/"+directory)
	}
	if len(before) < 2 {
		test.Fatalf("the fixture's tree holds the packages %q, want at least two", before)
	}
	last := before[len(before)-1]
	directory := strings.TrimPrefix(last, "example.com/fixture/")
	said := fixture.rerunAfterChange(kept, map[string]string{
		directory + "/order_test.go": "package " + filepath.Base(directory) + "\n",
	})
	// The commit's line, the pin's, the race tokens' and where it holds TypeScript, then the packages.
	after := fixture.arguments("tests")[4:]
	want := append([]string{last}, before[:len(before)-1]...)
	if strings.Join(after, " ") != strings.Join(want, " ") {
		test.Errorf("the second job handed the tests %q, want %q", after, want)
	}
	if !strings.Contains(said, integrateJobMarker+"test order: the 1 test packages and ") {
		test.Errorf("the second job doesn't say its order:\n%s", said)
	}
}
