//go:build unix

package main

import (
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
	"github.com/system-inc/cohere/internal/testing/executable_testing"
	"github.com/system-inc/cohere/internal/testing/needs"
)

// The integrate job's ask of the runner's whole-tree word, part by part (#s1f8sm3): which readers it takes out of its
// tests for root to judge, and the verb's end it hands the runner and keeps for its tests after.

// wholeTreeAskTree is a tree of module example.com/m with one commit, as readTreeListing reads a copied tree's
// modules.
func wholeTreeAskTree(test *testing.T) string {
	test.Helper()
	tree := test.TempDir()
	writeFixtureFile(test, filepath.Join(tree, "go.mod"), "module example.com/m\n\ngo 1.27\n")
	// os.Environ carries TestMain's seal, so this git runs without automatic maintenance (sealed_git).
	environment := append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com", "GIT_COMMITTER_NAME=test",
		"GIT_COMMITTER_EMAIL=test@example.com")
	fixtureGit(test, environment, tree, "", "init", "-q")
	fixtureGit(test, environment, tree, "", "add", ".")
	fixtureGit(test, environment, tree, "", "commit", "-q", "-m", "a module")
	return tree
}

// On the verb road the job takes out of its tests what root's steward whole-tree judges, and nothing else
// (#s1f8sm3): a keyed reader's package, and every race token of a keyed reader, gated or not, each asked of root; a
// gated reader's package stays, its other tests run there with its gate unset, and it counts as keyed this job, so no
// gate is opened for it; a reader with no key, and a package no reader holds, stay as they are; and a reader the
// tests don't list is asked nothing. Over the real list, every keyed reader with no gate leaves the tests and every
// other stays, and nothing the verb guard names is left in them.
func TestTheJobTakesOutOnlyWhatRootsCommandJudges(test *testing.T) {
	test.Parallel()
	tree := wholeTreeAskTree(test)
	const module = "example.com/m/"
	plain := whole_tree_readers.Reader{Directory: "internal/plain", Keyed: true}
	gated := whole_tree_readers.Reader{Directory: "internal/gated", Keyed: true, Gate: "COHERE_GATED_TREE_TESTS",
		GatedTests: []string{"TestTree"}}
	unkeyed := whole_tree_readers.Reader{Directory: "internal/unkeyed"}
	unlisted := whole_tree_readers.Reader{Directory: "internal/unlisted", Keyed: true}
	readers := []whole_tree_readers.Reader{plain, gated, unkeyed, unlisted}
	packages := []string{module + plain.Directory, module + gated.Directory, module + unkeyed.Directory,
		module + "internal/other"}
	races := []string{"./" + plain.Directory, "./" + gated.Directory + "@^TestTree$", "./" + unkeyed.Directory,
		"./internal/other"}
	stage := &wholeTreeStage{tree: tree}
	left, asked, takenError := stage.takenForAsk(readers, packages, races)
	if takenError != nil {
		test.Fatal(takenError)
	}
	if want := []string{module + gated.Directory, module + unkeyed.Directory, module + "internal/other"}; !slices.Equal(
		left, want) {
		test.Errorf("the tests left %q, want %q", left, want)
	}
	if want := []wholeTreeAskedRun{
		{directory: plain.Directory, importPath: module + plain.Directory},
		{directory: gated.Directory, importPath: module + gated.Directory},
		{directory: plain.Directory, importPath: module + plain.Directory, race: true},
		{directory: gated.Directory, importPath: module + gated.Directory, race: true},
	}; !slices.Equal(asked, want) {
		test.Errorf("root was asked %+v, want %+v", asked, want)
	}
	racesKept := racesLeft(races, stage.racesTaken)
	if want := []string{"./" + unkeyed.Directory, "./internal/other"}; !slices.Equal(racesKept, want) {
		test.Errorf("the -race run kept %q, want %q", racesKept, want)
	}
	if !slices.Equal(stage.taken, []string{module + plain.Directory}) ||
		!slices.Equal(slices.Sorted(maps.Keys(stage.keyed)), []string{module + gated.Directory,
			module + plain.Directory}) ||
		!slices.Equal(slices.Collect(maps.Keys(stage.gating.keyed)), []string{module + gated.Directory}) {
		test.Errorf("the stage noted taken %q, keyed %q and gated %q", stage.taken, slices.Collect(maps.Keys(
			stage.keyed)), slices.Collect(maps.Keys(stage.gating.keyed)))
	}
	if opened := testsGatesOpened(readers, stage.gating.keyed); len(opened) != 0 {
		test.Errorf("gates opened in the tests for readers root judges: %q", opened)
	}
	if named := wholeTreeReadersInRecordedRuns(readers, left, racesKept, stage.gating.keyed); len(named) != 0 {
		test.Errorf("the verb guard names readers left in the tests: %q", named)
	}
	every := []string{}
	for _, reader := range whole_tree_readers.Readers {
		every = append(every, module+reader.Directory)
	}
	stage = &wholeTreeStage{tree: tree}
	left, _, takenError = stage.takenForAsk(whole_tree_readers.Readers, every, nil)
	if takenError != nil {
		test.Fatal(takenError)
	}
	for _, reader := range whole_tree_readers.Readers {
		if stays, want := slices.Contains(left, module+reader.Directory), !reader.Keyed || reader.Gate != ""; stays !=
			want {
			test.Errorf("%s stays in the tests %t, want %t", reader.Directory, stays, want)
		}
	}
	if named := wholeTreeReadersInRecordedRuns(whole_tree_readers.Readers, left, nil,
		stage.gating.keyed); len(named) != 0 {
		test.Errorf("over the real list the verb guard names readers left in the tests: %q", named)
	}
}

