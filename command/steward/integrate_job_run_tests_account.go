package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
	"github.com/system-inc/steward-go/source/gotest"
)

// testsRead is the tests' run as the report reads it: the library's when its road ran them (libraryRun), the script's
// output's (scriptTestsRun) when the script's did, and nil when no test ran.
func (job *integrateJobRun) testsRead() *testsRun {
	if job.libraryRun != nil {
		return job.libraryRun
	}
	if job.testOutput == nil {
		return nil
	}
	run := scriptTestsRun(job.testOutput)
	return &run
}

// testsAccount is the Tests step's account after its go tests ran and the copied tree was given back its modes, on
// either road, read from tests, the run as both roads hand it (testsRun), with verdict, the run's verdict, or
// unavailable, why it is none, and after, what the account reads beside the run (testsAfter): the Go cache, the Swift
// engines and the tree's stamp walked after the tests; the tests' environment; the packages that ran and replayed and
// the verdict cache's counts; the test logs of the work directories; why each package reran, or under the runner's
// go-test verb that its logs are unread; the steps and the stops; the whole tree readers' proof; the verdict's lines
// (verdictLine); and the landing refused when the tests moved the tree. The script's output, on its road alone, adds
// the variables it dropped, its plain run's timeline and each part's CPU. It returns what was tested and where, or a
// refusal's code.
func (job *integrateJobRun) testsAccount(tests testsRun, verdict boxVerdict, unavailable string,
	after testsAfter) (string, int) {
	phases, gated, dueReaders := after.phases, after.gated, after.dueReaders
	phases.enter("reading the run")
	job.sayCache(after.cacheBefore, job.readCache())
	job.saySwiftEngines(after.swiftBefore, after.started)
	phases.enter("tree walks")
	moved := job.sayTree("after the tests", after.trees)
	phases.enter("reading the run")
	for _, line := range tests.environment {
		job.say("test environment %s", line)
	}
	for line := range strings.SplitSeq(string(tests.output), "\n") {
		if dropped, isDropped := strings.CutPrefix(line, boxDroppedMarker); isDropped {
			job.say("test environment dropped %s, the runner's, which move every job and no test reads", dropped)
		}
	}
	ran, ranRead := job.sayPackagesOf(tests)
	job.sayVerdicts(after.verdictsBefore, ran, ranRead)
	// On the script's road alone, whatever the script printed: no output at all, as a script that never started leaves,
	// still says it gave no package result to time.
	if job.libraryRun == nil {
		job.sayPlainTimeline(tests.output, after.started)
	}
	readsStarted := phases.enter("test logs")
	reads, readsError := gotest.TestReads(after.testWork, wholeTreeTestLogName)
	job.say("disk tests' work directories' test logs read at %s in %s", after.testWork,
		integrateJobSeconds(time.Since(readsStarted)))
	phases.enter(testsRestPhase)
	// Read now, the work directories and the tests' temporary directory are nothing anyone reads again, so they are
	// measured and removed beside the checks rather than on this step's path (setAsideLeftovers).
	job.setAsideLeftovers([][2]string{{"tests' work directories", after.testWork},
		{"tests' temporary directory", job.testsTemporary()}})
	if readsError != nil {
		job.say("why tests the test logs at %s are unread: %v", after.testWork, readsError)
		// A due whole tree reader's log is its proof, so with none read nothing integrates (#zwaj870).
		if len(dueReaders) > 0 {
			fmt.Fprintf(job.errorStream, "steward: the test logs couldn't be read, so the whole tree readers that "+
				"ran can't be proven and nothing integrates: %v\n", readsError)
			return "", 1
		}
	}
	// The verb keeps no test log of a run it records, so under it the account says what isn't read rather than read
	// nothing as passed.
	phases.enter("why")
	if job.goTestRunner != "" {
		for _, said := range goTestVerbLogsUnread {
			job.say("%s", said)
		}
	} else {
		job.sayWhy(tests.parts, tests.unread, slices.Concat(gated.listing.packages, job.readers.taken),
			slices.Concat(gated.races, job.readers.racesTaken), moved, tests.environment,
			gateEnvironment(after.share("the test binaries")), reads)
	}
	phases.enter("reading the run")
	for _, step := range verdict.steps {
		job.sayMarker("step box %s", step)
	}
	if verdict.race != nil {
		for _, step := range verdict.race.steps {
			job.sayMarker("step box -race %s", step)
		}
	}
	// Each part's own CPU and the parts' summed against the box (#ca09g8n), on the script's road, whose output says
	// them; its cores are the ones the job handed the script (macBoxCoresSetting).
	for _, line := range partsCpuLines(tests.output, macBoxCores()) {
		job.say("tests %s", line)
	}
	// Each job the stage stopped at its first red, which ran in part or not at all (#1j7qd09, lever 3).
	for _, stopped := range verdict.stopped {
		job.say("stopped %s", stopped)
	}
	if verdict.race != nil {
		for _, stopped := range verdict.race.stopped {
			job.say("stopped -race %s", stopped)
		}
	}
	noVerdict := unavailable
	if noVerdict == "" {
		noVerdict = verdict.shardRefusal()
	}
	// A run with no verdict ended short of what it was asked, so what it never reached, a due whole tree reader's run
	// among it, left no log that says anything of the change. Its own reason is the refusal, said before the readers
	// are proven, whose refusal would otherwise stand in its place and hide it (J-fpkbs48).
	if noVerdict != "" {
		fmt.Fprintf(
			job.errorStream,
			"steward: no verdict from %s's own run, so nothing integrates: %s\n",
			integrateJobBox,
			noVerdict,
		)
		return "", 1
	}
	failed := func(importPath string) bool { return slices.Contains(verdict.packagesFailed, importPath) }
	raceFailed := func(importPath string) bool {
		return verdict.race != nil && slices.Contains(verdict.race.packagesFailed, importPath)
	}
	logs, logsError := logsOfRunParts(tests.parts, tests.unread, reads, false)
	raceLogsRead, raceLogsError := logsOfRunParts(tests.parts, tests.unread, reads, true)
	logsError = errors.Join(logsError, raceLogsError)
	if logsError != nil {
		job.say("whole tree logs unread: %v", logsError)
		// As with the test logs unread: a due whole tree reader's log is its proof, so nothing integrates.
		if len(dueReaders) > 0 {
			fmt.Fprintf(job.errorStream, "steward: the tests' output couldn't be read whole, so the whole tree "+
				"readers that ran can't be proven and nothing integrates: %v\n", logsError)
			return "", 1
		}
	}
	// A due reader's go test that replayed from go's cache started no wrapper, so left no log (#kew2qrw).
	job.readers.replays = wholeTreeGoReplaysOf(tests.parts)
	job.readWholeTreeGatedRuns(tests.parts, tests.unread, reads)
	phases.enter("proof")
	proveError := errors.Join(job.proveWholeTree(whole_tree_readers.Readers, dueReaders, logs, raceLogsRead, failed),
		job.readers.proveWholeTreeRaces(dueReaders, raceLogsRead, raceFailed))
	phases.enter(testsRestPhase)
	verdict.skipped = gatedSkipsDropped(verdict.skipped, job.readers.gating.keyed)
	if proveError != nil {
		// A run that refused or failed says so first, each failing test with its output as verdictLine says it on any
		// red, and the readers' refusal after it, so neither hides the other. Run one after another, as the runner's
		// go-test verb runs them, a red in Tests stops the whole-tree job before it starts, and the gated tests it
		// never ran refused the job with eight packages named failed and none of their output said (J-9rpd52j).
		if verdict.refused != "" || verdict.failed() || (verdict.race != nil && verdict.race.failed()) {
			// Ignored: a red verdict's code is 1, which the readers' refusal returns in any case.
			verdictLine(job.tree, gated.covered, verdict, "shared uid, "+job.cacheSaid(), previousSkips{})
		}
		fmt.Fprintf(job.errorStream, "steward: %v\n", proveError)
		return "", 1
	}
	code, where := verdictLine(job.tree, gated.covered, verdict, "shared uid, "+job.cacheSaid(),
		readGateSkips(job.rerunRecordDirectory()))
	if code != 0 {
		return "", code
	}
	// Asked once the verdict is green, so a red test, or a job stopped at one, which leaves a reader no log, is said as
	// itself rather than as the log it left none of.
	if unprovenError := job.readers.wholeTreeUnprovenError(); unprovenError != nil {
		fmt.Fprintf(job.errorStream, "steward: %v\n", unprovenError)
		return "", 1
	}
	// Kept for the next job only once the whole job passes (keepPassedSkips): a job whose checks then refuse never
	// lands, so its skips are no count a later job may read a jump against.
	job.passedSkips = &gateSkips{Skipped: len(testsNamed(verdict.skipped)), Merge: job.merge}
	// A test that wrote into the copied tree saved its key with an input the next job's fresh tree won't have, so every
	// package reading what it moved reruns on every landing after (#d49qcjg): the landing is refused, naming the paths.
	if len(moved) > 0 {
		fmt.Fprintf(job.errorStream, "steward: the tests moved %d path(s) of the copied tree off its stamp, so "+
			"nothing integrates: %s\n", len(moved), strings.Join(moved, ", "))
		return "", 1
	}
	tested := testedNamed(gated.covered) + " " + where
	job.ran = append(job.ran, tested)
	return tested, 0
}
