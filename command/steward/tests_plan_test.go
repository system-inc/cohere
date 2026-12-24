package main

import (
	"errors"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
	release "github.com/system-inc/cohere/internal/release/packaging"
	"github.com/system-inc/cohere/internal/testing/needs"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
	"github.com/system-inc/steward-go/source/gotest"
	"github.com/system-inc/steward-go/source/steward"
)

// The tests of the library's test plan (tests_plan.go): from the inputs the script is handed, the plan the library
// runs, each value read from where the script reads it.

// fixedTestsPlanInputs are inputs as an integrate job with no verb and no runner's cache holds them: three listed
// packages, one of them the driver's shard row, three race tokens, one with a run, a forecast in series with one
// package and one -race run to rerun, and an environment holding something of every kind the script sets or takes out.
func fixedTestsPlanInputs() testsPlanInputs {
	handed := []string{"PATH=/account/bin", "HOME=/home/job", "GOFLAGS=-mod=mod",
		"GOMODCACHE=/opt/loom-tools/gomod-cohere", "GOPATH=/account/go", "GOTMPDIR=/account/tmp",
		"LOOM_JOB_COMMIT=abc", swiftEngineSharedVariable + "=/swift/shared", "STEWARD_EVENT=Land",
		needs.SwiftToolchainVariable + "=xcode", steward.VariablePreviousBaseline + "=e30="}
	return testsPlanInputs{
		packages: []string{"example.com/m/alpha", goTestVerbSwiftPackage, "example.com/m/beta"},
		races:    []string{"./alpha", "./beta@^TestBeta$", "./internal/driver"},
		raceImportPaths: map[string]string{"./alpha": "example.com/m/alpha", "./beta": "example.com/m/beta",
			"./internal/driver": goTestVerbSwiftPackage},
		forecast: testsForecast{beside: false, reruns: []string{"example.com/m/beta"},
			raceReruns: []string{"./alpha"}},
		shardTable: boxShardTable,
		cores:      12,
		cache: testsGoCache{cache: "/scratch/temporary/" + testsGoCacheOwn, own: true,
			testsCache: "/scratch/temporary/" + testsGoCacheOwn},
		handed: handed,
		// A variable taken out of what the script is handed, which the steward itself still runs with.
		running:   append(slices.Clone(handed), "EXAMPLE_STEWARD_ONLY=1"),
		git:       "/developer/usr/bin/git",
		temporary: "/scratch/temporary",
		tree:      "/scratch/tree",
	}
}

// The plan of a job with no verb holds, field by field, what the script runs: the listed packages as they are, each
// race token as its import path with its run, every row of the shard table, the box's cores, the forecast's reruns
// and its -race reruns' packages first, in series, the script's timeout, -count=1 on a cache of the job's own, -work,
// and no go-test command.
func TestTheTestsPlanReadsEachValueFromWhereTheScriptReadsIt(test *testing.T) {
	test.Parallel()
	plan, planError := testsPlan(fixedTestsPlanInputs())
	if planError != nil {
		test.Fatal(planError)
	}
	if want := []string{"example.com/m/alpha", goTestVerbSwiftPackage, "example.com/m/beta"}; !slices.Equal(
		plan.Packages, want) {
		test.Errorf("the plan's packages are %q, want %q", plan.Packages, want)
	}
	if want := []gotest.RaceToken{{Package: "example.com/m/alpha"}, {Package: "example.com/m/beta",
		Run: "^TestBeta$"}, {Package: goTestVerbSwiftPackage}}; !slices.Equal(plan.Races, want) {
		test.Errorf("the plan's races are %v, want %v", plan.Races, want)
	}
	rows := []string{}
	for _, row := range plan.Shards {
		rows = append(rows, row.String())
	}
	if want := strings.Split(boxShardTable, "\n"); !slices.Equal(rows, want) {
		test.Errorf("the plan's shard rows are %q, want the table's %q", rows, want)
	}
	if want := []string{"example.com/m/beta", "example.com/m/alpha"}; !slices.Equal(plan.First, want) {
		test.Errorf("the plan runs %q first, want the forecast's reruns and its -race reruns' packages, %q",
			plan.First, want)
	}
	if plan.Cores != 12 || plan.ShardGoMaxProcs != 0 || plan.Beside || plan.Timeout != 30*time.Minute ||
		!plan.CountOnce || plan.Platform != "" || plan.Directory != "" {
		test.Errorf("the plan reads cores %d, shard threads %d, beside %v, timeout %s, count once %v, platform %q, "+
			"directory %q, want 12, 0, false, 30m0s, true, empty and empty", plan.Cores, plan.ShardGoMaxProcs,
			plan.Beside, plan.Timeout, plan.CountOnce, plan.Platform, plan.Directory)
	}
	if !slices.Equal(plan.Flags, []string{"-work"}) || plan.TestCommand != nil || len(plan.Jobs) != 0 ||
		len(plan.Passes) != 0 {
		test.Errorf("the plan's flags are %q, its command %v, its jobs %v and passes %v, want -work alone and none",
			plan.Flags, plan.TestCommand, plan.Jobs, plan.Passes)
	}
}

