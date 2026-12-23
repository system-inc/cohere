//go:build unix

package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/steward-go/source/report"
	"github.com/system-inc/steward-go/source/steward"
)

// The fill's tests, beside the integrate job's (integrate_job_test.go): a fill judges main's own tip and lands
// nothing (#fnrchck), so its refusals, its one line of output, its skipped measurement and its steps are pinned here.

// A fill, a Warm, judges the commit it runs at, so it takes no change, and no message, since it integrates nothing
// (#fnrchck): either is refused as verify reads its options, in words, exiting 2 as the options' errors do, before
// anything is copied or run.
func TestAFillRefusesAChangeOrAMessage(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name string
		// handed is what the fill is handed beside the Warm: its arguments and variables.
		handed func(fixture *integrateJobFixture) ([]string, []string)
		want   string
	}{
		{name: "a change", handed: func(fixture *integrateJobFixture) ([]string, []string) {
			return nil, []string{steward.VariableChangeCommit + "=" + fixture.merged()}
		}, want: steward.VariableRunReason + " is Warm, a run that judges the commit it runs at, and " +
			steward.VariableChangeCommit + " names a change beside it"},
		{name: "a message", handed: func(*integrateJobFixture) ([]string, []string) {
			return []string{"--message", "a module filled"}, nil
		}, want: "verify takes --message for an Integrate alone, what it integrates, and " +
			steward.VariableRunReason + " is Warm"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			arguments, variables := row.handed(fixture)
			ran := fixture.runJob(append(arguments, "--task", fixtureTask), append(fixture.warming(),
				variables...)...)
			if ran.exit != 2 || !strings.Contains(ran.errors, row.want) {
				test.Fatalf("a fill handed %s exited %d, want 2 saying %q:\n%s", row.name, ran.exit, row.want,
					ran.errors)
			}
			if _, statError := os.Stat(filepath.Join(fixture.home, integrateJobScratch)); statError == nil {
				test.Errorf("a fill handed %s made its scratch before it refused", row.name)
			}
			if calls := readMaybeMissing(test, filepath.Join(fixture.replies, "calls")); len(calls) > 0 {
				test.Errorf("a fill handed %s ran %q", row.name, calls)
			}
		})
	}
}

// A green fill at main's tip, a landing, says the tree it copied, main's own, as its one line of output, `filled
// <tree>` (#fnrchck): no finisher's lines, and never `integrated` or `landed`. Its tests are handed main's commit.
func TestAFillPassesMainsTipAndSaysFilled(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	tip := fixture.landedMain()
	ran := fixture.fill()
	if ran.exit != 0 {
		test.Fatalf("the fill exited %d, its last line %q:\n%s", ran.exit, ran.lastLine, ran.errors)
	}
	tree := fixture.git(fixture.repository, "rev-parse", tip+"^{tree}")
	// Its one line of its own is its last, after the steward library's lines for a person.
	if ran.lastLine != "filled "+tree || strings.Count(ran.output, "filled ") != 1 || ran.integrated != "" {
		test.Errorf("the fill printed %q, want only `filled %s`", ran.output, tree)
	}
	for _, refused := range []string{"integrated ", "landed", integrateJobMarker + "performance ",
		integrateJobMarker + "tree ", integrateJobMarker + "message "} {
		if strings.Contains(ran.output, refused) || strings.Contains(ran.errors, refused) {
			test.Errorf("the fill says %q:\n%s\n%s", refused, ran.output, ran.errors)
		}
	}
	if tested := fixture.arguments("tests"); len(tested) == 0 || tested[0] != tip {
		test.Errorf("the fill's tests were handed %q, want main's tip %s first", tested, tip)
	}
}

// A fill measures nothing (#fnrchck): performanceScript never runs, so the stand-in bash is called for the build and
// the tests alone, the report's Measure step is Skipped saying a fill measures nothing, which the log says in no line
// of its own, and no record is printed for Loom to keep (#6v8r4nn), since a fill prints no landing's lines.
func TestAFillRunsNoMeasurement(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.landedMain()
	ran := fixture.fill()
	if ran.exit != 0 {
		test.Fatalf("the fill exited %d, its last line %q:\n%s", ran.exit, ran.lastLine, ran.errors)
	}
	if calls := string(readMaybeMissing(test, filepath.Join(fixture.replies, "calls"))); calls != "build\ntests\n" {
		test.Errorf("the fill's scripts ran %q, want the build and the tests alone", calls)
	}
	// The library skips a Warm's measurement itself, before the step runs, and gives no reason.
	if measure := fixture.stepEnd(ran, "Measure"); measure.Outcome != report.StepSkipped || endReason(measure) != "" {
		test.Errorf("the report's Measure step ended %s saying %q, want Skipped by the library", measure.Outcome,
			endReason(measure))
	}
	noDroppedLines(test, ran.errors)
	if strings.Contains(ran.output+ran.errors, integrateJobMarker+"performance ") {
		test.Errorf("the fill printed a performance line:\n%s\n%s", ran.output, ran.errors)
	}
}

