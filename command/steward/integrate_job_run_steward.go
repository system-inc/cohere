package main

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"

	"github.com/system-inc/cohere/internal/command_line/streams"
	"github.com/system-inc/steward-go/source/report"
	"github.com/system-inc/steward-go/source/steward"
)

// cohere's steward as our steward contract declares it (#1tbvfes, #38xq1ba): every project's steward follows
// one contract, its commands, their steps, their report and their exit codes, on a library per language, and cohere's
// verify, the integrate job Loom's runner runs on every pull request, is the Go library's first user. Its steps are the
// integrate job's own, each one job.step of today's name and work; the library orders them, writes their report, which
// says each step's end and outcome where Loom reads them, and says what cohere checks to `steward explain`.

// goModVersion is the Go cohere's go.mod names, the toolchain its declaration says it needs.
const goModVersion = "1.27"

// verifyFlags are every option parseIntegrateJobOptions takes, so the library takes what cohere's own parser does.
var verifyFlags = []steward.Flag{
	{Name: "task", TakesValue: true, Help: "the task the merge finishes, which the landing's subject names"},
	{Name: "message", TakesValue: true, Help: "what the merge integrates, when its commits don't say it in one"},
	{Name: "preflight-only", Help: "make a pull request's merge here and run its preflight and a type-check alone"},
	{Name: "pull-request-head", TakesValue: true, Help: "with --preflight-only, the pull request's head"},
	{Name: "title", TakesValue: true, Help: "with --preflight-only, the pull request's title"},
	{Name: "onto", TakesValue: true, Help: "with --preflight-only, what to merge onto, else main's or the queue's"},
	{Name: "pull-request", TakesValue: true, Help: "with --preflight-only, the pull request's number"},
}

// verifyInputs are the variables verify reads that Loom's runner and the box hand it, in the order it first reads them:
// in its start, then in its steps, then in its report. The COHERE_DEV_ ones, which stand in for a tool or the pool in a
// test or on a member's Mac, are left out.
var verifyInputs = []string{
	runnerStewardCacheVariable,
	"GOCACHE",
	"GOCACHEPROG",
	integrateJobHistoryVariable,
	integrateJobCommitVariable,
	integrateJobBoxVariable,
	"GOMODCACHE",
	goTestFileVariable,
	jobStartedVariable,
	runnerCohereCacheVariable,
	runnerSharedCacheVariable,
	swiftEngineSharedVariable,
	swiftEngineLayerVariable,
	"TMPDIR",
	performanceBaselineVariable,
	performanceOldestVariable,
	runnerSharedCacheBytesBeforeVariable,
	runnerSharedCacheBytesVariable,
	runnerSharedCacheRemovedVariable,
}

// verifyMetrics are what the measure step's record holds of each Go row (performanceChecks), each a median in
// milliseconds, named by its place in the record.
var verifyMetrics = []report.DeclaredMetric{
	{Name: "cold.root.wall", Unit: "ms", Better: report.BetterLower},
	{Name: "cold.root.user", Unit: "ms", Better: report.BetterLower},
	{Name: "cold.root.system", Unit: "ms", Better: report.BetterLower},
	{Name: "cold.reference.wall", Unit: "ms", Better: report.BetterLower},
	{Name: "cold.reference.user", Unit: "ms", Better: report.BetterLower},
	{Name: "cold.reference.system", Unit: "ms", Better: report.BetterLower},
	{Name: "warm.reference.wall", Unit: "ms", Better: report.BetterLower},
	{Name: "warm.reference.user", Unit: "ms", Better: report.BetterLower},
	{Name: "warm.reference.system", Unit: "ms", Better: report.BetterLower},
	{Name: "timeline.root.listing", Unit: "ms", Better: report.BetterLower},
	{Name: "timeline.root.handover", Unit: "ms", Better: report.BetterLower},
	{Name: "timeline.root.builds", Unit: "ms", Better: report.BetterLower},
	{Name: "timeline.root.run", Unit: "ms", Better: report.BetterLower},
}

