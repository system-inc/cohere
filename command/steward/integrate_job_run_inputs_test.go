//go:build unix

package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/own_go_cache"
	"github.com/system-inc/steward-go/source/report"
	"github.com/system-inc/steward-go/source/steward"
)

// The tests of verify reading the runner's STEWARD_ variables (integrate_job_run_inputs.go, #yz8zhmj), and beside two
// of them the older names Loom's runner still hands (#2eac2mg): each read alone, both read as one value when equal,
// both refused when they differ, and none read as none.

// Each of the runner's variables verify reads is read by the contract's grammar, a relative directory from the
// working directory, and one that isn't set is nil, never empty, but the run reason, Local when none is set. One set
// but unreadable is refused, naming it.
func TestTheRunnersVariablesAreReadByTheirGrammar(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	if makeError := os.MkdirAll(filepath.Join(directory, "history", "cohere.git"), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	writeFixtureFile(test, filepath.Join(directory, "a file"), "not a directory\n")
	change, base := strings.Repeat("a", 40), strings.Repeat("b", 40)
	inputs, readError := readStewardInputs(map[string]string{
		steward.VariableRunReason: "Integrate", steward.VariableChangeCommit: change,
		steward.VariableBaseCommit: base, steward.VariableGitRepository: "history/cohere.git",
		steward.VariableTask: "#" + fixtureTask, steward.VariablePreviousBaseline: "e30=",
		steward.VariableCacheDirectory: directory, steward.VariableReplay: "Kept",
	}, directory)
	if readError != nil {
		test.Fatal(readError)
	}
	for name, read := range map[string][2]string{
		steward.VariableRunReason:        {string(inputs.runReason), "Integrate"},
		steward.VariableChangeCommit:     {*inputs.change, change},
		steward.VariableBaseCommit:       {*inputs.base, base},
		steward.VariableGitRepository:    {*inputs.gitRepository, filepath.Join(directory, "history", "cohere.git")},
		steward.VariableTask:             {*inputs.task, "#" + fixtureTask},
		steward.VariablePreviousBaseline: {*inputs.baseline, "e30="},
		steward.VariableCacheDirectory:   {*inputs.cache, directory},
		steward.VariableReplay:           {string(*inputs.replay), "Kept"},
	} {
		if read[0] != read[1] {
			test.Errorf("%s read %q, want %q", name, read[0], read[1])
		}
	}
	none, noneError := readStewardInputs(map[string]string{}, directory)
	if noneError != nil || none != (stewardInputs{runReason: report.RunReasonLocal}) {
		test.Errorf("no variable set read %+v, %v, want a Local run with every other one nil", none, noneError)
	}
	empty, emptyError := readStewardInputs(map[string]string{steward.VariablePreviousBaseline: ""}, directory)
	if emptyError != nil || empty.baseline == nil || *empty.baseline != "" {
		test.Errorf("an empty %s read %v, %v, want set and empty, which says there is none",
			steward.VariablePreviousBaseline, empty.baseline, emptyError)
	}
	for _, row := range []struct {
		name, value, refusal string
	}{
		{steward.VariableRunReason, "Someday", `STEWARD_RUN_REASON is "Someday", and a run reason is Integrate, ` +
			"Preview, Warm, ReleaseCandidate, Integrated, Local"},
		{steward.VariableChangeCommit, "abc",
			`STEWARD_CHANGE_COMMIT is "abc", and a commit is 40 lowercase hex digits`},
		{steward.VariableChangeCommit, strings.Repeat("A", 40), "and a commit is 40 lowercase hex digits"},
		{steward.VariableBaseCommit, "main", `STEWARD_BASE_COMMIT is "main", and a commit is 40 lowercase hex digits`},
		{steward.VariableGitRepository, "nowhere", "STEWARD_GIT_REPOSITORY names no directory that can be read"},
		{steward.VariableGitRepository, "a file", "STEWARD_GIT_REPOSITORY names a file, and it must name a directory"},
		{steward.VariableCacheDirectory, "", "STEWARD_CACHE_DIRECTORY is set but empty, and names no directory"},
		{integrateJobCacheVariable, "", "COHERE_INTEGRATE_CACHE is set, and verify keeps no Go cache of its own"},
		{integrateJobCacheVariable, directory,
			"COHERE_INTEGRATE_CACHE is set, and verify keeps no Go cache of its own"},
		{steward.VariableTask, "", "STEWARD_TASK is set but empty, and names no task"},
		{steward.VariablePreviousBaseline, "not base64", "STEWARD_PREVIOUS_BASELINE isn't base64"},
		{steward.VariablePreviousBaseline, "eyJh",
			"STEWARD_PREVIOUS_BASELINE is base64, but what it holds isn't one JSON value"},
		{steward.VariableReplay, "Sometimes", `STEWARD_REPLAY is "Sometimes", and a replay is Kept or None`},
	} {
		if _, rowError := readStewardInputs(map[string]string{row.name: row.value}, directory); rowError == nil ||
			!strings.Contains(rowError.Error(), row.refusal) {
			test.Errorf("%s=%q read with %v, want a refusal saying %q", row.name, row.value, rowError, row.refusal)
		}
	}
}

// verify's options are read from the run reason: an Integrate's change is the merge it judges, a Preview's the test
// merge, and a Warm and a Local run judge the commit they run at, a Warm's base kept to be held to it. STEWARD_TASK is
// --task, each alone or both when equal, and both refused when they differ, naming both. An Integrated and a
// ReleaseCandidate run, a STEWARD_REPLAY of None, a change on a run that judges none, and an Integrate or a Preview
// with none are refused in words. An Integrate needs its task, and --message is an Integrate's alone.
func TestVerifysOptionsReadTheRunnersVariables(test *testing.T) {
	test.Parallel()
	change, base := strings.Repeat("a", 40), strings.Repeat("b", 40)
	integrate, preview, warm := report.RunReasonIntegrate, report.RunReasonPreview, report.RunReasonWarm
	local := report.RunReasonLocal
	none, kept := steward.ReplayNone, steward.ReplayKept
	task, otherTask, hashTask := fixtureTask, "other", "#"+fixtureTask
	for _, row := range []struct {
		name      string
		arguments string
		inputs    stewardInputs
		options   integrateJobOptions
		refusal   string
	}{
		{
			name: "an Integrate",
			inputs: stewardInputs{runReason: integrate, change: &change, base: &base,
				task: &hashTask},
			options: integrateJobOptions{RunReason: integrate, Merge: change, Base: base, Task: task},
		},
		{name: "an Integrate beside --task and a message", arguments: "--task " + task + " --message landed",
			inputs: stewardInputs{runReason: integrate, change: &change, base: &base, task: &task, replay: &kept},
			options: integrateJobOptions{RunReason: integrate, Merge: change, Base: base, Task: task,
				Message: "landed"}},
		{name: "a Preview", inputs: stewardInputs{runReason: preview, change: &change, base: &base, task: &task},
			options: integrateJobOptions{RunReason: preview, Proof: change, Base: base, Task: task}},
		{name: "an Integrate with no base", inputs: stewardInputs{runReason: integrate, change: &change, task: &task},
			refusal: "STEWARD_RUN_REASON is Integrate, and STEWARD_BASE_COMMIT names no base to judge the change against"},
		{name: "a Preview with no base", inputs: stewardInputs{runReason: preview, change: &change, task: &task},
			refusal: "STEWARD_RUN_REASON is Preview, and STEWARD_BASE_COMMIT names no base to judge the change against"},
		{name: "a Warm", inputs: stewardInputs{runReason: warm, base: &base, task: &task},
			options: integrateJobOptions{RunReason: warm, Fill: true, Base: base, Task: task}},
		{name: "a Local run", inputs: stewardInputs{runReason: local},
			options: integrateJobOptions{RunReason: local, Fill: true}},
		{name: "a task other than --task", arguments: "--task " + task,
			inputs:  stewardInputs{runReason: integrate, change: &change, base: &base, task: &otherTask},
			refusal: `STEWARD_TASK is "other" and --task is "` + task + `"`},
		{name: "an Integrated run", inputs: stewardInputs{runReason: report.RunReasonIntegrated},
			refusal: "STEWARD_RUN_REASON is Integrated, and verify judges Loom's merge"},
		{name: "a ReleaseCandidate", inputs: stewardInputs{runReason: report.RunReasonReleaseCandidate},
			refusal: "STEWARD_RUN_REASON is ReleaseCandidate, and verify judges Loom's merge"},
		{name: "an Integrate with no change", inputs: stewardInputs{runReason: integrate, task: &task},
			refusal: "STEWARD_RUN_REASON is Integrate, and STEWARD_CHANGE_COMMIT names no change to judge"},
		{name: "a Preview with no change", inputs: stewardInputs{runReason: preview, task: &task},
			refusal: "STEWARD_RUN_REASON is Preview, and STEWARD_CHANGE_COMMIT names no change to judge"},
		{name: "a change on a Warm", inputs: stewardInputs{runReason: warm, change: &change},
			refusal: "STEWARD_RUN_REASON is Warm, a run that judges the commit it runs at, and " +
				"STEWARD_CHANGE_COMMIT names a change beside it"},
		{name: "a change on a Local run", inputs: stewardInputs{runReason: local, change: &change},
			refusal: "STEWARD_RUN_REASON is Local, a run that judges the commit it runs at"},
		{name: "a replay of None", inputs: stewardInputs{runReason: integrate, change: &change, replay: &none},
			refusal: "STEWARD_REPLAY is None, a run that reads nothing kept"},
		{name: "an Integrate with no task", inputs: stewardInputs{runReason: integrate, change: &change, base: &base},
			refusal: "STEWARD_RUN_REASON is Integrate, and verify needs the task it finishes"},
		{name: "a message on a Preview", arguments: "--message proved",
			inputs: stewardInputs{runReason: preview, change: &change, base: &base, task: &task},
			refusal: "verify takes --message for an Integrate alone, what it integrates, and STEWARD_RUN_REASON is " +
				"Preview"},
		{name: "a retired flag", arguments: "--merge " + change, inputs: stewardInputs{runReason: integrate},
			refusal: `"--merge" is none of them: what it judges, the runner says in STEWARD_RUN_REASON`},
	} {
		options, parseError := parseIntegrateJobOptions(strings.Fields(row.arguments), row.inputs)
		switch {
		case row.refusal == "" && (parseError != nil || options != row.options):
			test.Errorf("%s: the options read %+v, %v, want %+v", row.name, options, parseError, row.options)
		case row.refusal != "" && (parseError == nil || !strings.Contains(parseError.Error(), row.refusal)):
			test.Errorf("%s: the options read with %v, want a refusal saying %q", row.name, parseError, row.refusal)
		}
	}
}

// withoutHistoryVariable is the fixture's environment with no integrateJobHistoryVariable, so the runner's
// STEWARD_GIT_REPOSITORY alone names the job's history.
func (fixture *integrateJobFixture) withoutHistoryVariable() {
	fixture.environment = slices.DeleteFunc(slices.Clone(fixture.environment), func(variable string) bool {
		return strings.HasPrefix(variable, integrateJobHistoryVariable+"=")
	})
}

// stewardBaselineOf is the record baselineSetting hands in performanceBaselineVariable, as STEWARD_PREVIOUS_BASELINE's
// value.
func stewardBaselineOf(test *testing.T, record performanceFile) string {
	test.Helper()
	return strings.TrimPrefix(baselineSetting(test, record), performanceBaselineVariable+"=")
}

// An integrate job reads the runner's variables alone, with none of Loom's older names beside them, and each beside its
// older name when the two are equal: the history from STEWARD_GIT_REPOSITORY beside LOOM_JOB_HISTORY, and its baseline
// from STEWARD_PREVIOUS_BASELINE beside COHERE_PERFORMANCE_BASELINE. It integrates the merge, its record read against
// the baseline, and its landing naming the task, which it reads from STEWARD_TASK. The library runs its own FirstParent
// before verify's preflight, holding the merge's first parent to STEWARD_BASE_COMMIT, and every step passes.
func TestAnIntegrateJobReadsTheRunnersVariablesBesideLoomsOlderNames(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name  string
		alone bool
	}{
		{name: "the runner's alone", alone: true},
		{name: "both and equal"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
			merge := fixture.merged()
			baseline := previousPerformance(test, performancePreviousCommit, performanceBox,
				performanceSpreadOf(9850, 9600, 10000), performanceSpreadOf(39000, 38000, 40000))
			environment := append(fixture.judging(report.RunReasonIntegrate, merge),
				steward.VariableTask+"=#"+fixtureTask,
				steward.VariablePreviousBaseline+"="+stewardBaselineOf(test, baseline))
			if row.alone {
				fixture.withoutHistoryVariable()
			} else {
				// Written another way, with a trailing slash, the history is still the one the older name names.
				environment = append(environment,
					steward.VariableGitRepository+"="+fixture.historyRepository()+"/", baselineSetting(test, baseline))
			}
			ran := fixture.runJob([]string{"--message", "a module measured and gated"}, environment...)
			if ran.exit != 0 || ran.integrated == "" {
				test.Fatalf("the integrate job exited %d, its last line %q:\n%s", ran.exit, ran.lastLine, ran.errors)
			}
			said := readLanding(test, ran.output)
			fixture.checkMergesOwnTree(merge, said)
			if said.record == nil || said.record.Against != performancePreviousCommit {
				test.Errorf("the record wasn't read against the baseline's %s:\n%s", performancePreviousCommit,
					said.written)
			}
			if !strings.HasPrefix(said.message, "Land #"+fixtureTask+": ") {
				test.Errorf("the landing's message doesn't name the task #%s:\n%s", fixtureTask, said.message)
			}
			outcome, ends := fixture.stepEnds(ran)
			steps := integrationSteps
			if outcome != report.OutcomePassed || !slices.Equal(stepNames(ends), steps) {
				test.Fatalf("the report reads %s with the steps %q, want Passed with %q", outcome, stepNames(ends),
					steps)
			}
			for _, ended := range ends {
				if ended.Outcome != report.StepPassed {
					test.Errorf("the report's %s step ended %s, want Passed", ended.Name, ended.Outcome)
				}
			}
		})
	}
}

