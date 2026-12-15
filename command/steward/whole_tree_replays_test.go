//go:build unix

package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/testing/build_inputs"
	"github.com/system-inc/steward-go/source/gotest"
)

// A due run that left no test log refuses the job, naming its reader, its plain run and its -race run alike
// (#kew2qrw): J-7zc2639's load -race run was due, left none, and the job passed. Its proof keeps no pass, and the
// refusal waits for the verdict, so the proofs themselves still pass. Runs that left their logs refuse nothing.
func TestADueRunThatLeftNoLogRefusesTheJob(test *testing.T) {
	test.Parallel()
	fixture := newWholeTreeJobFixture(test)
	token := "./internal/corpus" + raceRunSeparator + "^TestAWalk$"
	_, due, _, wholeTreeError := fixture.job(test).readers.plan(fixture.readers, fixture.packages(), []string{token},
		fixture.build)
	if wholeTreeError != nil || len(due) != 2 {
		test.Fatalf("the job ran %v apart (%v), want the corpus's plain run and its -race run", due, wholeTreeError)
	}
	silent := fixture.job(test)
	if proveError := silent.proveWholeTree(fixture.readers, due, wholeTreeRunsRead{}); proveError != nil {
		test.Fatalf("the proofs of runs that left no log refused on their own: %v", proveError)
	}
	unproven := silent.readers.wholeTreeUnprovenError()
	for _, named := range []string{"internal/corpus left no test log", "internal/corpus -race left no test log"} {
		if unproven == nil || !strings.Contains(unproven.Error(), named) {
			test.Errorf("runs that left no log refused the job with %v, want it to name %q", unproven, named)
		}
	}
	if len(silent.readers.passes) != 0 {
		test.Errorf("runs that left no log kept %d passes", len(silent.readers.passes))
	}
	logged := fixture.job(test)
	if proveError := logged.proveWholeTree(fixture.readers, due, wholeTreeRunsRead{reads: fixture.walked(),
		raceReads: fixture.walked()}); proveError != nil {
		test.Fatal(proveError)
	}
	if unprovenError := logged.readers.wholeTreeUnprovenError(); unprovenError != nil {
		test.Errorf("runs that left their logs refused the job: %v", unprovenError)
	}
}

// A run go replayed from its cache left no log, and counts only when the replay store keeps a pass of its run whose
// key held the same binary (#kew2qrw): with none kept it refuses the job, naming the reader and the binary; with one
// kept it is proven, said with that pass's key, though its own key moved since; and with the pass kept of another
// binary it refuses again. Only the whole-tree and whole-tree-race steps' `(cached)` lines count as a reader's replay.
func TestARunGoReplayedIsProvenOnlyByAPassKeptOfItsBinary(test *testing.T) {
	test.Parallel()
	fixture := newWholeTreeJobFixture(test)
	token := "./internal/corpus" + raceRunSeparator + "^TestAWalk$"
	_, due, _, wholeTreeError := fixture.job(test).readers.plan(fixture.readers, fixture.packages(), []string{token},
		fixture.build)
	if wholeTreeError != nil || len(due) != 2 || !due[1].race {
		test.Fatalf("the job ran %v apart (%v), want the corpus's plain run and its -race run", due, wholeTreeError)
	}
	// proveRace is job's proof of due's -race run alone, due[1], from raceReads and replays, with its error and its
	// refusals as one, as the job says them.
	proveRace := func(job *integrateJobRun, due []dueWholeTreeReader, raceReads map[string][]string,
		replays wholeTreeReplays) error {
		raceRefusals, proveError := job.readers.proveRaces(due[1:], wholeTreeRunsRead{raceReads: raceReads,
			replays: replays})
		return errors.Join(proveError, refusalsError(raceRefusals))
	}
	cached := `{"Action":"output","Package":"` + fixture.corpus + `","Output":"ok  \t` + fixture.corpus +
		`\t(cached)\n"}` + "\n" + `{"Action":"pass","Package":"` + fixture.corpus + `"}` + "\n"
	output := []byte(cached + boxStepMarker + "tests 1\n" + boxRaceMarker + "\n" + cached + boxStepMarker +
		"whole-tree-race 0\n")
	replays := wholeTreeGoReplaysOf(scriptTestsRun(output).parts)
	if !replays.race[fixture.corpus] || replays.plain[fixture.corpus] {
		test.Fatalf("the replays read %v, want the corpus's -race run alone, since the tests step's isn't a reader's",
			replays)
	}
	unkept := fixture.job(test)
	if proveError := proveRace(unkept, due, nil, replays); proveError != nil {
		test.Fatal(proveError)
	}
	if unproven := unkept.readers.wholeTreeUnprovenError(); unproven == nil || !strings.Contains(unproven.Error(),
		"internal/corpus -race replayed from go's cache, and no pass of its binary "+due[1].binary[:12]) {
		test.Errorf("a replay with no pass kept refused the job with %v, want it named with its binary", unproven)
	}

	first := fixture.job(test)
	if proveError := proveRace(first, due, fixture.walked(), wholeTreeReplays{}); proveError != nil {
		test.Fatal(proveError)
	}
	first.readers.keepWholeTreePasses()
	// The same run, its key moved in a part other than its binary, as a later job's is.
	moved := slices.Clone(due)
	moved[1].key = strings.Repeat("f", 64)
	var account bytes.Buffer
	proven := fixture.job(test)
	proven.account = bufio.NewWriter(&account)
	if proveError := proveRace(proven, moved, nil, replays); proveError != nil {
		test.Fatal(proveError)
	}
	if unproven := proven.readers.wholeTreeUnprovenError(); unproven != nil {
		test.Errorf("a replay of a binary whose pass is kept refused the job: %v", unproven)
	}
	said := "whole tree internal/corpus -race replayed from go's cache, proven at " + due[1].key[:12]
	if !strings.Contains(account.String(), said) {
		test.Errorf("the account said\n%s\nwant %q", account.String(), said)
	}
	rebuilt := slices.Clone(moved)
	rebuilt[1].binary = strings.Repeat("e", 64)
	other := fixture.job(test)
	if proveError := proveRace(other, rebuilt, nil, replays); proveError != nil {
		test.Fatal(proveError)
	}
	if unproven := other.readers.wholeTreeUnprovenError(); unproven == nil {
		test.Error("a replay of another binary than the pass kept was proven")
	}
}