// The plan's environment is the script's line for line: the runner's variables out but the Swift engine's, every
// `STEWARD_` one out, the account's Go settings out, `GOTMPDIR` out, then the tests' path with the job's git first, the
// pinned toolchain, its flags, the installed modules read offline, the Go cache and the tests' share of it, the
// temporary directory and the tree set; and every variable the steward runs with that this leaves unset, a gate taken
// out of what the script is handed among them, is unset.
func TestTheTestsPlansEnvironmentIsTheScriptsLineForLine(test *testing.T) {
	test.Parallel()
	inputs := fixedTestsPlanInputs()
	plan, planError := testsPlan(inputs)
	if planError != nil {
		test.Fatal(planError)
	}
	want := map[string]string{
		"PATH":                            integrateJobTestsPath(inputs.git),
		"HOME":                            "/home/job",
		"GOROOT":                          macBoxGoroot,
		"GOTOOLCHAIN":                     "local",
		"GOENV":                           "off",
		"GOFLAGS":                         own_go_cache.TestsGoFlags,
		"GOMODCACHE":                      "/opt/loom-tools/gomod-cohere",
		"GOPROXY":                         "off",
		"GOSUMDB":                         "off",
		"GOCACHE":                         "/scratch/temporary/" + testsGoCacheOwn,
		own_go_cache.TestsGoCacheVariable: "/scratch/temporary/" + testsGoCacheOwn,
		"TMPDIR":                          "/scratch/temporary",
		"PWD":                             "/scratch/tree",
		swiftEngineSharedVariable:         "/swift/shared",
		needs.SwiftToolchainVariable:      "xcode",
	}
	if !maps.Equal(plan.Variables, want) {
		test.Errorf("the plan's variables are %v, want %v", plan.Variables, want)
	}
	wantUnset := []string{"EXAMPLE_STEWARD_ONLY", "GOCACHEPROG", "GOINSECURE",
		"GONOSUMCHECK", "GONOSUMDB", "GOPATH", "GOPRIVATE", "GOTMPDIR", "GOWORK", "LOOM_JOB_COMMIT", "STEWARD_EVENT",
		steward.VariablePreviousBaseline}
	if !slices.Equal(plan.Unset, wantUnset) {
		test.Errorf("the plan unsets %q, want %q", plan.Unset, wantUnset)
	}
}

