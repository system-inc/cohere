//go:build darwin || linux

package main

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
	"github.com/system-inc/cohere/internal/testing/executable_testing"
	"github.com/system-inc/cohere/internal/testing/needs"
	"github.com/system-inc/cohere/internal/testing/test_log"
	"github.com/system-inc/steward-go/source/gotest"
	"github.com/system-inc/steward-go/source/report"
)

// packageEnd is a package's own end in `go test -json`, which go says once its test binary has.
func packageEnd(importPath string, action string) string {
	return `{"Action":"` + action + `","Package":"` + importPath + `","Elapsed":1}` + "\n"
}

// workOpened is the line a go test opens its output with, naming its work directory, by which its logs are found.
func workOpened(work string) string {
	return `{"Action":"build-output","Output":"WORK=/work/` + work + `\n"}` + "\n"
}

// plantedRed is a test of importPath failing in its own words, and its package's end after it.
func plantedRed(importPath string) string {
	return `{"Action":"output","Package":"` + importPath + `","Test":"TestPlanted","Output":"planted: it fails\n"}` +
		"\n" + testEnd(importPath, "fail", "TestPlanted") + packageEnd(importPath, "fail")
}

// keyedRunsProof is what a proof of due's keyed runs made of a run: each refusal, the passes kept, and the reasons an
// unlogged run left.
type keyedRunsProof struct {
	refused  error
	passes   int
	unproven []string
}

// provenRuns proves due in a job of fixture's own as the account after the tests does, from tests, the run's go tests
// on either road, its verdict and reads, the logs by work directory.
func provenRuns(test *testing.T, fixture *wholeTreeJobFixture, due []dueWholeTreeReader, tests testsRun,
	verdict boxVerdict, reads map[string]map[string][]string) keyedRunsProof {
	test.Helper()
	job := fixture.job(test)
	for _, each := range due {
		if each.reader.Gate != "" && !each.race {
			job.readers.gating.keyed = map[string]whole_tree_readers.Reader{each.importPath: each.reader}
		}
	}
	logs, logsError := logsOfRunParts(tests.parts, tests.unread, reads, false)
	raceLogs, raceLogsError := logsOfRunParts(tests.parts, tests.unread, reads, true)
	gated, gatedError := gatedRunsOf(tests.parts, tests.unread, reads)
	if readError := errors.Join(logsError, raceLogsError, gatedError); readError != nil {
		test.Fatal(readError)
	}
	runs := wholeTreeRunsRead{reads: logs, raceReads: raceLogs, failed: verdict.packagesFailed, gated: gated,
		replays: wholeTreeGoReplaysOf(tests.parts), ends: wholeTreeEndsOf(tests.parts, verdict)}
	if verdict.race != nil {
		runs.raceFailed = verdict.race.packagesFailed
	}
	refused := job.proveWholeTree(fixture.readers, due, runs)
	return keyedRunsProof{refused: refused, passes: len(job.readers.passes), unproven: job.readers.unproven}
}

// scriptProof is provenRuns of output, what the tests' script printed after its marker line, read as readBoxRun reads
// it.
func scriptProof(test *testing.T, fixture *wholeTreeJobFixture, due []dueWholeTreeReader, output string,
	reads map[string]map[string][]string) (keyedRunsProof, boxVerdict) {
	test.Helper()
	said := []byte(boxMarker + "0123abcd on darwin/arm64\n" + output)
	verdict, unavailable := readBoxRun(said, nil, "the box", "0123abcd", nil)
	if unavailable != "" {
		test.Fatalf("the run gives no verdict: %s\n%s", unavailable, said)
	}
	return provenRuns(test, fixture, due, scriptTestsRun(said), verdict, reads), verdict
}

