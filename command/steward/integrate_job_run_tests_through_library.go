package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
	"github.com/system-inc/steward-go/source/gotest"
	"github.com/system-inc/steward-go/source/steward"
)

// The Tests step has a second road, the library's test run (#na5ttma, head 2, the judge's half and inert): with
// testsThroughLibraryVariable set to 1 its go tests run through steward-go's gotest.RunTests, as one plan
// (testsPlan), in place of the gate's script. Unset, the step runs the script as it always has, and nothing sets it,
// so every job runs the script. The script's refusals of the toolchain, node and module cache the road leaves to the
// Build step, which runs the same script in its build mode first (buildScript): every job runs Build, which steward
// never replays, and cohere's verify takes no --step, so Tests never runs after a Build that refused or didn't run.
// After its run the account is the script road's own (testsAccount), read from what the library ran in place of the
// script's output.

// testsThroughLibraryVariable, set to 1, runs the Tests step's go tests through the library (testsOnLibrary). steward
// reads it as a job starts and takes it out of its own environment (takeTestsThroughLibrary), so no test the job
// starts, on either road, reads it and no test's key carries it.
const testsThroughLibraryVariable = "COHERE_TESTS_THROUGH_LIBRARY"

// integrateJobTestsGoVariable names a go the library's test run finds in place of the pinned toolchain's, for a test.
// Unset, it finds the pinned toolchain's own, the go the script runs (sharedBoxPinnedGo).
const integrateJobTestsGoVariable = "COHERE_DEV_INTEGRATE_JOB_TESTS_GO"

// testsThroughLibraryTree is how the library's test run names the tree its tools run in (steward.Context.InTree).
const testsThroughLibraryTree = "the job's copy of the merge"

// takeTestsThroughLibrary reads testsThroughLibraryVariable through lookup and takes it out through unset, whatever
// it holds, and reports whether it asks for the library's road: 1 does, empty doesn't, and anything else is an error
// naming the two it takes.
func takeTestsThroughLibrary(lookup func(string) (string, bool), unset func(string) error) (bool, error) {
	value, set := lookup(testsThroughLibraryVariable)
	if !set {
		return false, nil
	}
	if unsetError := unset(testsThroughLibraryVariable); unsetError != nil {
		return false, fmt.Errorf("taking %s out of the job's environment: %w", testsThroughLibraryVariable, unsetError)
	}
	switch strings.TrimSpace(value) {
	case "":
		return false, nil
	case "1":
		return true, nil
	}
	return false, fmt.Errorf("%s=%q, and it takes 1, for the tests through the library, or nothing, for the "+
		"gate's script", testsThroughLibraryVariable, value)
}

// testsGo is the go the library's test run finds: the pinned toolchain's, at macBoxGoroot, the one the script runs by
// its full path, or the one integrateJobTestsGoVariable names.
func testsGo() string {
	return settingOr(integrateJobTestsGoVariable, filepath.Join(macBoxGoroot, "bin", "go"))
}

// testsToolFind is find with go answered as testsGo, so every go the library runs, the tests' among them, is the one
// the script runs and never the first on the steward's path, and every other tool found as find finds it.
func testsToolFind(find func(string) (string, error)) func(string) (string, error) {
	tests := testsGo()
	return func(name string) (string, error) {
		if name == "go" {
			return tests, nil
		}
		return find(name)
	}
}