// The plan's environment keeps the variables sharedBoxTestsVariables names and none other, as the script's does: with
// no escape, as a runner hands it, every named variable reaches the tests, and neither a variable nothing names nor
// one that moves every job, the measure's baseline, both of them unset; and testsKeptVariable keeps more, for a test's
// fixture, the escape itself kept out.
func TestTheTestsPlansEnvironmentKeepsTheNamedVariablesAlone(test *testing.T) {
	test.Parallel()
	inputs := fixedTestsPlanInputs()
	inputs.cache.program = "/runner/program"
	named := []string{"HOME=/home/job", "USER=loom", "LOGNAME=loom", "GOMAXPROCS=4", homeVariable + "=/pool/home",
		release.SwiftResolvedVariable + "=/swift/set", swiftEngineLayerVariable + "=/swift/layer"}
	inputs.handed = append(append(inputs.handed, named...), "EXAMPLE_NEW_RUNNER_VARIABLE=1")
	inputs.running = append(inputs.running, "EXAMPLE_NEW_RUNNER_VARIABLE=1")
	plan, planError := testsPlan(inputs)
	if planError != nil {
		test.Fatal(planError)
	}
	if want := slices.Sorted(slices.Values(strings.Fields(sharedBoxTestsVariables))); !slices.Equal(
		slices.Sorted(maps.Keys(plan.Variables)), want) {
		test.Errorf("the plan's tests start with %q, want the named variables %q",
			slices.Sorted(maps.Keys(plan.Variables)), want)
	}
	for _, dropped := range []string{"EXAMPLE_NEW_RUNNER_VARIABLE", steward.VariablePreviousBaseline} {
		if _, set := plan.Variables[dropped]; set || !slices.Contains(plan.Unset, dropped) {
			test.Errorf("the plan keeps %s: variables %v, unset %q", dropped, plan.Variables, plan.Unset)
		}
	}
	for _, setting := range named {
		name, value, _ := strings.Cut(setting, "=")
		if plan.Variables[name] != value {
			test.Errorf("the plan's %s is %q, want the handed %q", name, plan.Variables[name], value)
		}
	}
	inputs.handed = append(inputs.handed, testsKeptVariable+"=EXAMPLE_NEW_RUNNER_VARIABLE")
	escaped, escapedError := testsPlan(inputs)
	if escapedError != nil {
		test.Fatal(escapedError)
	}
	if _, kept := escaped.Variables[testsKeptVariable]; kept ||
		escaped.Variables["EXAMPLE_NEW_RUNNER_VARIABLE"] != "1" {
		test.Errorf("the escape didn't keep the variable it names alone: %v", escaped.Variables)
	}
}

// The escape is a test's alone: the plan handed testsKeptVariable in a job of Loom's, which runnerKindFolderVariable
// says, is refused in words naming both, as the script refuses it; either alone makes a plan.
func TestTheTestsPlanRefusesTheTestsEscapeInAJobOfLoomsRunner(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		handed  []string
		refused bool
	}{
		{handed: []string{testsKeptVariable + "=EXAMPLE", runnerKindFolderVariable + "=/kinds/integrate"},
			refused: true},
		{handed: []string{testsKeptVariable + "=EXAMPLE"}},
		{handed: []string{runnerKindFolderVariable + "=/kinds/integrate"}},
	} {
		inputs := fixedTestsPlanInputs()
		inputs.handed = append(inputs.handed, row.handed...)
		_, planError := testsPlan(inputs)
		refused := planError != nil && strings.Contains(planError.Error(), testsKeptVariable+" keeps variables") &&
			strings.Contains(planError.Error(), runnerKindFolderVariable+" says this is a job of Loom's runner")
		if refused != row.refused || (planError != nil) != row.refused {
			test.Errorf("handed %q the plan was refused %v (%v), want %v", row.handed, refused, planError, row.refused)
		}
	}
}

// A cache the runner serves through a program hands the tests that program, never -count=1, and the tests' share of
// the cache is the kept folder, since no test may inherit the program.
func TestTheTestsPlanOnTheRunnersProgramKeepsItsCache(test *testing.T) {
	test.Parallel()
	inputs := fixedTestsPlanInputs()
	inputs.cache = testsGoCache{cache: "/runner/layer", program: "/runner/program", testsCache: "/runner/steward/" +
		macBoxTestsGoCache}
	plan, planError := testsPlan(inputs)
	if planError != nil {
		test.Fatal(planError)
	}
	if plan.CountOnce || plan.Variables["GOCACHE"] != "/runner/layer" ||
		plan.Variables["GOCACHEPROG"] != "/runner/program" ||
		plan.Variables[own_go_cache.TestsGoCacheVariable] != "/runner/steward/"+macBoxTestsGoCache ||
		slices.Contains(plan.Unset, "GOCACHEPROG") {
		test.Errorf("on the runner's program the plan reads count once %v, variables %v, unset %q", plan.CountOnce,
			plan.Variables, plan.Unset)
	}
}

