package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

// The runner's go-test verb (#stewverb): a proof whose script runs as a pool Mac's second account, B, has its tests'
// verdicts recorded only when the runner's own go ran them, which the script asks for as
// `loom-job-runner go-test [-race] [-run=<pattern>] <pattern>...` on the end the runner names in goTestFileVariable
// (loom-node job_wrapper/go_test_client.go). Root runs `go test -json` with the job kind's own flags and environment
// in a fresh copy of the job's work, one verb at a time, and streams go's output and exit back. So when the job hands
// steward that end, and only then, the gate's recorded runs, the module's, each shard's and the -race runs, go through
// the verb, one after another (throughGoTestVerb); the shard listing, the whole tree readers, the test binaries' builds
// and the checks' own go tests stay on the account's own go. And since the verb tests the work, never the tree the lay
// copies, the preflight first holds the work to the very commit the job judges (workHeldToMerge, road (c)).

// goTestFileVariable names the descriptor of the runner's go-test verb, which the runner sets in a second account's
// script alone.
const goTestFileVariable = "LOOM_GO_TEST_FD"

// goTestRunner is where loom-node's release lays the runner, root:root 0755, on Linux and on a Mac alike: its
// runnerPath (loom-node job_wrapper/jobwrapper.go), the path every job's sudoers line and a Mac's LaunchDaemon run
// it by. goTestRunnerVariable names another in its place, for a test.
const (
	goTestRunner         = "/usr/local/sbin/loom-job-runner"
	goTestRunnerVariable = "COHERE_DEV_INTEGRATE_JOB_RUNNER"
)

// goTestVerbRunner is the runner whose go-test verb the tests run through, read from lookup, the job's environment:
// empty when goTestFileVariable is empty or unset, so the tests run as they always have, and else goTestRunner, or
// the one goTestRunnerVariable names, which must stand there as an executable file, or why it doesn't, naming both.
func goTestVerbRunner(lookup func(string) string) (string, error) {
	if strings.TrimSpace(lookup(goTestFileVariable)) == "" {
		return "", nil
	}
	runner := goTestRunner
	if standIn := strings.TrimSpace(lookup(goTestRunnerVariable)); standIn != "" {
		runner = standIn
	}
	information, statError := os.Stat(runner)
	switch {
	case statError != nil:
		return "", fmt.Errorf("%s is set, so the tests run through the runner's go-test verb, and the runner "+
			"isn't at %s: %w", goTestFileVariable, runner, statError)
	case !information.Mode().IsRegular() || information.Mode().Perm()&0o111 == 0:
		return "", fmt.Errorf("%s is set, so the tests run through the runner's go-test verb, and %s is no "+
			"executable file but %s", goTestFileVariable, runner, information.Mode())
	}
	return runner, nil
}

// workHeldToMerge is the preflight's last part when the job hands the tests the runner's go-test verb
// (goTestVerbRunner, read from lookup), and nothing otherwise: the work's `HEAD` and first parent read in the job's
// own directory, held to the merge and its base (workHeld), and then the runner kept as the one the tests run through
// (gateScript), so they go through the verb only once the work is the tree the job judges. A runner that isn't
// there, a work that doesn't read, or one that isn't the merge refuses the job before any test, saying why.
func (job *integrateJobRun) workHeldToMerge(lookup func(string) string) (string, int) {
	runner, runnerError := goTestVerbRunner(lookup)
	if runnerError != nil {
		fmt.Fprintf(job.errorStream, "steward: %v, so no test runs\n", runnerError)
		return "", 1
	}
	if runner == "" {
		return "", 0
	}
	parents, parentsError := trustedGit(job.directory, "rev-list", "--parents", "-n", "1", "HEAD")
	if parentsError != nil {
		fmt.Fprintf(job.errorStream, "steward: the job's work at %s has no HEAD to read (%v), and the runner's "+
			"go-test verb tests the work, so no test runs\n", job.directory, parentsError)
		return "", 1
	}
	if refusal := workHeld(parents, job.merge, job.base); refusal != "" {
		fmt.Fprintf(job.errorStream, "steward: %s, so no test runs\n", refusal)
		return "", 1
	}
	job.goTestRunner = runner
	return "the tests through " + runner + "'s go-test verb, in the work at " + shortCommit(job.merge), 0
}

// workHeld is why the work, whose `HEAD` and parents parents says as `git rev-list --parents -n 1 HEAD` prints them,
// isn't the tree the job judges, empty when it is: its `HEAD` must be merge by its whole sha, and its first parent
// base, the merge's first parent as the preflight read it from the job's history. A fill judges the commit it runs
// at and read no base, so with base empty the first parent isn't held. Each refusal names both commits.
func workHeld(parents string, merge string, base string) string {
	fields := strings.Fields(parents)
	if len(fields) == 0 || fields[0] != merge {
		head := "nothing"
		if len(fields) > 0 {
			head = fields[0]
		}
		return fmt.Sprintf("the job's work is at %s, and the job judges %s: the runner's go-test verb tests the "+
			"work, so its verdicts would be another tree's", head, merge)
	}
	if base == "" {
		return ""
	}
	if len(fields) < 2 || fields[1] != base {
		first := "no parent"
		if len(fields) >= 2 {
			first = fields[1]
		}
		return fmt.Sprintf("the job's work at %s has %s as its first parent, and the preflight read the merge onto "+
			"%s: the runner's go-test verb tests the work, so its verdicts would be another base's", merge, first,
			base)
	}
	return ""
}

