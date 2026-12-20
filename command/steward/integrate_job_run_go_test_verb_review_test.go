//go:build unix

package main

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
	"github.com/system-inc/cohere/internal/testing/executable_testing"
	"github.com/system-inc/cohere/internal/testing/needs"
	"github.com/system-inc/steward-go/source/report"
)

// The verb road's checks from #854's review (#stewverb): the whole tree readers it refuses, the end each process may
// hold, a red read as red beside a refusal, one red shard among several, the preflight's hold on the work, the Swift
// shard the account's own go keeps, and the account of the logs the verb keeps none of.

// verbGate is the gate's script with the shard table table in place of its own and its recorded runs through the
// verbRunner stand-in, written for the test, its account's lane on the threads of a run that is no Preview.
func verbGate(test *testing.T, table string) string {
	test.Helper()
	return verbGateOn(test, table, ownGoLaneThreadsFor(report.RunReasonIntegrate, 0))
}

// verbGateOn is verbGate with the account's lane on lane's threads.
func verbGateOn(test *testing.T, table string, lane ownGoLaneThreads) string {
	test.Helper()
	runner := filepath.Join(test.TempDir(), "loom-job-runner")
	if writeError := executable_testing.WriteFile(runner, []byte(verbRunner), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	gate, replaceError := replacedOnce(sharedBoxGate, boxShardTableLine, table)
	if replaceError != nil {
		test.Fatal(replaceError)
	}
	throughVerb, verbError := throughGoTestVerb(gate, runner, lane)
	if verbError != nil {
		test.Fatal(verbError)
	}
	return throughVerb
}

// Under the verb a gated whole tree reader that wasn't keyed this job, its package among the tests', refuses them
// before any runs: its gate would be exported for the recorded runs, and the verb's go reads root's environment alone,
// so its tree tests would skip and the run go green without them (M2). With no verb the same reader's gate is opened
// in Tests, as before.
func TestUnderTheVerbAGatedReaderNotKeyedRefusesTheTests(test *testing.T) {
	test.Parallel()
	readers := []whole_tree_readers.Reader{
		{Directory: "internal/go_language/load", Keyed: true, Gate: "COHERE_TREE_TESTS",
			GatedTests: []string{"TestATreeTest"}},
	}
	job := &integrateJobRun{tree: "/scratch/tree", scratch: "/scratch", git: "/developer/usr/bin/git",
		errorStream: discarded()}
	job.readers = job.newWholeTreeStage()
	script, scriptError := job.gateScript()
	if scriptError != nil {
		test.Fatal(scriptError)
	}
	packages := []string{"github.com/system-inc/cohere/internal/edit",
		"github.com/system-inc/cohere/internal/go_language/load"}
	opened, _, openedError := job.testsGated(readers, packages, script, macBoxWholeTreeLine, nil)
	if openedError != nil || !strings.Contains(opened, "testsGates='COHERE_TREE_TESTS=1'") {
		test.Fatalf("with no verb the gate wasn't opened in Tests (%v)", openedError)
	}
	job.goTestRunner = goTestRunner
	verbScript, verbError := job.gateScript()
	if verbError != nil {
		test.Fatal(verbError)
	}
	gated, _, gatedError := job.testsGated(readers, packages, verbScript, macBoxWholeTreeLine, nil)
	if gatedError == nil || !strings.Contains(gatedError.Error(), "COHERE_TREE_TESTS") ||
		!strings.Contains(gatedError.Error(), "internal/go_language/load") {
		test.Errorf("under the verb a gated reader not keyed returned a script (%v):\n%s", gatedError,
			firstLine(gated))
	}
	// One whose package the tests don't hold runs nothing through the verb, so nothing is refused.
	if _, _, unlistedError := job.testsGated(readers, packages[:1], verbScript, macBoxWholeTreeLine,
		nil); unlistedError != nil {
		test.Errorf("under the verb a gated reader the tests don't hold refused them: %v", unlistedError)
	}
}

// Under the verb every whole tree reader whose tests would run in the recorded runs is named before any test, so the
// job refuses: a keyed reader that failed closed into Tests, a gated one not keyed, and a keyed reader's -race token
// left in the -race run. A reader keyed this job, a gated one keyed this job, whose package stays in Tests with its
// gate unset, and a reader that is never keyed are not.
func TestUnderTheVerbTheReadersThatWouldRunInTheRecordedRunsAreNamed(test *testing.T) {
	test.Parallel()
	const module = "github.com/system-inc/cohere/"
	census := whole_tree_readers.Reader{Directory: "internal/go_language/project/own_census", Keyed: true}
	load := whole_tree_readers.Reader{Directory: "internal/go_language/load", Keyed: true, Gate: "COHERE_TREE_TESTS"}
	sizes := whole_tree_readers.Reader{Directory: "internal/testing/guard/file_size"}
	readers := []whole_tree_readers.Reader{census, load, sizes}
	for _, row := range []struct {
		name     string
		packages []string
		races    []string
		gated    map[string]whole_tree_readers.Reader
		named    []string
	}{
		{name: "every reader keyed", packages: []string{module + "internal/edit", module + load.Directory,
			module + sizes.Directory}, gated: map[string]whole_tree_readers.Reader{module + load.Directory: load}},
		{name: "a keyed reader failed closed", packages: []string{module + census.Directory},
			named: []string{census.Directory + " in Tests"}},
		{name: "a gated reader not keyed", packages: []string{module + load.Directory},
			named: []string{load.Directory + " in Tests"}},
		{name: "a keyed reader's -race token left", races: []string{"./" + load.Directory + "@TestRaced"},
			gated: map[string]whole_tree_readers.Reader{module + load.Directory: load},
			named: []string{load.Directory + " under -race"}},
	} {
		named := wholeTreeReadersInRecordedRuns(readers, row.packages, row.races, row.gated)
		if len(named) != len(row.named) {
			test.Errorf("%s: named %q, want %q", row.name, named, row.named)
			continue
		}
		for index, want := range row.named {
			if !strings.HasPrefix(named[index], want) {
				test.Errorf("%s: named %q, want it opening %q", row.name, named[index], want)
			}
		}
	}
}

// The whole tree readers never keyed, which the verb road lets run in the recorded runs, are the size guard and
// library_entry. The size guard's walk passes over every directory whose name begins with a dot and over the
// TypeScript submodule, the two parts of the tree the verb's copy holds otherwise than the copied tree. library_entry
// reads the root by one stat (#y9x94tc) and walks nothing: build_inputs.Record reads the packages the builds of its
// host and command/cohere read, none in a dot directory and none of the submodule's testdata, which the verb's copy
// leaves out. A reader added unkeyed has to be weighed here first.
func TestTheVerbRoadLetsOnlyTheWeighedReadersRunUnkeyed(test *testing.T) {
	test.Parallel()
	unkeyed := []string{}
	for _, reader := range whole_tree_readers.Readers {
		if !reader.Keyed {
			unkeyed = append(unkeyed, reader.Directory)
		}
	}
	if !slices.Equal(unkeyed, []string{"internal/testing/guard/file_size", "internal/testing/library_entry"}) {
		test.Errorf("the unkeyed whole tree readers are %q, want the size guard and library_entry", unkeyed)
	}
}

// Steward marks the verb's end it was handed close-on-exec as it takes it (S1), so no child it starts holds it, the
// checks', git's and cohere's among them; only the tests' script is handed it. An end whose close-on-exec is cleared,
// as one inherited from the runner is, reaches no child once taken.
func TestTheVerbsEndStewardTakesReachesNoChildItStarts(test *testing.T) {
	test.Parallel()
	stat := needs.Tool(test, "stat", "the child stats the end's descriptor, which it holds only when inherited")
	reader, writer, pipeError := os.Pipe()
	if pipeError != nil {
		test.Fatal(pipeError)
	}
	defer reader.Close() // Ignored: the test reads nothing more of it
	defer writer.Close() // Ignored: the taken end is closed on its own below
	// Duplicated with no close-on-exec under the fork lock, as the runner hands it, and taken under it, so no child of
	// another test inherits it in between.
	syscall.ForkLock.Lock()
	number, duplicateError := syscall.Dup(int(writer.Fd()))
	var taken *os.File
	if duplicateError == nil {
		taken = takeRunnerEnd(number, "the runner's go-test verb's end")
	}
	syscall.ForkLock.Unlock()
	if duplicateError != nil {
		test.Fatal(duplicateError)
	}
	defer taken.Close() // Ignored: the end is the test's own and nothing reads it after
	// stat, which opens nothing of its own before it reads the descriptor: a shell keeps descriptors of its own from 10
	// up, so a shell's redirection to the end's number could reach one of the shell's in its place.
	child := exec.Command(stat, "/dev/fd/"+strconv.Itoa(number))
	if output, childError := child.CombinedOutput(); childError == nil {
		test.Errorf("a child steward started reached the verb's end at %d:\n%s", number, output)
	}
}

// In the tests' script the verb's end is held at goTestEndInScript and lent at 3 to the verb's own call alone (S1):
// the runner reaches it, and a go the script starts, the pinned toolchain's in goroot's bin, holds it at neither
// descriptor, so no test, listing or reader binary, the merge's own code, can ask the verb. Before, the end stood at 3
// for every command the script started.
func TestInTheTestsScriptOnlyTheVerbsCallHoldsTheEnd(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the tests' script runs in bash")
	stand := filepath.Join(test.TempDir(), "bin")
	if makeError := os.Mkdir(stand, 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	records := filepath.Join(stand, "records")
	goStandIn := "#!/bin/sh\n" +
		"! { printf go >&3; } 2>/dev/null || echo 'go held 3' >> " + shellQuoted(records) + "\n" +
		"! { printf go >&" + strconv.Itoa(goTestEndInScript) + "; } 2>/dev/null || echo 'go held the end' >> " +
		shellQuoted(records) + "\n"
	runner := filepath.Join(stand, "loom-job-runner")
	runnerStandIn := "#!/bin/sh\nprintf verb >&\"$" + goTestFileVariable + "\"\n" +
		"! { true >&" + strconv.Itoa(goTestEndInScript) + "; } 2>/dev/null || " +
		"echo 'the runner held the end twice' >> " + shellQuoted(records) + "\n"
	for place, contents := range map[string]string{filepath.Join(stand, "go"): goStandIn, runner: runnerStandIn} {
		if writeError := executable_testing.WriteFile(place, []byte(contents), 0o755); writeError != nil {
			test.Fatal(writeError)
		}
	}
	reader, writer, pipeError := os.Pipe()
	if pipeError != nil {
		test.Fatal(pipeError)
	}
	defer reader.Close() // Ignored: the test has read what it reads, and the pipe goes with it
	defer writer.Close() // Ignored: closed already once the script ended, or the test failed before
	environment := append(slices.DeleteFunc(os.Environ(), func(variable string) bool {
		return strings.HasPrefix(variable, "LOOM_") || strings.HasPrefix(variable, "PATH=") ||
			strings.HasPrefix(variable, integrateJobShellVariable+"=")
	}), "PATH="+stand+":/usr/bin:/bin")
	handedEnvironment, handed := (&integrateJobRun{goTestEnd: writer}).goTestHanded(environment)
	script := "set -euo pipefail\ngoroot=" + shellQuoted(filepath.Dir(stand)) + "\n" +
		goTestVerbBlock(runner, "", "", nil, ownGoLaneThreadsFor("", 0)) + sharedBoxRunnerVariablesBlock +
		"go probe\ngoTestVerb probe\n"
	output, runError := runIntegrateJobScriptHanding(test.TempDir(), script, nil, withTestsKept(handedEnvironment),
		handed,
		discarded())
	if runError != nil {
		test.Fatalf("the script failed (%v):\n%s", runError, output)
	}
	if closeError := writer.Close(); closeError != nil {
		test.Fatal(closeError)
	}
	reached, readError := io.ReadAll(reader)
	if readError != nil || string(reached) != "verb" {
		test.Errorf("the end read %q (%v), want the verb's call alone", reached, readError)
	}
	if held := string(readMaybeMissing(test, records)); held != "" {
		test.Errorf("a command other than the verb's call held the end:\n%s", held)
	}
}

// A test that fails through the verb reads red, the test named, and no refusal (S2). A run in which the verb refused
// one call and a test failed in another reads red too, naming the failing test and the refusal both, so neither the
// red nor the road's failure hides the other.
func TestARedTestThroughTheVerbReadsRedNamingItBesideAnyRefusal(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate is a bash script")
	needs.Tool(test, "sha256sum", "the gate digests the toolchain with it, as the boxes do")
	for _, row := range []struct {
		name        string
		packages    []string
		environment []string
		refused     bool
	}{
		{name: "a red test", packages: []string{"./..."},
			environment: []string{"VERB_FAILS=example.com/module TestPlantedFailure"}},
		{name: "a red test and a refusal", packages: []string{"example.com/module/plain",
			"example.com/module/sharded"}, environment: []string{"VERB_FAILS=example.com/module/plain " +
			"TestPlantedFailure", "VERB_REFUSES=GoTestBusy", "VERB_REFUSES_ON=TestTwo"}, refused: true},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			calls, head, output, gateError := verbGateRun(test, verbGate(test, verbShardTable), "", row.packages,
				row.environment)
			if gateError == nil {
				test.Fatalf("a red through the verb ended green, calling\n%s\n%s", calls, output)
			}
			verdict, unavailable := readBoxRun(output, gateError, "the box", head, nil)
			report := verdict.failureReport()
			if unavailable != "" || !verdict.failed() || verdict.refused != "" ||
				!strings.Contains(report, "TestPlantedFailure") {
				test.Fatalf("a red through the verb read as unavailable %q, failed %v, refused %q, report:\n%s\n%s",
					unavailable, verdict.failed(), verdict.refused, report, output)
			}
			if named := strings.Contains(report, "GoTestBusy"); named != row.refused {
				test.Errorf("the red's report names the refusal %t, want %t:\n%s", named, row.refused, report)
			}
		})
	}
}