// Under the runner's go-test verb the plan hands the verb's program and its end as steward holds it, keeps no work
// directory, and names what the verb can't carry as the script does: the driver's darwin pin's tests, and the two
// whole packages.
func TestTheTestsPlanUnderTheVerbNamesWhatItCantCarry(test *testing.T) {
	test.Parallel()
	inputs := fixedTestsPlanInputs()
	inputs.goTestRunner, inputs.goTestEnd = goTestRunner, "7"
	plan, planError := testsPlan(inputs)
	if planError != nil {
		test.Fatal(planError)
	}
	if len(plan.Flags) != 0 || plan.TestCommand == nil || plan.TestCommand.Program != goTestRunner ||
		plan.TestCommand.Descriptor != "7" {
		test.Fatalf("under the verb the plan's flags are %q and its command %v", plan.Flags, plan.TestCommand)
	}
	_, swiftShard, swiftError := goTestVerbSwiftShard()
	if swiftError != nil {
		test.Fatal(swiftError)
	}
	uncarried := plan.TestCommand.Uncarried
	if len(uncarried) != 3 || uncarried[0].Package != goTestVerbSwiftPackage || uncarried[0].Platform != "darwin" ||
		"^("+strings.Join(uncarried[0].Tests, "|")+")$" != swiftShard {
		test.Fatalf("the verb's uncarried are %v, want the driver's darwin pin %s first", uncarried, swiftShard)
	}
	whole := []string{uncarried[1].Package, uncarried[2].Package}
	if !slices.Equal(whole, goTestVerbUncarriedPackages()) || len(uncarried[1].Tests)+len(uncarried[2].Tests) != 0 {
		test.Errorf("the verb's whole uncarried packages are %v, want %q", uncarried[1:], goTestVerbUncarriedPackages())
	}
}

// Under the runner's go-test verb every test job runs on the account's own go, Uncarried, as the script runs the
// readers' jobs beside the verb: the readers' jobs keep -work ahead of their wrapper, as the script's whole-tree jobs
// keep it there, so their logs are still read, and the gated package's job keeps its gate and gets no -work, as the
// module's run gets none under the verb. The plan's own flags stay empty.
func TestUnderTheVerbTheTestJobsRunOnTheAccountsOwnGo(test *testing.T) {
	test.Parallel()
	inputs := fixedTestsPlanInputs()
	inputs.goTestRunner, inputs.goTestEnd = goTestRunner, "7"
	inputs.gatesOpened = map[string]string{"example.com/m/alpha": "COHERE_ALPHA_TREE_TESTS"}
	reader := whole_tree_readers.Reader{Directory: "internal/alpha_reader"}
	inputs.dueReaders = []dueWholeTreeReader{
		{reader: reader, importPath: "example.com/m/internal/alpha_reader"},
		{reader: reader, importPath: "example.com/m/internal/alpha_reader", race: true,
			token: "./internal/alpha_reader@^TestRace$"},
	}
	inputs.readers = &wholeTreeStage{scratch: "/scratch"}
	plan, planError := testsPlan(inputs)
	if planError != nil {
		test.Fatal(planError)
	}
	want := []gotest.TestJob{
		{Name: "tests COHERE_ALPHA_TREE_TESTS", Packages: []string{"example.com/m/alpha"},
			Variables: map[string]string{"COHERE_ALPHA_TREE_TESTS": "1"}, Uncarried: true},
		{Name: "whole-tree", Packages: []string{"example.com/m/internal/alpha_reader"},
			Flags: []string{"-work", "-exec", "/scratch/whole-tree-run"}, Unsharded: true, Uncarried: true},
		{Name: "whole-tree-race internal/alpha_reader", Packages: []string{"example.com/m/internal/alpha_reader"},
			Race: true, Run: "^TestRace$", Flags: []string{"-work", "-exec", "/scratch/whole-tree-race-run"},
			Unsharded: true, Uncarried: true},
	}
	if !reflect.DeepEqual(plan.Jobs, want) {
		test.Errorf("under the verb the plan's jobs are %+v, want %+v", plan.Jobs, want)
	}
	if len(plan.Flags) != 0 || plan.TestCommand == nil {
		test.Errorf("under the verb the plan's flags are %q and its command %v", plan.Flags, plan.TestCommand)
	}
}

// A plan the script wouldn't run as handed is refused: a core budget that is no count of cores or holds no test binary,
// as the script's budget block refuses it, and a race token whose directory the listing read no import path for.
func TestTheTestsPlanRefusesWhatItCantCarry(test *testing.T) {
	test.Parallel()
	for _, budget := range []string{"eight", "1"} {
		budgeted := fixedTestsPlanInputs()
		budgeted.handed = append(budgeted.handed, boxCoreBudgetVariable+"="+budget)
		if _, planError := testsPlan(budgeted); planError == nil {
			test.Errorf("a core budget of %q made a plan, want a refusal", budget)
		}
	}
	unlisted := fixedTestsPlanInputs()
	unlisted.races = append(unlisted.races, "./gamma")
	if _, planError := testsPlan(unlisted); planError == nil || !strings.Contains(planError.Error(), "./gamma") {
		test.Errorf("an unlisted race token made the plan %v, want a refusal naming it", planError)
	}
}

