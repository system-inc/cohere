//go:build unix

package main

import (
	"encoding/base64"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/steward-go/source/report"
)

// A merge that changes nothing the measured cohere is built from is main's binary, so the integrate job builds and
// times nothing, its report's Measure step Skipped saying so (#0g9pbgt): here a change to a test of alpha, a package
// command/cohere doesn't import, onto a main that already holds the command. A change to the command itself is
// measured, its Measure step Passed. J-ttynkm3 spent 115 s timing a test-only change, since the baseline's own
// same-binary skip needs a baseline taken on a quiet box.
func TestAMergeOfMainsBinaryIsNeverMeasured(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name     string
		path     string
		contents string
		measured bool
	}{
		{"a test outside what the command imports", filepath.Join("alpha", "alpha_test.go"),
			"package alpha\n\nimport \"testing\"\n\nfunc TestAlphaChanged(test *testing.T) {}\n", false},
		// J-ttynkm3's own case: #103 changed tests in command/cohere and command/steward, and nothing else.
		{"a test in the command's own directory", filepath.Join("command", "cohere", "main_test.go"),
			"package main\n\nimport \"testing\"\n\nfunc TestMain(test *testing.T) {}\n", false},
		{"the command itself", filepath.Join("command", "cohere", "main.go"),
			"package main\n\n// Changed.\nfunc main() {}\n", true},
		{"a file the command embeds", filepath.Join("command", "cohere", "embedded", "settings.json"), "{}\n", true},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
			worktree := fixture.worktree("a")
			// The command embeds a directory, so a change in it changes the binary though no Go file changed.
			writeFixtureFile(test, filepath.Join(worktree, "command", "cohere", "embed.go"),
				"package main\n\nimport \"embed\"\n\n//go:embed embedded\nvar embedded embed.FS\n")
			writeFixtureFile(test, filepath.Join(worktree, "command", "cohere", "embedded", "settings.json"), "[]\n")
			fixture.git(worktree, "add", ".")
			fixture.git(worktree, "commit", "-q", "-m", fixtureSubject("the command embeds its settings"))
			fixture.landedMain()
			writeFixtureFile(test, filepath.Join(worktree, row.path), row.contents)
			fixture.git(worktree, "add", ".")
			fixture.git(worktree, "commit", "-q", "-m", fixtureSubject("a change to "+row.name))
			ran := fixture.integrateJob(fixture.merged())
			if ran.exit != 0 {
				test.Fatalf("the integrate job exited %d:\n%s", ran.exit, ran.errors)
			}
			skipped := "Not measured: nothing the measured cohere is built from changed since "
			if timed := fixture.arguments("measure") != nil; timed != row.measured {
				test.Errorf("the measurement's script ran %t, want %t:\n%s", timed, row.measured, ran.errors)
			}
			measure := fixture.stepEnd(ran, "Measure")
			if said := measure.Outcome == report.StepSkipped &&
				strings.HasPrefix(endReason(measure), skipped); said == row.measured {
				test.Errorf("the report says main's binary went unmeasured %t, want %t: Measure ended %s saying %q",
					said, !row.measured, measure.Outcome, endReason(measure))
			}
			if row.measured && measure.Outcome != report.StepPassed {
				test.Errorf("the report's Measure step ended %s of a measured merge, want Passed", measure.Outcome)
			}
			noDroppedLines(test, ran.errors)
		})
	}
}

