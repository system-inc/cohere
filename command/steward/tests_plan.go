package main

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/system-inc/cohere/internal/testing/own_go_cache"
	"github.com/system-inc/cohere/internal/testing/tagged_tests"
	"github.com/system-inc/steward-go/source/gotest"
)

// The Tests step's go tests as one gotest.Plan, for the library's test run (testsOnLibrary): the same packages, -race
// runs, shards, order, timeout, cache and environment the gate's script runs them with, each read from where the
// script reads it, so the two roads run the same go tests.

// testsPlanInputs are what the integrate job's tests hold once they are listed, keyed and forecast, the script's own
// inputs, read the way job.tests hands them to the script.
type testsPlanInputs struct {
	// packages are the listed import paths the module's run tests, the keyed whole tree readers taken out, and races
	// the race tokens left to the -race runs, each `./<directory>` or `./<directory>@<run>` (racePatterns), whose
	// import paths raceImportPaths holds by their directory (gateListing).
	packages        []string
	races           []string
	raceImportPaths map[string]string
	// forecast is the job's forecast of its test parts (testsForecast): beside each other or in series, and what
	// reruns, which runs first.
	forecast testsForecast
	// shardTable is the shard table, a row a line (boxShardTable), and cores the box's cores (macBoxCores).
	shardTable string
	cores      int
	// cache is the tests' Go cache (readTestsGoCache).
	cache testsGoCache
	// handed is the environment the script is handed for the tests, running the steward's own, whose every variable
	// the tests run without unless the script's environment sets it, git the integrate job's git, temporary the
	// tests' temporary directory (testsTemporary), and tree the copied tree the tests run in.
	handed    []string
	running   []string
	git       string
	temporary string
	tree      string
	// goTestRunner is the runner whose go-test verb the tests run through, and goTestEnd its end's descriptor as
	// goTestFileVariable names it in steward's process, both empty with no verb.
	goTestRunner string
	goTestEnd    string
	// dueReaders are the whole tree readers whose runs are due (wholeTreeStage.plan), in its order, and readers the
	// stage that found them due, which wrote the wrappers their plain and -race tests run through
	// (wholeTreeWrapperPath) as its runners say (wholeTreeRunner).
	dueReaders []dueWholeTreeReader
	readers    *wholeTreeStage
	// gatesOpened is the gate the script's module run opens for each gated reader whose package that run holds, by the
	// package's import path (testsGatesListed).
	gatesOpened map[string]string
}

// testsPlan is inputs as one plan:
//
//   - Packages: the listed import paths, the keyed readers taken out, in the listing's order, and each package whose
//     gate the module's run opens taken out for a job of its own.
//   - Races: each race token, its directory turned into the import path the listing read for it.
//   - Shards: each row of the shard table, through gotest.ParseShardRow, the grammar the script reads.
//   - Cores: the box's cores, which a row asking for 0 shards and the shards in series share, or under a core budget
//     the budget's, which the script's rows asking for 0 shards are dealt by.
//   - ShardGoMaxProcs: none, so the library shares the cores as the script's shards do, or under a core budget
//     boxCoreBudgetThreads, as the script's shards run there.
//   - First: the forecast's reruns, and the packages of its -race reruns.
//   - Beside: the forecast's way, and never under a core budget, which the script runs in series.
//   - Timeout: sharedBoxTestTimeout.
//   - CountOnce: a Go cache of the job's own, as sharedBoxCacheBlock gives -count=1.
//   - Flags: -work, as the script's integrate job keeps each go test's work directory, and none under the verb.
//   - Variables and Unset: the script's environment line for line (testsPlanEnvironment).
//   - Jobs: the gated packages and the due whole tree readers, each as the script runs them (testsPlanJobs), and under
//     the verb each Uncarried, on the account's own go, the readers' with -work.
//   - TestCommand: the runner's go-test verb when the job hands one, with what it can't carry (goTestVerbUncarried).
func testsPlan(inputs testsPlanInputs) (gotest.Plan, error) {
	timeout, timeoutError := time.ParseDuration(sharedBoxTestTimeout)
	if timeoutError != nil {
		return gotest.Plan{}, fmt.Errorf("the tests' timeout %q reads as no duration: %w", sharedBoxTestTimeout,
			timeoutError)
	}
	races := []gotest.RaceToken{}
	for _, token := range inputs.races {
		race, raceError := raceTokenOf(token, inputs.raceImportPaths)
		if raceError != nil {
			return gotest.Plan{}, raceError
		}
		races = append(races, race)
	}
	shards, shardsError := shardRows(inputs.shardTable)
	if shardsError != nil {
		return gotest.Plan{}, shardsError
	}
	first := slices.Clone(inputs.forecast.reruns)
	for _, token := range inputs.forecast.raceReruns {
		race, raceError := raceTokenOf(token, inputs.raceImportPaths)
		if raceError != nil {
			return gotest.Plan{}, raceError
		}
		if !slices.Contains(first, race.Package) {
			first = append(first, race.Package)
		}
	}
	variables, unset, budget, environmentError := testsPlanEnvironment(inputs)
	if environmentError != nil {
		return gotest.Plan{}, environmentError
	}
	packages, jobs, jobsError := testsPlanJobs(inputs, variables["GOFLAGS"])
	if jobsError != nil {
		return gotest.Plan{}, jobsError
	}
	plan := gotest.Plan{
		Packages:  packages,
		Races:     races,
		Shards:    shards,
		Cores:     inputs.cores,
		First:     first,
		Jobs:      jobs,
		Beside:    inputs.forecast.beside,
		Timeout:   timeout,
		CountOnce: inputs.cache.own,
		Flags:     []string{"-work"},
		Variables: variables,
		Unset:     unset,
	}
	if budget.cores > 0 {
		plan.Cores, plan.ShardGoMaxProcs, plan.Beside = budget.cores, budget.threads, false
	}
	if inputs.goTestRunner == "" {
		return plan, nil
	}
	uncarried, uncarriedError := goTestVerbUncarriedTests(shards)
	if uncarriedError != nil {
		return gotest.Plan{}, uncarriedError
	}
	// The verb keeps no work directory, as the script's verb drops -work, and the library refuses a flag it can't
	// carry. Every job runs on the account's own go, as the script runs the readers' jobs beside the verb with their
	// wrapper, and as it would run a gated package with its gate, which its environment alone carries: a reader's job
	// keeps -work, as the script's whole-tree jobs keep it under the verb, since its test log is its proof.
	plan.Flags = nil
	for index := range plan.Jobs {
		plan.Jobs[index].Uncarried = true
		if step, _, _ := strings.Cut(plan.Jobs[index].Name, " "); step == wholeTreeJobStep ||
			step == wholeTreeRaceJobStep {
			plan.Jobs[index].Flags = append([]string{"-work"}, plan.Jobs[index].Flags...)
		}
	}
	plan.TestCommand = &gotest.TestCommand{Program: inputs.goTestRunner, Descriptor: inputs.goTestEnd,
		Uncarried: uncarried}
	return plan, nil
}