// cohereProject is cohere's steward: its verify, the integrate job's steps run on job, its release (release.go), and
// what explain says of it. It declares no generator, so verify has no Generated step: each generated file is held
// current by its own test in Tests until steward-go's Generated step replays and reads a Warm's base (#x9j5htd). A
// nil job declares the steps without running any, for --help and explain.
func cohereProject(job *integrateJobRun) steward.Project {
	return steward.Project{
		Name:       "cohere",
		Toolchains: map[string]string{"go": goModVersion},
		Inputs:     verifyInputs,
		Metrics:    verifyMetrics,
		Release:    releaseCommand(),
		Verify: &steward.Command{
			Steps: []steward.Step{
				{
					Name:  "Preflight",
					Phase: report.PhasePreflight,
					Description: "the job's mirrors made from the history, and in seconds, before any gate, a " +
						"merge refused whose candidate main already holds, or whose subjects, task or gitlinks " +
						"break our conventions",
					Run: func(*steward.Context) error { return job.preflightStep() },
				},
				{
					Name:  "Copy",
					Phase: report.PhasePreflight,
					Description: "the merge's tree and its TypeScript pin copied under the scratch, updated from " +
						"the copy the job before kept when it proves the merge's, and copied afresh when it doesn't",
					Run: func(*steward.Context) error {
						return verifyOutcome("copy", job.step("copy", job.copyTree))
					},
				},
				{
					Name:  "Build",
					Phase: report.PhaseBuild,
					Description: "every package and test variant the tests run compiled into their Go cache, so the " +
						"job's compiling shows apart from its testing",
					Run: func(*steward.Context) error {
						return verifyOutcome("build", job.step("build", job.build))
					},
				},
				{
					Name:        "Vet",
					Phase:       report.PhaseCheck,
					Description: checkDescription("vet"),
					Run:         func(*steward.Context) error { return job.checkStep("vet") },
				},
				{
					Name:        "RuleCpu",
					Phase:       report.PhaseCheck,
					Description: checkDescription("rule-cpu"),
					Run:         func(*steward.Context) error { return job.checkStep("rule-cpu") },
				},
				{
					Name:        "Isolation",
					Phase:       report.PhaseCheck,
					Description: checkDescription("isolation"),
					Run:         func(*steward.Context) error { return job.checkStep("isolation") },
				},
				{
					Name:        "SelfCheck",
					Phase:       report.PhaseCheck,
					Description: checkDescription("self-check"),
					Run:         func(*steward.Context) error { return job.checkStep("self-check") },
				},
				{
					Name:        "LinuxTypes",
					Phase:       report.PhaseCheck,
					Description: checkDescription("linux-types"),
					Run:         func(*steward.Context) error { return job.checkStep("linux-types") },
				},
				{
					Name:  "Tests",
					Phase: report.PhaseTest,
					Description: "the module's tests as a gate box runs them, then the packages race_gated.go names " +
						"under -race, on the runner's Go cache",
					Run: func(stepContext *steward.Context) error { return job.testsStep(stepContext) },
				},
				{
					Name: "Documentation",
					// Test, though it checks, since it is collected after the tests, and a step's phase sets its place.
					Phase:       report.PhaseTest,
					Description: checkDescription("documentation"),
					Run:         func(*steward.Context) error { return job.checkStep("documentation") },
				},
				{
					Name:        "SwiftTests",
					Phase:       report.PhaseTest,
					Description: checkDescription("swift-tests"),
					Run:         func(*steward.Context) error { return job.checkStep("swift-tests") },
				},
				{
					Name:  "Measure",
					Phase: report.PhaseMeasure,
					Description: "cohere measured on the job's own box against main's last landed record, last, so " +
						"a red pays nothing for a number, and the landing's lines made",
					Run: job.measureStep,
				},
			},
			Flags: verifyFlags,
		},
	}
}

