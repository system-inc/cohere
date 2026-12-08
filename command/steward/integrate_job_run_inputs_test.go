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

// The tests of verify reading the runner's STEWARD_ variables beside its own older names (integrate_job_run_inputs.go,
// #qfykcda): each read alone, both read as one value when equal, both refused when they differ, and none read as none.

// Each of the runner's variables verify reads is read by the contract's grammar, a relative directory from the
// working directory, and one that isn't set is nil, never empty. One set but unreadable is refused, naming it.
func TestTheRunnersVariablesAreReadByTheirGrammar(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	if makeError := os.MkdirAll(filepath.Join(directory, "history", "cohere.git"), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	writeFixtureFile(test, filepath.Join(directory, "a file"), "not a directory\n")
	commit := strings.Repeat("a", 40)
	inputs, readError := readStewardInputs(map[string]string{
		steward.VariableEvent: "Land", steward.VariableCandidate: commit,
		steward.VariableHistory: "history/cohere.git", steward.VariableTask: "#" + fixtureTask,
		steward.VariableBaseline: "e30=", steward.VariableCache: directory, steward.VariableReplay: "Kept",
	}, directory)
	if readError != nil {
		test.Fatal(readError)
	}
	for name, read := range map[string][2]string{
		steward.VariableEvent:     {string(*inputs.event), "Land"},
		steward.VariableCandidate: {*inputs.candidate, commit},
		steward.VariableHistory:   {*inputs.history, filepath.Join(directory, "history", "cohere.git")},
		steward.VariableTask:      {*inputs.task, "#" + fixtureTask},
		steward.VariableBaseline:  {*inputs.baseline, "e30="},
		steward.VariableCache:     {*inputs.cache, directory},
		steward.VariableReplay:    {string(*inputs.replay), "Kept"},
	} {
		if read[0] != read[1] {
			test.Errorf("%s read %q, want %q", name, read[0], read[1])
		}
	}
	none, noneError := readStewardInputs(map[string]string{}, directory)
	if noneError != nil || none != (stewardInputs{}) {
		test.Errorf("no variable set read %+v, %v, want every one nil", none, noneError)
	}
	empty, emptyError := readStewardInputs(map[string]string{steward.VariableBaseline: ""}, directory)
	if emptyError != nil || empty.baseline == nil || *empty.baseline != "" {
		test.Errorf("an empty %s read %v, %v, want set and empty, which says there is none", steward.VariableBaseline,
			empty.baseline, emptyError)
	}
	for _, row := range []struct {
		name, value, refusal string
	}{
		{steward.VariableEvent, "Someday",
			`STEWARD_EVENT is "Someday", and an event is Land, Proof, Fill, Push or Ask`},
		{steward.VariableCandidate, "abc", `STEWARD_CANDIDATE is "abc", and a commit is 40 lowercase hex digits`},
		{steward.VariableCandidate, strings.Repeat("A", 40), "and a commit is 40 lowercase hex digits"},
		{steward.VariableHistory, "nowhere", "STEWARD_HISTORY names no directory that can be read"},
		{steward.VariableHistory, "a file", "STEWARD_HISTORY names a file, and it must name a directory"},
		{steward.VariableCache, "", "STEWARD_CACHE is set but empty, and names no directory"},
		{integrateJobCacheVariable, "", "COHERE_INTEGRATE_CACHE is set, and verify keeps no Go cache of its own"},
		{integrateJobCacheVariable, directory,
			"COHERE_INTEGRATE_CACHE is set, and verify keeps no Go cache of its own"},
		{steward.VariableTask, "", "STEWARD_TASK is set but empty, and names no task"},
		{steward.VariableBaseline, "not base64", "STEWARD_BASELINE isn't base64"},
		{steward.VariableBaseline, "eyJh", "STEWARD_BASELINE is base64, but what it holds isn't one JSON value"},
		{steward.VariableReplay, "Sometimes", `STEWARD_REPLAY is "Sometimes", and a replay is Kept or None`},
	} {
		if _, rowError := readStewardInputs(map[string]string{row.name: row.value}, directory); rowError == nil ||
			!strings.Contains(rowError.Error(), row.refusal) {
			test.Errorf("%s=%q read with %v, want a refusal saying %q", row.name, row.value, rowError, row.refusal)
		}
	}
}

// verify's options read the runner's variables as their older names: `STEWARD_EVENT=Land` with STEWARD_CANDIDATE is
// --merge, a Fill is --fill, and STEWARD_TASK is --task, each alone or both when equal, and both refused when they
// differ, naming both. The run's event is read once with them: a Land, a Fill, or a proof's Land or Ask, an Ask when
// STEWARD_EVENT names none. A Proof is --proof, its candidate the test merge. A Push, a STEWARD_REPLAY of None and a
// candidate where none is judged are refused in words, and none set reads the command line alone, as it did.
func TestVerifysOptionsReadTheRunnersVariables(test *testing.T) {
	test.Parallel()
	merge, other := strings.Repeat("a", 40), strings.Repeat("b", 40)
	land, fill, push, ask := report.RunEventLand, report.RunEventFill, report.RunEventPush, report.RunEventAsk
	proof := report.RunEventProof
	none, kept := steward.ReplayNone, steward.ReplayKept
	task, otherTask, hashTask := fixtureTask, "other", "#"+fixtureTask
	for _, row := range []struct {
		name      string
		arguments string
		inputs    stewardInputs
		options   integrateJobOptions
		refusal   string
	}{
		{name: "none set", arguments: "--merge " + merge + " --task " + task,
			options: integrateJobOptions{Event: land, Merge: merge, Task: task}},
		{name: "a Land alone", inputs: stewardInputs{event: &land, candidate: &merge, task: &hashTask},
			options: integrateJobOptions{Event: land, Merge: merge, Task: task}},
		{name: "a Fill alone", inputs: stewardInputs{event: &fill, task: &task},
			options: integrateJobOptions{Event: fill, Fill: true, Task: task}},
		{name: "a Land beside its flags", arguments: "--merge " + merge + " --task " + task,
			inputs:  stewardInputs{event: &land, candidate: &merge, task: &task, replay: &kept},
			options: integrateJobOptions{Event: land, Merge: merge, Task: task}},
		{name: "a Fill beside --fill", arguments: "--fill --task " + task, inputs: stewardInputs{event: &fill},
			options: integrateJobOptions{Event: fill, Fill: true, Task: task}},
		{name: "a proof on no event", arguments: "--proof " + merge + " --task " + task,
			options: integrateJobOptions{Event: ask, Proof: merge, Task: task}},
		{name: "a proof on a Land", arguments: "--proof " + merge + " --task " + task,
			inputs:  stewardInputs{event: &land, candidate: &merge},
			options: integrateJobOptions{Event: land, Proof: merge, Task: task}},
		{name: "a proof on an Ask", arguments: "--proof " + merge + " --task " + task,
			inputs: stewardInputs{event: &ask}, options: integrateJobOptions{Event: ask, Proof: merge, Task: task}},
		{name: "a candidate other than --merge", arguments: "--merge " + merge + " --task " + task,
			inputs: stewardInputs{event: &land, candidate: &other},
			refusal: `STEWARD_CANDIDATE is "` + other + `" and --merge is "` + merge + `": they name one fact and ` +
				"say different things, so verify refuses rather than pick one"},
		{name: "a candidate other than --proof", arguments: "--proof " + merge + " --task " + task,
			inputs: stewardInputs{candidate: &other}, refusal: `STEWARD_CANDIDATE is "` + other + `" and --proof is "`},
		{name: "a task other than --task", arguments: "--merge " + merge + " --task " + task,
			inputs: stewardInputs{task: &otherTask}, refusal: `STEWARD_TASK is "other" and --task is "` + task + `"`},
		{name: "a Fill beside --merge", arguments: "--merge " + merge + " --task " + task,
			inputs:  stewardInputs{event: &fill},
			refusal: "STEWARD_EVENT is Fill and --merge is a Land: they name one fact and say different things"},
		{name: "a Land beside --fill", arguments: "--fill --task " + task, inputs: stewardInputs{event: &land},
			refusal: "STEWARD_EVENT is Land and --fill is a Fill"},
		{name: "an Ask beside --merge", arguments: "--merge " + merge + " --task " + task,
			inputs: stewardInputs{event: &ask}, refusal: "STEWARD_EVENT is Ask and --merge is a Land"},
		{name: "a Push", inputs: stewardInputs{event: &push, candidate: &merge, task: &task},
			refusal: "STEWARD_EVENT is Push, a run after a change landed"},
		{name: "a Proof", inputs: stewardInputs{event: &proof, candidate: &merge, task: &task},
			options: integrateJobOptions{Event: proof, Proof: merge, Task: task}},
		{name: "a Proof beside --proof", arguments: "--proof " + merge + " --task " + task,
			inputs: stewardInputs{event: &proof}, options: integrateJobOptions{Event: proof, Proof: merge, Task: task}},
		{name: "a Proof whose candidate isn't --proof's", arguments: "--proof " + merge + " --task " + task,
			inputs: stewardInputs{event: &proof, candidate: &other}, refusal: `STEWARD_CANDIDATE is "` + other +
				`" and --proof is "`},
		{name: "a Proof beside --merge", arguments: "--merge " + merge + " --task " + task,
			inputs: stewardInputs{event: &proof}, refusal: "STEWARD_EVENT is Proof and --merge is a Land"},
		{name: "a Proof with no candidate", inputs: stewardInputs{event: &proof, task: &task},
			refusal: "verify --proof, or STEWARD_EVENT=Proof, needs the test merge's whole sha"},
		{name: "a proof on a Fill", arguments: "--proof " + merge + " --task " + task,
			inputs:  stewardInputs{event: &fill},
			refusal: "STEWARD_EVENT is Fill, and --proof judges GitHub's test merge"},
		{name: "a replay of None", arguments: "--merge " + merge + " --task " + task,
			inputs: stewardInputs{replay: &none}, refusal: "STEWARD_REPLAY is None, a run that reads nothing kept"},
		{name: "a candidate on a fill", inputs: stewardInputs{event: &fill, candidate: &merge, task: &task},
			options: integrateJobOptions{Event: fill, Fill: true, FillCandidate: merge, Task: task}},
		{name: "a candidate on no Land", inputs: stewardInputs{candidate: &merge, task: &task},
			refusal: "STEWARD_CANDIDATE names the merge to judge on a Land alone, and STEWARD_EVENT is Ask"},
		{name: "a Land with no candidate", inputs: stewardInputs{event: &land, task: &task},
			refusal: "verify needs --merge <the merge's whole sha> and --task <id>, or STEWARD_EVENT=Land with " +
				"STEWARD_CANDIDATE and STEWARD_TASK"},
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
// STEWARD_HISTORY alone names the job's history.
func (fixture *integrateJobFixture) withoutHistoryVariable() {
	fixture.environment = slices.DeleteFunc(slices.Clone(fixture.environment), func(variable string) bool {
		return strings.HasPrefix(variable, integrateJobHistoryVariable+"=")
	})
}

// stewardBaselineOf is the record baselineSetting hands in performanceBaselineVariable, as STEWARD_BASELINE's value.
func stewardBaselineOf(test *testing.T, record performanceFile) string {
	test.Helper()
	return strings.TrimPrefix(baselineSetting(test, record), performanceBaselineVariable+"=")
}

// An integrate job reads the runner's variables as it reads its older names, each alone, with none of the older ones
// beside it, and each beside its older name when the two are equal: the merge and the task from `STEWARD_EVENT=Land`,
// STEWARD_CANDIDATE and STEWARD_TASK, the history from STEWARD_HISTORY and its baseline from STEWARD_BASELINE. It
// integrates the merge, its record read against the baseline, and its landing naming the task. Alone, the runner's
// STEWARD_BASE beside them has the library run its own FirstParent before verify's preflight, which holds the merge's
// first parent to main as the preflight does, and both pass.
func TestAnIntegrateJobReadsTheRunnersVariablesAsItsOlderNames(test *testing.T) {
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
			main := fixture.git(fixture.repository, "rev-parse", "main")
			baseline := previousPerformance(test, performancePreviousCommit, performanceBox,
				performanceSpreadOf(9850, 9600, 10000), performanceSpreadOf(39000, 38000, 40000))
			arguments := []string{"--message", "a module measured and gated"}
			environment := []string{steward.VariableEvent + "=" + string(report.RunEventLand),
				steward.VariableCandidate + "=" + merge, steward.VariableTask + "=#" + fixtureTask,
				steward.VariableBaseline + "=" + stewardBaselineOf(test, baseline)}
			if row.alone {
				fixture.withoutHistoryVariable()
				environment = append(environment, steward.VariableHistory+"="+fixture.historyRepository(),
					steward.VariableBase+"="+main)
			} else {
				arguments = append(arguments, "--merge", merge, "--task", fixtureTask)
				// Written another way, with a trailing slash, the history is still the one the older name names.
				environment = append(environment, steward.VariableHistory+"="+fixture.historyRepository()+"/",
					baselineSetting(test, baseline))
			}
			ran := fixture.runJob(arguments, environment...)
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
			steps := verifySteps
			if row.alone {
				steps = append([]string{steward.FirstParentStepName}, verifySteps...)
			}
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

// An integrate job handed one fact under both its names, the runner's and its own older one, saying different things,
// refuses (exit 2) before anything is copied, naming both, rather than judge what one of them never said: the merge,
// the event, the task, the history and the baseline.
func TestAnIntegrateJobRefusesTwoNamesThatDiffer(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name string
		// environment is handed the fixture and says the job's environment beside its arguments.
		environment func(fixture *integrateJobFixture) []string
		refusal     string
	}{
		{name: "merge", environment: func(fixture *integrateJobFixture) []string {
			return []string{steward.VariableEvent + "=Land", steward.VariableCandidate + "=" + strings.Repeat("b", 40)}
		}, refusal: `STEWARD_CANDIDATE is "` + strings.Repeat("b", 40) + `" and --merge is "`},
		{name: "event", environment: func(fixture *integrateJobFixture) []string {
			return []string{steward.VariableEvent + "=" + string(report.RunEventFill)}
		}, refusal: "STEWARD_EVENT is Fill and --merge is a Land"},
		{name: "task", environment: func(fixture *integrateJobFixture) []string {
			return []string{steward.VariableTask + "=another"}
		}, refusal: `STEWARD_TASK is "another" and --task is "` + fixtureTask + `"`},
		{name: "history", environment: func(fixture *integrateJobFixture) []string {
			return []string{steward.VariableHistory + "=" + fixture.test.TempDir()}
		}, refusal: "and " + integrateJobHistoryVariable + "'s cohere.git is "},
		{name: "baseline", environment: func(fixture *integrateJobFixture) []string {
			return []string{steward.VariableBaseline + "=", baselineSetting(fixture.test,
				previousPerformance(fixture.test, performancePreviousCommit, performanceBox,
					performanceSpreadOf(9850, 9600, 10000), performanceSpreadOf(39000, 38000, 40000)))}
		}, refusal: `STEWARD_BASELINE is "" and ` + performanceBaselineVariable + ` is "`},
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

// STEWARD_CACHE names the runner's shared Go cache (system_cohere's ruling (1) on #zw1p37e): one that is the folder
// the runner's verdict-cache program serves, `--owned` in `GOCACHEPROG`, which the tests read, is taken, and the tests
// run on that folder. One naming another folder is refused (exit 2) naming both, and so is one handed where no such
// program serves a folder, naming what `GOCACHEPROG` holds, each before anything is copied.
func TestStewardCacheIsHeldToTheFolderTheVerdictProgramServes(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name string
		// named is STEWARD_CACHE given the shared folder and another, and program whether the verdict-cache program
		// serves the shared folder.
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
				return "STEWARD_CACHE is " + other + ", and the runner's verdict-cache program serves " + shared +
					": the tests read the folder the program serves, so verify refuses a STEWARD_CACHE that names " +
					"another"
			}},
		{name: "no program", named: func(shared string, _ string) string { return shared },
			refusal: func(shared string, _ string) string {
				return "STEWARD_CACHE is " + shared + `, and no verdict-cache program of the runner's serves a Go ` +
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
				steward.VariableCache+"="+row.named(shared, other))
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