// One shard that fails through the verb fails its package's job and the run, while every other shard still runs, one
// after another (S3): the shards are waited for in series and a red one is remembered.
func TestOneRedShardThroughTheVerbFailsTheRunAndTheOthersStillRun(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate is a bash script")
	needs.Tool(test, "sha256sum", "the gate digests the toolchain with it, as the boxes do")
	calls, head, output, gateError := verbGateRun(test, verbGate(test, verbShardTable), "",
		[]string{"example.com/module/plain", "example.com/module/sharded"},
		[]string{"VERB_FAILS=example.com/module/sharded TestTwo"})
	want := []string{"example.com/module/plain fd=3", "-run=^(TestOne|TestThree)$ example.com/module/sharded fd=3",
		"-run=^(TestTwo|TestFour)$ example.com/module/sharded fd=3"}
	if got := strings.Split(strings.TrimSpace(calls), "\n"); !slices.Equal(got, want) {
		test.Errorf("the gate called\n%s\nwant every shard, one after another\n%s", strings.Join(got, "\n"),
			strings.Join(want, "\n"))
	}
	if gateError == nil || !strings.Contains(string(output), boxStepMarker+"sharded:example.com/module/sharded ") {
		test.Fatalf("a red shard ended the run %v:\n%s", gateError, output)
	}
	verdict, unavailable := readBoxRun(output, gateError, "the box", head, nil)
	if unavailable != "" || !strings.Contains(verdict.failureReport(), "TestTwo") {
		test.Errorf("a red shard read as unavailable %q, report:\n%s", unavailable, verdict.failureReport())
	}
}

