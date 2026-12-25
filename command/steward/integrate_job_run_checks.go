package main

import (
	"bufio"
	"context"
	"fmt"
	"slices"
	"time"
)

// fillIsolatesNothing is why a fill skips the unit isolation, which isolates the rules a merge changes against main,
// its first parent: a fill judges main's tip itself and changes nothing of its own, and the tip it runs at was
// isolated when it landed. Loom's runner copies a fill's history shallow at the tip, so the tip has no first parent
// there to read, and reading one refused every fill's checks (J-kexdjp4, #e94a6r4). A candidate's merge always has its
// first parent, main, in its history, since the preflight refuses a merge whose first parent isn't the commit the job
// runs at.
const fillIsolatesNothing = "a fill judges main's own tip, which changes nothing of its own"

// goVerdictsOnly is why a fill or a proof leaves out the Linux types, the documentation, cohere on the tree and the
// Swift package's tests (#macprove): each exists for the Go tests' verdicts, which Shackler's integration replays, and
// none of the four is in the verdict cache, while the integration still runs all four. A cold Swift suite on a pool Mac
// ran past its own 45 minutes, and a red verify keeps nothing, so Sun2's seed J-24xtm8v kept none of 10,436 Go passes.
const goVerdictsOnly = "a fill or a proof records the Go tests' verdicts alone, and the integration runs it"

// integrateJobCheckNames are the checks the job runs, each a step of its own (cohereProject, checkStep), by the name
// its account lines say: go vet, the rule CPU budget, the unit isolation of the rules the landing changes, cohere on
// the tree and the types for Linux before the tests, which read nothing the tests leave (#1j7qd09), and the
// documentation and the Swift package's tests after them. Those two read nothing the Go tests write either, and are
// minutes of their own whenever their keys move, and the types for Linux are a minute of CPU, so each of the three runs
// on a goroutine of its own that its step waits for (besideCheckNames): the types for Linux beside the checks before
// them, from the moment go vet starts, the documentation beside the tests from the moment the tests step starts, and
// the Swift tests at their own step, since the Go tests went red beside them (J-q8kt0sg, besideStartedNames).
var integrateJobCheckNames = []string{"vet", "rule-cpu", "isolation", "self-check", "linux-types", "documentation",
	"swift-tests"}

// checkVerifyName is the name the report has for the check named name, which schema 7's failedStep names a check that
// refused by (reportFailedChecks) and its output is kept by (checkOutputs): its name in verify, or, for the two verify
// has no part for, the Swift tests' swiftTests and the Linux types' linuxTypes.
func checkVerifyName(name string) string {
	return map[string]string{"vet": "vet", "linux-types": "linuxTypes", "rule-cpu": "ruleCpu",
		"isolation": "isolation", "self-check": "selfCheck", "documentation": "documentation",
		"swift-tests": "swiftTests"}[name]
}

// checkSkipped is why the job skips the check named name, empty when it runs it: the unit isolation on a fill
// (fillIsolatesNothing), and on a fill or a proof the Linux types, the documentation, cohere on the tree and the Swift
// package's tests (goVerdictsOnly).
func (job *integrateJobRun) checkSkipped(name string) string {
	switch {
	case name == "isolation" && job.options.Fill:
		return fillIsolatesNothing
	case slices.Contains([]string{"linux-types", "documentation", "self-check", "swift-tests"}, name) &&
		(job.options.Fill || job.options.Proof != ""):
		return goVerdictsOnly
	}
	return ""
}