// testsPlanJobs are inputs' packages less each whose gate the module's run opens, and the plan's test jobs, after the
// rest in this order, so the gated packages, which the script runs with the module, come before the readers:
//
//   - A job of each package whose gate the module's run opens (gatesOpened), named `tests <gate>` and setting that gate
//     to 1 alone, so the gate reaches that package's tests and no other run, not even the package's own -race tokens,
//     which stay among the plan's races and run with every gate unset, as the script runs them. A package with a row of
//     shards runs in its shards, as the script's plain shards run with the gates open. No other package reads a gate:
//     each is read by its own package's tree tests alone, through tree_gate.SkipUnlessOpen.
//   - The due readers' plain runs in one job, named wholeTreeJobStep, `-exec` naming the plain wrapper, as the script's
//     whole-tree job runs them in one go test (wholeTreeTestLine).
//   - Each due reader's -race run in a job of its own, named wholeTreeRaceJobStep, a space and its directory, under
//     -race with its token's run and `-exec` naming the -race wrapper, as the script's whole-tree-race job runs each
//     token in a go test of its own (wholeTreeRaceTestLine), in the order the gate lists them.
//
// The readers' jobs are Unsharded: the script runs a reader whole even where its package has a row of shards, as
// load's and check's do, and a gated reader's wrapper names its gated tests last, which would stand in for each
// shard's own -run. A job's step in the script is its name up to its first space: `tests`, the module's run, whose
// shards the library says apart, and the readers' wholeTreeJobStep and wholeTreeRaceJobStep. Each keyed binary its
// wrapper runs is the one buildWholeTreeReaders built and keyed, and its key holds the script's lines and the wrapper,
// exec prefix and all, as the stage's runner says (wholeTreeStage.wholeTreeRunner): each job runs the wrapper the
// stage wrote by that runner's text, named by the stage itself, so the run and the key can't name two wrappers.
func testsPlanJobs(inputs testsPlanInputs, goFlags string) ([]string, []gotest.TestJob, error) {
	packages := slices.DeleteFunc(slices.Clone(inputs.packages), func(importPath string) bool {
		_, gated := inputs.gatesOpened[importPath]
		return gated
	})
	jobs := []gotest.TestJob{}
	for _, importPath := range slices.Sorted(maps.Keys(inputs.gatesOpened)) {
		if !slices.Contains(inputs.packages, importPath) {
			continue
		}
		gate := inputs.gatesOpened[importPath]
		jobs = append(jobs, gotest.TestJob{Name: "tests " + gate, Packages: []string{importPath},
			Variables: map[string]string{gate: "1"}})
	}
	plain, races := []string{}, []gotest.TestJob{}
	for _, due := range inputs.dueReaders {
		if !due.race {
			plain = append(plain, due.importPath)
			continue
		}
		_, run, _ := strings.Cut(due.token, raceRunSeparator)
		races = append(races, gotest.TestJob{Name: wholeTreeRaceJobStep + " " + due.reader.Directory,
			Packages: []string{due.importPath}, Race: true, Run: run, Flags: []string{"-exec",
				inputs.readers.wholeTreeWrapperPath(true)}, Unsharded: true})
	}
	if len(plain) > 0 {
		jobs = append(jobs, gotest.TestJob{Name: wholeTreeJobStep, Packages: plain,
			Flags: []string{"-exec", inputs.readers.wholeTreeWrapperPath(false)}, Unsharded: true})
	}
	tagged, taggedError := taggedPlanJobs(inputs, goFlags)
	if taggedError != nil {
		return nil, nil, taggedError
	}
	return packages, append(append(tagged, jobs...), races...), nil
}

