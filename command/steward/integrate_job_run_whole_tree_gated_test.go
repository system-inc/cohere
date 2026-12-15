//go:build unix

package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
	"github.com/system-inc/cohere/internal/testing/build_inputs"
	"github.com/system-inc/steward-go/source/gotest"
)

// fixtureGate is the gate the gated fixture readers name, which the real fixture's tree tests read.
const fixtureGate = "COHERE_FIXTURE_TREE_TESTS"

// gatedFixture is newWholeTreeJobFixture with its keyed corpus gated: its two walks run apart, and the rest of its
// package in Tests.
func gatedFixture(test *testing.T) *wholeTreeJobFixture {
	test.Helper()
	fixture := newWholeTreeJobFixture(test)
	fixture.readers[0].Gate = fixtureGate
	fixture.readers[0].GatedTests = []string{"TestAWalk", "TestBWalk"}
	fixture.readers[0].Environment = []string{fixtureGate, "PWD"}
	return fixture
}

// gatedJob is fixture's job with its binaries folder made, as the build of the readers makes it.
func gatedJob(test *testing.T, fixture *wholeTreeJobFixture) *integrateJobRun {
	test.Helper()
	job := fixture.job(test)
	if makeError := os.MkdirAll(job.readers.wholeTreeBinaries(), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	return job
}

// gatedOutput is the tests' script's output of a gated reader's two runs: its Tests run, whose go test kept work
// directory go-build-tests, and its keyed run, which kept go-build-keyed, each its events and then its step.
func gatedOutput(testsEvents string, keyedEvents string) []byte {
	return []byte(`{"Action":"build-output","Output":"WORK=/work/go-build-tests\n"}` + "\n" + testsEvents +
		boxStepMarker + "tests 1\n" + `{"Action":"build-output","Output":"WORK=/work/go-build-keyed\n"}` + "\n" +
		keyedEvents + boxStepMarker + wholeTreeJobStep + " 1\n")
}

// testEnd is a top-level test's end in `go test -json`.
func testEnd(importPath string, action string, name string) string {
	return `{"Action":"` + action + `","Package":"` + importPath + `","Test":"` + name + `"}` + "\n"
}

// A gated reader stays in Tests (#unexpl1): its package is kept in the module's go test and never taken out, it runs
// apart named on the script's line, and its wrapper is handed its gate and the anchored run of its gated tests. Its
// key moves when its gate or its gated tests do, so a pass kept for another way of running it never replays.
func TestAGatedReaderStaysInTestsAndIsKeyedByItsGateAndRun(test *testing.T) {
	test.Parallel()
	fixture := gatedFixture(test)
	job := gatedJob(test, fixture)
	kept, due, line, wholeTreeError := job.readers.plan(fixture.readers, fixture.packages(), nil, fixture.build)
	if wholeTreeError != nil {
		test.Fatal(wholeTreeError)
	}
	if !slices.Equal(kept, fixture.packages()) || len(due) != 1 || due[0].importPath != fixture.corpus ||
		!strings.Contains(line, "wholeTreeDue='"+fixture.corpus+"'") {
		test.Fatalf("the job kept %q, ran %v apart and said %q, want every package kept and the corpus run apart", kept,
			due, line)
	}
	if _, isGated := job.readers.gating.keyed[fixture.corpus]; !isGated || len(job.readers.taken) != 0 {
		test.Errorf("the job noted %v gated and took %q out, want the corpus gated and nothing taken",
			job.readers.gating.keyed, job.readers.taken)
	}
	keyed := job.readers.keyedBinaryOf(fixture.readers[0], false)
	if gate := string(readMaybeMissing(test, keyed+wholeTreeGateName)); gate != fixtureGate {
		test.Errorf("the wrapper is handed the gate %q, want %s", gate, fixtureGate)
	}
	if run := string(readMaybeMissing(test, keyed+wholeTreeRunName)); run != "^(TestAWalk|TestBWalk)$" {
		test.Errorf("the wrapper is handed the run %q, want the gated tests anchored", run)
	}
	if !slices.Contains(due[0].inputs, "environment "+fixtureGate+"=1") {
		test.Errorf("the key's inputs %q don't hold the gate at 1", due[0].inputs)
	}
	keyOf := func(change func(reader *whole_tree_readers.Reader)) string {
		test.Helper()
		// The same tree, so only the reader moves its key, and a job of its own, which keeps no pass.
		readers := slices.Clone(fixture.readers)
		change(&readers[0])
		_, changedDue, _, changedError := gatedJob(test, fixture).readers.plan(readers, fixture.packages(), nil,
			fixture.build)
		if changedError != nil || len(changedDue) != 1 {
			test.Fatalf("the changed reader ran %v apart (%v)", changedDue, changedError)
		}
		return changedDue[0].key
	}
	if same := keyOf(func(*whole_tree_readers.Reader) { /* The reader as it was keyed. */ }); same != due[0].key {
		test.Fatalf("the same reader keyed %s and %s", same, due[0].key)
	}
	for name, change := range map[string]func(reader *whole_tree_readers.Reader){
		"another gate": func(reader *whole_tree_readers.Reader) {
			reader.Gate = "COHERE_FIXTURE_OTHER_TREE_TESTS"
			reader.Environment = []string{"COHERE_FIXTURE_OTHER_TREE_TESTS", "PWD"}
		},
		"another gated test": func(reader *whole_tree_readers.Reader) { reader.GatedTests = []string{"TestAWalk"} },
		"no gate": func(reader *whole_tree_readers.Reader) {
			reader.Gate, reader.GatedTests, reader.Environment = "", nil, []string{"PWD"}
		},
	} {
		if moved := keyOf(change); moved == due[0].key {
			test.Errorf("%s left the key at %s", name, moved)
		}
	}
}

// Every gated test must pass by name in its keyed run (#unexpl1): one that skipped, a name no test has, one that
// failed, or a run that ran none refuses the job naming each, and keeps no pass. Only a run where each passed keeps
// one.
func TestEveryGatedTestMustPassByNameInItsKeyedRun(test *testing.T) {
	test.Parallel()
	notFailed := func(string) bool { return false }
	for _, row := range []struct {
		name    string
		keyed   string
		refused []string
	}{
		{"each passed", "", nil},
		{"one skipped", "TestBWalk skip", []string{"TestBWalk skipped in its keyed run"}},
		{"a name no test has", "TestBWalk none", []string{"TestBWalk never ran in its keyed run"}},
		{"one failed", "TestBWalk fail", []string{"TestBWalk failed in its keyed run"}},
		{"none ran", "none", []string{"TestAWalk never ran", "TestBWalk never ran"}},
	} {
		fixture := gatedFixture(test)
		job := gatedJob(test, fixture)
		_, due, _, wholeTreeError := job.readers.plan(fixture.readers, fixture.packages(), nil, fixture.build)
		if wholeTreeError != nil || len(due) != 1 {
			test.Fatalf("%s: the job ran %v apart (%v)", row.name, due, wholeTreeError)
		}
		ends := map[string]string{"TestAWalk": "pass", "TestBWalk": "pass"}
		switch name, action, _ := strings.Cut(row.keyed, " "); {
		case row.keyed == "none":
			ends = map[string]string{}
		case action == "none":
			delete(ends, name)
		case row.keyed != "":
			ends[name] = action
		}
		keyedEvents := ""
		for _, name := range slices.Sorted(maps.Keys(ends)) {
			keyedEvents += testEnd(fixture.corpus, ends[name], name)
		}
		output := gatedOutput(testEnd(fixture.corpus, "skip", "TestAWalk")+testEnd(fixture.corpus, "skip",
			"TestBWalk"), keyedEvents)
		reads := map[string]map[string][]string{
			"go-build-tests": {fixture.corpus: {gotest.LogHeaderLine, "open ../../top.go"}},
			"go-build-keyed": {fixture.corpus: fixture.walked()[fixture.corpus]},
		}
		tests := scriptTestsRun(output)
		runs, runsError := gatedRunsOf(tests.parts, tests.unread, reads)
		if runsError != nil {
			test.Fatal(runsError)
		}
		job.readers.gating.runs = runs
		logs, logsError := logsOfRunParts(tests.parts, tests.unread, reads, false)
		if logsError != nil {
			test.Fatal(logsError)
		}
		proveError := job.proveWholeTree(fixture.readers, due, logs, nil, notFailed)
		if row.refused == nil {
			if proveError != nil || len(job.readers.passes) != 1 {
				test.Errorf("%s: the run was refused (%v), keeping %d passes, want its pass kept", row.name,
					proveError, len(job.readers.passes))
			}
			continue
		}
		if proveError == nil || len(job.readers.passes) != 0 {
			test.Errorf("%s: the run was proven (%v), keeping %d passes, want it refused", row.name, proveError,
				len(job.readers.passes))
			continue
		}
		for _, said := range row.refused {
			if !strings.Contains(proveError.Error(), "internal/corpus's gated test "+said) {
				test.Errorf("%s: the refusal doesn't say %q:\n%v", row.name, said, proveError)
			}
		}
	}
}

// The walker check holds a gated reader the other way round (#unexpl1): its Tests run, its gate unset, must read no
// root, and one that does is refused as a gate that leaks, while one that doesn't is never refused as a listed reader
// that no longer walks. Its keyed run must read the root, or it is refused as one that no longer walks. A stat of the
// root is a read of it as an open is, since go's test cache keys either on the root (#y9x94tc). A gated reader that
// failed closed into Tests ran there with its gate open, and is held as any listed reader is. Only the keyed run's log
// is held to its key.
func TestAGatedReadersTestsRunMustReadNoRoot(test *testing.T) {
	test.Parallel()
	notFailed := func(string) bool { return false }
	opensRoot := []string{gotest.LogHeaderLine, "open ../.."}
	statsRoot := []string{gotest.LogHeaderLine, "stat ../.."}
	readsAFile := []string{gotest.LogHeaderLine, "open ../../top.go"}
	// A Tests run is keyed by go, so it may read what the keyed run's key doesn't judge: only the keyed run's log is
	// held to that key.
	readsADocument := []string{gotest.LogHeaderLine, "open ../../documentation/guide.md"}
	for _, row := range []struct {
		name         string
		failedClosed bool
		tests, keyed []string
		refused      string
	}{
		{"a Tests run opening the root", false, opensRoot, nil, "so its gate leaks"},
		{"a Tests run stating the root", false, statsRoot, nil, "so its gate leaks"},
		{"a Tests run reading no root", false, readsADocument, nil, ""},
		{"a keyed run reading no root", false, readsAFile, readsAFile, "no longer reads the repository's root"},
		{"a keyed run opening the root", false, readsAFile, nil, ""},
		{"a keyed run stating the root alone", false, readsAFile, append(slices.Clone(readsAFile), "stat ../.."), ""},
		{"failed closed, opening the root", true, opensRoot, nil, ""},
		{"failed closed, stating the root", true, statsRoot, nil, ""},
		{"failed closed, reading no root", true, readsAFile, nil, "no longer reads the repository's root"},
	} {
		fixture := gatedFixture(test)
		job := gatedJob(test, fixture)
		var due []dueWholeTreeReader
		if !row.failedClosed {
			_, keyedDue, _, wholeTreeError := job.readers.plan(fixture.readers, fixture.packages(), nil, fixture.build)
			if wholeTreeError != nil || len(keyedDue) != 1 {
				test.Fatalf("%s: the job ran %v apart (%v)", row.name, keyedDue, wholeTreeError)
			}
			due = keyedDue
		}
		keyed := row.keyed
		if keyed == nil {
			keyed = fixture.walked()[fixture.corpus]
		}
		reads := map[string]map[string][]string{"go-build-tests": {fixture.corpus: row.tests,
			fixture.census: fixture.walked()[fixture.census]}}
		keyedEvents := ""
		if !row.failedClosed {
			reads["go-build-keyed"] = map[string][]string{fixture.corpus: keyed}
			keyedEvents = testEnd(fixture.corpus, "pass", "TestAWalk") + testEnd(fixture.corpus, "pass", "TestBWalk")
		}
		tests := scriptTestsRun(gatedOutput("", keyedEvents))
		runs, runsError := gatedRunsOf(tests.parts, tests.unread, reads)
		logs, logsError := logsOfRunParts(tests.parts, tests.unread, reads, false)
		if runsError != nil || logsError != nil {
			test.Fatal(runsError, logsError)
		}
		job.readers.gating.runs = runs
		proveError := job.proveWholeTree(fixture.readers, due, logs, nil, notFailed)
		switch {
		case row.refused == "" && proveError != nil:
			test.Errorf("%s: refused: %v", row.name, proveError)
		case row.refused != "" && (proveError == nil || !strings.Contains(proveError.Error(), row.refused)):
			test.Errorf("%s: said %v, want a refusal saying %q", row.name, proveError, row.refused)
		}
	}
}

// A gated reader whose gate is misdeclared, or whose key can't be read, fails closed into Tests as an unkeyed reader
// does, and its gate is opened in the Tests run for that job, so its tree tests still run there (#unexpl1). One keyed
// this job opens none, and its gated tests' skips in Tests are dropped by their exact names, a subtest's kept.
func TestAGatedReaderThatFailsClosedOpensItsGateInTests(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name   string
		change func(reader *whole_tree_readers.Reader)
		opened []string
	}{
		{"keyed", func(*whole_tree_readers.Reader) { /* The reader as the fixture gates it. */ }, []string{}},
		{
			"its gate outside its environment",
			func(reader *whole_tree_readers.Reader) { reader.Environment = []string{"PWD"} },
			[]string{fixtureGate + "=1"},
		},
		{
			"a judges pattern matching nothing",
			func(reader *whole_tree_readers.Reader) { reader.Judges = []string{"**/*.none"} },
			[]string{fixtureGate + "=1"},
		},
	} {
		fixture := gatedFixture(test)
		row.change(&fixture.readers[0])
		job := gatedJob(test, fixture)
		kept, _, _, wholeTreeError := job.readers.plan(fixture.readers, fixture.packages(), nil, fixture.build)
		if wholeTreeError != nil || !slices.Equal(kept, fixture.packages()) {
			test.Fatalf("%s: the job kept %q (%v), want every package", row.name, kept, wholeTreeError)
		}
		if opened := testsGatesOpened(fixture.readers, job.readers.gating.keyed); !slices.Equal(opened, row.opened) {
			test.Errorf("%s: the Tests run opens %q, want %q", row.name, opened, row.opened)
		}
		// A gated test's own skip is dropped when its reader was keyed, never a subtest's of it, which skipped on its
		// own.
		skipped := map[string][]string{fixture.corpus: {"TestAWalk", "TestAWalk/sub", "TestOther"}}
		want := []string{"TestAWalk/sub", "TestOther"}
		if len(row.opened) > 0 {
			want = skipped[fixture.corpus]
		}
		if dropped := gatedSkipsDropped(
			skipped,
			job.readers.gating.keyed,
		); !slices.Equal(dropped[fixture.corpus], want) {
			test.Errorf("%s: the skips said are %q, want %q", row.name, dropped[fixture.corpus], want)
		}
	}
	environment := withoutWholeTreeGates([]string{fixtureGate + "=1", "PATH=/bin", fixtureGate + "X=1"},
		gatedFixture(test).readers)
	if !slices.Equal(environment, []string{"PATH=/bin", fixtureGate + "X=1"}) {
		test.Errorf("the tests' environment is %q, want every gate taken out and nothing else", environment)
	}
}

