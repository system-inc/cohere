//go:build unix

package main

import (
	"path/filepath"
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
		{"the second job", integrateJobMarker + "test parts beside: 0 of 2 test packages and 0 of 1 -race runs are " +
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