// goTestVerbBlock is the part of the gate's script that keeps the verb's end aside before
// sharedBoxRunnerVariablesBlock takes every runner's variable out of the tests' environment, and defines goTestVerb,
// the one call that hands it on: runner's go-test verb, handed its arguments, with the end in its own environment
// alone, so no test reads it.
func goTestVerbBlock(runner string) string {
	return `# The runner's go-test verb's end, kept here before the runner's variables leave the tests' environment, and
# handed to the verb's own call alone (#stewverb).
goTestEnd="${` + goTestFileVariable + `:-}"; goTestRunner=` + shellQuoted(runner) + `
goTestVerb() { ` + goTestFileVariable + `="$goTestEnd" "$goTestRunner" go-test "$@"; }
`
}

// goTestVerbSeriesMarker is the series line the gate's script says when its test jobs run one after another because
// the verb runs one go test at a time (boxSeriesMarker).
const goTestVerbSeriesMarker = boxSeriesMarker + "the runner's go-test verb runs one go test at a time, so the " +
	"test jobs run one after another"

// goTestVerbRewrites are what throughGoTestVerb replaces in the gate's script, each from with to, and how many times
// from must stand there: each recorded go test's own flags, the count, -work, -timeout and -json, which the kind's row
// and the verb carry, left to the verb, its `-run` joined to its pattern, as the client carries only a joined one;
// the shards of a sharded package run each waiting for the one before; and the test jobs choose to run one after
// another before any other choice is read. A gate script that holds any of them another number of times is not the one
// this was written for, so the job refuses rather than run part of it beside the verb.
var goTestVerbRewrites = []struct {
	from  string
	to    string
	count int
}{
	// The module's run, handed every package (sharedBoxGate).
	{`go test $countFlag -timeout ` + sharedBoxTestTimeout + ` -json "$@"`, `goTestVerb "$@"`, 1},
	// The module's run beside the shard table's packages.
	{`go test $countFlag -timeout ` + sharedBoxTestTimeout + ` -json $others`, `goTestVerb $others`, 1},
	// The -race run of the plain race tokens.
	{`go test $countFlag -timeout ` + sharedBoxTestTimeout + ` -json -race $plainRaces`,
		`goTestVerb -race $plainRaces`, 1},
	// Each narrowed -race run, its run joined to -run.
	{`go test $countFlag -timeout ` + sharedBoxTestTimeout + ` -json -race -run "${race#*` + raceRunSeparator + `}"`,
		`goTestVerb -race -run="${race#*` + raceRunSeparator + `}"`, 1},
	// A sharded package whose listing held no test, run whole, in a stage's job and alone, under the plain run's and
	// the -race run's shards each (sharedBoxShards).
	{`go test $countFlag ${raceFlag:-} -timeout ` + sharedBoxTestTimeout + ` -json "$sharded"`,
		`goTestVerb ${raceFlag:-} "$sharded"`, 4},
	// Each shard, its tests joined to -run, on the root's threads rather than two of its own.
	{`GOMAXPROCS=2 go test $countFlag ${raceFlag:-} -timeout ` + sharedBoxTestTimeout + ` -json \` + "\n" +
		`        -run "^(${shardNames[shard]// /|})$"`,
		`goTestVerb ${raceFlag:-} \` + "\n" + `        -run="^(${shardNames[shard]// /|})$"`, 2},
	// The shards run one after another: each is waited for as it ends, and a red one remembered.
	{"    ) &\n    shardProcesses=\"$shardProcesses $!\"", `    ) || shardsFailedInSeries=1`, 2},
	{`  for shardProcess in $shardProcesses; do wait "$shardProcess" || shardsFailed=1; done`,
		`  [ -z "${shardsFailedInSeries:-}" ] || shardsFailed=1`, 2},
	// The test jobs one after another, whatever the forecast, the box or its budget asks.
	{`besideAtOnce=""` + "\n" + `if [ -n "${` + boxCoreBudgetVariable + `:-}" ]; then`,
		`besideAtOnce=""` + "\n" + `if [ -n "${goTestRunner:-}" ]; then` + "\n" +
			`  echo "` + goTestVerbSeriesMarker + `"` + "\n" +
			`elif [ -n "${` + boxCoreBudgetVariable + `:-}" ]; then`, 1},
}

// throughGoTestVerb is script, the gate's (sharedBoxGate, as macBoxScript holds it), with its recorded go tests run
// through runner's go-test verb (goTestVerbRewrites), the verb's end kept for them alone (goTestVerbBlock), or why it
// can't be: a script holding a rewritten part another number of times than the verb's road expects.
func throughGoTestVerb(script string, runner string) (string, error) {
	held := []error{}
	if count := strings.Count(script, sharedBoxRunnerVariablesBlock); count != 1 {
		held = append(held, fmt.Errorf("the gate's script holds the runner's variables' block %d times, not once",
			count))
	}
	for _, rewrite := range goTestVerbRewrites {
		if count := strings.Count(script, rewrite.from); count != rewrite.count {
			held = append(held, fmt.Errorf("the gate's script holds %q %d times, not %d", rewrite.from, count,
				rewrite.count))
		}
	}
	if heldError := errors.Join(held...); heldError != nil {
		return "", fmt.Errorf("the tests can't run through the runner's go-test verb: %w", heldError)
	}
	verbScript := strings.Replace(script, sharedBoxRunnerVariablesBlock,
		goTestVerbBlock(runner)+sharedBoxRunnerVariablesBlock, 1)
	for _, rewrite := range goTestVerbRewrites {
		verbScript = strings.ReplaceAll(verbScript, rewrite.from, rewrite.to)
	}
	return verbScript, nil
}