// A fill judges main's own tip, which changes nothing of its own, so it isolates no rule's fixtures, its report's
// Isolation step Skipped saying so, even with the isolation test in its tree and its history shallow at the tip, as
// Loom's runner copies a fill's: there the tip has no first parent, and reading one refused every fill's checks
// (J-kexdjp4, #e94a6r4).
func TestAFillOnAShallowHistoryIsolatesNothingAndSaysSo(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	// The isolation test's package sits in go_language, a race token's package, which the gate's listing must find.
	fixture.commitOn(fixture.worktree("a"), map[string]string{unitIsolationFile: "package check\n",
		"internal/go_language/go_language.go": "package go_language\n"}, "check: the isolation test")
	tip := fixture.landedMain()
	writeFixtureFile(test, filepath.Join(fixture.historyRepository(), "shallow"), tip+"\n")
	ran := fixture.fill()
	if ran.exit != 0 {
		test.Fatalf("the fill exited %d, its last line %q:\n%s", ran.exit, ran.lastLine, ran.errors)
	}
	if isolation := fixture.stepEnd(ran, "Isolation"); isolation.Outcome != report.StepSkipped ||
		endReason(isolation) != fillIsolatesNothing {
		test.Errorf("the report's Isolation step ended %s saying %q, want Skipped saying %q", isolation.Outcome,
			endReason(isolation), fillIsolatesNothing)
	}
}

// A fill runs the steps an integration's does at the same tree, in the same order, but the measurement (#fnrchck), the
// checks only an integration runs (goVerdictsOnly) and the unit isolation, which a fill skips (fillIsolatesNothing), so
// the two compare step by step, as their reports say them: the copy, the build, the tests, and each check they share.
func TestAFillSaysTheStepsAnIntegrationDoes(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	merge := fixture.merged()
	integrated := fixture.integrateJob(merge)
	if integrated.exit != 0 {
		test.Fatalf("the integration exited %d:\n%s", integrated.exit, integrated.errors)
	}
	fixture.git(fixture.repository, "update-ref", "refs/heads/main", merge)
	fixture.historyHolds(merge)
	filled := fixture.fill()
	if filled.exit != 0 {
		test.Fatalf("the fill exited %d:\n%s", filled.exit, filled.errors)
	}
	// A fill leaves out the library's FirstParent, since it judges no change, the measurement, the checks only an
	// integration runs (goVerdictsOnly) and the isolation.
	want := slices.DeleteFunc(fixture.ranSteps(integrated), func(step string) bool {
		return slices.Contains([]string{steward.FirstParentStepName, "Measure", "LinuxTypes", "Documentation",
			"SelfCheck", "SwiftTests", "Isolation"}, step)
	})
	if got := fixture.ranSteps(filled); !slices.Equal(got, want) || !slices.Contains(got, "Vet") ||
		!slices.Contains(got, "Build") {
		test.Errorf("the fill's steps are %q, want the integration's but the measurement and the integration's own "+
			"checks, %q", got, want)
	}
}

// Loom's runner hands a Warm the base it judges as STEWARD_BASE_COMMIT, which is the commit the fill runs at: the fill
// runs as it does without one. A base that isn't that commit would be judged in its place, so it is refused, exiting 2,
// before anything is copied or run.
func TestAFillTakesItsOwnCommitAsItsBase(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	tip := fixture.landedMain()
	ran := fixture.fill(steward.VariableBaseCommit + "=" + tip)
	if ran.exit != 0 || !strings.HasPrefix(ran.lastLine, "filled ") {
		test.Fatalf("a fill handed its own commit exited %d, its last line %q:\n%s", ran.exit, ran.lastLine, ran.errors)
	}
}

// TestAFillRefusesAnotherBase hands a fill a base other than the commit it runs at.
func TestAFillRefusesAnotherBase(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	tip := fixture.landedMain()
	other := fixture.git(fixture.repository, "rev-parse", tip+"^1")
	ran := fixture.fill(steward.VariableBaseCommit + "=" + other)
	want := steward.VariableBaseCommit + " is " + other + ", and a Warm run judges the commit it runs at, " + tip
	if ran.exit != 2 || !strings.Contains(ran.errors, want) {
		test.Fatalf("a fill handed %s exited %d, want 2 saying %q:\n%s", other, ran.exit, want, ran.errors)
	}
	if _, statError := os.Stat(filepath.Join(fixture.home, integrateJobScratch)); statError == nil {
		test.Errorf("a fill handed another base made its scratch before it refused")
	}
}