// verbLanes is what the verb's stand-ins said of a run, calls, by lane: each call of the verb, each run of the
// account's own go, and every other line, a meeting's or a run's threads, each in the order said.
func verbLanes(calls string) ([]string, []string, []string) {
	verb, account, said := []string{}, []string{}, []string{}
	for _, line := range strings.Split(strings.TrimSpace(calls), "\n") {
		switch {
		case strings.HasSuffix(line, " fd=3"):
			verb = append(verb, line)
		case strings.HasPrefix(line, "the account's go "):
			account = append(account, line)
		case line != "":
			said = append(said, line)
		}
	}
	return verb, account, said
}

// internal/driver's darwin pin, whose real Swift tests read the Swift toolchain's key and the installed Swift set,
// which the verb's environment can't carry, runs on the account's own go beside the verb, unrecorded, with today's
// environment, and never holds the verb's end; the package's other shards go through the verb.
func TestUnderTheVerbTheSwiftPinRunsOnTheAccountsOwnGo(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate is a bash script")
	needs.Tool(test, "sha256sum", "the gate digests the toolchain with it, as the boxes do")
	row, pin, rowError := goTestVerbSwiftShard()
	if rowError != nil {
		test.Fatal(rowError)
	}
	pinned := strings.Fields(strings.NewReplacer("^(", "", ")$", "", "|", " ").Replace(pin))
	listed := slices.Concat([]string{"TestDriverOne", "TestDriverTwo"}, pinned)
	calls, head, output, gateError := verbGateRun(test, verbGate(test, "shardTable='"+row+"'"), "",
		[]string{goTestVerbSwiftPackage}, []string{"VERB_LISTED=" + strings.Join(listed, " "),
			"VERB_ACCOUNT_RUN=" + pin})
	if gateError != nil {
		test.Fatalf("the driver's shards failed (%v), calling\n%s\n%s", gateError, calls, output)
	}
	// The two lanes run at once, so each is held to its own calls.
	verb, account, other := verbLanes(calls)
	wantVerb := []string{"-run=^(TestDriverOne)$ " + goTestVerbSwiftPackage + " fd=3",
		"-run=^(TestDriverTwo)$ " + goTestVerbSwiftPackage + " fd=3"}
	wantAccount := []string{"the account's go ran " + pin + " " + goTestVerbSwiftPackage}
	if !slices.Equal(verb, wantVerb) || !slices.Equal(account, wantAccount) || len(other) > 0 {
		test.Errorf("the driver's shards called\n%s\nwant through the verb\n%s\nand on the account's go\n%s",
			calls, strings.Join(wantVerb, "\n"), strings.Join(wantAccount, "\n"))
	}
	verdict, unavailable := readBoxRun(output, gateError, "the box", head, nil)
	if unavailable != "" || verdict.failed() || verdict.shardRefusal() != "" {
		test.Errorf("the driver's shards read as %q, failed %v, shards %q:\n%s", unavailable, verdict.failed(),
			verdict.shardRefusal(), output)
	}
	if said := goTestVerbUnrecordedSaid([]string{goTestVerbSwiftPackage}); !strings.Contains(said,
		goTestVerbSwiftPackage) || goTestVerbUnrecordedSaid([]string{"example.com/module"}) != "" {
		test.Errorf("the account says %q of the driver's unrecorded shard", said)
	}
}