// checkDescription is what explain says of the check named name, its step's description.
func checkDescription(name string) string {
	return map[string]string{
		"vet": "the box taken, whole on a Land or a Fill, which the runner gave the run, and through a pool token " +
			"on a proof, then go vet of every module the gate covers, before the tests, which it reads nothing of, " +
			"so a refusal costs seconds",
		"linux-types": "every package and its tests type-checked for Linux from source, under each build tag a " +
			"tagged job runs with and under race, since the landing's own tests run on a Mac alone, run beside the " +
			"checks from the moment vet starts and collected before the tests, replayed when a pass keyed its " +
			"inputs, and skipped on a fill or a proof",
		"rule-cpu": "the rule CPU budget: no rule of cohere's own takes more than its share of the corpus's time, " +
			"before the tests",
		"isolation": "the unit isolation of the rules the merge changes against main, before the tests, and " +
			"skipped on a fill, which changes nothing of its own",
		"self-check": "cohere built at the merge's tree and run on it, refusing unless it reads 0 findings, 0 type " +
			"errors and no gap, before the tests, and skipped on a fill or a proof",
		"documentation": "the documentation check, its examples recaptured from the lint tests, run beside the " +
			"tests from the moment they start and collected after them, replayed when a pass keyed its inputs, and " +
			"skipped on a fill or a proof",
		"swift-tests": "the Swift package's tests, run in their own step after the Go tests, never beside them, " +
			"since the Go tests go red under the contention beside them, replayed when a pass keyed their inputs, " +
			"then the pool token given back when one was taken, and skipped on a fill or a proof",
	}[name]
}

// stewardEnvironment is the process's own, as the library reads it, but for its streams, which are steward's, so its
// lines are delivered in order with the job's: its errors go to streams.Errors, and its standard output, its report's
// frames among it, is written whole after what both streams hold (stewardOutput). Nor does it read the machine: the
// job's report reads the machine already (readReportMachine).
func stewardEnvironment() steward.Environment {
	environment := steward.FromProcess()
	environment.StandardOutput = stewardOutput{output: &streams.Output, errors: &streams.Errors, file: &os.Stdout}
	environment.StandardError = streams.Errors
	environment.Machine = steward.MachineReader{}
	return environment
}

// runVerify runs cohere's verify through the library, handed arguments, `verify` and its flags, and returns its exit
// code. On a pass it does what follows the steps: a fill keeps its passed skips and ends on `filled <tree>`, a proof on
// `proved <tree>`, and an integration keeps its passed skips and whole tree readers' passes and ends on the landing's
// lines, never the finisher's lines on a fill or a proof. With the tests through the library, the library finds go as
// the pinned toolchain's (testsToolFind), the go the script runs.
func (job *integrateJobRun) runVerify(arguments []string) int {
	environment := stewardEnvironment()
	if job.testsThroughLibrary {
		environment.Tools.Find = testsToolFind(environment.Tools.Find)
	}
	code := job.runSteps(cohereProject(job), arguments, environment)
	if code != 0 {
		return code
	}
	if job.options.Fill {
		job.keepPassedSkips()
		streams.Show(job.errorStream)
		fmt.Fprintf(streams.Output, "filled %s\n", job.mergeTree)
		return 0
	}
	// A proof keeps nothing of its own, no passed skip and no whole tree reader's pass, since what it proved hasn't
	// landed: Loom keeps a candidate's writes only once it lands (#mqnd074), and its verdict is its exit and this line.
	if job.options.Proof != "" {
		streams.Show(job.errorStream)
		fmt.Fprintf(streams.Output, "proved %s\n", job.mergeTree)
		return 0
	}
	// A pass whose measure step made no lines has nothing to land, and a green exit with no landing's lines would read
	// to Loom as an integration. The measure step makes them whatever its measurement did (landUnmeasured), so only
	// the library skipping the step itself leaves none, which a Warm would, though a Warm is a fill (takeStewardInputs)
	// and ends above, so this guard holds the road closed should another way to skip it come.
	if job.landing == "" {
		fmt.Fprintf(job.errorStream, "steward: verify passed, but its measure step made no landing's lines, so "+
			"nothing integrates\n")
		return 1
	}
	// Kept only now, once the landing's lines are made, so a job refused even there keeps no count.
	job.keepPassedSkips()
	// Only now, every check passed, so a job that refuses keeps no whole tree reader's pass (#zwaj870). Under the
	// runner's go-test verb root ran them and keeps their passes in the job account's store (wholeTreeAsked), so this
	// account neither keeps nor sweeps anything of its own store: kept with no reader built, the sweep would take every
	// verdict file past its age.
	if job.goTestRunner == "" {
		job.readers.keepWholeTreePasses()
	}
	// What was said first is delivered first, so the landing's lines are the last of everything printed.
	streams.Show(job.errorStream)
	fmt.Fprint(streams.Output, job.landing)
	return 0
}