// An integrate job on Sun1 measures on Sun1, and says so however its measurement ends: the record names Sun1, measured,
// busy, of the baseline's own binary or of main's unchanged one, and every line of the job's log and its landing's
// message that names a box names Sun1, a measurement that failed and one the box refused among them. No line names
// Shackler, whose numbers these aren't. A record skipped since Sun1 wasn't quiet is reported NotQuiet, never as main's
// binary.
func TestAnIntegrateJobsMeasurementNamesTheBoxItRanOn(test *testing.T) {
	test.Parallel()
	quiet := shacklerSays([]int64{9900, 9700, 9800})
	// Eleven of the box's twelve cores busy across the runs, far more than the runs themselves used.
	busy := strings.Replace(quiet, performanceMarker+"cpu every 2 ", performanceMarker+"cpu every 2 "+
		strings.Repeat("8 ", 400), 1)
	baseline := previousPerformance(test, performancePreviousCommit, performanceBox,
		performanceSpreadOf(9850, 9600, 10000), performanceSpreadOf(39000, 38000, 40000))
	baseline.Machine.Name = "Sun1"
	for _, row := range []struct {
		name string
		// said is what the box's script says and exit its exit, and unchanged a merge that changes nothing the
		// measured cohere is built from, so no script runs.
		said, exit string
		unchanged  bool
		baseline   performanceFile
		// wants are what the job's log says of the measurement, and measured the report line's word for it, empty when
		// the measurement failed and there is no record.
		wants    []string
		measured string
	}{
		{name: "measured", said: quiet, baseline: baseline, measured: "Measured",
			wants: []string{"steward: Sun1 measured ", "Measured on Sun1: against 11111111: cold root +0.0% by " +
				"instructions (level), 9.80 s, was 9.85 s; "}},
		{name: "a box that wasn't quiet", said: busy, baseline: baseline, measured: "NotQuiet",
			wants: []string{"steward: Not measured: Sun1 wasn't quiet, other processes used "}},
		{name: "the baseline's own binary", said: performanceMarker + "tested COMMIT on darwin/arm64\n" +
			performanceMarker + "binary " + performanceFixtureBinary + "\n" + performanceSameBinaryMarker + "\n",
			baseline: sameBinaryPerformance(baseline), measured: "MainsBinary",
			wants: []string{"steward: Not measured: Sun1 built "}},
		{name: "nothing the binary is built from changed", unchanged: true, baseline: baseline,
			measured: "MainsBinary",
			wants:    []string{"Not measured: nothing the measured cohere is built from changed "}},
		{name: "a measurement that ended badly", said: quiet, exit: "1", baseline: baseline,
			wants: []string{"steward: Sun1's measurement failed: Sun1's measurement ended exit status 1 "}},
		{name: "a measurement the box refused", said: performanceRefusedMarker + "cohere didn't build at COMMIT\n",
			exit: "1", baseline: baseline,
			wants: []string{"steward: Sun1's measurement failed: Sun1 refused to measure it: cohere didn't build at "}},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			if row.said != "" {
				fixture.reply("measure.run", row.said)
			}
			if row.exit != "" {
				fixture.reply("measure.exit", row.exit)
			}
			if row.unchanged {
				fixture.landedMain()
				worktree := fixture.worktree("a")
				writeFixtureFile(test, filepath.Join(worktree, "alpha", "alpha_test.go"),
					"package alpha\n\nimport \"testing\"\n\nfunc TestAlphaChanged(test *testing.T) {}\n")
				fixture.git(worktree, "add", ".")
				fixture.git(worktree, "commit", "-q", "-m", fixtureSubject("a change to a test alone"))
			}
			ran := fixture.integrateJob(fixture.merged(), integrateJobBoxVariable+"=Sun1",
				baselineSetting(test, fixture.besideItsReference(row.baseline)))
			if ran.exit != 0 || ran.integrated == "" {
				test.Fatalf("the integrate job exited %d, its last line %q:\n%s", ran.exit, ran.lastLine, ran.errors)
			}
			written := ""
			for _, line := range strings.Split(ran.output, "\n") {
				if encoded, found := strings.CutPrefix(line, integrateJobMarker+"performance "); found {
					contents, decodeError := base64.StdEncoding.DecodeString(encoded)
					if decodeError != nil {
						test.Fatalf("the performance line holds no padded base64: %v\n%s", decodeError, line)
					}
					written = string(contents)
				}
			}
			if (written != "") != (row.measured != "") {
				test.Fatalf("the landing's lines carry the record %q, want one %t", written, row.measured != "")
			}
			if written != "" {
				record := performanceFile{}
				if unmarshalError := json.Unmarshal([]byte(written), &record); unmarshalError != nil {
					test.Fatalf("the record doesn't read: %v\n%s", unmarshalError, written)
				}
				if record.Machine.Name != "Sun1" {
					test.Errorf("the record names the box %q, want Sun1:\n%s", record.Machine.Name, written)
				}
			}
			_, keys := readReportLine(test, ran.errors)
			wantMeasured := ""
			if row.measured != "" {
				wantMeasured = `"` + row.measured + `"`
			}
			if string(keys["measured"]) != wantMeasured {
				test.Errorf("the report line says measured %s, want %s", keys["measured"], wantMeasured)
			}
			said := ran.errors + ran.output + fixture.integrationOf(ran).Message + "\n" + written
			for _, want := range row.wants {
				if !strings.Contains(said, want) {
					test.Errorf("the integrate job doesn't say %q:\n%s", want, ran.errors)
				}
			}
			for _, line := range strings.Split(said, "\n") {
				if strings.Contains(line, "Shackler") {
					test.Errorf("a job on Sun1 says a line naming Shackler: %s", line)
				}
			}
		})
	}
}