// The preflight holds the commit the verb tests, LOOM_GO_TEST_TREE, to the proof's merge before any test once the job
// is handed the verb (road (c) by commit on #stewverb). The runner copies no `.git` into the work, as J-4e4d856's had
// none. A job whose tree is the merge is tested through the verb, its tests' script calling goTestVerb, and its
// account says what the verb keeps no log of (S5), even with its work at another commit, since the work isn't what the
// verb tests. A tree at the base (Loom's fourth mutant), or none named, refuses in the preflight, naming the commits,
// and no test runs.
func TestAProofHandedTheVerbHoldsItsTreeToItsMergeBeforeAnyTest(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name string
		// work is the job's commit, its LOOM_JOB_COMMIT, and tree the verb's, its LOOM_GO_TEST_TREE, each read from
		// the fixture's merge and base.
		work, tree func(merge string, base string) string
		// refused is what the refusal says, with the commits it names, empty when the job is tested.
		refused func(merge string, base string) []string
	}{
		{name: "a tree at the merge", work: func(merge string, _ string) string { return merge },
			tree: func(merge string, _ string) string { return merge }},
		{name: "a tree at the merge, the work at the base", work: func(_ string, base string) string { return base },
			tree: func(merge string, _ string) string { return merge }},
		{name: "a tree at the base", work: func(merge string, _ string) string { return merge },
			tree: func(_ string, base string) string { return base },
			refused: func(merge string, base string) []string {
				return []string{"the runner's go-test verb tests " + base, "the job judges " + merge}
			}},
		{name: "no tree named", work: func(merge string, _ string) string { return merge },
			tree: func(string, string) string { return "" },
			refused: func(merge string, _ string) []string {
				return []string{goTestTreeVariable + " is unset", "the job judges " + merge}
			}},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			merge := fixture.merged()
			runner := filepath.Join(test.TempDir(), "loom-job-runner")
			if writeError := executable_testing.WriteFile(runner, []byte(verbRunner), 0o755); writeError != nil {
				test.Fatal(writeError)
			}
			end, openError := os.OpenFile(filepath.Join(test.TempDir(), "end"), os.O_CREATE|os.O_WRONLY, 0o600)
			if openError != nil {
				test.Fatal(openError)
			}
			defer end.Close() // Ignored: the job wrote nothing to it, and the test reads nothing of it
			fixture.handed = []*os.File{end}
			base := fixture.git(fixture.worktree("a"), "rev-parse", merge+"^1")
			ran := fixture.runJob([]string{"--task", fixtureTask}, append(
				fixture.judging(report.RunReasonPreview, merge),
				integrateJobCommitVariable+"="+row.work(merge, base),
				goTestFileVariable+"=3",
				goTestTreeVariable+"="+row.tree(merge, base),
				goTestRunnerVariable+"="+runner,
			)...)
			if _, statError := os.Lstat(filepath.Join(fixture.job, ".git")); !errors.Is(statError, fs.ErrNotExist) {
				test.Fatalf("the job's work holds a `.git` (%v), and the runner copies none", statError)
			}
			script := string(readMaybeMissing(test, filepath.Join(fixture.replies, "tests.script")))
			if row.refused != nil {
				refused := row.refused(merge, base)
				if ran.exit == 0 || script != "" || !strings.Contains(ran.errors, "so no test runs") {
					test.Errorf("%s exited %d, its tests' script %d bytes:\n%s", row.name, ran.exit, len(script),
						ran.errors)
				}
				for _, said := range refused {
					if !strings.Contains(ran.errors, said) {
						test.Errorf("%s: the refusal doesn't say %q:\n%s", row.name, said, ran.errors)
					}
				}
				return
			}
			if ran.exit != 0 || !strings.Contains(script, "goTestModule \"$@\"") ||
				!strings.Contains(script, shellQuoted(runner)) {
				test.Fatalf("a job at the merge exited %d, its tests' script through the verb %t:\n%s", ran.exit,
					strings.Contains(script, "goTestVerb"), ran.errors)
			}
			for _, said := range goTestVerbLogsUnread {
				if !strings.Contains(ran.errors, integrateJobAccount+said) {
					test.Errorf("the account doesn't say %q:\n%s", said, ran.errors)
				}
			}
		})
	}
}