// The gates opened in Tests reach the module's run alone (#unexpl1): its go test sees each at 1, and the -race run,
// which runs with every gate unset, sees none.
func TestTheGatesOpenedInTestsReachTheModulesRunAlone(test *testing.T) {
	test.Parallel()
	needsTools(test, "bash", "sha256sum")
	seen := resolvedTemporary(test)
	// The stand-in reads fixtureGate by its name written out, so the guard of the COHERE_ variables tests set
	// (internal/testing/guard/environment_variables) sees it read.
	goScript := `#!/bin/bash
case "$1" in
env) [ "$2" = GOOS ] && echo darwin; [ "$2" = GOARCH ] && echo arm64; exit 0 ;;
mod) [ "$2" = verify ] && echo "all modules verified"; exit 0 ;;
test)
  case " $* " in
  *" -race "*) printf '%s\n' "${COHERE_FIXTURE_TREE_TESTS-unset}" > "$GATE_SEEN/race"
    echo '{"Action":"pass","Package":"example.com/raced"}' ;;
  *) printf '%s\n' "${COHERE_FIXTURE_TREE_TESTS-unset}" > "$GATE_SEEN/tests"
    echo '{"Action":"pass","Package":"example.com/module"}' ;;
  esac ;;
esac
`
	_, output, gateError := gateRunWithGo(test, goScript, "./internal/edit", nil, "GATE_SEEN="+seen,
		"testsGates="+fixtureGate+"=1")
	if gateError != nil {
		test.Fatalf("the gate failed: %v\n%s", gateError, output)
	}
	if tests := string(readMaybeMissing(test, filepath.Join(seen, "tests"))); tests != "1\n" {
		test.Errorf("the module's run saw the gate as %q, want 1:\n%s", tests, output)
	}
	if race := string(readMaybeMissing(test, filepath.Join(seen, "race"))); race != "unset\n" {
		test.Errorf("the -race run saw the gate as %q, want it unset:\n%s", race, output)
	}
}