// testsOnLibrary is the Tests step's go tests run through the library, called by job.tests once the tests are listed,
// keyed, forecast and the tree held, with what job.tests read: forecast; gatesOpened, the gate the script's module
// run would open of each gated reader whose package it holds (testsGatesListed), each package run by a test job of its
// own with that gate; handed, the environment the script would be handed; releaseTree, which gives the copied tree
// back its modes; and after, what the account after the tests reads beside them, the listing and the due whole tree
// readers among it, each reader run by a test job through its wrapper. A gate the script opens with no reader of it
// listed is left out, since only that reader's tests read it, and go keys a test only on what it reads. It makes the
// tests' temporary directory and their own Go cache as the script makes them, builds the plan (testsPlan), says under
// the runner's go-test verb the tests it runs unrecorded (testsUnrecordedSaid), says the go it runs by its path and
// `go version`, and runs the plan inside the job's copied tree (steward.Context.InTree). Then it moves the go tests'
// work directories into the tests' work folder (testWorkMoved), gives the tree back its modes, and reads what ran
// (libraryTestsRun, libraryVerdict) into the account both roads share (testsAccount), writing the run's units with
// the why that account read.
func (job *integrateJobRun) testsOnLibrary(stepContext *steward.Context, forecast testsForecast,
	gatesOpened map[string]string, handed []string, releaseTree func() error, after testsAfter) (string, int) {
	gated, dueReaders := after.gated, after.dueReaders
	kept := job.steward
	if kept == "" {
		kept = job.scratch
	}
	cache := readTestsGoCache(kept, job.testsTemporary())
	if madeError := job.testsTemporaryMade(cache); madeError != nil {
		fmt.Fprintf(job.errorStream, "steward: %v, so no test ran\n", madeError)
		return "", 1
	}
	plan, planError := testsPlan(testsPlanInputs{
		packages:             gated.listing.packages,
		races:                gated.races,
		raceImportPaths:      gated.listing.raceImportPaths,
		forecast:             forecast,
		shardTable:           boxShardTable,
		cores:                macBoxCores(),
		cache:                cache,
		handed:               handed,
		running:              os.Environ(),
		git:                  job.git,
		temporary:            job.testsTemporary(),
		tree:                 job.tree,
		goTestRunner:         job.goTestRunner,
		goTestEnd:            os.Getenv(goTestFileVariable),
		dueReaders:           dueReaders,
		wholeTreeWrapper:     job.readers.wholeTreeWrapperPath(false),
		wholeTreeRaceWrapper: job.readers.wholeTreeWrapperPath(true),
		gatesOpened:          gatesOpened,
	})
	if planError != nil {
		fmt.Fprintf(job.errorStream, "steward: the tests' plan for the library doesn't read: %v, so no test ran\n",
			planError)
		return "", 1
	}
	if job.goTestRunner != "" {
		if said := testsUnrecordedSaid(gated.listing.packages, plan.Jobs); said != "" {
			job.say("%s", said)
		}
	}
	var ran gotest.TestsRan
	var runError error
	started := time.Now()
	treeError := stepContext.InTree(testsThroughLibraryTree, job.tree, func() error {
		if goError := job.sayTestsGo(stepContext, plan); goError != nil {
			return goError
		}
		ran, runError = gotest.RunTests(stepContext, plan)
		return nil
	})
	wall := time.Since(started)
	if treeError != nil {
		fmt.Fprintf(job.errorStream, "steward: the tests through the library didn't run: %v\n", treeError)
		return "", 1
	}
	job.say("tests through the library: %d passed, %d failed, %d skipped, %d go tests", ran.Passed, ran.Failed,
		ran.Skipped, len(ran.Runs))
	if runError != nil {
		fmt.Fprintf(job.errorStream, "steward: the tests through the library ended: %v\n", runError)
	}
	for _, unmoved := range testWorkMoved(job.testsTemporary(), after.testWork) {
		job.say("work unmoved %s", unmoved)
	}
	after.phases.enter("release")
	if releaseError := releaseTree(); releaseError != nil {
		fmt.Fprintf(job.errorStream, "steward: giving the copied tree back its modes after the tests: %v, so nothing "+
			"integrates\n", releaseError)
		return "", 1
	}
	tests := libraryTestsRun(ran, plan.Beside, wall, plan.Variables)
	job.libraryRun = &tests
	verdict, unavailable := libraryVerdict(ran, tests, runError, integrateJobBox, job.merge,
		len(gated.races)+len(dueRaceTokens(dueReaders)) > 0)
	tested, code := job.testsAccount(tests, verdict, unavailable, after)
	if unitsError := ran.WriteUnits(stepContext, job.rerunReport); unitsError != nil {
		fmt.Fprintf(job.errorStream, "steward: the tests' units weren't written: %v\n", unitsError)
	}
	return tested, code
}