// The packages the verb can't carry are the ones the census named (#hfd5x1y): internal/driver's Swift pin, whose tests
// read what the verb's environment can't carry, and the two whose tests read the module's git, which the verb's copy
// lacks, TestSetsAtACommitMatchTheTree, which would skip green, and TestNoGplFileIsTracked, which would fail red. Each
// whole one is no race token, since the -race runs hand none to the account's go. And under the verb the module's run
// hands those two to the account's own go, beside the verb, and every other package to the verb.
func TestTheVerbsUncarriedPackagesAreTheOnesTheCensusNamed(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate is a bash script")
	needs.Tool(test, "sha256sum", "the gate digests the toolchain with it, as the boxes do")
	const module = "github.com/system-inc/cohere/"
	named := []string{}
	for _, uncarried := range goTestVerbUncarried {
		named = append(named, uncarried.importPath+map[bool]string{true: " darwin pin", false: ""}[uncarried.darwinPin])
	}
	if want := []string{module + "internal/driver darwin pin", module + "internal/release/changelog",
		module + "internal/release/notices"}; !slices.Equal(named, want) {
		test.Errorf("the verb can't carry %q, want the census's %q", named, want)
	}
	for _, whole := range goTestVerbUncarriedPackages() {
		for _, raced := range raceGated {
			if module+raced.directory == whole {
				test.Errorf("%s, which the account's go runs whole, is a race token the verb would run", whole)
			}
		}
	}
	whole := goTestVerbUncarriedPackages()
	calls, head, output, gateError := verbGateRun(test, verbGate(test, verbShardTable), "",
		append([]string{module + "internal/edit"}, whole...),
		[]string{"VERB_ACCOUNT_PACKAGES=" + strings.Join(whole, " ")})
	if gateError != nil {
		test.Fatalf("the module's run failed (%v), calling\n%s\n%s", gateError, calls, output)
	}
	want := []string{module + "internal/edit fd=3", "the account's go ran " + strings.Join(whole, " ")}
	if got := strings.Split(strings.TrimSpace(calls), "\n"); !slices.Equal(got, want) {
		test.Errorf("the module's run called\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	verdict, unavailable := readBoxRun(output, gateError, "the box", head, nil)
	if unavailable != "" || verdict.failed() || verdict.packagesPassed != 3 {
		test.Errorf("the module's run read as %q, failed %v, %d passed:\n%s", unavailable, verdict.failed(),
			verdict.packagesPassed, output)
	}
	said := goTestVerbUnrecordedSaid(append([]string{module + "internal/edit"}, whole...))
	for _, uncarriedPackage := range whole {
		if !strings.Contains(said, uncarriedPackage+", since ") {
			test.Errorf("the account doesn't name %s with why: %q", uncarriedPackage, said)
		}
	}
}

// verbLaneRun runs the gate through the verb with internal/driver's row alone as its shard table, its listing two
// tests and the Swift pin's, its account's lane on lane's threads, handed packages and races, its account's own go
// keeping the pin, its stand-ins meeting as meets pairs them (verbMeet) and environment beside. It returns the pin's
// run, what the stand-ins said, the tree's commit, the output and how the gate ended.
func verbLaneRun(test *testing.T, lane ownGoLaneThreads, races string, packages []string, meets string,
	environment ...string,
) (string, string, string, []byte, error) {
	test.Helper()
	row, pin, rowError := goTestVerbSwiftShard()
	if rowError != nil {
		test.Fatal(rowError)
	}
	pinned := strings.Fields(strings.NewReplacer("^(", "", ")$", "", "|", " ").Replace(pin))
	module, _ := strings.CutSuffix(goTestVerbSwiftPackage, "/internal/driver")
	calls, head, output, gateError := verbGateRun(
		test,
		verbGateOn(test, "shardTable='"+row+"'", lane),
		races,
		packages,
		append([]string{"VERB_LISTED=" + strings.Join(slices.Concat([]string{"TestDriverOne", "TestDriverTwo"},
			pinned), " "), "VERB_ACCOUNT_RUN=" + pin, "VERB_MODULE=" + module, "VERB_MEET=" + test.TempDir(),
			"VERB_MEETS=" + meets}, environment...),
	)
	return pin, calls, head, output, gateError
}

// Under the verb the account's own lane, the Swift pin's plain and -race runs, starts beside the verb's lane rather
// than inside its package's job (#m69cgj3): the verb's first call, the module's run, and the pin's plain run meet. Each
// lane keeps its own order, the verb's calls one after another as before and never two at once, the pin's plain run
// before its -race run, both on ownGoLaneLeast, and the shards read as they always have. The lane's CPU is
// said as a part's, so the parts' CPU summed holds it.
func TestUnderTheVerbTheAccountsLaneStartsBesideTheVerbsLane(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate is a bash script")
	needs.Tool(test, "sha256sum", "the gate digests the toolchain with it, as the boxes do")
	races := "./internal/driver"
	lane := ownGoLaneThreadsFor(report.RunReasonIntegrate, 0)
	pin, calls, head, output, gateError := verbLaneRun(test, lane, races,
		[]string{"example.com/module/plain", goTestVerbSwiftPackage}, "verb:plain plain:verb")
	if gateError != nil {
		test.Fatalf("the lanes failed (%v), calling\n%s\n%s", gateError, calls, output)
	}
	verb, account, other := verbLanes(calls)
	driver := goTestVerbSwiftPackage
	wantVerb := []string{"example.com/module/plain fd=3",
		"-run=^(TestDriverOne)$ " + driver + " fd=3", "-run=^(TestDriverTwo)$ " + driver + " fd=3",
		"-race -run=^(TestDriverOne)$ " + driver + " fd=3", "-race -run=^(TestDriverTwo)$ " + driver + " fd=3"}
	wantAccount := []string{"the account's go ran " + pin + " " + driver,
		"the account's go ran -race " + pin + " " + driver}
	if !slices.Equal(verb, wantVerb) || !slices.Equal(account, wantAccount) {
		test.Errorf("the lanes called\n%s\nwant through the verb, in order\n%s\nand on the account's go, in order\n%s",
			calls, strings.Join(wantVerb, "\n"), strings.Join(wantAccount, "\n"))
	}
	for _, want := range []string{"verb met plain", "plain met verb"} {
		if !slices.Contains(other, want) {
			test.Errorf("the stand-ins never said %q, so the lanes didn't start together:\n%s", want, calls)
		}
	}
	for _, want := range []string{"plain on " + strconv.Itoa(lane.threads) + " threads",
		"race on " + strconv.Itoa(lane.threads) + " threads"} {
		if !slices.Contains(other, want) {
			test.Errorf("the pin's runs never said %q:\n%s", want, calls)
		}
	}
	if strings.Contains(calls, "overlapped") {
		test.Errorf("two of the verb's calls ran at once:\n%s", calls)
	}
	if !strings.Contains(string(output), boxShardThreadsMarker+driver+"'s 3 shards run on root's threads through "+
		"the runner's go-test verb, and only the Swift pin on the account's lane, on "+strconv.Itoa(lane.threads)+
		" threads, "+lane.why) {
		test.Errorf("the threads marker didn't say the verb's threads:\n%s", output)
	}
	verdict, unavailable := readBoxRun(output, gateError, "the box", head, strings.Split(races, ","))
	if unavailable != "" || verdict.failed() || verdict.shardRefusal() != "" || verdict.race == nil ||
		verdict.race.failed() {
		test.Errorf("the lanes read as %q, failed %v, shards %q:\n%s", unavailable, verdict.failed(),
			verdict.shardRefusal(), output)
	}
	if !slices.ContainsFunc(readPartsCpu(output), func(part partCpu) bool { return part.name == "own-go" }) {
		test.Errorf("the account's lane said no CPU of its own:\n%s", output)
	}
}

// Within the account's lane its two runs keep the forecast's choice, as the verb's lane keeps its own one after
// another: asked beside each other, the pin's plain and -race runs meet, and asked one after another, the plain run
// meets nothing and the -race run, after it, finds it already run.
func TestTheAccountsLaneKeepsTheForecastsWay(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate is a bash script")
	needs.Tool(test, "sha256sum", "the gate digests the toolchain with it, as the boxes do")
	for _, row := range []struct {
		asked string
		want  []string
	}{
		{asked: "on", want: []string{"plain met race", "race met plain"}},
		{asked: "off", want: []string{"plain alone", "race met plain"}},
	} {
		test.Run(row.asked, func(test *testing.T) {
			test.Parallel()
			_, calls, _, output, gateError := verbLaneRun(test, ownGoLaneThreadsFor("", 0), "./internal/driver",
				[]string{goTestVerbSwiftPackage}, "plain:race race:plain", "besideAsked="+row.asked,
				"VERB_MEET_SECONDS=2")
			if gateError != nil {
				test.Fatalf("the lanes failed (%v), calling\n%s\n%s", gateError, calls, output)
			}
			_, _, other := verbLanes(calls)
			for _, want := range row.want {
				if !slices.Contains(other, want) {
					test.Errorf("asked %s, the pin's runs never said %q:\n%s", row.asked, want, calls)
				}
			}
		})
	}
}

// Off darwin the Swift pin holds on no platform the box has, so it is set aside, and the account's lane starts nothing
// and says no CPU: every shard goes through the verb.
func TestOffDarwinTheAccountsLaneRunsNothing(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate is a bash script")
	needs.Tool(test, "sha256sum", "the gate digests the toolchain with it, as the boxes do")
	_, calls, head, output, gateError := verbLaneRun(test, ownGoLaneThreadsFor("", 0), "./internal/driver",
		[]string{goTestVerbSwiftPackage}, "", "VERB_GOOS=linux")
	if gateError != nil {
		test.Fatalf("the shards failed off darwin (%v), calling\n%s\n%s", gateError, calls, output)
	}
	if _, account, _ := verbLanes(calls); len(account) > 0 || strings.Contains(string(output), "own-go") {
		test.Errorf("off darwin the account's lane ran:\n%s\n%s", calls, output)
	}
	verdict, unavailable := readBoxRun(output, gateError, "the box", head, []string{"./internal/driver"})
	if unavailable != "" || verdict.failed() || verdict.shardRefusal() != "" {
		test.Errorf("off darwin the shards read as %q, failed %v, shards %q:\n%s", unavailable, verdict.failed(),
			verdict.shardRefusal(), output)
	}
}

// The account's lane leaves the verb its own threads (Loom's answer on #m69cgj3): on a Preview Loom's body runs the
// verb on goTestVerbPreviewThreads, so the lane takes the box's cores less those, never fewer than ownGoLaneLeast, and
// on any other run the verb runs on every core, so the lane keeps ownGoLaneLeast. The pin's plain and -race runs
// beside each other share the lane's threads, half each and never fewer than ownGoLaneLeast. The job hands its own run
// reason and its box's cores to the script, and the lane's go and the threads marker both say the lane's number.
func TestTheAccountsLaneLeavesTheVerbItsOwnThreads(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		runReason report.RunReason
		cores     int
		threads   int
		together  int
	}{
		{report.RunReasonPreview, 16, 14, 7},
		{report.RunReasonPreview, 8, 6, 3},
		{report.RunReasonPreview, 4, 2, 2},
		{report.RunReasonPreview, 3, 2, 2},
		{report.RunReasonIntegrate, 16, 2, 2},
		{report.RunReasonWarm, 16, 2, 2},
	} {
		lane := ownGoLaneThreadsFor(row.runReason, row.cores)
		if lane.threads != row.threads || lane.together != row.together {
			test.Errorf("a %s on %d cores runs the lane on %d threads, %d each beside each other, want %d and %d",
				row.runReason, row.cores, lane.threads, lane.together, row.threads, row.together)
		}
		preview := strconv.Itoa(row.cores) + " cores less the " + strconv.Itoa(goTestVerbPreviewThreads)
		if (row.runReason == report.RunReasonPreview) != strings.Contains(lane.why, preview) {
			test.Errorf("a %s on %d cores says why %q", row.runReason, row.cores, lane.why)
		}
	}
	for _, runReason := range []report.RunReason{report.RunReasonPreview, report.RunReasonIntegrate} {
		job := &integrateJobRun{tree: "/scratch/tree", scratch: "/scratch", git: "/developer/usr/bin/git",
			goTestRunner: goTestRunner}
		job.options.RunReason = runReason
		script, scriptError := job.gateScript()
		if scriptError != nil {
			test.Fatal(scriptError)
		}
		want := "ownGoThreads=" + strconv.Itoa(ownGoLaneThreadsFor(runReason, macBoxCores()).threads) + ";"
		if !strings.Contains(script, want) {
			test.Errorf("a %s's script doesn't hold %q", runReason, want)
		}
	}
}

// A Preview's lane runs on the cores the verb leaves: its pin's runs on the box's cores less the verb's 2, and the
// driver's threads marker says that number and why.
func TestOnAPreviewTheAccountsLaneRunsOnTheCoresTheVerbLeaves(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate is a bash script")
	needs.Tool(test, "sha256sum", "the gate digests the toolchain with it, as the boxes do")
	lane := ownGoLaneThreadsFor(report.RunReasonPreview, 8)
	_, calls, _, output, gateError := verbLaneRun(test, lane, "./internal/driver", []string{goTestVerbSwiftPackage},
		"")
	if gateError != nil {
		test.Fatalf("the lanes failed (%v), calling\n%s\n%s", gateError, calls, output)
	}
	if _, _, other := verbLanes(calls); !slices.Contains(other, "plain on 6 threads") ||
		!slices.Contains(other, "race on 6 threads") {
		test.Errorf("on a Preview of 8 cores the pin's runs didn't run on 6 threads:\n%s", calls)
	}
	if !strings.Contains(string(output), boxShardThreadsMarker+goTestVerbSwiftPackage+"'s 3 shards run on root's "+
		"threads through the runner's go-test verb, and only the Swift pin on the account's lane, on 6 threads, the "+
		"box's 8 cores less the 2 the runner's go-test verb runs on in a Preview") {
		test.Errorf("the threads marker didn't say a Preview's threads:\n%s", output)
	}
}

// On a Preview whose forecast asks the test jobs beside each other, the pin's plain and -race runs meet in the
// account's lane and share the cores the verb leaves, half each: on 8 cores, 3 apiece rather than 6 each, so the two
// hold no more than the lane does, and the threads marker says so.
func TestOnAPreviewThePinsRunsBesideEachOtherShareTheLanesCores(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate is a bash script")
	needs.Tool(test, "sha256sum", "the gate digests the toolchain with it, as the boxes do")
	_, calls, _, output, gateError := verbLaneRun(test, ownGoLaneThreadsFor(report.RunReasonPreview, 8),
		"./internal/driver", []string{goTestVerbSwiftPackage}, "plain:race race:plain", "besideAsked=on")
	if gateError != nil {
		test.Fatalf("the lanes failed (%v), calling\n%s\n%s", gateError, calls, output)
	}
	_, _, other := verbLanes(calls)
	for _, want := range []string{"plain met race", "race met plain", "plain on 3 threads", "race on 3 threads"} {
		if !slices.Contains(other, want) {
			test.Errorf("on a Preview of 8 cores the pin's runs beside each other never said %q:\n%s", want, calls)
		}
	}
	if !strings.Contains(string(output), "the Swift pin on the account's lane, on 3 threads, the box's 8 cores less "+
		"the 2 the runner's go-test verb runs on in a Preview, halved between its plain and -race runs beside each "+
		"other") {
		test.Errorf("the threads marker didn't say the shared threads:\n%s", output)
	}
}

// The account's lane opens the Tests run's gates for the pin's plain run alone, as the plain shards it stands in for
// open them and no -race run does (macBoxTestsGatesLine), even with the -race run after the plain one in the same lane.
func TestTheAccountsLaneOpensTheTestsGatesForThePlainPinAlone(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate is a bash script")
	needs.Tool(test, "sha256sum", "the gate digests the toolchain with it, as the boxes do")
	_, calls, _, output, gateError := verbLaneRun(test, ownGoLaneThreadsFor("", 0), "./internal/driver",
		[]string{goTestVerbSwiftPackage}, "", "testsGates=VERB_GATE=1")
	if gateError != nil {
		test.Fatalf("the lanes failed (%v), calling\n%s\n%s", gateError, calls, output)
	}
	if _, _, other := verbLanes(calls); !slices.Contains(other, "plain gated") ||
		slices.Contains(other, "race gated") {
		test.Errorf("the gates reached the pin's runs otherwise than the plain one's alone:\n%s", calls)
	}
}

// A pin whose end the account's lane never writes, here a folder standing where it goes, fails its shard once the
// lane has ended, saying so, rather than holding the package's job until the integrate job's ceiling. It is bounded by
// what ran, as the stop at a red is: the stand-in writes the end itself a minute on, so a join that waited for it
// would read the pin passed, and the run ends green, the stand-in saying the end came late.
func TestAPinWhoseEndNeverComesFailsItsShardOnceTheLaneEnds(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate is a bash script")
	needs.Tool(test, "sha256sum", "the gate digests the toolchain with it, as the boxes do")
	_, calls, head, output, gateError := verbLaneRun(test, ownGoLaneThreadsFor("", 0), "./internal/driver",
		[]string{goTestVerbSwiftPackage}, "", "besideAsked=on", "VERB_ACCOUNT_UNENDED=plain", "VERB_MEET_SECONDS=60")
	if gateError == nil || strings.Contains(calls, "plain ended late") {
		test.Fatalf("a pin whose end never came ended %v, calling\n%s\n%s", gateError, calls, output)
	}
	if said := "the account's own lane ended without the Swift pin's plain end"; !strings.Contains(string(output),
		said) {
		test.Errorf("the run doesn't say %q:\n%s", said, output)
	}
	verdict, unavailable := readBoxRun(output, gateError, "the box", head, []string{"./internal/driver"})
	if unavailable == "" && !verdict.failed() && verdict.shardRefusal() == "" {
		test.Errorf("a pin whose end never came read green:\n%s", output)
	}
}

// A lane that exits without its own end still ends the join: here the lane's write of its end fails, so it exits
// under set -e, and its exit trap writes the end, failed, in its place, so the shard waiting on a pin whose end never
// came reads red, saying so. It is bounded by what ran, as above: a join waiting for the late end the stand-in writes a
// minute on would read the pin passed, and the stand-in would say the end came late.
func TestALaneThatExitsWithoutItsEndStillEndsTheJoin(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate is a bash script")
	needs.Tool(test, "sha256sum", "the gate digests the toolchain with it, as the boxes do")
	_, calls, _, output, gateError := verbLaneRun(test, ownGoLaneThreadsFor("", 0), "./internal/driver",
		[]string{goTestVerbSwiftPackage}, "", "besideAsked=on", "VERB_ACCOUNT_UNENDED=plain", "VERB_LANE_UNENDED=1",
		"VERB_MEET_SECONDS=60")
	if gateError == nil || strings.Contains(calls, "plain ended late") {
		test.Fatalf("a lane that exited without its end ended %v, calling\n%s\n%s", gateError, calls, output)
	}
	if said := "the account's own lane ended without the Swift pin's plain end"; !strings.Contains(string(output),
		said) {
		test.Errorf("the run doesn't say %q:\n%s", said, output)
	}
	if strings.Contains(string(output), boxCpuMarker+"own-go ") {
		test.Errorf("the lane's end its exit trap wrote said a CPU:\n%s", output)
	}
}

// A red in the verb's lane while the account's lane still runs stops the stage as any red does: the jobs after it are
// named stopped, the run ends red naming the verb lane's failing test, and the lane is never waited for, so it says
// no CPU and the integrate job's stop of the script's group ends it (verbGateRun). It is bounded as the first red's
// stop is (TestAnIntegrateJobsStageStopsAtItsFirstRed), by what still runs: the lane's pin waits a minute for a meeting
// that never comes, so a stage that waited for it would see the pin end alone and the lane say its CPU.
func TestARedInTheVerbsLaneStopsTheStageWithoutWaitingForTheAccountsLane(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate is a bash script")
	needs.Tool(test, "sha256sum", "the gate digests the toolchain with it, as the boxes do")
	_, calls, head, output, gateError := verbLaneRun(test, ownGoLaneThreadsFor("", 0), "",
		[]string{"example.com/module/plain", goTestVerbSwiftPackage}, "plain:never", "VERB_MEET_SECONDS=60",
		"VERB_FAILS=example.com/module/plain TestPlanted", "integrateJob=1")
	if gateError == nil {
		test.Fatalf("a red in the verb's lane passed:\n%s", output)
	}
	if _, account, _ := verbLanes(calls); len(account) != 1 || strings.Contains(calls, "plain alone") {
		test.Errorf("the account's lane wasn't left running at the red, calling\n%s", calls)
	}
	said := string(output)
	stopped := boxStoppedMarker + "sharded:" + goTestVerbSwiftPackage + " at the first red, before it started"
	if !strings.Contains(said, stopped) {
		test.Errorf("the run doesn't say %q:\n%s", stopped, said)
	}
	if strings.Contains(said, boxCpuMarker+"own-go ") {
		test.Errorf("the account's lane, never waited for, said its CPU:\n%s", said)
	}
	verdict, unavailable := readBoxRun(output, gateError, "the box", head, nil)
	if unavailable != "" || !verdict.failed() || !strings.Contains(verdict.failureReport(), "TestPlanted") {
		test.Errorf("the stopped run read as unavailable %q, failed %v, report:\n%s\n%s", unavailable,
			verdict.failed(), verdict.failureReport(), said)
	}
}

// A red in the Swift pin's shard, which runs on the account's own go beside the verb, reads red, the failing test
// named, as any shard's red does, and the run fails.
func TestARedInTheSwiftPinOnTheAccountsOwnGoReadsRed(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate is a bash script")
	needs.Tool(test, "sha256sum", "the gate digests the toolchain with it, as the boxes do")
	row, pin, rowError := goTestVerbSwiftShard()
	if rowError != nil {
		test.Fatal(rowError)
	}
	pinned := strings.Fields(strings.NewReplacer("^(", "", ")$", "", "|", " ").Replace(pin))
	calls, head, output, gateError := verbGateRun(test, verbGate(test, "shardTable='"+row+"'"), "",
		[]string{goTestVerbSwiftPackage}, []string{"VERB_LISTED=" + strings.Join(append([]string{"TestDriverOne"},
			pinned...), " "), "VERB_ACCOUNT_RUN=" + pin, "VERB_ACCOUNT_FAILS=" + pinned[0]})
	if gateError == nil || !strings.Contains(calls, "the account's go ran "+pin) {
		test.Fatalf("a red Swift pin ended %v, calling\n%s\n%s", gateError, calls, output)
	}
	verdict, unavailable := readBoxRun(output, gateError, "the box", head, nil)
	if unavailable != "" || !verdict.failed() || !strings.Contains(verdict.failureReport(), pinned[0]) {
		test.Errorf("a red Swift pin read as unavailable %q, failed %v, report:\n%s\n%s", unavailable,
			verdict.failed(), verdict.failureReport(), output)
	}
}