// An integrate job handed one fact under both its names, the runner's and an older one, saying different things,
// refuses (exit 2) before anything is copied, naming both, rather than judge what one of them never said: the task,
// beside --task, the history, beside LOOM_JOB_HISTORY, and the baseline, beside COHERE_PERFORMANCE_BASELINE.
func TestAnIntegrateJobRefusesTwoNamesThatDiffer(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name string
		// environment is handed the fixture and says the job's environment beside its arguments.
		environment func(fixture *integrateJobFixture) []string
		refusal     string
	}{
		{name: "task", environment: func(fixture *integrateJobFixture) []string {
			return []string{steward.VariableTask + "=another"}
		}, refusal: `STEWARD_TASK is "another" and --task is "` + fixtureTask + `"`},
		{name: "history", environment: func(fixture *integrateJobFixture) []string {
			return []string{steward.VariableGitRepository + "=" + fixture.test.TempDir()}
		}, refusal: "and " + integrateJobHistoryVariable + "'s cohere.git is "},
		{name: "baseline", environment: func(fixture *integrateJobFixture) []string {
			return []string{steward.VariablePreviousBaseline + "=", baselineSetting(fixture.test,
				previousPerformance(fixture.test, performancePreviousCommit, performanceBox,
					performanceSpreadOf(9850, 9600, 10000), performanceSpreadOf(39000, 38000, 40000)))}
		}, refusal: `STEWARD_PREVIOUS_BASELINE is "" and ` + performanceBaselineVariable + ` is "`},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			ran := fixture.integrateJob(fixture.merged(), row.environment(fixture)...)
			if ran.exit != 2 || ran.integrated != "" {
				test.Fatalf("the integrate job exited %d, its last line %q, want 2 and no landing:\n%s", ran.exit,
					ran.lastLine, ran.errors)
			}
			if !strings.Contains(ran.errors, "steward: ") || !strings.Contains(ran.errors, row.refusal) ||
				!strings.Contains(ran.errors, "they name one fact and say different things") {
				test.Errorf("the integrate job doesn't refuse saying %q:\n%s", row.refusal, ran.errors)
			}
			fixture.checkNothingCopied(ran)
		})
	}
}

