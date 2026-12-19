//go:build unix

package main

import (
	"fmt"
	"path/filepath"
	"strconv"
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

// An integration handed no baseline measures one change in every, whichever its commit's first 15 hex digits, read as
// a number, are a multiple of, so a job run again for the same change decides the same (#cmt0ks3, Loom's ask): of the
// sixteen changes that differ only in their fifteenth digit, every four measures four, every one measures them all,
// and a change that isn't hex measures.
func TestOneChangeInEveryHandedNoBaselineMeasures(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		every    uint64
		measured int
	}{{4, 4}, {1, 16}, {2, 8}, {16, 1}} {
		measured := 0
		for digit := range 16 {
			if measuresUnbaselined(fmt.Sprintf("00000000000000%x%s", digit, strings.Repeat("f", 25)), row.every) {
				measured++
			}
		}
		if measured != row.measured {
			test.Errorf("one in %d measures %d of sixteen changes, want %d", row.every, measured, row.measured)
		}
	}
	if !measuresUnbaselined(strings.Repeat("z", 40), 4) || !measuresUnbaselined("abc", 4) {
		test.Error("a change that isn't 15 hex digits is left unmeasured")
	}
	for value, want := range map[string]uint64{"": performanceUnbaselinedEveryDefault, "1": 1, "7": 7} {
		if every, everyError := performanceUnbaselinedEvery(value); everyError != nil || every != want {
			test.Errorf("%s=%q reads %d (%v), want %d", performanceUnbaselinedEveryVariable, value, every,
				everyError, want)
		}
	}
	for _, value := range []string{"0", "-4", "four", "4 "} {
		if _, everyError := performanceUnbaselinedEvery(value); everyError == nil {
			test.Errorf("%s=%q is read as a number of landings", performanceUnbaselinedEveryVariable, value)
		}
	}
}

// A merge handed no baseline that isn't the one in every that measures skips the timed runs in a moment and lands as a
// quiet window's does (#cmt0ks3): its Measure step Skipped saying none was handed and that this landing isn't one that
// measures, its message saying it carries no record, and no performance line, so Loom's next baseline is the last
// record measured. Handed a baseline, the same merge under the same setting measures.
func TestAMergeHandedNoBaselineMeasuresOnlyWhenItsTurnComes(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name     string
		baseline bool
	}{{"no baseline", false}, {"a baseline", true}} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
			merge := fixture.merged()
			// The smallest every whose turn this merge isn't, so the row never rests on the merge's hash.
			number, parseError := strconv.ParseUint(merge[:15], 16, 64)
			if parseError != nil {
				test.Fatal(parseError)
			}
			every := uint64(2)
			for number%every == 0 {
				every++
			}
			environment := []string{performanceUnbaselinedEveryVariable + "=" + strconv.FormatUint(every, 10)}
			if row.baseline {
				environment = append(environment, baselineSetting(test, previousPerformance(test,
					performancePreviousCommit, performanceBox, performanceSpreadOf(9850, 9600, 10000),
					performanceSpreadOf(39000, 38000, 40000))))
			}
			ran := fixture.integrateJob(merge, environment...)
			if ran.exit != 0 || ran.integrated == "" {
				test.Fatalf("the integrate job exited %d, its last line %q:\n%s", ran.exit, ran.lastLine, ran.errors)
			}
			timed := fixture.arguments("measure") != nil
			performanceLine := strings.Contains(ran.output, integrateJobMarker+"performance ")
			measure := fixture.stepEnd(ran, "Measure")
			if row.baseline {
				if !timed || !performanceLine || measure.Outcome != report.StepPassed {
					test.Errorf("a merge handed a baseline wasn't measured: timed %t, a performance line %t, "+
						"Measure %s saying %q:\n%s", timed, performanceLine, measure.Outcome, endReason(measure),
						ran.errors)
				}
				return
			}
			reason := fmt.Sprintf("%s, and until Loom hands one a landing in %d measures, which this one isn't",
				noBaselineHanded, every)
			if timed || performanceLine {
				test.Errorf("a merge whose turn it isn't was timed %t, its performance line said %t:\n%s", timed,
					performanceLine, ran.output)
			}
			if measure.Outcome != report.StepSkipped || endReason(measure) != reason {
				test.Errorf("Measure ended %s saying %q, want Skipped saying %q", measure.Outcome,
					endReason(measure), reason)
			}
			if want := "Not measured: " + reason + ", so this landing carries no record"; !strings.Contains(
				fixture.integrationOf(ran).Message, want) {
				test.Errorf("the landing's message doesn't say %q:\n%s", want, fixture.integrationOf(ran).Message)
			}
		})
	}
}