// dueCorpus is fixture's corpus due for its plain run and, after it, its -race run.
func dueCorpus(test *testing.T, fixture *wholeTreeJobFixture) (plain dueWholeTreeReader, race dueWholeTreeReader) {
	test.Helper()
	_, due, _, planError := gatedJob(test, fixture).readers.plan(fixture.readers, fixture.packages(),
		[]string{"./internal/corpus" + raceRunSeparator + "^TestAWalk$"}, fixture.build)
	if planError != nil || len(due) != 2 || due[0].race || !due[1].race {
		test.Fatalf("the plan ran %v apart (%v), want the corpus's plain run and its -race run", due, planError)
	}
	return due[0], due[1]
}

// A keyed run a red elsewhere stopped adds no refusal of its own and keeps no pass (#z66n0xj), gated or not: stopped
// before it started, stopped beside the red and named so, or stopped partway in the red's own go test, which no line
// names, its log cut short with none of the root in it. The red is the job's one failure. Under -race the same, with
// the half never printed once the plain half is red, and with a log cut short on a read its key can't vouch for.
func TestAKeyedRunARedStoppedAddsNoReasonOfItsOwn(test *testing.T) {
	test.Parallel()
	const other = "example.com/keyed/internal/other"
	module := workOpened("go-build-tests") + plantedRed(other) + boxStepMarker + "tests 1\n"
	passed := workOpened("go-build-tests") + packageEnd(other, "pass") + boxStepMarker + "tests 1\n"
	apart := boxApartMarker + "\n"
	for _, row := range []struct {
		name   string
		race   bool
		output string
	}{
		{"before it started", false, module + apart + boxStoppedMarker + wholeTreeJobStep +
			" at the first red, before it started\n" + boxStepMarker + wholeTreeJobStep + " 0\n"},
		{"beside the red", false, boxStoppedMarker + wholeTreeJobStep + " at the first red, " + other + "\n" + module +
			apart + boxStepMarker + wholeTreeJobStep + " 9 " + boxStepBeside + "\n"},
		{"partway in the red's own go test", false, passed + apart + workOpened("go-build-keyed") + plantedRed(other) +
			boxStepMarker + wholeTreeJobStep + " 9 " + boxStepBeside + "\n"},
		{"-race, its half never printed", true, module},
		{"-race, before it started", true, passed + boxRaceMarker + "\n" + workOpened("go-build-race") +
			plantedRed(other) + boxStepMarker + "race 1\n" + boxStoppedMarker + wholeTreeRaceJobStep +
			" at the first red, before it started\n" + boxStepMarker + wholeTreeRaceJobStep + " 0\n"},
		{"-race, partway in the red's own job", true, passed + boxRaceMarker + "\n" + workOpened("go-build-red") +
			plantedRed(other) + workOpened("go-build-keyed") + boxStepMarker + wholeTreeRaceJobStep + " 9 " +
			boxStepBeside + "\n"},
	} {
		for _, gated := range []bool{false, true} {
			fixture := newWholeTreeJobFixture(test)
			if gated {
				fixture = gatedFixture(test)
			}
			each, race := dueCorpus(test, fixture)
			if row.race {
				each = race
			}
			// What a log cut short holds: no read of the root yet, and one the corpus's key doesn't judge.
			reads := map[string]map[string][]string{"go-build-keyed": {fixture.corpus: {gotest.LogHeaderLine,
				"open ../../top.go", "open ../../documentation/guide.md"}}}
			proof, verdict := scriptProof(test, fixture, []dueWholeTreeReader{each}, row.output, reads)
			if proof.refused != nil || proof.passes != 0 || len(proof.unproven) != 0 {
				test.Errorf("%s, gated %t: the stopped run was refused (%v), kept %d passes and left %q unproven, "+
					"want nothing said and nothing kept", row.name, gated, proof.refused, proof.passes, proof.unproven)
			}
			failures := verdict.failureReport()
			if verdict.race != nil {
				failures += verdict.race.failureReport()
			}
			if !strings.Contains(failures, other+" TestPlanted\n    planted: it fails\n") {
				test.Errorf("%s: the run's own failure isn't said:\n%s", row.name, failures)
			}
		}
	}
}