// runSteps runs project's command, handed arguments, through the library in environment, and returns its exit code. A
// step that held the token gives it back on its way out, and on a way out none could take, a panic the library caught,
// it is given back here, so no road leaves it held.
func (job *integrateJobRun) runSteps(project steward.Project, arguments []string, environment steward.Environment) int {
	code := steward.Run(project, arguments, environment)
	job.releaseToken(code)
	return code
}

// verifyOutcome is what a step whose job.step, named name, returned code tells the library: nil for 0, NotNow for the
// quiet window's 75, which says try again later, and Failed for any other refusal, whose reason the step's own lines
// said.
func verifyOutcome(name string, code int) error {
	switch code {
	case 0:
		return nil
	case quietRefusedExitCode:
		return steward.NotNow("a quiet window holds the machine, as the " + name + " step's lines say")
	}
	return fmt.Errorf("the %s step refused, as its lines say", name)
}

// preflightStep is the job's first step: preflight, or a fill's (fillPreflight) or a proof's (proofPreflight), and
// then, when the job hands the tests the runner's go-test verb, the verb's tree held to the merge (treeHeldToMerge).
func (job *integrateJobRun) preflightStep() error {
	work := job.preflight
	if job.options.Fill {
		work = job.fillPreflight
	}
	if job.options.Proof != "" {
		work = job.proofPreflight
	}
	return verifyOutcome("preflight", job.step("preflight", func() (string, int) {
		said, code := work()
		if code != 0 {
			return said, code
		}
		held, heldCode := job.treeHeldToMerge(os.Getenv)
		if heldCode != 0 || held == "" {
			return said, heldCode
		}
		return said + "; " + held, 0
	}))
}

// takeBox takes the box the checks and the tests run on, held from the first check's step to the last's. A run whose
// runner gave it the box takes it whole (boxIsTheRuns, takeWholeBox), and any other a token of the pool
// (takeSteppedToken). Each step takes its share as the pool is when it starts. A pool that couldn't be read or waited
// in refuses as a step does, and the quiet window keeps its 75.
func (job *integrateJobRun) takeBox() error {
	what := map[bool]string{false: "integrate job of ", true: "fill job at "}[job.options.Fill]
	if job.options.Proof != "" {
		what = "proof job of "
	}
	// Never as a commit gate: an integrate job is one of the long runs a commit gate goes ahead of.
	take := func(what string) (*steppedToken, int) { return takeSteppedToken("verify", what, false) }
	if job.boxIsTheRuns() {
		take = takeWholeBox
	}
	token, code := take(what + shortCommit(job.merge))
	if token == nil {
		job.releaseToken(code)
		if code == quietRefusedExitCode {
			return steward.NotNow("a quiet window holds the machine, so the checks and the tests don't start")
		}
		return errors.New("the checks and the tests took no box to run on, as the lines above say")
	}
	job.token = token
	return nil
}

// checkStep is the step of the check named name (integrateJobCheckNames): the first takes the box (takeBox) and starts
// the types for Linux beside the checks (besideFirstCheckNames), and each runs its check on it, or collects the one
// that ran beside (check), the account and the report naming the check, and its seconds the report's checks step's,
// added (stepReportedAs). The checks that read nothing the tests leave run before them, so a refusal there ends the job
// in seconds rather than after the tests' minutes (#1j7qd09), with only the types for Linux beside them, which are
// stopped: J-424p486 spent 778 s in its tests, then refused in its checks in 17 s on one long line the self-check
// found. A check that refuses leaves any still beside unread (stopBeside) and gives the box back, and the last gives it
// back whatever it did, so the measurement runs with it free. A check the run leaves out (checkSkipped) is skipped, its
// report's step Skipped saying why.
func (job *integrateJobRun) checkStep(name string) error {
	last := name == integrateJobCheckNames[len(integrateJobCheckNames)-1]
	if name == integrateJobCheckNames[0] {
		if takeError := job.takeBox(); takeError != nil {
			return takeError
		}
		// In the token's own share, never one it borrowed: a later step may give the borrowed cores back while this
		// still runs on them.
		job.startBesideChecks(besideFirstCheckNames, func(string) []string { return job.token.ownShare() })
	}
	if skipped := job.checkSkipped(name); skipped != "" {
		if last {
			job.releaseToken(0)
		}
		return steward.Skip(skipped)
	}
	if job.token == nil {
		return fmt.Errorf("the %s check holds no box to run on, since the first check took none", name)
	}
	code := job.stepReportedAs(name, "checks", func() (string, int) { return job.check(name, job.token.share) })
	if code != 0 {
		job.stopBeside("the " + name + " step refused")
	}
	if code != 0 || last {
		job.releaseToken(code)
	}
	return verifyOutcome(name, code)
}

