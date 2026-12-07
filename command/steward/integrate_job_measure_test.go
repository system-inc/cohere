//go:build unix

package main

import (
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