// The library's road stops a keyed run too: its go tests after a red never start, and one the red stopped partway
// holds what it printed until then. Neither adds a reason, as on the script's road.
func TestAKeyedRunTheLibraryStoppedAddsNoReasonOfItsOwn(test *testing.T) {
	test.Parallel()
	fixture := gatedFixture(test)
	plain, race := dueCorpus(test, fixture)
	unit := func(importPath string, job string, outcome report.StepOutcome, run int) gotest.TestUnit {
		return gotest.TestUnit{Unit: report.UnitEnded{Name: importPath + job, Outcome: outcome}, Run: run,
			Package: importPath}
	}
	red := gotest.TestRun{Stream: []byte(plantedRed(fixture.other)), Work: "go-build-tests"}
	partway := gotest.TestRun{Stream: []byte(testEnd(fixture.corpus, "pass", "TestAWalk")), Work: "go-build-keyed"}
	for name, ran := range map[string]gotest.TestsRan{
		"never started": {Runs: []gotest.TestRun{red}, Red: "a planted red", Units: []gotest.TestUnit{
			unit(fixture.other, "", report.StepFailed, 0),
			unit(fixture.corpus, " "+wholeTreeJobStep, report.StepSkipped, -1)}},
		"partway": {Runs: []gotest.TestRun{red, partway}, Red: "a planted red", Units: []gotest.TestUnit{
			unit(fixture.other, "", report.StepFailed, 0),
			unit(fixture.corpus, " "+wholeTreeJobStep, report.StepSkipped, 1)}},
	} {
		tests := libraryTestsRun(ran, false, time.Second, map[string]string{})
		verdict, unavailable := libraryVerdict(ran, tests, errors.New("the go tests went red"), "the box", "commit",
			true)
		if unavailable != "" {
			test.Fatalf("%s: the run gives no verdict: %s", name, unavailable)
		}
		reads := map[string]map[string][]string{"go-build-keyed": {fixture.corpus: {gotest.LogHeaderLine,
			"open ../../top.go"}}}
		proof := provenRuns(test, fixture, []dueWholeTreeReader{plain, race}, tests, verdict, reads)
		if proof.refused != nil || proof.passes != 0 || len(proof.unproven) != 0 {
			test.Errorf("%s: the stopped runs were refused (%v), kept %d passes and left %q unproven", name,
				proof.refused, proof.passes, proof.unproven)
		}
	}
}

// A keyed run that started, wasn't stopped and ran none of its gated tests is refused naming each (#unexpl1), in a run
// that is otherwise green and in one a red elsewhere already refuses: go said its package's end, so nothing stopped it.
func TestAKeyedRunThatRanNoneStillRefusesInARedRun(test *testing.T) {
	test.Parallel()
	for name, module := range map[string]string{
		"a green run": packageEnd("example.com/keyed/internal/other", "pass"),
		"a red run":   plantedRed("example.com/keyed/internal/other"),
	} {
		fixture := gatedFixture(test)
		plain, _ := dueCorpus(test, fixture)
		output := workOpened("go-build-tests") + module + boxStepMarker + "tests 1\n" + boxApartMarker + "\n" +
			workOpened("go-build-keyed") + packageEnd(fixture.corpus, "pass") + boxStepMarker + wholeTreeJobStep +
			" 1\n"
		proof, _ := scriptProof(test, fixture, []dueWholeTreeReader{plain}, output, map[string]map[string][]string{
			"go-build-keyed": {fixture.corpus: fixture.walked()[fixture.corpus]}})
		for _, want := range []string{"TestAWalk never ran in its keyed run", "TestBWalk never ran in its keyed run"} {
			if proof.refused == nil || !strings.Contains(proof.refused.Error(), want) || proof.passes != 0 {
				test.Errorf("%s: a keyed run that ran none was refused with %v, keeping %d passes, want %q", name,
					proof.refused, proof.passes, want)
			}
		}
	}
}

