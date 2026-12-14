//go:build darwin || linux

package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/testing/executable_testing"
)

// swiftTreeStandIn stands in for swift in a run whose processes the sampler reads: it runs `tree-child`, which runs
// `tree-grandchild`, which lives two seconds, then prints `swift.reply` and exits 1. Each script runs a line after
// the one it waits on, so no shell execs its last command in its own place and every process keeps its own pid.
const swiftTreeStandIn = `#!/bin/sh
"$INTEGRATE_JOB_REPLIES/tree-child"
cat "$INTEGRATE_JOB_REPLIES/swift.reply"
exit 1
`

// swiftTreeRow is a row of the table a refusal writes, its pid, its parent and its command line.
var swiftTreeRow = regexp.MustCompile(`(?m)^  pid (\d+), parent (\d+), started [^,]+, seen \S+ to \S+: (.*)$`)

// swiftTreeHeading is the table's heading, holding swift's pid.
var swiftTreeHeading = regexp.MustCompile(`(?m)^steward: the processes under swift test \(pid (\d+)\), reading the ` +
	`process table \d+ times 250ms apart: `)

// A refused run writes the processes under swift after swift's own lines (#e0nbrqs): swift, the child it started and
// the grandchild the child started, each with its parent, so the chain from swift down reads from the rows.
func TestARefusedSwiftRunWritesEveryProcessUnderSwiftWithItsParent(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	environment := fixture.withSwiftTests(true, swiftTestsFailing)
	for name, script := range map[string]string{
		filepath.Join(filepath.Dir(fixture.log), "swift"): swiftTreeStandIn,
		filepath.Join(fixture.replies, "tree-child"): "#!/bin/sh\n\"$INTEGRATE_JOB_REPLIES/tree-grandchild\"\n" +
			"echo the child ended\n",
		// Timing: two seconds is eight of the sampler's reads, so a loaded box still reads the grandchild alive.
		filepath.Join(fixture.replies, "tree-grandchild"): "#!/bin/sh\nsleep 2\necho the grandchild ended\n",
	} {
		if writeError := executable_testing.WriteFile(name, []byte(script), 0o755); writeError != nil {
			test.Fatal(writeError)
		}
	}
	ran := fixture.integrateJob(fixture.merged(), environment...)
	if ran.exit != 1 || ran.integrated != "" {
		test.Fatalf("the integrate job exited %d, its last line %q, want 1 and no landing:\n%s", ran.exit,
			ran.lastLine, ran.errors)
	}
	heading := swiftTreeHeading.FindStringSubmatch(ran.errors)
	if heading == nil {
		test.Fatalf("the refusal writes no table of the processes under swift:\n%s", ran.errors)
	}
	if strings.Index(ran.errors, heading[0]) < strings.Index(ran.errors, " Its last 60 lines, of `swift test") {
		test.Errorf("the table comes before swift's own lines:\n%s", ran.errors)
	}
	parents := map[string]string{}
	pids := map[string]string{}
	for _, row := range swiftTreeRow.FindAllStringSubmatch(ran.errors[strings.Index(ran.errors, heading[0]):], -1) {
		for _, program := range []string{"/swift test ", "/tree-child", "/tree-grandchild"} {
			if strings.Contains(row[3], program) {
				pids[program], parents[program] = row[1], row[2]
			}
		}
	}
	for program, wantParent := range map[string]string{"/swift test ": "", "/tree-child": heading[1],
		"/tree-grandchild": pids["/tree-child"]} {
		if pids[program] == "" {
			test.Errorf("the table has no row for %s:\n%s", program, ran.errors)
			continue
		}
		if wantParent != "" && parents[program] != wantParent {
			test.Errorf("%s's row names parent %s, want %s:\n%s", program, parents[program], wantParent, ran.errors)
		}
	}
	if pids["/swift test "] != heading[1] {
		test.Errorf("swift's row is pid %s, and the heading names pid %s:\n%s", pids["/swift test "], heading[1],
			ran.errors)
	}
}

// A passing run says in one line how many distinct processes it saw under swift, and writes no table.
func TestAPassingSwiftRunSaysHowManyProcessesItSawAndWritesNoTable(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	environment := fixture.withSwiftTests(true, swiftTestsPassing)
	ran := fixture.integrateJob(fixture.merged(), environment...)
	if ran.exit != 0 || ran.integrated == "" {
		test.Fatalf("the integrate job exited %d, its last line %q:\n%s", ran.exit, ran.lastLine, ran.errors)
	}
	said := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(integrateJobAccount) + `swift-tests saw \d+ distinct ` +
		`process(es)? under swift test, reading the process table \d+ times 250ms apart$`)
	if !said.MatchString(ran.errors) {
		test.Errorf("the account doesn't say how many processes it saw under swift:\n%s", ran.errors)
	}
	if swiftTreeHeading.MatchString(ran.errors) || swiftTreeRow.MatchString(ran.errors) {
		test.Errorf("a pass writes the table of the processes under swift:\n%s", ran.errors)
	}
}