// taggedPlanJobs are the jobs of each tagged package (tagged_tests.Rows) the run tests: its plain job, named
// tagged_tests.JobStep, when its package is among the run's, and its -race job, named tagged_tests.RaceJobStep, when
// the row has one and its plain race token is among the races, each unsharded and run with the tag
// (taggedVariables) and the run tagged_tests.Run gives that job, as the script's tagged jobs run them. A row
// whose tag selects no test is an error naming it.
func taggedPlanJobs(inputs testsPlanInputs, goFlags string) ([]gotest.TestJob, error) {
	jobs := []gotest.TestJob{}
	for _, row := range tagged_tests.Rows {
		if _, statError := os.Stat(filepath.Join(inputs.tree, filepath.FromSlash(row.Directory))); statError != nil {
			continue
		}
		run, runError := tagged_tests.Run(inputs.tree, row, false)
		if runError != nil {
			return nil, runError
		}
		for _, importPath := range inputs.packages {
			if strings.HasSuffix(importPath, "/"+row.Directory) {
				jobs = append(jobs, gotest.TestJob{Name: tagged_tests.JobStep(row), Packages: []string{importPath},
					Variables: taggedVariables(goFlags, row), Run: run, Unsharded: true})
			}
		}
		if !row.Race {
			continue
		}
		raceRun, raceRunError := tagged_tests.Run(inputs.tree, row, true)
		if raceRunError != nil {
			return nil, raceRunError
		}
		if importPath, raced := inputs.raceImportPaths["./"+row.Directory]; raced &&
			slices.Contains(inputs.races, "./"+row.Directory) {
			jobs = append(jobs, gotest.TestJob{Name: tagged_tests.RaceJobStep(row), Packages: []string{importPath},
				Race: true, Variables: taggedVariables(goFlags, row), Run: raceRun, Unsharded: true})
		}
	}
	return jobs, nil
}

// taggedVariables is the environment a tagged job's go test adds to the plan's own: its `GOFLAGS` with the row's tag
// appended, `-tags=<tag>`. The library refuses a -tags among a job's flags, and its plan-wide Tags would build every
// test with the tag, so the one go test that wants it is handed it through `GOFLAGS`, which go reads for every command
// the test starts.
func taggedVariables(goFlags string, row tagged_tests.Row) map[string]string {
	return map[string]string{"GOFLAGS": strings.TrimSpace(goFlags + " -tags=" + row.Tag)}
}

// raceTokenOf is token, `./<directory>` or `./<directory>@<run>`, as the library's race token: the import path
// importPaths holds for its directory, and its run. A directory the listing read no import path for is an error, as
// listGatePackages refuses it.
func raceTokenOf(token string, importPaths map[string]string) (gotest.RaceToken, error) {
	directory, run, _ := strings.Cut(token, raceRunSeparator)
	importPath, listed := importPaths[directory]
	if !listed {
		return gotest.RaceToken{}, fmt.Errorf("the race token %s names no package the gate lists", token)
	}
	return gotest.RaceToken{Package: importPath, Run: run}, nil
}