// A failed keyed run's log is judged as its passing run's trim would have left it (#kfrwbwk), plain and under -race: a
// stat of the default `GOPATH` outside the module, as J-ez97r0v's failed reader made 231 times, says nothing beside the
// failing test, while a read inside the tree its key doesn't judge is still refused, alone. A run that passed is
// judged by every line of its log, so the same stat refuses it, and so it does a gated reader whose keyed run passed
// though its package failed in Tests.
func TestAFailedKeyedRunIsJudgedByTheReadsAPassingOneShows(test *testing.T) {
	test.Parallel()
	gopath := filepath.Join(resolvedTemporary(test), "home", "go")
	outside, inside := "stat "+gopath, "open ../../documentation/guide.md"
	const refusal = " read what its key can't vouch for: "
	for _, row := range []struct {
		name             string
		race, gated, red bool
		// testsRed plants the red in the corpus's Tests run, its keyed run passing.
		testsRed bool
		read     string
		refused  string
	}{
		{name: "failed, outside the module", red: true, read: outside},
		{name: "failed, inside the tree", red: true, read: inside, refused: inside},
		{name: "failed under -race, outside the module", race: true, red: true, read: outside},
		{name: "failed under -race, inside the tree", race: true, red: true, read: inside, refused: inside},
		{name: "passed, outside the module", read: outside, refused: outside},
		{name: "passed under -race, outside the module", race: true, read: outside, refused: outside},
		{name: "passed gated, failed in Tests", gated: true, testsRed: true, read: outside, refused: outside},
	} {
		fixture := newWholeTreeJobFixture(test)
		if row.gated {
			fixture = gatedFixture(test)
		}
		each, race := dueCorpus(test, fixture)
		if row.race {
			each = race
		}
		keyed := testEnd(fixture.corpus, "pass", "TestAWalk") + testEnd(fixture.corpus, "pass", "TestBWalk") +
			packageEnd(fixture.corpus, "pass")
		if row.red {
			keyed = plantedRed(fixture.corpus)
		}
		module := packageEnd(fixture.other, "pass")
		if row.testsRed {
			module = plantedRed(fixture.corpus)
		}
		output := workOpened("go-build-tests") + module + boxStepMarker + "tests 1\n"
		if row.race {
			output += boxRaceMarker + "\n" + workOpened("go-build-keyed") + keyed + boxStepMarker +
				wholeTreeRaceJobStep + " 1\n"
		} else {
			output += boxApartMarker + "\n" + workOpened("go-build-keyed") + keyed + boxStepMarker + wholeTreeJobStep +
				" 1\n"
		}
		// The read made again and again, as a test makes one, with the corpus's own walk before it.
		log := append(slices.Clone(fixture.walked()[fixture.corpus]), row.read, row.read)
		proof, verdict := scriptProof(test, fixture, []dueWholeTreeReader{each}, output,
			map[string]map[string][]string{"go-build-keyed": {fixture.corpus: log}})
		said := ""
		if proof.refused != nil {
			said = proof.refused.Error()
		}
		if row.refused == "" && said != "" {
			test.Errorf("%s: refused beside its failing test:\n%s", row.name, said)
		}
		if row.refused != "" && (!strings.Contains(said, "internal/corpus"+raceSaid(row.race)+refusal+row.refused) ||
			strings.Count(said, refusal) != 2) {
			test.Errorf("%s: said\n%s\nwant %q refused, each time it was read, and nothing else", row.name, said,
				row.refused)
		}
		if proof.passes != 0 {
			test.Errorf("%s: %d passes were kept, want none", row.name, proof.passes)
		}
		failures := verdict.failureReport()
		if verdict.race != nil {
			failures += verdict.race.failureReport()
		}
		if failing := strings.Contains(failures, "TestPlanted\n    planted: it fails\n"); failing != (row.red ||
			row.testsRed) {
			test.Errorf("%s: the failing test is said %t:\n%s", row.name, failing, failures)
		}
	}
}