// checkNothingCopied holds ran, a job that refused its inputs, to having run no step and made no scratch.
func (fixture *integrateJobFixture) checkNothingCopied(ran integrateJobRan) {
	fixture.test.Helper()
	if strings.Contains(ran.errors, integrateJobAccount+"start ") {
		fixture.test.Errorf("a step ran in a job that refused its inputs:\n%s", ran.errors)
	}
	if _, statError := os.Stat(filepath.Join(fixture.home, integrateJobScratch)); !errors.Is(statError,
		os.ErrNotExist) {
		fixture.test.Errorf("the integrate job made its scratch though it refused its inputs (%v)", statError)
	}
}

// checkRefusedBeforeAnythingIsCopied holds ran, a job, to refusing its inputs (exit 2) in words saying refusal, before
// any step ran or its scratch was made.
func (fixture *integrateJobFixture) checkRefusedBeforeAnythingIsCopied(ran integrateJobRan, refusal string) {
	fixture.test.Helper()
	if ran.exit != 2 || ran.integrated != "" {
		fixture.test.Fatalf("the integrate job exited %d, its last line %q, want 2 and no landing:\n%s", ran.exit,
			ran.lastLine, ran.errors)
	}
	if !strings.Contains(ran.errors, "steward: "+refusal) {
		fixture.test.Errorf("the integrate job doesn't refuse saying %q:\n%s", refusal, ran.errors)
	}
	fixture.checkNothingCopied(ran)
}