// processTreeChildrenVariable, set to a count, makes TestProcessTreeHelper start that many copies of this test binary
// and wait for them, each holding for processTreeHoldVariable's time, so a test reads a real tree of its own binary
// and starts no other program (#5wj23dd).
const (
	processTreeChildrenVariable = "COHERE_DEV_PROCESS_TREE_CHILDREN"
	processTreeHoldVariable     = "COHERE_DEV_PROCESS_TREE_HOLD"
)

// TestProcessTreeHelper is the process tree's tests' child, run as this binary under -test.run: with
// processTreeHoldVariable set it holds that long and returns, and with processTreeChildrenVariable set it starts that
// many holding copies of itself and waits for each, so none outlives it. Run with neither, as every package run does,
// it returns at once.
func TestProcessTreeHelper(test *testing.T) {
	test.Parallel()
	if hold, set := os.LookupEnv(processTreeHoldVariable); set {
		duration, parseError := time.ParseDuration(hold)
		if parseError != nil {
			test.Fatal(parseError)
		}
		time.Sleep(duration)
		return
	}
	count, set := os.LookupEnv(processTreeChildrenVariable)
	if !set {
		return
	}
	children, countError := strconv.Atoi(count)
	if countError != nil {
		test.Fatal(countError)
	}
	environment := []string{processTreeHoldVariable + "=1s"}
	for _, variable := range os.Environ() {
		if !strings.HasPrefix(variable, processTreeChildrenVariable+"=") {
			environment = append(environment, variable)
		}
	}
	started := make([]*exec.Cmd, 0, children)
	for range children {
		child := processTreeHelper(environment)
		if startError := child.Start(); startError != nil {
			test.Fatal(startError)
		}
		started = append(started, child)
	}
	for _, child := range started {
		if waitError := child.Wait(); waitError != nil {
			test.Error(waitError)
		}
	}
}

// processTreeHelper is this test binary run as TestProcessTreeHelper alone, in environment.
func processTreeHelper(environment []string) *exec.Cmd {
	helper := exec.Command(os.Args[0], "-test.run=^TestProcessTreeHelper$")
	helper.Env = environment
	return helper
}

// The sampler keeps at most its bound of rows, and counts each sighting past it: this binary started as a helper that
// starts thirty holding copies of itself at once, sampled with a bound of five, keeps five rows and says it dropped
// the rest.
func TestTheProcessTreeKeepsNoMoreRowsThanItsBoundAndCountsTheRest(test *testing.T) {
	test.Parallel()
	helper := processTreeHelper(append(os.Environ(), processTreeChildrenVariable+"=30"))
	sampled, runError := runSampled(context.Background(), helper, 20*time.Millisecond, 5)
	if runError != nil {
		test.Fatal(runError)
	}
	if len(sampled.rows) != 5 || sampled.dropped == 0 {
		test.Errorf("the sampler kept %d rows and dropped %d sightings, want 5 rows and some dropped:\n%s",
			len(sampled.rows), sampled.dropped, sampled.table(swiftTreeShown))
	}
	if want := "; " + strconv.Itoa(sampled.dropped) + " sightings of processes past its bound of 5 rows were " +
		"dropped"; !strings.Contains(sampled.table(swiftTreeShown), want) {
		test.Errorf("the table doesn't say %q:\n%s", want, sampled.table(swiftTreeShown))
	}
}

// The sampling ends when a read shows the process it started exited, then waits for it: this binary started to exit 3
// at once (exitCodeVariable) is read, reaped and its exit returned, long before the bound the test hands it.
func TestTheSamplingEndsWhenTheProcessItStartedExits(test *testing.T) {
	test.Parallel()
	// A readiness bound: the child exits in milliseconds, and only a sampler that never sees it exit reaches this.
	bounded, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	exiting := exec.Command(os.Args[0])
	exiting.Env = append(os.Environ(), exitCodeVariable+"=3")
	sampled, runError := runSampled(bounded, exiting, swiftTreeInterval, swiftTreeKept)
	if bounded.Err() != nil {
		test.Errorf("the sampler read the table until its bound passed, after %d reads", sampled.samples)
	}
	var exited *exec.ExitError
	if !errors.As(runError, &exited) || exited.ExitCode() != 3 {
		test.Errorf("the sampled child ended with %v, want exit 3", runError)
	}
	if sampled.samples == 0 || sampled.unread != "" {
		test.Errorf("the sampler read the table %d times, its failure %q, want a read and none", sampled.samples,
			sampled.unread)
	}
}