// testsUnrecordedSaid is the account's line, under the runner's go-test verb, of the tests the account's own go runs
// unrecorded on the library's road: goTestVerbUnrecordedSaid of packages, the listing's, and each of jobs, the plan's,
// run Uncarried, by its name and packages, since the verb carries none of their flags or variables.
func testsUnrecordedSaid(packages []string, jobs []gotest.TestJob) string {
	said := []string{}
	packagesSaid := strings.TrimPrefix(goTestVerbUnrecordedSaid(packages), goTestVerbUnrecordedOpening)
	if packagesSaid != "" {
		said = append(said, packagesSaid)
	}
	for _, job := range jobs {
		if job.Uncarried {
			said = append(said, "the "+job.Name+" job, "+strings.Join(job.Packages, ", ")+", since the verb carries "+
				"none of its flags or variables")
		}
	}
	if len(said) == 0 {
		return ""
	}
	return goTestVerbUnrecordedOpening + strings.Join(said, "; ")
}

// testWorkMoved moves each work directory the go tests made under temporary, their temporary directory, into
// testWork, as the script moves them once its tests end, for the account to read each one's test logs
// (gotest.TestReads), and returns each it couldn't move, with why. The temporary directory was made empty before the
// tests (testsTemporaryMade), so every work directory in it is theirs.
func testWorkMoved(temporary string, testWork string) []string {
	works, globError := filepath.Glob(filepath.Join(temporary, "go-build*"))
	if globError != nil {
		return []string{fmt.Sprintf("%s: %v", temporary, globError)}
	}
	unmoved := []string{}
	for _, work := range works {
		if renameError := os.Rename(work, filepath.Join(testWork, filepath.Base(work))); renameError != nil {
			unmoved = append(unmoved, fmt.Sprintf("%s: %v", work, renameError))
		}
	}
	return unmoved
}

// sayTestsGo says the go the library's test run runs, by its path and what `go version` answers under the plan's
// environment, or the error of a go that didn't answer.
func (job *integrateJobRun) sayTestsGo(stepContext *steward.Context, plan gotest.Plan) error {
	result, runError := stepContext.RunTool(steward.Tool{Name: "go", Arguments: []string{"version"},
		Variables: plan.Variables, Unset: plan.Unset})
	if runError != nil {
		return fmt.Errorf("the tests' go at %s didn't run: %w", testsGo(), runError)
	}
	if result.Failed() {
		return fmt.Errorf("the tests' go at %s exited %d asked its version: %s", testsGo(), result.ExitCode,
			strings.Join(result.Lines(), " "))
	}
	job.say("tests go %s, %s", testsGo(), strings.TrimSpace(string(result.Output)))
	return nil
}

// testsTemporaryMade makes the tests' temporary directory empty, and their own Go cache in it when cache is the
// job's own, as the script makes them (macBoxTemporaryBlock, sharedBoxCacheBlock): the directory removed whole, made
// again for the job alone, and the cache a folder of the job's own, never a link.
func (job *integrateJobRun) testsTemporaryMade(cache testsGoCache) error {
	temporary := job.testsTemporary()
	if removeError := removeWhole(temporary); removeError != nil {
		return fmt.Errorf("the tests' temporary directory %s couldn't be emptied: %w", temporary, removeError)
	}
	if makeError := os.Mkdir(temporary, 0o700); makeError != nil {
		return fmt.Errorf("the tests' temporary directory %s couldn't be made: %w", temporary, makeError)
	}
	if !cache.own {
		return nil
	}
	if makeError := os.Mkdir(cache.cache, 0o755); makeError != nil {
		return fmt.Errorf("the tests' own Go cache %s couldn't be made: %w", cache.cache, makeError)
	}
	return nil
}

// testsGatesListed is the gate of each gated reader of readers whose gate the script's module run opens
// (testsGatesOpened, keyed being the gated readers keyed this job) and whose package is among packages, the module
// run's, by that package's import path, as withTestsGatesOpened matches them: the packages whose tree tests run in a
// job of their own with their gate open (testsPlanJobs).
func testsGatesListed(readers []whole_tree_readers.Reader, keyed map[string]whole_tree_readers.Reader,
	packages []string) map[string]string {
	opened := testsGatesOpened(readers, keyed)
	listed := map[string]string{}
	for _, reader := range readers {
		if reader.Gate == "" || !slices.Contains(opened, reader.Gate+"=1") {
			continue
		}
		for _, importPath := range packages {
			if strings.HasSuffix(importPath, "/"+reader.Directory) {
				listed[importPath] = reader.Gate
			}
		}
	}
	return listed
}
