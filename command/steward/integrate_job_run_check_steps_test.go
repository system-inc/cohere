//go:build unix

package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/steward-go/source/report"
)

// The tests of each check as a step of its own (checkStep, #s0m6ca4): a red check names itself in the library's
// record and in the report line, whose steps stay the six Loom's reader takes, the checks' seconds added as one.

// everyCheckRuns commits to worktree a what makes every check run on the merge: the rule CPU budget's test, the
// documentation's generator, the isolation's test and a changed rule with a fixture in a race token's package.
func (fixture *integrateJobFixture) everyCheckRuns() {
	fixture.test.Helper()
	fixture.commitOn(fixture.worktree("a"), map[string]string{
		ruleCpuCheck:                                                       "package registry\n",
		documentationGenerator + "/main.go":                                "package main\n\nfunc main() {}\n",
		unitIsolationFile:                                                  "package check\n",
		"internal/go_language/go_language.go":                              "package go_language\n",
		"internal/go_language/rules/gamma/analyzer.go":                     "package gamma\n",
		"internal/go_language/rules/gamma/testdata/src/flagged/flagged.go": "package flagged\n",
	}, "check: every check runs")
}

// A red in each check ends the job at that check's own step: the library's record reads that step Failed and every
// step after it Skipped, which the log says in no line of its own, the report line says the failed step, `{step:
// "checks", check}` in the words Loom's reader takes, and the report line's steps are the six it takes, the checks
// among them.
func TestARedCheckNamesItsOwnStep(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name string
		// step is the library's step that fails, and check what failedStep says of it.
		step, check string
		// red is the job's environment, beside its arguments, that makes the check red.
		red func(fixture *integrateJobFixture) []string
	}{
		{name: "vet", step: "Vet", check: "vet", red: func(fixture *integrateJobFixture) []string {
			return []string{"INTEGRATE_JOB_GO_FAILS= vet "}
		}},
		{name: "rule CPU budget", step: "RuleCpu", check: "ruleCpu", red: func(fixture *integrateJobFixture) []string {
			return []string{"INTEGRATE_JOB_GO_FAILS=-run=^" + ruleCpuTest + "$"}
		}},
		{name: "isolation", step: "Isolation", check: "isolation", red: func(fixture *integrateJobFixture) []string {
			return []string{"INTEGRATE_JOB_GO_FAILS=-run=^" + unitIsolationTest + "$"}
		}},
		{name: "self-check", step: "SelfCheck", check: "selfCheck", red: func(fixture *integrateJobFixture) []string {
			return []string{`INTEGRATE_JOB_COHERE_FINDING={"kind":"finding","path":"command/long.go","line":3,` +
				`"column":121,"rule":"max-line-length","message":"a line over 120 columns"}`}
		}},
		{name: "Linux types", step: "LinuxTypes", check: "linuxTypes",
			red: func(fixture *integrateJobFixture) []string {
				return []string{"INTEGRATE_JOB_GO_FAILS= -pgo=off "}
			}},
		{name: "documentation", step: "Documentation", check: "documentation",
			red: func(fixture *integrateJobFixture) []string {
				return []string{"INTEGRATE_JOB_DOCUMENTATION_FAILS=1"}
			}},
		{name: "Swift tests", step: "SwiftTests", check: "swiftTests",
			red: func(fixture *integrateJobFixture) []string {
				environment := fixture.withSwiftTests(true, swiftTestsFailing)
				fixture.reply("swift.exit", "1")
				return environment
			}},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
			fixture.everyCheckRuns()
			environment := row.red(fixture)
			ran := fixture.integrateJob(fixture.merged(), environment...)
			if ran.exit != 1 || ran.integrated != "" {
				test.Fatalf("the integrate job exited %d, its last line %q, want 1 and no landing:\n%s", ran.exit,
					ran.lastLine, ran.errors)
			}
			outcome, ends := fixture.stepEnds(ran)
			failedAt := slices.Index(integrationSteps, row.step)
			if outcome != report.OutcomeFailed || !slices.Equal(stepNames(ends), integrationSteps) || failedAt < 0 {
				test.Fatalf("the report reads %s with the steps %q, want Failed with %q", outcome, stepNames(ends),
					integrationSteps)
			}
			for index, ended := range ends {
				want := report.StepPassed
				switch {
				case index == failedAt:
					want = report.StepFailed
				case index > failedAt:
					want = report.StepSkipped
				}
				if ended.Outcome != want {
					test.Errorf("the record's %s step ended %s, want %s", ended.Name, ended.Outcome, want)
				}
			}
			failed := reportFailedStep{Step: "checks", Check: row.check}
			said, marshalError := json.Marshal(failed)
			if marshalError != nil {
				test.Fatal(marshalError)
			}
			noDroppedLines(test, ran.errors)
			line, keys := readReportLine(test, ran.errors)
			read := reportFailedStep{}
			if unmarshalError := json.Unmarshal(keys["failedStep"], &read); unmarshalError != nil || read != failed {
				test.Errorf("the report line's failedStep reads %s (%v), want %s", keys["failedStep"],
					unmarshalError, said)
			}
			if steps := slices.Sorted(maps.Keys(line.Steps)); !isSubsetOf(steps, reportSteps) ||
				!slices.Contains(steps, "checks") {
				test.Errorf("the report line's steps are %q, want the checks among %q alone", steps, reportSteps)
			}
		})
	}
}