// A keyed run that passed with a test skipped keeps no pass, plain or under -race, and refuses nothing (#btmw4fe): what
// made the test skip, one core among them, is in no key, so its pass would replay on a machine where the test runs. A
// subtest's skip counts as its parent's would, though its parent says it passed, and another reader's skips count for
// nothing here.
func TestAKeyedRunThatSkippedATestKeepsNoPass(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name string
		race bool
		ends string
		kept int
	}{
		{name: "every test passed", ends: "pass TestAWalk", kept: 1},
		{name: "every test passed under -race", race: true, ends: "pass TestAWalk", kept: 1},
		{name: "a test skipped", ends: "pass TestAWalk, skip TestBWalk"},
		{name: "a test skipped under -race", race: true, ends: "pass TestAWalk, skip TestBWalk"},
		{name: "a subtest skipped under -race", race: true, ends: "skip TestAWalk/on_two_cores, pass TestAWalk"},
	} {
		fixture := newWholeTreeJobFixture(test)
		each, race := dueCorpus(test, fixture)
		step, opened := wholeTreeJobStep, boxApartMarker
		if row.race {
			each, step, opened = race, wholeTreeRaceJobStep, boxRaceMarker
		}
		keyed := ""
		for end := range strings.SplitSeq(row.ends, ", ") {
			action, name, _ := strings.Cut(end, " ")
			keyed += testEnd(fixture.corpus, action, name)
		}
		output := workOpened("go-build-tests") + testEnd(fixture.other, "skip", "TestElsewhere") +
			packageEnd(fixture.other, "pass") + boxStepMarker + "tests 1\n" + opened + "\n" +
			workOpened("go-build-keyed") + keyed + packageEnd(fixture.corpus, "pass") + boxStepMarker + step + " 1\n"
		proof, _ := scriptProof(test, fixture, []dueWholeTreeReader{each}, output,
			map[string]map[string][]string{"go-build-keyed": {fixture.corpus: fixture.walked()[fixture.corpus]}})
		if proof.refused != nil || proof.passes != row.kept {
			test.Errorf("%s: kept %d passes (%v), want %d", row.name, proof.passes, proof.refused, row.kept)
		}
	}
}

// A run whose log is clean keeps its pass only when its end was read as `pass`, plain and under -race (#btmw4fe): with
// no end read, nobody can say no test skipped, and an end that says skip is a package that ran none. Neither refuses.
func TestAKeyedRunWithNoPassReadKeepsNoPass(test *testing.T) {
	test.Parallel()
	fixture := newWholeTreeJobFixture(test)
	plain, race := dueCorpus(test, fixture)
	for _, each := range []dueWholeTreeReader{plain, race} {
		due := []dueWholeTreeReader{each}
		skipped := wholeTreeEnds{plain: map[string]string{each.importPath: "skip"},
			race: map[string]string{each.importPath: "skip"}}
		for name, row := range map[string]struct {
			ends wholeTreeEnds
			kept int
		}{
			"an end read as pass": {ends: passedEnds(due), kept: 1},
			"no end read":         {},
			"an end read as skip": {ends: skipped},
		} {
			job := fixture.job(test)
			prove := job.readers.provePlain
			if each.race {
				prove = job.readers.proveRaces
			}
			refusals, proveError := prove(due, wholeTreeRunsRead{reads: fixture.walked(), raceReads: fixture.walked(),
				ends: row.ends})
			if proveError != nil || len(refusals) != 0 || len(job.readers.passes) != row.kept {
				test.Errorf("%s, -race %t: kept %d passes (%v, %q), want %d", name, each.race, len(job.readers.passes),
					proveError, refusals, row.kept)
			}
		}
	}
}