// boxIsTheRuns reports whether the job's runner gave it the whole box, so its checks and tests take no pool token: an
// Integrate, Loom's judge of the merge it made, and a Warm, which warms main's caches, as the run reason
// takeStewardInputs read says (#38xq1ba: the pool is dropped on those, kept for a Local run). Loom's runner runs one at
// a time on the box it gives them, so the pool would only cost a wait and a quarter of the cores. A Preview shares the
// pool: Loom runs it on the pool Macs, beside other work, and nothing says its box is its own.
func (job *integrateJobRun) boxIsTheRuns() bool {
	return job.options.Proof == "" &&
		(job.options.RunReason == report.RunReasonIntegrate || job.options.RunReason == report.RunReasonWarm)
}

// testsStep starts the checks that run beside the tests (startBesideChecks), then runs the tests on the box the
// checks before them took, leaving the checks beside them unread (stopBeside) and giving the box back when they
// refuse, then reports the test-result cache gets the verdicts line said (sayVerdicts) as the step's Counts, on a
// refusal too when the gets were read, and none when the line said none: no snapshot program, no snapshot, or the
// counts unread. The Counts are steward-go's, each column once by the name Loom's framed report reader reads
// (gotest.CountVerdictsSnapshot, Local and Missed) and the seconds the snapshot saved (countVerdictsSavedSeconds),
// since that reader leaves the whole group out when a name comes twice. Beside them it counts each keyed whole tree
// reader's patterns taken on trust (writeUncontrolledCounts). Each is written though an earlier one is refused, and a
// refused write fails the step, beside any refusal of the tests'.
func (job *integrateJobRun) testsStep(stepContext *steward.Context) error {
	if job.token == nil {
		return errors.New("the tests hold no box to run on, since the checks before them took none")
	}
	job.startBesideChecks(besideStartedNames, job.token.share)
	code := job.step("tests", func() (string, int) { return job.tests(stepContext, job.token.share) })
	if code != 0 {
		job.stopBeside("the tests step refused")
		job.releaseToken(code)
	}
	var countsError error
	if job.verdictCounts != nil {
		countsError = job.verdictCounts.WriteCounts(stepContext)
	}
	return errors.Join(verifyOutcome("tests", code), countsError, job.writeUncontrolledCounts(stepContext))
}

// writeUncontrolledCounts writes, for each whole tree reader the tests keyed (wholeTreeStage.keyed), how many of its
// NamesJudged patterns it takes on trust, each no control of its test shows moving its answer, as a Count of the step
// named for its import path (gotest.NamesJudged.CountUncontrolled), zero included, in import path order. Each reader's
// is written once, though its -race run is keyed too, since Loom's framed report reader drops every count of a name
// that comes twice. Each is written though an earlier one is refused, and every refusal is answered.
func (job *integrateJobRun) writeUncontrolledCounts(stepContext *steward.Context) error {
	var refused []error
	for _, importPath := range slices.Sorted(maps.Keys(job.readers.keyed)) {
		refused = append(refused, job.readers.keyed[importPath].JudgedNames().CountUncontrolled(stepContext,
			importPath))
	}
	return errors.Join(refused...)
}