// isSubsetOf reports whether every one of names is among allowed.
func isSubsetOf(names []string, allowed []string) bool {
	for _, name := range names {
		if !slices.Contains(allowed, name) {
			return false
		}
	}
	return true
}

// A step the report names otherwise than its lines do, each check under the checks, is said by its own name on the
// account, its start and what it said as it passed, in its step line under the marker, which Loom's job page reads,
// and in the landing's steps, and its seconds are added to the reported step's, each check's to the checks' that came
// before it, so the report's checks step is all of them. One that refuses is recorded as the reported step, and says
// it refused on the error stream by its own name.
//
// Not parallel: a step shows what it said on its job's error stream, through the package's streams.
func TestAStepReportedAsAnotherAddsItsSeconds(test *testing.T) {
	var buffer bytes.Buffer
	job := &integrateJobRun{errorStream: bufio.NewWriter(&buffer)}
	taking := func(said string, code int) func() (string, int) {
		return func() (string, int) {
			time.Sleep(160 * time.Millisecond)
			return said, code
		}
	}
	job.stepReportedAs("vet", "checks", taking("go vet", 0))
	afterOne := job.stepSeconds["checks"]
	job.stepReportedAs("documentation", "checks", taking("the documentation", 0))
	afterTwo := job.stepSeconds["checks"]
	if code := job.stepReportedAs("swift-tests", "checks", taking("", 1)); code != 1 {
		test.Errorf("a refused step returned %d, want 1", code)
	}
	if keys := slices.Collect(maps.Keys(job.stepSeconds)); !slices.Equal(keys, []string{"checks"}) ||
		afterOne <= 0 || afterTwo <= afterOne || job.stepSeconds["checks"] <= afterTwo {
		test.Errorf("the steps' seconds are %v, after one %v and after two %v, want the checks' alone, each "+
			"check's added", job.stepSeconds, afterOne, afterTwo)
	}
	if job.failedStep == nil || *job.failedStep != (reportFailedStep{Step: "checks"}) {
		test.Errorf("the refused step is recorded as %+v, want the checks", job.failedStep)
	}
	if len(job.steps) != 2 || !strings.HasPrefix(job.steps[0], "vet ") ||
		!strings.HasPrefix(job.steps[1], "documentation ") {
		test.Errorf("the landing's steps are %q, want each check's own name", job.steps)
	}
	for _, want := range []string{"start vet", "vet go vet", "start documentation",
		"documentation the documentation", "start swift-tests"} {
		if !strings.Contains(buffer.String(), integrateJobAccount+want+"\n") {
			test.Errorf("the job's lines don't say %q:\n%s", want, buffer.String())
		}
	}
	for _, want := range []string{integrateJobMarker + "step vet ", integrateJobMarker + "step documentation ",
		"steward: verify step swift-tests refused in "} {
		if !strings.Contains(buffer.String(), want) {
			test.Errorf("the job's lines don't say %q:\n%s", want, buffer.String())
		}
	}
	if strings.Contains(buffer.String(), integrateJobAccount+"swift-tests ") {
		test.Errorf("the job's lines say what a refused step said as though it passed:\n%s", buffer.String())
	}
	noDroppedLines(test, buffer.String())
}
