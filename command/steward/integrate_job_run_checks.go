package main

import (
	"bufio"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
)

// fillIsolatesNothing is why a fill skips the unit isolation, which isolates the rules a merge changes against main,
// its first parent: a fill judges main's tip itself and changes nothing of its own, and the tip it runs at was
// isolated when it landed. Loom's runner lays a fill's history shallow at the tip, so the tip has no first parent there
// to read, and reading one refused every fill's checks (J-kexdjp4, #e94a6r4). A candidate's merge always has its first
// parent, main, in its history, since the preflight refuses a merge whose first parent isn't the commit the job runs
// at.
const fillIsolatesNothing = "a fill judges main's own tip, which changes nothing of its own"

// goVerdictsOnly is why a fill or a proof leaves out the documentation, cohere on the tree and the Swift package's
// tests (#macprove): each exists for the Go tests' verdicts, which Shackler's integration replays, and none of the
// three is in the verdict cache, while the integration still runs all three. A cold Swift suite on a pool Mac ran past
// its own 45 minutes, and a red verify keeps nothing, so Sun2's seed J-24xtm8v kept none of 10,436 Go passes.
const goVerdictsOnly = "a fill or a proof records the Go tests' verdicts alone, and the integration runs it"

// checks runs the gate's other checks here, each through the gate's own function and in its environment: go vet, the
// rule CPU budget, the unit isolation of the rules the landing changes, the documentation, replayed when its inputs
// match a pass the store recorded (integrateJobReplay), cohere on the tree, on the cohere cache the runner keeps when
// it declares one (linkCohereCache), and the Swift package's tests, replayed as the documentation is (swiftTests).
// share is a step's environment, a pool token's or the whole box's.
//
// With beforeTests, it runs those that read nothing the tests leave, which the job runs before them (#1j7qd09): go vet,
// the rule CPU budget, the unit isolation and cohere on the tree. Without, it runs the rest, after the tests: the
// documentation, whose check recaptures its examples from the lint tests' output, which Go replays from the cache the
// tests just filled (capture.ToOutput), and costs minutes run before them, and the Swift package's tests, a suite of
// minutes of its own whenever its key moves, which waits behind the Go tests as their tests do.
func (job *integrateJobRun) checks(share func(string) []string, beforeTests bool) (string, int) {
	covered, readGatedWorkspaceError := readGatedWorkspace(job.tree)
	if readGatedWorkspaceError != nil {
		fmt.Fprintf(job.errorStream, "steward: reading the modules to vet: %v\n", readGatedWorkspaceError)
		return "", 1
	}
	// timed runs one check, the account saying its seconds, and returns its exit code and what the gate's account
	// says of it, empty when it checked nothing. A check that says it ran here, passed or refused, keeps its seconds in
	// part, schema 5's verify's; one the tree lacks, or one the replay store replayed, leaves part unset, never 0. What
	// the check said of itself is kept in output beside what its commands printed.
	timed := func(name string, part **float64, output *checkOutput, check func() (int, string, bool)) (int, string) {
		started := time.Now()
		code, said, ranHere := 0, "", false
		job.keepingJobErrors(output, func() { code, said, ranHere = check() })
		elapsed := time.Since(started)
		job.say("step %s %s", name, integrateJobSeconds(elapsed))
		if part != nil && ranHere {
			*part = reportSeconds(elapsed)
		}
		return code, said
	}
	checked := []string{}
	// kept is what each check printed and said, by its name in verify, which it writes to the terminal as well, kept on
	// the job for the report once it ends (checkOutputs).
	kept := map[string]*checkOutput{"vet": {}, "ruleCpu": {}, "isolation": {}, "documentation": {}, "selfCheck": {},
		"swiftTests": {}}
	for _, check := range []struct {
		name string
		// verifyName is the check's name in verify, which schema 7's failedStep names a check that refused by, or the
		// name its output is kept by for one verify has no part for, the Swift tests' swiftTests (reportFailedChecks).
		verifyName string
		// part is where verify keeps the check's seconds, nil for the self-check, whose parts, its build, its run and
		// its summaries, it times apart (verifySelfCheck), so the cache link before them is in no part, and nil for
		// the Swift tests, since report schema 6's verify keys are fixed.
		part **float64
		// beforeTests is whether the check runs before the tests, reading nothing they leave.
		beforeTests bool
		// integrationOnly is whether only an integration runs it, never a fill or a proof (goVerdictsOnly).
		integrationOnly bool
		run             func() (int, string, bool)
	}{
		{"vet", "vet", &job.verify.Vet, true, false, func() (int, string, bool) {
			return goVet(context.Background(), job.tree, covered.Patterns(), gateEnvironment(share("go vet")),
				kept["vet"]), "go vet", true
		}},
		{"rule-cpu", "ruleCpu", &job.verify.RuleCpu, true, false, func() (int, string, bool) {
			code, ran := checkRuleCpu(job.tree,
				func() []string { return gateEnvironment(share("the rule CPU budget check")) }, kept["ruleCpu"])
			return code, map[bool]string{true: "the rule CPU budget"}[ran], ran
		}},
		{"isolation", "isolation", &job.verify.Isolation, true, false, func() (int, string, bool) {
			if job.options.Fill {
				job.say("isolation skipped: %s", fillIsolatesNothing)
				return 0, "", false
			}
			code, ran, said := checkUnitIsolation(job.tree, job.merge,
				func() []string { return gateEnvironment(share("the unit isolation")) }, kept["isolation"])
			return code, map[bool]string{true: said}[ran], ran
		}},
		{"documentation", "documentation", &job.verify.Documentation, false, true, func() (int, string, bool) {
			say := func(line string) { job.say("%s", line) }
			// Set only when the check itself ran: a replay never calls it, and a tree with no generator checked
			// nothing.
			documentationRan := false
			code, said := integrateJobReplay{directory: job.replayDirectory(), by: job.merge, say: say}.run(
				job.errorStream, "documentation", documentationKey, job.tree, func() (int, string) {
					documentationCode, documentationChecked := checkDocumentation(job.tree,
						func() []string { return gateEnvironment(share("the documentation check")) },
						kept["documentation"])
					documentationRan = documentationChecked
					return documentationCode, map[bool]string{true: "the documentation"}[documentationChecked]
				})
			return code, said, documentationRan
		}},
		{"self-check", "selfCheck", nil, true, true, func() (int, string, bool) {
			// Before the tests, its caches withdrawn from the tree once it ends (withdrawCohereCaches), so the cache
			// the runner keeps is never what a test reads, and the tree the tests run on is the one the lay stamped.
			absent := job.absentCohereCacheFolders()
			code := job.linkCohereCache()
			ran, cohere := false, cohereRan{}
			if code == 0 {
				code, ran, cohere = checkCohere(job.tree, gateCohereArguments,
					func() []string { return gateEnvironment(share("building cohere")) },
					func() []string { return gateEnvironment(share("cohere on the tree")) }, kept["selfCheck"])
				job.verifySelfCheck(cohere)
				job.selfCheckRecords = cohere.records
			}
			if withdrawCode := job.withdrawCohereCaches(absent); code == 0 {
				code = withdrawCode
			}
			return code, map[bool]string{true: "cohere on the tree, 0 findings and no gaps"}[ran && code == 0], ran
		}},
		{"swift-tests", "swiftTests", nil, false, true, func() (int, string, bool) {
			say := func(line string) { job.say("%s", line) }
			// Set only when swift test itself ran: a replay never calls it, and a tree with no Swift package tested
			// nothing.
			swiftRan := false
			code, said := integrateJobReplay{directory: job.replayDirectory(), by: job.merge, say: say}.run(
				job.errorStream, "swift-tests", job.swiftTestsKey, job.tree, func() (int, string) {
					swiftCode, swiftSaid, swiftChecked := job.swiftTests()
					swiftRan = swiftChecked
					return swiftCode, swiftSaid
				})
			return code, said, swiftRan
		}},
	} {
		if check.beforeTests != beforeTests {
			continue
		}
		if check.integrationOnly && (job.options.Fill || job.options.Proof != "") {
			job.say("%s skipped: %s", check.name, goVerdictsOnly)
			continue
		}
		output := kept[check.verifyName]
		code, said := timed(check.name, check.part, output, check.run)
		if job.checkOutputs == nil {
			job.checkOutputs = map[string][]byte{}
		}
		job.checkOutputs[check.verifyName] = output.Bytes()
		if output.Held() {
			job.heldCheck = check.verifyName
		}
		if code != 0 {
			// Named here, where the check refused, so the step that ends the job never has to guess which. A check that
			// Loom's reader takes no name for is said by its step alone, as schema 7 allows.
			job.failedStep = &reportFailedStep{Step: "checks"}
			if slices.Contains(reportFailedChecks, check.verifyName) {
				job.failedStep.Check = check.verifyName
			}
			return "", code
		}
		if said != "" {
			checked = append(checked, said)
		}
	}
	job.ran = append(job.ran, checked...)
	return strings.Join(checked, ", "), 0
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