// releaseToken waits for the checks still beside the steps, interrupting the Swift tests were they beside
// (awaitBeside), gives back the pool token the checks and the tests ran through, when one is held, and waits for the
// tests' leftovers, removed beside the checks, so nothing of the job's runs after its steps. Once released, it does
// nothing again. code is the exit code of the step that gives the box back, which the pool's run record keeps for the
// job (run_record.go): the first release is the one recorded.
func (job *integrateJobRun) releaseToken(code int) {
	job.awaitBeside()
	if job.token != nil {
		job.token.release(code)
	}
	job.awaitLeftovers()
}

// measureStep measures the merge last, once every test and check has passed, so a red pays nothing for a number it
// never needs. It then makes the landing's lines, which carry the record, only now, so a job that refuses hands Loom
// none, whatever its exit. A measurement never holds back the verdict or the landing (Kirk's ruling, agreed by Loom on
// #mqnd074, steward-go#24): one that refused, or whose record couldn't be written, the library records Skipped as a
// measurement that failed, with its MeasurementFailed finding, and the landing's lines are made without a record
// (notMeasured), so the merge integrates and a later landing measures; a quiet window over it is Skipped saying so,
// the same way. A box that wasn't quiet is Skipped with its reason, its NotQuiet record still on the landing's lines,
// and a merge that builds main's binary, or a tree with no cohere to measure, is Skipped saying so, its landing's lines
// made as a measured merge's are. A fill and a proof measure nothing, and the step is Skipped saying so.
func (job *integrateJobRun) measureStep(stepContext *steward.Context) error {
	skipped := ""
	switch {
	case job.options.Fill:
		skipped = "a fill measures nothing"
	case job.options.Proof != "":
		skipped = "a proof measures nothing"
	}
	if skipped != "" {
		return steward.Skip(skipped)
	}
	var measurementError error
	switch code := job.step("measure", job.measure); code {
	case 0:
		lines, linesError := job.landingLines()
		if linesError != nil {
			fmt.Fprintf(job.errorStream, "steward: %v\n", linesError)
			measurementError = fmt.Errorf("the measurement's record couldn't be written: %w", linesError)
			break
		}
		job.landing = lines
		if integrateError := job.integrate(stepContext); integrateError != nil {
			return integrateError
		}
		// A box that wasn't quiet took no numbers, so the step is Skipped saying why, as the contract's busy box is,
		// while the landing's lines carry the record that says so and the report line its NotQuiet, as Loom reads
		// them today: what Loom keeps after such a record is Loom's to settle (#pxdcbdv). A merge that builds main's
		// binary, or a tree with no cohere, took none either, and its step is Skipped saying why in the measurement's
		// words, the report's only place for them.
		switch {
		case job.measuredAs == "NotQuiet" && job.record != nil:
			return steward.Skip(job.record.Skipped)
		case job.measuredAs != "Measured":
			return steward.Skip(report.OneLine(job.measured))
		}
		return nil
	case quietRefusedExitCode:
		measurementError = steward.Skip("a quiet window holds the machine, so nothing is measured")
	default:
		measurementError = verifyOutcome("measure", code)
	}
	return job.landUnmeasured(stepContext, measurementError)
}

// landUnmeasured makes the landing's lines of a merge whose measurement took no numbers it carries, why its error,
// the measure step's, which it returns for the library to record: the record left out, and with it the landing's
// performance line, which Loom reads a missing one of as no record to keep (#pxdcbdv), its report line saying no
// measured, and the landing's body saying why and that a later landing measures.
func (job *integrateJobRun) landUnmeasured(stepContext *steward.Context, why error) error {
	job.notMeasured = report.OneLine(why.Error())
	job.record, job.measuredAs = nil, ""
	job.measured = "Not measured: " + job.notMeasured + ", so this landing carries no record, and a later landing " +
		"measures."
	// Ignored: with no record there is nothing to render, which is the lines' one error.
	job.landing, _ = job.landingLines()
	if integrateError := job.integrate(stepContext); integrateError != nil {
		return integrateError
	}
	return why
}

// integrate hands the library the tree and message the merge integrates with, the report's Integration, on an
// Integrate alone: a Local run judges a checkout that nothing integrates.
func (job *integrateJobRun) integrate(stepContext *steward.Context) error {
	if job.options.RunReason != report.RunReasonIntegrate {
		return nil
	}
	return stepContext.Integration(job.mergeTree, job.landingMessageOf())
}