// An integrate job keeps no Go cache of its own: handed COHERE_INTEGRATE_CACHE, set at all, even empty, and even beside
// the runner's shared Go cache, it refuses (exit 2) before anything is copied, in words naming the shared cache its
// tests run on in its place.
func TestAnIntegrateJobRefusesACacheOfItsOwn(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name string
		// named is what COHERE_INTEGRATE_CACHE holds, given a folder; and shared whether the runner's shared Go cache
		// is beside it.
		named  func(folder string) string
		shared bool
	}{
		{name: "a folder", named: func(folder string) string { return folder }},
		{name: "empty", named: func(string) string { return "" }},
		{name: "beside the runner's shared cache", named: func(folder string) string { return folder }, shared: true},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			environment := []string{integrateJobCacheVariable + "=" + row.named(test.TempDir())}
			if row.shared {
				environment = append(environment, keptSettings(test.TempDir())...)
			}
			ran := fixture.integrateJob(fixture.merged(), environment...)
			fixture.checkRefusedBeforeAnythingIsCopied(ran, "COHERE_INTEGRATE_CACHE is set, and verify keeps no Go "+
				"cache of its own: its tests run on the runner's shared Go cache, GOCACHE with LOOM_CACHE_GO_SHARED "+
				"naming the same folder, and what it keeps between jobs is kept in LOOM_CACHE_STEWARD_SHARED")
		})
	}
}