// A due run whose test passed and whose log doesn't reach its end keeps no pass and refuses the job, naming its reader,
// its plain run and its -race run alike (#r0g1nrp): the log is its header alone, which is all gotest.TestReads makes of
// an empty file, or was cut partway, every read left in it one the reader's key vouches for, or is two processes' and
// the first one's was cut. A log with its end keeps the pass. A run that failed has no end to reach, so its log
// refuses nothing beside the failing test.
func TestADueRunWhoseLogHasNoEndKeepsNoPass(test *testing.T) {
	test.Parallel()
	fixture := newWholeTreeJobFixture(test)
	plain, race := dueCorpus(test, fixture)
	whole := fixture.walked()[fixture.corpus]
	cut := whole[:len(whole)-1]
	for _, row := range []struct {
		name   string
		log    []string
		failed bool
		kept   bool
	}{
		{name: "whole", log: whole, kept: true},
		{name: "two processes', each whole", log: slices.Concat(whole, whole), kept: true},
		{name: "its header alone", log: []string{gotest.LogHeaderLine}},
		{name: "cut partway", log: cut},
		{name: "two processes', the first cut", log: slices.Concat(cut, whole)},
		{name: "two processes', the last cut", log: slices.Concat(whole, cut)},
		{name: "cut partway, its test failed", log: cut, failed: true},
	} {
		for _, each := range []dueWholeTreeReader{plain, race} {
			job := fixture.job(test)
			due, logs := []dueWholeTreeReader{each}, map[string][]string{fixture.corpus: row.log}
			runs, prove := wholeTreeRunsRead{reads: logs, ends: passedEnds(due)}, job.readers.provePlain
			if each.race {
				runs, prove = wholeTreeRunsRead{raceReads: logs, ends: passedEnds(due)}, job.readers.proveRaces
			}
			if row.failed {
				runs.failed, runs.raceFailed = []string{fixture.corpus}, []string{fixture.corpus}
			}
			refusals, proveError := prove(due, runs)
			if proveError != nil || len(refusals) != 0 || (len(job.readers.passes) == 1) != row.kept {
				test.Errorf("%s, -race %t: kept %d passes (%v, %q), want one kept: %t", row.name, each.race,
					len(job.readers.passes), proveError, refusals, row.kept)
			}
			named := "internal/corpus" + raceSaid(each.race) + " left a test log with no end"
			unproven := job.readers.wholeTreeUnprovenError()
			if wants := !row.kept && !row.failed; wants != (unproven != nil) ||
				(wants && !strings.Contains(unproven.Error(), named)) {
				test.Errorf("%s, -race %t: the job was refused with %v, want it to name %q: %t", row.name, each.race,
					unproven, named, wants)
			}
		}
	}
}

// The gate's own script, run one job after another in an integrate job, leaves the readers' runs with no end once the
// module's run is red: it names the plain one stopped before it started and never prints the -race half, and both read
// as stopped (wholeTreeEnds.stopped). With the module green each ends, and neither does.
func TestTheGatesScriptLeavesAStoppedReaderNoEnd(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate is a bash script")
	needs.Tool(test, "sha256sum", "the gate digests the toolchain with it, as the boxes do")
	// redGo names a plain run's package example.com/module and a -race one's example.com/raced, whatever it is asked.
	plain := dueWholeTreeReader{importPath: "example.com/module"}
	race := dueWholeTreeReader{importPath: "example.com/raced", race: true}
	for _, red := range []bool{true, false} {
		environment := []string{"integrateJob=1", "besideAsked=off", "wholeTreeDue=example.com/module",
			"wholeTreeExec=/usr/bin/true", "wholeTreeRaceDue=./raced@^TestA$", "wholeTreeRaceExec=/usr/bin/true"}
		if red {
			environment = append(environment, "GATE_MODULE_FAILS=1")
		}
		commit, output, gateError := gateRunWithGo(test, redGo, "./internal/edit", nil, environment...)
		if (gateError != nil) != red {
			test.Fatalf("the gate with a red module %t ended %v:\n%s", red, gateError, output)
		}
		verdict, unavailable := readBoxRun(output, gateError, "the box", commit, nil)
		if unavailable != "" {
			test.Fatalf("the gate with a red module %t gives no verdict: %s\n%s", red, unavailable, output)
		}
		ends := wholeTreeEndsOf(scriptTestsRun(output).parts, verdict)
		if ends.stopped(plain) != red || ends.stopped(race) != red {
			test.Errorf("with a red module %t the readers' runs read as stopped %t and %t, ends %+v:\n%s", red,
				ends.stopped(plain), ends.stopped(race), ends, output)
		}
		if said := boxStoppedMarker + wholeTreeJobStep + " at the first red, before it started\n"; strings.Contains(
			string(output), said) != red {
			test.Errorf("with a red module %t the script's stop line %q is wrong:\n%s", red, said, output)
		}
	}
}

