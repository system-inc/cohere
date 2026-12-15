//go:build unix

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
)

// wholeTreeWrapperBefore is the plain wrapper every pass kept before the exec prefix was keyed through, byte for byte:
// its runner, which each key holds, is the script's line and these bytes, so a stage with no prefix must write and hash
// exactly these, or every pass kept so far reruns.
const wholeTreeWrapperBefore = `#!/bin/sh
log="$(dirname "$1")/whole-tree-testlog.txt"; shift
keyed="BINARIES/$(printf '%s' "$PWD" | sha256sum | cut -c1-16).test"
want=$(cat "$keyed.sum") || { echo "steward: no keyed binary for $PWD" >&2; exit 1; }
got=$(sha256sum "$keyed" | cut -c1-64)
if [ "$got" != "$want" ]; then
  echo "steward: the keyed binary $keyed is $got, not the $want its key holds" >&2
  exit 1
fi
child=""
if [ -e "$keyed.path" ]; then child=$(cat "$keyed.path") || exit 1; fi
cgo=""
if [ -e "$keyed.cgo" ]; then cgo="CGO_ENABLED=$(cat "$keyed.cgo")" || exit 1; fi
verdicts=""
pending=""
if [ -e "$keyed.verdicts" ]; then
  verdicts="COHERE_VERDICT_STORE=$(cat "$keyed.verdicts")" || exit 1
  pending="COHERE_VERDICT_PENDING=$keyed.verdicts-pending"
fi
gate=""
run=""
if [ -e "$keyed.gate" ]; then
  gate="$(cat "$keyed.gate")=1" || exit 1
  run="-test.run=$(cat "$keyed.run")" || exit 1
fi
for variable in $(env | sed -n 's/^\(GIT_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$variable"; done
unset COHERE_VERDICT_STORE COHERE_VERDICT_PENDING
temporary="$keyed.tmp"
rm -rf "$temporary" && mkdir "$temporary" || { echo "steward: no temporary root at $temporary" >&2; exit 1; }
env PATH="$child" TMPDIR="$temporary" GOTMPDIR="$temporary" ${cgo:+"$cgo"} ${verdicts:+"$verdicts"} \
  ${pending:+"$pending"} ${gate:+"$gate"} "$keyed" -test.testlogfile="$log" "$@" ${run:+"$run"}
status=$?
rm -rf "$temporary"
exit "$status"
`

// A stage with no exec prefix wraps and keys each reader's run exactly as every pass kept so far was keyed: its plain
// and -race wrappers are wholeTreeWrapperBefore's bytes, and its runners, plain, gated and -race, the script's lines
// and those bytes, so each pass the replay store keeps still replays.
func TestAStageWithNoExecPrefixKeysEachRunAsBefore(test *testing.T) {
	test.Parallel()
	stage := &wholeTreeStage{}
	raceBefore := strings.Replace(wholeTreeWrapperBefore, `cut -c1-16).test"`, `cut -c1-16).race.test"`, 1)
	runnerBefore := `go test $countFlag -timeout 30m -json -exec "$wholeTreeExec" $wholeTreeDue` + "\n" +
		wholeTreeWrapperBefore
	gated := whole_tree_readers.Reader{Directory: "gated", Gate: "COHERE_FIXTURE_TREE_TESTS",
		GatedTests: []string{"TestAWalk", "TestBWalk"}}
	for _, row := range []struct {
		name, got, want string
	}{
		{"the plain wrapper", stage.wholeTreeWrapper(), wholeTreeWrapperBefore},
		{"the -race wrapper", stage.wholeTreeRaceWrapper(), raceBefore},
		{"the runner", stage.wholeTreeRunner(), runnerBefore},
		{"an ungated reader's runner", stage.wholeTreeRunnerOf(whole_tree_readers.Reader{Directory: "plain"}),
			runnerBefore},
		{"a gated reader's runner", stage.wholeTreeRunnerOf(gated), runnerBefore +
			"\nCOHERE_FIXTURE_TREE_TESTS=1 -test.run=^(TestAWalk|TestBWalk)$"},
		{"the -race runner", stage.wholeTreeRaceRunner("^TestAWalk$"), `go test $countFlag -timeout 30m -json -race ` +
			`-exec "$wholeTreeRaceExec" -run "$run" "${race%%@*}"` + "\n^TestAWalk$\n" + raceBefore},
	} {
		if row.got != row.want {
			test.Errorf("%s with no exec prefix reads\n%s\nwant\n%s", row.name, row.got, row.want)
		}
	}
}