// check runs the check named name here, through the gate's own function and in its environment: go vet, the rule CPU
// budget, the unit isolation of the rules the landing changes, or cohere on the tree, on the cohere cache the runner
// keeps when it declares one (linkCohereCache); the types for Linux, which ran beside those, the documentation, which
// ran beside the tests, and the Swift package's tests, which start at their step, it collects (collectBeside). share is
// a step's environment, a pool token's or the whole box's. It returns what the gate's account says of the check, empty
// when it checked nothing, and its exit code. A check that says it ran here, passed or refused, keeps its seconds in
// part, schema 5's verify's; one the tree lacks, or one the replay store replayed, leaves part unset, never 0. What the
// check printed and said is kept on the job by its name in verify for the report once it ends (checkOutputs), which it
// writes to the terminal as well.
func (job *integrateJobRun) check(name string, share func(string) []string) (string, int) {
	if slices.Contains(besideCheckNames, name) {
		return job.collectBeside(name, share)
	}
	output := &checkOutput{}
	// part is where verify keeps the check's seconds, nil for the self-check, whose parts, its build, its run and its
	// summaries, it times apart (verifySelfCheck), so the cache link before them is in no part.
	var part **float64
	var run func() (int, string, bool)
	switch name {
	case "vet":
		part = &job.verify.Vet
		run = func() (int, string, bool) {
			covered, readGatedWorkspaceError := readGatedWorkspace(job.tree)
			if readGatedWorkspaceError != nil {
				fmt.Fprintf(job.errorStream, "steward: reading the modules to vet: %v\n", readGatedWorkspaceError)
				return 1, "", false
			}
			return goVet(context.Background(), job.tree, covered.Patterns(), gateEnvironment(share("go vet")),
				output), "go vet", true
		}
	case "rule-cpu":
		part = &job.verify.RuleCpu
		run = func() (int, string, bool) {
			code, ran := checkRuleCpu(job.tree,
				func() []string { return gateEnvironment(share("the rule CPU budget check")) }, output)
			return code, map[bool]string{true: "the rule CPU budget"}[ran], ran
		}
	case "isolation":
		part = &job.verify.Isolation
		run = func() (int, string, bool) {
			code, ran, said := checkUnitIsolation(job.tree, job.merge,
				func() []string { return gateEnvironment(share("the unit isolation")) }, output)
			return code, map[bool]string{true: said}[ran], ran
		}
	case "self-check":
		run = func() (int, string, bool) {
			// Before the tests, its caches withdrawn from the tree once it ends (withdrawCohereCaches), so the cache
			// the runner keeps is never what a test reads, and the tree the tests run on is the one the copy stamped.
			absent := job.absentCohereCacheFolders()
			code := job.linkCohereCache()
			ran, cohere := false, cohereRan{}
			if code == 0 {
				enginesBefore, started := job.swiftEngineLayerBefore(swiftEngineSelfCheck), time.Now()
				code, ran, cohere = checkCohere(job.tree, gateCohereArguments,
					func() []string { return gateEnvironment(share("building cohere")) },
					func() []string { return gateEnvironment(share("cohere on the tree")) }, output)
				job.verifySelfCheck(cohere)
				job.selfCheckRecords = cohere.records
				if ran {
					// Said on a refusal too, whose seconds the compile is as much a part of.
					job.saySwiftEngines(enginesBefore, started, swiftEngineSelfCheck)
				}
			}
			if withdrawCode := job.withdrawCohereCaches(absent); code == 0 {
				code = withdrawCode
			}
			return code, map[bool]string{true: "cohere on the tree, 0 findings and no gaps"}[ran && code == 0], ran
		}
	default:
		fmt.Fprintf(job.errorStream, "steward: the job has no check named %s\n", name)
		return "", 1
	}
	started := time.Now()
	code, said, ranHere := 0, "", false
	job.keepingJobErrors(output, func() { code, said, ranHere = run() })
	if part != nil && ranHere {
		*part = reportSeconds(time.Since(started))
	}
	return job.checkEnded(name, output, code, said)
}

// checkEnded keeps what the check named name left once it ended, here or beside the steps: output, what it printed and
// said, by its name in verify (checkOutputs), whether a process held that output past its wait (heldCheck), and, its
// exit code not 0, the failed step with the check named; and on a pass what it said, which it returns, among what the
// gate ran (ran).
func (job *integrateJobRun) checkEnded(name string, output *checkOutput, code int, said string) (string, int) {
	verifyName := checkVerifyName(name)
	if job.checkOutputs == nil {
		job.checkOutputs = map[string][]byte{}
	}
	job.checkOutputs[verifyName] = output.Bytes()
	if output.Held() {
		job.heldCheck = verifyName
	}
	if code != 0 {
		// Named here, where the check refused, so the step that ends the job never has to guess which. A check whose
		// name isn't among the reader's words is said by its step alone, since any other word loses the whole report.
		job.failedStep = &reportFailedStep{Step: "checks"}
		if slices.Contains(reportFailedChecks, verifyName) {
			job.failedStep.Check = verifyName
		}
		return "", code
	}
	if said == "" {
		return "nothing here to check", 0
	}
	job.ran = append(job.ran, said)
	return said, 0
}

// keepingJobErrors runs work with the job's errorStream teed into kept (keepingErrors), and gives the job its own
// stream back once work returns. A step (step) and each of the checks keep what they said this way.
func (job *integrateJobRun) keepingJobErrors(kept *checkOutput, work func()) {
	saying := job.errorStream
	keepingErrors(kept, saying, func(teed *bufio.Writer) {
		job.errorStream = teed
		defer func() { job.errorStream = saying }()
		work()
	})
}