// shardRows are table's rows, a row a line, as gotest.ParseShardRow reads each, the grammar sharedBoxShards reads.
func shardRows(table string) ([]gotest.ShardRow, error) {
	rows := []gotest.ShardRow{}
	for line := range strings.SplitSeq(table, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		row, rowError := gotest.ParseShardRow(line)
		if rowError != nil {
			return nil, rowError
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// goTestVerbUncarriedTests is goTestVerbUncarried as the library's go-test command takes it: each whole package, and
// the package whose darwin pin's tests alone the account's own go runs, those tests, read from its row of rows.
func goTestVerbUncarriedTests(rows []gotest.ShardRow) ([]gotest.UncarriedTests, error) {
	uncarried := []gotest.UncarriedTests{}
	for _, entry := range goTestVerbUncarried {
		if !entry.darwinPin {
			uncarried = append(uncarried, gotest.UncarriedTests{Package: entry.importPath})
			continue
		}
		tests := []string{}
		for _, row := range rows {
			for _, pin := range row.Pins {
				if row.Package == entry.importPath && pin.Platform == "darwin" {
					tests = append(tests, pin.Tests...)
				}
			}
		}
		if len(tests) == 0 {
			return nil, fmt.Errorf("the shard table holds no darwin pin of %s, the tests the account's own go runs "+
				"beside the verb", entry.importPath)
		}
		uncarried = append(uncarried, gotest.UncarriedTests{Package: entry.importPath, Platform: "darwin",
			Tests: tests})
	}
	return uncarried, nil
}

// testsPlanEnvironment is the environment the script's tests start in, as the library's Variables and Unset, and the
// core budget the script was handed: handed, the script's own, with the account's Go settings taken out
// (sharedBoxUnsetGoVariables) and `GOTMPDIR`, then the tests' path, toolchain, flags and modules (sharedBoxGate), their
// Go cache (sharedBoxCacheBlock), their temporary directory (macBoxScript) and the tree they run in set over it, and
// under a core budget, which a gate box alone is handed, each test binary's threads and go test's -p in its flags, as
// the budget block sets them (testsCoreBudget); and of it only the variables sharedBoxTestsVariables names and those
// testsKeptVariable names beside them, as sharedBoxRunnerVariablesBlock keeps them. The budget is read from handed, as
// the script reads it, since the tests' environment keeps none. Every variable the steward runs with or the script is
// handed that this leaves unset is Unset, so the tests start with this environment and no other. testsKeptVariable
// set beside runnerKindFolderVariable is an error, as the script refuses it.
func testsPlanEnvironment(inputs testsPlanInputs) (map[string]string, []string, coreBudget, error) {
	environment := map[string]string{}
	for _, setting := range inputs.handed {
		if name, value, found := strings.Cut(setting, "="); found && name != "" {
			environment[name] = value
		}
	}
	_, keptSet := environment[testsKeptVariable]
	if _, kindSet := environment[runnerKindFolderVariable]; keptSet && kindSet {
		return nil, nil, coreBudget{}, fmt.Errorf("%s keeps variables for a test's own fixture, and %s says this "+
			"is a job of Loom's runner, whose tests start with the named variables alone", testsKeptVariable,
			runnerKindFolderVariable)
	}
	budget, budgetError := testsCoreBudget(environment[boxCoreBudgetVariable])
	if budgetError != nil {
		return nil, nil, coreBudget{}, budgetError
	}
	installedModules := environment["GOMODCACHE"]
	taken := append(strings.Fields(sharedBoxUnsetGoVariables), "GOTMPDIR")
	kept := append(strings.Fields(sharedBoxTestsVariables), strings.Fields(environment[testsKeptVariable])...)
	for name := range environment {
		if !slices.Contains(kept, name) || slices.Contains(taken, name) {
			taken = append(taken, name)
			delete(environment, name)
		}
	}
	maps.Copy(environment, map[string]string{
		"PATH":                            integrateJobTestsPath(inputs.git),
		"GOROOT":                          macBoxGoroot,
		"GOTOOLCHAIN":                     "local",
		"GOENV":                           "off",
		"GOFLAGS":                         own_go_cache.TestsGoFlags,
		"GOCACHE":                         inputs.cache.cache,
		own_go_cache.TestsGoCacheVariable: inputs.cache.testsCache,
		"TMPDIR":                          inputs.temporary,
		"PWD":                             inputs.tree,
	})
	if installedModules != "" {
		maps.Copy(environment, map[string]string{"GOMODCACHE": installedModules, "GOPROXY": "off", "GOSUMDB": "off"})
	}
	if inputs.cache.program != "" {
		environment["GOCACHEPROG"] = inputs.cache.program
	}
	if budget.cores > 0 {
		// -p=N as one word, as the budget block writes it, since go splits `GOFLAGS` on spaces.
		environment["GOMAXPROCS"] = boxCoreBudgetThreads
		environment["GOFLAGS"] += " -p=" + strconv.Itoa(budget.packages)
	}
	unset := []string{}
	for _, setting := range inputs.running {
		name, _, _ := strings.Cut(setting, "=")
		taken = append(taken, name)
	}
	for _, name := range taken {
		if _, set := environment[name]; !set && name != "" && !slices.Contains(unset, name) {
			unset = append(unset, name)
		}
	}
	slices.Sort(unset)
	return environment, unset, budget, nil
}