// The ask hands the runner the verb's end and keeps the job's own (#s1f8sm3): the runner reaches the end named at
// wholeTreeAskEndAt, and the tests' script after it is still handed the end, its go-test call reaching it in turn.
func TestTheAskLeavesTheVerbsEndToTheScript(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the tests' script runs in bash")
	stand := filepath.Join(test.TempDir(), "bin")
	if makeError := os.Mkdir(stand, 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	// The runner writes its word to the end it was handed, so the end's reader reads which calls reached it, in order,
	// and answers its whole-tree word with a binaries line.
	runner := filepath.Join(stand, "loom-job-runner")
	runnerStandIn := "#!/bin/sh\nprintf '%s;' \"$1\" >&\"$" + goTestFileVariable + "\"\n" +
		"[ \"$1\" != whole-tree ] || echo 'binaries /work/whole-tree-binaries'\n"
	if writeError := executable_testing.WriteFile(runner, []byte(runnerStandIn), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	reader, writer, pipeError := os.Pipe()
	if pipeError != nil {
		test.Fatal(pipeError)
	}
	defer reader.Close() // Ignored: the test has read what it reads, and the pipe goes with it
	defer writer.Close() // Ignored: closed already once the script ended, or the test failed before
	job := &integrateJobRun{goTestRunner: runner, goTestEnd: writer, scratch: test.TempDir(), errorStream: discarded()}
	output, errorsSaid, exit, askError := job.askWholeTree()
	if askError != nil || exit != 0 || output != "binaries /work/whole-tree-binaries\n" {
		test.Fatalf("the ask answered %q, exit %d (%v), saying %q", output, exit, askError, errorsSaid)
	}
	environment := append(slices.DeleteFunc(os.Environ(), func(variable string) bool {
		return strings.HasPrefix(variable, "LOOM_") || strings.HasPrefix(variable, "PATH=") ||
			strings.HasPrefix(variable, integrateJobShellVariable+"=")
	}), "PATH="+stand+":/usr/bin:/bin")
	handedEnvironment, handed := job.goTestHanded(environment)
	script := "set -euo pipefail\ngoroot=" + shellQuoted(filepath.Dir(stand)) + "\n" +
		goTestVerbBlock(runner, "", "", nil, ownGoLaneThreadsFor("", 0)) + sharedBoxRunnerVariablesBlock +
		"goTestVerb probe\n"
	scriptOutput, runError := runIntegrateJobScriptHanding(test.TempDir(), script, nil,
		withTestsKept(handedEnvironment), handed, discarded())
	if runError != nil {
		test.Fatalf("the tests' script after the ask failed (%v):\n%s", runError, scriptOutput)
	}
	if closeError := writer.Close(); closeError != nil {
		test.Fatal(closeError)
	}
	reached, readError := io.ReadAll(reader)
	if readError != nil || string(reached) != "whole-tree;go-test;" {
		test.Errorf("the end read %q (%v), want the ask's call and then the tests' own", reached, readError)
	}
}

// A runner that answers green and exits, but leaves a process holding its output, is the ask's failure once the wait
// runs out, never a job left waiting for the pipe to close (#s1f8sm3, the review's S1).
func TestAnAskWhoseRunnerLeavesItsOutputHeldIsNoAnswer(test *testing.T) {
	test.Parallel()
	runner := filepath.Join(test.TempDir(), "loom-job-runner")
	runnerStandIn := "#!/bin/sh\necho 'binaries /work/whole-tree-binaries'\nsleep 600 &\nexit 0\n"
	if writeError := executable_testing.WriteFile(runner, []byte(runnerStandIn), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	job := &integrateJobRun{goTestRunner: runner, scratch: test.TempDir(), errorStream: discarded(),
		wholeTreeAskWait: 200 * time.Millisecond}
	// Without the wait the ask waits on the held pipe until the sleep ends, and go test's own timeout fails the test.
	output, _, _, askError := job.askWholeTree()
	if askError == nil || output != "" || !strings.Contains(askError.Error(), "still held its output") {
		test.Errorf("a runner leaving its output held answered %q (%v), want the ask's failure", output, askError)
	}
}

// An answer past wholeTreeAnswerMost is the ask's failure and never read, though what was kept of it opens as an answer
// does and the runner ended green (#s1f8sm3, the review's S3).
func TestAnAskAnsweredPastItsBoundIsNoAnswer(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "head", "the runner's stand-in writes its answer's bytes with it")
	runner := filepath.Join(test.TempDir(), "loom-job-runner")
	runnerStandIn := "#!/bin/sh\necho 'binaries /work/whole-tree-binaries'\nhead -c " +
		strconv.Itoa(wholeTreeAnswerMost) + " /dev/zero\n"
	if writeError := executable_testing.WriteFile(runner, []byte(runnerStandIn), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	job := &integrateJobRun{goTestRunner: runner, scratch: test.TempDir(), errorStream: discarded()}
	output, _, _, askError := job.askWholeTree()
	if askError == nil || output != "" || !strings.Contains(askError.Error(), "ran past") {
		test.Errorf("an answer past its bound was read, %d bytes of it (%v), want the ask's failure", len(output),
			askError)
	}
}

// A runner that doesn't start is the ask's failure, said, never an answer read (#s1f8sm3).
func TestAnAskWhoseRunnerDoesntStartIsNoAnswer(test *testing.T) {
	test.Parallel()
	job := &integrateJobRun{goTestRunner: filepath.Join(test.TempDir(), "missing"), scratch: test.TempDir(),
		errorStream: discarded()}
	output, _, _, askError := job.askWholeTree()
	if askError == nil || output != "" || !strings.Contains(askError.Error(), "didn't start") {
		test.Errorf("a missing runner answered %q (%v), want the ask's failure", output, askError)
	}
}