// The due whole tree readers run as the script's two jobs run them: the plain ones together in one job named for the
// whole-tree step, through the plain wrapper, a gated one among them as any other, since its wrapper sets its gate and
// its run; and each -race one in a job of its own named for the whole-tree-race step and its directory, under -race
// with its token's run, through the -race wrapper, in the order they came. Every one runs unsharded, as the script
// runs a reader whole. Each job's name reads back its step, and the plan's own packages and races stay as they were.
func TestTheTestsPlanRunsTheDueReadersAsTheScriptRunsThem(test *testing.T) {
	test.Parallel()
	inputs := fixedTestsPlanInputs()
	alpha := whole_tree_readers.Reader{Directory: "internal/alpha_reader"}
	gamma := whole_tree_readers.Reader{Directory: "internal/gamma_reader", Gate: "COHERE_GAMMA_TREE_TESTS"}
	delta := whole_tree_readers.Reader{Directory: "internal/delta_reader"}
	inputs.dueReaders = []dueWholeTreeReader{
		{reader: alpha, importPath: "example.com/m/internal/alpha_reader"},
		{reader: alpha, importPath: "example.com/m/internal/alpha_reader", race: true,
			token: "./internal/alpha_reader@^(TestRaceOne|TestRaceTwo)$"},
		{reader: gamma, importPath: "example.com/m/internal/gamma_reader"},
		{reader: delta, importPath: "example.com/m/internal/delta_reader", race: true,
			token: "./internal/delta_reader"},
	}
	inputs.readers = &wholeTreeStage{scratch: "/scratch"}
	plan, planError := testsPlan(inputs)
	if planError != nil {
		test.Fatal(planError)
	}
	want := []gotest.TestJob{
		{Name: "whole-tree", Packages: []string{"example.com/m/internal/alpha_reader",
			"example.com/m/internal/gamma_reader"}, Flags: []string{"-exec", "/scratch/whole-tree-run"},
			Unsharded: true},
		{Name: "whole-tree-race internal/alpha_reader", Packages: []string{"example.com/m/internal/alpha_reader"},
			Race: true, Run: "^(TestRaceOne|TestRaceTwo)$", Flags: []string{"-exec", "/scratch/whole-tree-race-run"},
			Unsharded: true},
		{Name: "whole-tree-race internal/delta_reader", Packages: []string{"example.com/m/internal/delta_reader"},
			Race: true, Flags: []string{"-exec", "/scratch/whole-tree-race-run"}, Unsharded: true},
	}
	if !reflect.DeepEqual(plan.Jobs, want) {
		test.Errorf("the plan's jobs are %+v, want %+v", plan.Jobs, want)
	}
	steps := []string{}
	for _, job := range plan.Jobs {
		step, _, _ := strings.Cut(job.Name, " ")
		steps = append(steps, step)
	}
	if wantSteps := []string{wholeTreeJobStep, wholeTreeRaceJobStep, wholeTreeRaceJobStep}; !slices.Equal(steps,
		wantSteps) {
		test.Errorf("the jobs' names read back the steps %q, want the script's %q", steps, wantSteps)
	}
	fixed, fixedError := testsPlan(fixedTestsPlanInputs())
	if fixedError != nil {
		test.Fatal(fixedError)
	}
	if !slices.Equal(plan.Packages, fixed.Packages) || !slices.Equal(plan.Races, fixed.Races) {
		test.Errorf("the due readers moved the plan's packages %q or races %v", plan.Packages, plan.Races)
	}
}