// wholeTreeStoppedShell stands in for bash in a run of the due readers alone whose plain reader fails, having stated a
// path outside the module, so the script ends before its -race half: the -race reader never ran to an end.
var wholeTreeStoppedShell = strings.NewReplacer(
	`"getenv PWD" `+test_log.EndLine, `"stat /nowhere/home/go"`,
	`echo '{"Action":"pass","Package":"example.com/module/internal/reader"}'`,
	`printf '%s\n' '{"Action":"output","Package":"example.com/module/internal/reader","Test":"TestOne",'\
'"Output":"one failed\n"}'
echo '{"Action":"fail","Package":"example.com/module/internal/reader","Test":"TestOne"}'
echo '{"Action":"fail","Package":"example.com/module/internal/reader"}'`,
	`echo "`+boxRaceMarker+`"`, "exit 1",
).Replace(wholeTreeOnlyShell)

// A run of the due readers alone names its one failing reader with its failing test alone, never its reads outside the
// module, and says of a reader that red stopped that it was stopped, red and never passed, since it proved nothing.
//
// Not parallel: it sets integrateJobShellVariable, which runIntegrateJobScript reads from this process's environment.
func TestStewardWholeTreeNamesTheFailingReaderAloneAndTheStoppedAsStopped(test *testing.T) {
	needs.Tool(test, "sh", "the stand-in for bash is a shell script")
	needs.Tool(test, "git", "the proof lists the checkout's HEAD")
	tree := test.TempDir()
	commitFixture(test, tree, map[string]string{
		"go.mod":                         "module example.com/module\n\ngo 1.27\n",
		"internal/reader/reader_test.go": "package reader\n",
		"internal/racer/racer_test.go":   "package racer\n",
	})
	shell := filepath.Join(test.TempDir(), "shell")
	if writeError := executable_testing.WriteFile(shell, []byte(wholeTreeStoppedShell), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	test.Setenv(integrateJobShellVariable, shell)
	work := test.TempDir()
	stage := &wholeTreeStage{tree: tree, merge: wholeTreeCommandMerge, scratch: work, replay: test.TempDir(),
		account: func(string) {
			// The account's lines are the run's to say; the outcomes are what the test reads.
		}}
	due := []dueWholeTreeReader{
		{reader: whole_tree_readers.Reader{Directory: "internal/reader"},
			importPath: "example.com/module/internal/reader", key: strings.Repeat("d", 64)},
		{reader: whole_tree_readers.Reader{Directory: "internal/racer"},
			importPath: "example.com/module/internal/racer", key: strings.Repeat("e", 64), race: true,
			token: "./internal/racer@TestRace"},
	}
	said := []string{}
	for _, outcome := range stage.runDue(macBoxScript, "", "", due, []string{"SEEN=" + test.TempDir(),
		"TEST_WORK=" + testWorkIn(work), "COMMIT=" + wholeTreeCommandMerge}, discarded()) {
		said = append(said, outcome.line()+"\n"+outcome.failures)
	}
	want := []string{"red internal/reader: its test failed\n  example.com/module/internal/reader TestOne\n" +
		"    one failed\n  example.com/module/internal/reader\n",
		"red internal/racer -race: " + wholeTreeStoppedWhy + "\n"}
	if !slices.Equal(said, want) || len(stage.passes) != 0 {
		test.Errorf("the run's outcomes read\n%q\nwant\n%q, and no pass kept of %d", said, want, len(stage.passes))
	}
}