// The exec prefix is in every key (#stewverb): a stage running its readers behind one keys them apart from a stage
// running them directly and from one behind another prefix, plain run and -race run alike, so a pass kept one way never
// replays another. The wrapper it writes runs the keyed binary behind the prefix's words, each shell-quoted.
func TestTwoExecPrefixesKeyAReaderApart(test *testing.T) {
	test.Parallel()
	fixture := newWholeTreeJobFixture(test)
	token := "./internal/corpus" + raceRunSeparator + "^TestAWalk$"
	keysOf := func(prefix []string) (*integrateJobRun, []string) {
		test.Helper()
		job := fixture.job(test)
		job.readers.execPrefix = prefix
		_, due, _, wholeTreeError := job.readers.plan(fixture.readers, fixture.packages(), []string{token},
			fixture.build)
		if wholeTreeError != nil || len(due) != 2 || due[0].race || !due[1].race {
			test.Fatalf("behind %q the job ran %v apart (%v), want the corpus's plain run and its -race run", prefix,
				due, wholeTreeError)
		}
		return job, []string{due[0].key, due[1].key}
	}
	_, direct := keysOf(nil)
	broker, brokered := keysOf([]string{"/usr/local/sbin/loom-job-runner", "test-exec"})
	_, other := keysOf([]string{"/usr/local/sbin/loom-job-runner", "other-exec"})
	for index, run := range []string{"plain", "-race"} {
		if direct[index] == brokered[index] || brokered[index] == other[index] || direct[index] == other[index] {
			test.Errorf("the %s run keyed %s directly, %s behind test-exec and %s behind other-exec, want three keys",
				run, direct[index], brokered[index], other[index])
		}
	}
	for _, name := range []string{wholeTreeWrapperName, wholeTreeRaceWrapperName} {
		wrapper, readError := os.ReadFile(filepath.Join(broker.scratch, name))
		if readError != nil || !strings.Contains(string(wrapper),
			`${gate:+"$gate"} '/usr/local/sbin/loom-job-runner' 'test-exec' "$keyed" -test.testlogfile="$log"`) ||
			strings.Contains(string(wrapper), "BINARIES") {
			test.Errorf("the wrapper %s reads %q (%v), want the keyed binary run behind the prefix", name, wrapper,
				readError)
		}
	}
}

// The wrapper runs the reader's keyed binary behind the exec prefix: the prefix's first word is run, handed its other
// words, then the keyed binary, its test log, and go test's arguments, in that order, a word holding a space or a quote
// passed whole. With no prefix the keyed binary is run itself, handed the same arguments.
func TestTheWrapperRunsTheKeyedBinaryBehindItsExecPrefix(test *testing.T) {
	test.Parallel()
	needsTools(test, "sh", "sha256sum")
	binaries, directory, work := resolvedTemporary(test), resolvedTemporary(test), resolvedTemporary(test)
	record := filepath.Join(resolvedTemporary(test), "record")
	// The keyed binary and the prefix each stand in for what they run: each writes who it is and what it was handed,
	// with the shell's own printf, since the wrapper runs each with an empty `PATH`.
	keyed := keyedBinary(binaries, directory)
	writeExecutableFixture(test, keyed, "#!/bin/sh\nprintf '%s\\n' binary \"$@\" > '"+record+"'\n")
	sum, sumError := exec.Command("sha256sum", keyed).Output()
	if sumError != nil {
		test.Fatal(sumError)
	}
	writeFixtureFile(test, keyed+".sum", strings.Fields(string(sum))[0]+"\n")
	broker := filepath.Join(resolvedTemporary(test), "a broker's", "run")
	writeExecutableFixture(test, broker, "#!/bin/sh\nprintf '%s\\n' broker \"$@\" > '"+record+"'\n")
	log := "-test.testlogfile=" + filepath.Join(work, wholeTreeTestLogName)
	for _, row := range []struct {
		name   string
		prefix []string
		want   []string
	}{
		{"no prefix", nil, []string{"binary", log, "-test.v", "a word"}},
		{"a broker and its verb", []string{broker, "test exec"}, []string{"broker", "test exec", keyed, log, "-test.v",
			"a word"}},
	} {
		wrapper := filepath.Join(resolvedTemporary(test), wholeTreeWrapperName)
		stage := &wholeTreeStage{execPrefix: row.prefix}
		writeExecutableFixture(test, wrapper, strings.Replace(stage.wholeTreeWrapper(), "BINARIES", binaries, 1))
		run := exec.Command(wrapper, filepath.Join(work, "the.test"), "-test.v", "a word")
		run.Dir = directory
		run.Env = append(os.Environ(), "PWD="+directory)
		if output, runError := run.CombinedOutput(); runError != nil {
			test.Fatalf("%s: the wrapper ended %v:\n%s", row.name, runError, output)
		}
		said, readError := os.ReadFile(record)
		if readError != nil {
			test.Fatal(readError)
		}
		if want := strings.Join(row.want, "\n") + "\n"; string(said) != want {
			test.Errorf("%s: the run was handed\n%s\nwant\n%s", row.name, said, want)
		}
	}
}