// A due reader whose package has a row of shards, as load's and check's do, runs whole, as the script runs it through
// its wrapper, plain and -race alike: its jobs are Unsharded, so the library never deals it into shards whose -run its
// wrapper's gated run would stand in for, and the -race job's run stands beside the row. The row stays for the plan's
// own run of the package.
func TestTheTestsPlanRunsADueReaderOfAShardedPackageWhole(test *testing.T) {
	test.Parallel()
	load := "github.com/system-inc/cohere/internal/go_language/load"
	reader := whole_tree_readers.Reader{Directory: "internal/go_language/load", Gate: "COHERE_TREE_TESTS"}
	inputs := fixedTestsPlanInputs()
	inputs.packages = append(inputs.packages, load)
	inputs.dueReaders = []dueWholeTreeReader{
		{reader: reader, importPath: load},
		{reader: reader, importPath: load, race: true, token: "./internal/go_language/load@^TestLoadRace$"},
	}
	inputs.readers = &wholeTreeStage{scratch: "/scratch"}
	plan, planError := testsPlan(inputs)
	if planError != nil {
		test.Fatal(planError)
	}
	want := []gotest.TestJob{
		{Name: "whole-tree", Packages: []string{load}, Flags: []string{"-exec", "/scratch/whole-tree-run"},
			Unsharded: true},
		{Name: "whole-tree-race internal/go_language/load", Packages: []string{load}, Race: true,
			Run: "^TestLoadRace$", Flags: []string{"-exec", "/scratch/whole-tree-race-run"}, Unsharded: true},
	}
	if !reflect.DeepEqual(plan.Jobs, want) {
		test.Errorf("the plan's jobs are %+v, want %+v", plan.Jobs, want)
	}
	if !slices.Contains(plan.Packages, load) ||
		!slices.ContainsFunc(plan.Shards, func(row gotest.ShardRow) bool { return row.Package == load }) {
		test.Errorf("the gated reader's package left the plan's own sharded run: packages %q", plan.Packages)
	}
}

// A gated reader whose gate the module's run opens keeps its membership in a job of its own (the Go Square's third
// condition on #na5ttma): its package leaves the plan's packages for one job that sets its gate to 1 and nothing else,
// with no flag of its own, so it runs as the module's run does, with the plan's timeout and no wrapper, and in its
// shards, since its row stays; its -race token stays among the plan's races, run as before; and the gate is set in no
// other run, the plan's variables unsetting it for every go test but that job's.
func TestAnOpenGateReachesOnlyItsOwnPackagesJobAndKeepsItsMembership(test *testing.T) {
	test.Parallel()
	load := "github.com/system-inc/cohere/internal/go_language/load"
	inputs := fixedTestsPlanInputs()
	inputs.packages = append(inputs.packages, load)
	inputs.races = append(inputs.races, "./internal/go_language/load@^TestLoadRace$")
	inputs.raceImportPaths["./internal/go_language/load"] = load
	inputs.running = append(inputs.running, "COHERE_TREE_TESTS=1")
	inputs.gatesOpened = map[string]string{load: "COHERE_TREE_TESTS"}
	plan, planError := testsPlan(inputs)
	if planError != nil {
		test.Fatal(planError)
	}
	if slices.Contains(plan.Packages, load) {
		test.Errorf("the gated package stays among the plan's packages %q, which run with its gate unset",
			plan.Packages)
	}
	want := []gotest.TestJob{{Name: "tests COHERE_TREE_TESTS", Packages: []string{load},
		Variables: map[string]string{"COHERE_TREE_TESTS": "1"}}}
	if !reflect.DeepEqual(plan.Jobs, want) {
		test.Errorf("the plan's jobs are %+v, want the gated package's alone %+v", plan.Jobs, want)
	}
	if !slices.Contains(plan.Races, gotest.RaceToken{Package: load, Run: "^TestLoadRace$"}) {
		test.Errorf("the gated package's -race token left the plan's races %v", plan.Races)
	}
	if !slices.ContainsFunc(plan.Shards, func(row gotest.ShardRow) bool { return row.Package == load }) {
		test.Errorf("the gated package's row of shards left the plan's shards %v", plan.Shards)
	}
	if plan.Timeout != 30*time.Minute || len(plan.Flags) != 1 {
		test.Errorf("the gated package's job runs with timeout %s and flags %q, want the script's 30m0s and -work",
			plan.Timeout, plan.Flags)
	}
	if _, set := plan.Variables["COHERE_TREE_TESTS"]; set || !slices.Contains(plan.Unset, "COHERE_TREE_TESTS") {
		test.Errorf("the plan's own runs don't unset the gate: variables %v, unset %q", plan.Variables, plan.Unset)
	}
}