// The tests' run as the job composes it (testsGated), its script and its environment, through the real gate script and
// a stand-in go (#unexpl1): a gated reader that failed closed sees its gate at 1 in the module's run and in a plain
// shard; a keyed one sees its gate unset in both, though the job's own environment sets it; and the -race run sees
// neither, since every gate the job's environment set was taken out.
func TestTheTestsRunOpensTheGatesOfTheReadersThatFailedClosedAlone(test *testing.T) {
	test.Parallel()
	needsTools(test, "bash", "sha256sum")
	const keyedGate = "COHERE_FIXTURE_KEYED_TREE_TESTS"
	const closedGate = "COHERE_FIXTURE_CLOSED_TREE_TESTS"
	const sharded = "example.com/module/internal/sharded"
	keyed := whole_tree_readers.Reader{Directory: "internal/keyed", Keyed: true, Gate: keyedGate,
		GatedTests: []string{"TestAWalk"}, Environment: []string{keyedGate, "PWD"}}
	closed := whole_tree_readers.Reader{Directory: "internal/closed", Keyed: true, Gate: closedGate,
		GatedTests: []string{"TestAWalk"}, Environment: []string{closedGate, "PWD"}}
	job := &integrateJobRun{account: bufio.NewWriter(io.Discard), errorStream: discarded()}
	job.readers = job.newWholeTreeStage()
	job.readers.gating = wholeTreeGating{
		keyed: map[string]whole_tree_readers.Reader{"example.com/module/internal/keyed": keyed},
	}
	seen := resolvedTemporary(test)
	// Each go test says the two gates as it sees them, in a file named for its run: the -race run, the shard's, whose
	// listing is empty so it runs as one go test in its shard job, and the module's.
	goScript := `#!/bin/bash
case "$1" in
env) [ "$2" = GOOS ] && echo darwin; [ "$2" = GOARCH ] && echo arm64; exit 0 ;;
mod) [ "$2" = verify ] && echo "all modules verified"; exit 0 ;;
test)
  case " $* " in
  *" -list "*) exit 0 ;;
  *" -race "*) run=race; package=example.com/raced ;;
  *" ` + sharded + ` "*) run=shard; package=` + sharded + ` ;;
  *) run=tests; package=example.com/module/plain ;;
  esac
  printf '%s %s\n' "${` + keyedGate + `-unset}" "${` + closedGate + `-unset}" > "$GATE_SEEN/$run"
  echo '{"Action":"pass","Package":"'"$package"'"}' ;;
esac
`
	hold := func(_ string, bash *exec.Cmd) {
		// The script as the job's tests run it: the Mac's whole tree and gates lines before the shared gate, with a
		// shard table of the module's own, and the packages the module's run and the shard take apart.
		lined := strings.Replace(bash.Args[2], "shift 5\n", "shift 5\n"+macBoxWholeTreeLine+"\n"+
			macBoxTestsGatesLine+"\n", 1)
		lined = strings.Replace(lined, boxShardTableLine, "shardTable='"+sharded+" 1'", 1)
		script, environment, scriptError := job.testsGated([]whole_tree_readers.Reader{keyed, closed}, nil, lined,
			macBoxWholeTreeLine, bash.Env)
		if scriptError != nil {
			test.Fatal(scriptError)
		}
		bash.Args[2], bash.Env = script, environment
		bash.Args = append(bash.Args[:len(bash.Args)-1], "example.com/module/plain", sharded)
	}
	_, output, gateError := gateRunWithGo(test, goScript, "./internal/edit", hold, "GATE_SEEN="+seen,
		keyedGate+"=1", closedGate+"=0")
	if gateError != nil {
		test.Fatalf("the gate failed: %v\n%s", gateError, output)
	}
	for run, want := range map[string]string{"tests": "unset 1\n", "shard": "unset 1\n", "race": "unset unset\n"} {
		if gates := string(readMaybeMissing(test, filepath.Join(seen, run))); gates != want {
			test.Errorf("the %s run saw the keyed and the failed closed reader's gates as %q, want %q:\n%s", run, gates,
				want, output)
		}
	}
}