// A baseline measured on one of our Macs never vouches for its binary on the other: baselineBinary trusts it only for a
// job on the Mac it names, so a job on the other hands its script no binary of main's, measures the very binary the
// baseline measured, and its note says the baseline is another machine's.
func TestABaselineVouchesForItsBinaryOnlyOnItsOwnBox(test *testing.T) {
	test.Parallel()
	level := sameBinaryPerformance(previousPerformance(test, performancePreviousCommit, performanceBox,
		performanceSpreadOf(9850, 9600, 10000), performanceSpreadOf(39000, 38000, 40000)))
	for _, row := range []struct{ box, other string }{{"Sun1", "Shackler"}, {"Shackler", "Sun1"}} {
		test.Run(row.box, func(test *testing.T) {
			test.Parallel()
			own, others := level, level
			own.Machine.Name, others.Machine.Name = row.box, row.other
			if binary := baselineBinary(row.box, performanceBaseline{record: own,
				found: true}); binary != performanceFixtureBinary {
				test.Errorf("on %s its own baseline's binary reads %q, want %s", row.box, binary,
					performanceFixtureBinary)
			}
			if binary := baselineBinary(row.box, performanceBaseline{record: others, found: true}); binary != "" {
				test.Errorf("on %s the binary of %s's baseline reads %q, want none", row.box, row.other, binary)
			}
			fixture := newIntegrateJobFixture(test)
			fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
			merge := fixture.merged()
			ran := fixture.integrateJob(merge, integrateJobBoxVariable+"="+row.box, baselineSetting(test, others))
			if ran.exit != 0 || ran.integrated == "" {
				test.Fatalf("the integrate job exited %d, its last line %q:\n%s", ran.exit, ran.lastLine, ran.errors)
			}
			if measured := fixture.arguments("measure"); len(measured) != 8 {
				test.Errorf("the measurement was handed %q, want no binary of the baseline's", measured)
			}
			said := readLanding(test, ran.output)
			if said.record == nil {
				test.Fatalf("the landing's lines carry no record:\n%s", ran.output)
			}
			checkMeasuredRecord(test, *said.record, row.box, merge, fixture.git(fixture.repository, "rev-parse",
				"main"), fixture.reference)
			want := "measured on " + row.box + " (Apple M2 Max, 12 cores), and main's at 11111111 on " + row.other +
				" (Apple M2 Max, 12 cores): another machine, so not compared"
			if said.record.Note != want {
				test.Errorf("the note reads\n%s\nwant\n%s", said.record.Note, want)
			}
		})
	}
}