// STEWARD_CACHE_DIRECTORY names the runner's shared Go cache (system_cohere's ruling (1) on #zw1p37e): one that is the
// folder the runner's verdict-cache program serves, `--owned` in `GOCACHEPROG`, which the tests read, is taken, and the
// tests run on that folder. One naming another folder is refused (exit 2) naming both, and so is one handed where no
// such program serves a folder, naming what `GOCACHEPROG` holds, each before anything is copied.
func TestStewardCacheIsHeldToTheFolderTheVerdictProgramServes(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name string
		// named is STEWARD_CACHE_DIRECTORY given the shared folder and another, and program whether the verdict-cache
		// program serves the shared folder.
		named   func(shared string, other string) string
		program bool
		refusal func(shared string, other string) string
	}{
		{name: "the folder the program serves", named: func(shared string, _ string) string { return shared },
			program: true},
		{name: "written another way", named: func(shared string, _ string) string { return shared + "/" },
			program: true},
		{name: "another folder", named: func(_ string, other string) string { return other }, program: true,
			refusal: func(shared string, other string) string {
				return "STEWARD_CACHE_DIRECTORY is " +
					other +
					", and the runner's verdict-cache program serves " +
					shared +
					": the tests read the folder the program serves, so verify refuses a " +
					"STEWARD_CACHE_DIRECTORY that names another"
			}},
		{name: "no program", named: func(shared string, _ string) string { return shared },
			refusal: func(shared string, _ string) string {
				return "STEWARD_CACHE_DIRECTORY is " +
					shared +
					`, and no verdict-cache program of the runner's serves a Go ` +
					`cache here (GOCACHEPROG is ""), so verify can't hold it to the folder its tests read, and ` +
					"refuses it"
			}},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
			shared, other := test.TempDir(), test.TempDir()
			environment := append(own_go_cache.Environment(nil, shared), runnerSharedCacheVariable+"="+shared,
				steward.VariableCacheDirectory+"="+row.named(shared, other))
			if row.program {
				environment = append(environment, "GOCACHEPROG=/usr/local/sbin/loom-job-runner verdict-cache - "+
					"--owned "+shared+" /notes")
			}
			ran := fixture.integrateJob(fixture.merged(), environment...)
			if row.refusal != nil {
				fixture.checkRefusedBeforeAnythingIsCopied(ran, row.refusal(shared, other))
				return
			}
			if ran.exit != 0 || ran.integrated == "" {
				test.Fatalf("the integrate job exited %d, its last line %q:\n%s", ran.exit, ran.lastLine, ran.errors)
			}
			if want := integrateJobAccount + "build cache the runner's shared Go cache, " + shared + ", read and " +
				"written in place by every integrate job\n"; !strings.Contains(ran.errors, want) {
				test.Errorf("the account doesn't say %q:\n%s", want, ran.errors)
			}
		})
	}
}