// gatedModuleTest is the real fixture reader's tests: two that read the tree and skip with its gate closed, one whose
// name the first's is a prefix of, which an unanchored run would run too, and one that reads nothing of the tree.
const gatedModuleTest = `package gated

import (
	"os"
	"testing"
)

const nonce = NONCE

func gate(test *testing.T) {
	test.Helper()
	if os.Getenv("` + fixtureGate + `") != "1" {
		test.Skip("the tree tests run in the keyed run")
	}
}

func TestAWalk(test *testing.T) { gate(test) }

func TestBWalk(test *testing.T) { gate(test) }

func TestAWalker(test *testing.T) {}

func TestCFast(test *testing.T) {}
`

// The keyed run, through the real wrapper and a real test binary, runs with the gate at 1 and the gated tests alone,
// anchored, and each passes by name; the Tests run, with the gate unset and no run, skips them and runs the rest
// (#unexpl1). A gated reader whose tests read another variable than its gate skips them all in its keyed run, refused
// naming each. A keyed run go replays from its cache says its tests' passes as a run does. A gated reader that failed
// closed, its gate opened in Tests, runs its gated tests there, and none is said skipped.
func TestAGatedReadersKeyedRunGetsItsGateAndRunAndItsTestsRunNeither(test *testing.T) {
	test.Parallel()
	needsTools(test, "go", "sh", "sha256sum")
	module := resolvedTemporary(test)
	writeFixtureFile(test, filepath.Join(module, "go.mod"), "module example.com/gated\n\ngo 1.27\n")
	writeFixtureFile(test, filepath.Join(module, "gated", "gated_test.go"), strings.ReplaceAll(gatedModuleTest,
		"NONCE", strconv.FormatInt(time.Now().UnixNano(), 10)))
	// The go commands below read the module from disk in processes of their own, so Go's test cache keys this test on
	// it too.
	build_inputs.Record(test, module, "-test", "./gated")
	reader := whole_tree_readers.Reader{Directory: "gated", Keyed: true, Environment: []string{fixtureGate, "PWD"},
		Gate: fixtureGate, GatedTests: []string{"TestAWalk", "TestBWalk"}, Reason: "a fixture"}
	environment := append(withoutWholeTreeGates(withoutVcsStamping(os.Environ()), []whole_tree_readers.Reader{reader}),
		"GOWORK=off", "GOTOOLCHAIN=local", "GOPROXY=off", "GOFLAGS=")
	goIn := func(extra []string, arguments ...string) string {
		test.Helper()
		command := exec.Command("go", arguments...)
		command.Dir = module
		command.Env = append(slices.Clone(environment), extra...)
		output, runError := command.CombinedOutput()
		if runError != nil {
			test.Fatalf("go %s: %v\n%s", strings.Join(arguments, " "), runError, output)
		}
		return string(output)
	}
	job := &integrateJobRun{tree: module, scratch: resolvedTemporary(test), account: bufio.NewWriter(io.Discard),
		errorStream: discarded()}
	job.readers = job.newWholeTreeStage()
	keyed := job.readers.keyedBinaryOf(reader, false)
	if makeError := os.MkdirAll(filepath.Dir(keyed), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	goIn(nil, "test", "-c", "-o", keyed, "./gated")
	contents, readError := os.ReadFile(keyed)
	if readError != nil {
		test.Fatal(readError)
	}
	sum := sha256.Sum256(contents)
	writeFixtureFile(test, keyed+".sum", hex.EncodeToString(sum[:])+"\n")
	wrapper := filepath.Join(job.scratch, wholeTreeWrapperName)
	writeFixtureFile(test, wrapper, strings.ReplaceAll(wholeTreeWrapper, "BINARIES", job.readers.wholeTreeBinaries()))
	if chmodError := os.Chmod(wrapper, 0o755); chmodError != nil {
		test.Fatal(chmodError)
	}
	const importPath = "example.com/gated/gated"
	endsOf := func(stream string) map[string]string {
		return gatedResults([]byte(stream))[importPath]
	}
	keyedRun := func(gated whole_tree_readers.Reader) string {
		test.Helper()
		if childrenError := job.readers.writeWholeTreeChildren(gated, false, ""); childrenError != nil {
			test.Fatal(childrenError)
		}
		return goIn(nil, "test", "-json", "-exec", wrapper, "./gated")
	}

	keyedOutput := keyedRun(reader)
	if ends := endsOf(keyedOutput); len(ends) != 2 || ends["TestAWalk"] != "pass" || ends["TestBWalk"] != "pass" {
		test.Errorf("the keyed run ended %v, want the two gated tests passed and nothing else:\n%s", ends, keyedOutput)
	}
	testsOutput := goIn(nil, "test", "-json", "./gated")
	if ends := endsOf(testsOutput); ends["TestAWalk"] != "skip" || ends["TestBWalk"] != "skip" ||
		ends["TestAWalker"] != "pass" || ends["TestCFast"] != "pass" {
		test.Errorf("the Tests run ended %v, want the gated tests skipped and the rest passed:\n%s", ends, testsOutput)
	}
	tests := scriptTestsRun([]byte(testsOutput + boxStepMarker + "tests 1\n" + keyedOutput + boxStepMarker +
		wholeTreeJobStep + " 1\n"))
	runs, runsError := gatedRunsOf(tests.parts, tests.unread, nil)
	if runsError != nil {
		test.Fatal(runsError)
	}
	if unpassed := gatedTestsUnpassed(reader, runs.results[importPath]); len(unpassed) != 0 {
		test.Errorf("the keyed run was refused: %q", unpassed)
	}

	// Its tests read their own gate, never this one, so with this one open they skip.
	otherGate := reader
	otherGate.Gate, otherGate.Environment = "COHERE_FIXTURE_OTHER_TREE_TESTS", []string{
		"COHERE_FIXTURE_OTHER_TREE_TESTS",
		"PWD",
	}
	unopened := gatedTestsUnpassed(otherGate, endsOf(keyedRun(otherGate)))
	if len(unopened) != 2 || !strings.Contains(unopened[0], "TestAWalk skipped") ||
		!strings.Contains(unopened[1], "TestBWalk skipped") {
		test.Errorf("a gate the tests never read was refused with %q, want each gated test named skipped", unopened)
	}

	// The gated tests run as the keyed run runs them, twice, the second replayed from go's cache.
	opened := []string{fixtureGate + "=1"}
	goIn(opened, "test", "-json", "-run", reader.GatedRun(), "./gated")
	replayed := goIn(opened, "test", "-json", "-run", reader.GatedRun(), "./gated")
	if !strings.Contains(replayed, "(cached)") {
		test.Fatalf("the second run didn't replay:\n%s", replayed)
	}
	if unpassed := gatedTestsUnpassed(reader, endsOf(replayed)); len(unpassed) != 0 {
		test.Errorf("a replayed keyed run was refused: %q:\n%s", unpassed, replayed)
	}

	// Failed closed, the Tests run opens the gate, so the gated tests run there and none is said skipped.
	failedClosed := goIn(testsGatesOpened([]whole_tree_readers.Reader{reader}, nil), "test", "-json", "./gated")
	if ends := endsOf(failedClosed); ends["TestAWalk"] != "pass" || ends["TestBWalk"] != "pass" {
		test.Errorf("failed closed, the Tests run ended %v, want the gated tests passed:\n%s", ends, failedClosed)
	}
	if skipped := readTestJson([]byte(failedClosed)).skipped; len(skipped) != 0 {
		test.Errorf("failed closed, the Tests run said %v skipped, want none", skipped)
	}
}

// The list's gated readers each declare their gate whole (#unexpl1): a gate names GatedTests, GatedTests name a gate,
// the gate is a COHERE_ variable, so no shell, go or steward variable can be one, and no COHERE_VERDICT_ one, which the
// wrapper sets, and it is in the reader's environment, so its key holds its value. Each misdeclaration is refused, and
// so are two readers sharing one gate, since opening it for one that failed closed would open it for the other.
func TestEveryGatedWholeTreeReaderDeclaresItsGateWhole(test *testing.T) {
	test.Parallel()
	for _, reader := range whole_tree_readers.Readers {
		if why := reader.GateMisdeclared(); why != "" {
			test.Errorf("%s: %s", reader.Directory, why)
		}
		for _, name := range reader.GatedTests {
			if !strings.HasPrefix(name, "Test") || strings.ContainsAny(name, "/ ") {
				test.Errorf("%s: the gated test %q is no top-level test's name", reader.Directory, name)
			}
		}
	}
	whole := whole_tree_readers.Reader{Directory: "gated", Gate: fixtureGate, GatedTests: []string{"TestAWalk"},
		Environment: []string{fixtureGate, "PWD"}}
	if why := whole.GateMisdeclared(); why != "" {
		test.Errorf("a gate declared whole was refused: %s", why)
	}
	// gated is the reader with its gate named, and in its environment, so only the name is refused.
	gated := func(gate string) func(reader *whole_tree_readers.Reader) {
		return func(reader *whole_tree_readers.Reader) { reader.Gate, reader.Environment = gate, []string{gate, "PWD"} }
	}
	for name, change := range map[string]func(reader *whole_tree_readers.Reader){
		"a gate and no gatedTests": func(reader *whole_tree_readers.Reader) { reader.GatedTests = nil },
		"gatedTests and no gate":   func(reader *whole_tree_readers.Reader) { reader.Gate = "" },
		"a gate not in environment": func(
			reader *whole_tree_readers.Reader,
		) {
			reader.Environment = []string{"PWD"}
		},
	} {
		misdeclared := whole
		change(&misdeclared)
		if misdeclared.GateMisdeclared() == "" {
			test.Errorf("%s was kept", name)
		}
	}
	// A gate is a COHERE_ variable of steward's own naming, and none the wrapper sets for the run: the shell's, go's
	// and the wrapper's own, a lower-case name, and the verdict store's are each refused, in its own words.
	for gate, refusal := range map[string]string{
		"SHLVL":                      "is no COHERE_ variable",
		"GOFLAGS":                    "is no COHERE_ variable",
		"PATH":                       "is no COHERE_ variable",
		"cohere_fixture_tree_tests":  "is no COHERE_ variable",
		"COHERE_":                    "is no COHERE_ variable",
		"COHERE_VERDICT_STORE":       "is a COHERE_VERDICT_ variable",
		"COHERE_VERDICT_TREE_TESTS":  "is a COHERE_VERDICT_ variable",
		"COHERE_TREE_TESTS":          "",
		"COHERE_FIXTURE_TREE_TESTS2": "",
	} {
		misdeclared := whole
		gated(gate)(&misdeclared)
		if said := misdeclared.GateMisdeclared(); refusal == "" && said != "" ||
			!strings.Contains(said, refusal) {
			test.Errorf("the gate %s was said %q, want %q", gate, said, refusal)
		}
	}
	for _, variable := range wrapperVariables {
		misdeclared := whole
		gated(variable)(&misdeclared)
		if !strings.Contains(misdeclared.GateMisdeclared(), "is no COHERE_ variable") {
			test.Errorf("the wrapper's own %s as a gate was said %q, want refused as no COHERE_ variable", variable,
				misdeclared.GateMisdeclared())
		}
	}
	if shared := whole_tree_readers.GatesShared(whole_tree_readers.Readers); len(shared) != 0 {
		test.Errorf("the list's readers share the gates %q", shared)
	}
	other := whole
	other.Directory = "other"
	if shared := whole_tree_readers.GatesShared(
		[]whole_tree_readers.Reader{whole, other},
	); !slices.Equal(shared, []string{fixtureGate}) {
		test.Errorf("two readers sharing one gate were read as sharing %q", shared)
	}
	other.Gate, other.Environment = "COHERE_FIXTURE_OTHER_TREE_TESTS", []string{
		"COHERE_FIXTURE_OTHER_TREE_TESTS",
		"PWD",
	}
	if shared := whole_tree_readers.GatesShared([]whole_tree_readers.Reader{whole, other}); len(shared) != 0 {
		test.Errorf("two readers with gates of their own were read as sharing %q", shared)
	}
}

// A gated reader that is a row of the shard table runs in shards in Tests, and its keyed run's events follow them
// (#unexpl1): after boxApartMarker none of them is any shard's, so its shards cover its listing exactly once, its
// gated tests end once there, skipped with their gate unset, and pass by name in the keyed run.
func TestAGatedShardedReadersKeyedRunIsNoShardsRun(test *testing.T) {
	test.Parallel()
	const sharded = "example.com/keyed/internal/corpus"
	shard := func(index int, names ...string) string {
		said := boxShardMarker + strconv.Itoa(index) + " of 2 " + sharded + " 3s " + strings.Join(names, " ") + "\n"
		for _, name := range names {
			action := "pass"
			if strings.HasSuffix(name, "Walk") {
				action = "skip"
			}
			said += testEnd(sharded, action, name)
		}
		return said + `{"Action":"pass","Package":"` + sharded + `"}` + "\n"
	}
	output := boxShardListingMarker +
		sharded +
		" TestAWalk TestBWalk TestCFast\n" +
		shard(1, "TestAWalk", "TestCFast") +
		shard(2, "TestBWalk") +
		boxStepMarker +
		"sharded:" +
		sharded +
		" 3\n" +
		boxApartMarker +
		"\n" +
		testEnd(sharded, "pass", "TestAWalk") +
		testEnd(sharded, "pass", "TestBWalk") +
		`{"Action":"pass","Package":"` +
		sharded +
		`"}` +
		"\n" +
		boxStepMarker +
		wholeTreeJobStep +
		" 2\n"
	verdict := readTestJson([]byte(output))
	if len(verdict.shardGaps) != 0 || verdict.failed() {
		test.Errorf("the shards read with gaps %q, failed %t, want none", verdict.shardGaps, verdict.failed())
	}
	if ends := verdict.shardedRuns[sharded].testEnds; len(ends["TestAWalk"]) != 1 || len(ends["TestBWalk"]) != 1 {
		test.Errorf("the gated tests ended in shards %v, want once each", ends)
	}
	if skipped := verdict.skipped[sharded]; !slices.Equal(skipped, []string{"TestAWalk", "TestBWalk"}) {
		test.Errorf("the shards said %q skipped, want the gated tests", skipped)
	}
	tests := scriptTestsRun([]byte(output))
	runs, runsError := gatedRunsOf(tests.parts, tests.unread, nil)
	if runsError != nil {
		test.Fatal(runsError)
	}
	reader := whole_tree_readers.Reader{Directory: "internal/corpus", Gate: fixtureGate,
		GatedTests: []string{"TestAWalk", "TestBWalk"}}
	if unpassed := gatedTestsUnpassed(reader, runs.results[sharded]); len(unpassed) != 0 {
		test.Errorf("the keyed run after the shards was refused: %q", unpassed)
	}
}

// The gate's script prints boxApartMarker before the whole tree readers' own run, after the module's (#unexpl1).
func TestTheGatesScriptMarksTheReadersRunApart(test *testing.T) {
	test.Parallel()
	needsTools(test, "bash", "sha256sum")
	_, output, gateError := gateRun(test, "GATE_BARRIER="+test.TempDir(), "GATE_BARRIER_COUNT=1",
		"wholeTreeDue=example.com/whole", "wholeTreeExec=/usr/bin/true")
	if gateError != nil {
		test.Fatalf("the gate failed: %v\n%s", gateError, output)
	}
	said := string(output)
	module := strings.Index(said, `"Package":"example.com/module"`)
	marker := strings.Index(said, "\n"+boxApartMarker+"\n")
	whole := strings.Index(said, `"Package":"example.com/whole"`)
	if module < 0 || marker < module || whole < marker {
		test.Errorf("the run isn't printed module, apart marker, readers:\n%s", said)
	}
}