// The wrapper's log is never one go saves a result by (#kew2qrw): a real go test run through it twice on one Go cache,
// the same binary, arguments and wrapper path, runs both times and never says `(cached)`, while gotest.TestReads reads
// the log it had the test write. Under go's own name, testlog.txt, go saved the first run and replayed it in the second
// without starting the wrapper, as it did J-fq59ycv's load -race run in J-7zc2639.
func TestGoNeverReplaysARunThroughTheWrapper(test *testing.T) {
	test.Parallel()
	needsTools(test, "go", "sh", "sha256sum")
	module, binaries, work := resolvedTemporary(test), resolvedTemporary(test), resolvedTemporary(test)
	// The nonce makes the test binary this run's own, so no result another run saved can replay it.
	writeFixtureFile(test, filepath.Join(module, "go.mod"), "module example.com/wrapped\n\ngo 1.27\n")
	writeFixtureFile(test, filepath.Join(module, "wrapped", "wrapped_test.go"), "package wrapped\n\n"+
		"import \"testing\"\n\nconst nonce = "+strconv.FormatInt(time.Now().UnixNano(), 10)+"\n\n"+
		"func TestWrapped(test *testing.T) {}\n")
	// The go commands below read the module from disk in processes of their own, so Go's test cache keys this test on
	// it too.
	build_inputs.Record(test, module, "-test", "./wrapped")
	// The go work folders land in work, where gotest.TestReads reads them, as the tests' script moves them to testWork.
	environment := append(withoutVcsStamping(os.Environ()), "GOWORK=off", "GOTOOLCHAIN=local", "GOPROXY=off",
		"GOTMPDIR="+work)
	goIn := func(arguments ...string) string {
		test.Helper()
		command := exec.Command("go", arguments...)
		command.Dir = module
		command.Env = environment
		output, runError := command.CombinedOutput()
		if runError != nil {
			test.Fatalf("go %s: %v\n%s", strings.Join(arguments, " "), runError, output)
		}
		return string(output)
	}
	// The keyed binary and its sum, as the build of the whole tree readers writes them for go test's working directory.
	keyed := keyedBinary(binaries, strings.TrimSpace(goIn("list", "-f", "{{.Dir}}", "./wrapped")))
	goIn("test", "-c", "-o", keyed, "./wrapped")
	contents, readError := os.ReadFile(keyed)
	if readError != nil {
		test.Fatal(readError)
	}
	sum := sha256.Sum256(contents)
	writeFixtureFile(test, keyed+".sum", hex.EncodeToString(sum[:])+"\n")
	wrapper := filepath.Join(resolvedTemporary(test), wholeTreeWrapperName)
	writeFixtureFile(test, wrapper, strings.ReplaceAll((&wholeTreeStage{}).wholeTreeWrapper(), "BINARIES", binaries))
	if chmodError := os.Chmod(wrapper, 0o755); chmodError != nil {
		test.Fatal(chmodError)
	}
	for attempt := 1; attempt <= 2; attempt++ {
		output := goIn("test", "-work", "-json", "-exec", wrapper, "./wrapped")
		passed := strings.Contains(output, `"Action":"pass","Package":"example.com/wrapped/wrapped"`)
		if strings.Contains(output, "(cached)") || !passed {
			test.Fatalf("run %d through the wrapper didn't run and pass:\n%s", attempt, output)
		}
	}
	reads, readsError := gotest.TestReads(work, wholeTreeTestLogName)
	if readsError != nil {
		test.Fatal(readsError)
	}
	logged := 0
	for _, byPackage := range reads {
		if len(byPackage["example.com/wrapped/wrapped"]) > 0 {
			logged++
		}
	}
	if logged != 2 {
		test.Errorf("gotest.TestReads read the wrapper's log of %d runs, want both: %v", logged, reads)
	}
}