// Under a core budget the plan keeps it as the script's budget block does: each test binary on boxCoreBudgetThreads
// threads, go test's -p the budget over them in the tests' flags, the budget itself out of their environment, which
// keeps the named variables alone, the parts in series whatever the forecast asks, shards on the same threads, and the
// budget's cores what a row asking for 0 shards is dealt by. The script's block reads the threads from the same
// constant.
func TestTheTestsPlanKeepsACoreBudgetAsTheScriptDoes(test *testing.T) {
	test.Parallel()
	inputs := fixedTestsPlanInputs()
	inputs.handed = append(inputs.handed, boxCoreBudgetVariable+"=9")
	inputs.running = append(inputs.running, "GOMAXPROCS=16")
	inputs.forecast.beside = true
	plan, planError := testsPlan(inputs)
	if planError != nil {
		test.Fatal(planError)
	}
	if _, budgetKept := plan.Variables[boxCoreBudgetVariable]; plan.Variables["GOMAXPROCS"] != boxCoreBudgetThreads ||
		plan.Variables["GOFLAGS"] != own_go_cache.TestsGoFlags+" -p=4" || budgetKept ||
		!slices.Contains(plan.Unset, boxCoreBudgetVariable) || slices.Contains(plan.Unset, "GOMAXPROCS") {
		test.Errorf("under a budget of 9 the plan's variables are %v and its unset %q", plan.Variables, plan.Unset)
	}
	if plan.Beside || plan.Cores != 9 || plan.ShardGoMaxProcs != 2 {
		test.Errorf("under a budget of 9 the plan runs beside %v on %d cores, shards on %d threads, want in series, "+
			"9 and 2", plan.Beside, plan.Cores, plan.ShardGoMaxProcs)
	}
	for _, line := range []string{
		"budgetPackages=$(( " + boxCoreBudgetVariable + " / 2 ))",
		`export GOMAXPROCS=2 GOFLAGS="$GOFLAGS -p=$budgetPackages"`,
	} {
		if !strings.Contains(sharedBoxGate, line) {
			test.Errorf("the script's budget block doesn't hold %q", line)
		}
	}
}

// The script's unset line names the account's Go settings the plan takes out, from the one constant both read.
func TestTheScriptUnsetsTheGoSettingsThePlanTakesOut(test *testing.T) {
	test.Parallel()
	if !strings.Contains(sharedBoxGate, "\nunset GOFLAGS GOCACHEPROG GOCACHE GOMODCACHE GOPATH GOWORK GOPROXY "+
		"GONOSUMDB GONOSUMCHECK GOPRIVATE GOINSECURE GOSUMDB\n") {
		test.Errorf("the script's unset line isn't the one it was")
	}
	if !strings.Contains(sharedBoxCacheBlock, "\n  gocache=\"$TMPDIR/cohere-gate-gocache\"\n") {
		test.Errorf("the script's own Go cache isn't the folder it was")
	}
}

// The switch is read once and taken out of the job's environment whatever it says: 1 picks the library's road,
// nothing or empty the script's, and anything else is refused naming the two it takes.
func TestTheSwitchIsReadAndTakenOut(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		value   string
		set     bool
		through bool
		refused bool
	}{
		{value: "", set: false},
		{value: "", set: true},
		{value: "1", set: true, through: true},
		{value: "yes", set: true, refused: true},
	} {
		taken := []string{}
		through, takeError := takeTestsThroughLibrary(func(name string) (string, bool) {
			if name != testsThroughLibraryVariable {
				return "", false
			}
			return row.value, row.set
		}, func(name string) error {
			taken = append(taken, name)
			return nil
		})
		if through != row.through || (takeError != nil) != row.refused {
			test.Errorf("%q (set %v) reads as through the library %v, refused %v, want %v and %v", row.value, row.set,
				through, takeError, row.through, row.refused)
		}
		if want := map[bool][]string{true: {testsThroughLibraryVariable}, false: {}}[row.set]; !slices.Equal(taken,
			want) {
			test.Errorf("%q (set %v) took %q out of the environment, want %q", row.value, row.set, taken, want)
		}
	}
	_, takeError := takeTestsThroughLibrary(func(string) (string, bool) { return "1", true },
		func(string) error { return errors.New("planted") })
	if takeError == nil {
		test.Errorf("a switch that couldn't be taken out read as taken")
	}
}
