//go:build darwin || linux

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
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
// the grandchild the child started, each with its parent, so the chain from swift down reads from the rows, and, since
// it ended before its bound, no list of the tests still running (#4yek22e). A process seen between its fork and its
// exec shows its parent's command line, so the test finds each program by the chain from swift's pid, never by its
// command line alone (#0mnepcv).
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
	// Only a run stopped at its bound says which tests were still running.
	if strings.Contains(ran.errors, " swift test started had ") {
		test.Errorf("a run that failed before its bound lists the tests still running:\n%s", ran.errors)
	}
	rows := swiftTreeRow.FindAllStringSubmatch(ran.errors[strings.Index(ran.errors, heading[0]):], -1)
	swiftCommand := ""
	for _, row := range rows {
		if row[1] == heading[1] {
			swiftCommand = row[3]
		}
	}
	if !strings.Contains(swiftCommand, "/swift test ") {
		test.Errorf("the row for the heading's pid %s reads %q, want swift test's:\n%s", heading[1], swiftCommand,
			ran.errors)
	}
	chain := map[string]bool{heading[1]: true}
	for _, program := range []string{"/tree-child", "/tree-grandchild"} {
		under := map[string]bool{}
		for _, row := range rows {
			if strings.Contains(row[3], program) && chain[row[2]] {
				under[row[1]] = true
			}
		}
		if len(under) == 0 {
			test.Errorf("the table has no row for %s whose parent is the row before it in the chain from swift:\n%s",
				program, ran.errors)
			return
		}
		chain = under
	}
}

// A row's command line is read at every sighting, so a process seen between its fork and its exec, showing its
// parent's command line, and a shell that execs a shell script, whose name stays `sh`, each read as the program they
// went on to run; a process first read without a command line reads as its name until one can be read, and one that
// can no longer be read, as an exited process's can't, keeps the last read (#0mnepcv).
func TestARowReadsItsCommandLineAtEverySighting(test *testing.T) {
	test.Parallel()
	began := time.Unix(1_000, 0)
	commands := map[int]string{10: "/bin/sh swift test", 11: "/bin/sh swift test"}
	tree := &processTree{root: 10, bound: swiftTreeKept, rows: map[processKey]*processRow{},
		readCommand: func(pid int) string { return commands[pid] }}
	read := []processSighting{
		{pid: 10, parent: 1, started: began, name: "sh"},
		{pid: 11, parent: 10, started: began.Add(time.Millisecond), name: "sh"},
		{pid: 12, parent: 11, started: began.Add(2 * time.Millisecond), name: "sh"},
	}
	commandOf := func(sighting processSighting) string {
		row := tree.rows[processKey{pid: sighting.pid, started: sighting.started.UnixNano()}]
		if row == nil {
			return ""
		}
		return row.command
	}
	tree.take(read, 0)
	if got := commandOf(read[2]); got != "sh" {
		test.Errorf("a process whose command line can't be read reads %q, want its name, sh", got)
	}
	commands[11], commands[12] = "/bin/sh tree-child", "/bin/sh tree-grandchild"
	tree.take(read, time.Second)
	for _, want := range []struct {
		sighting processSighting
		command  string
	}{{read[1], "/bin/sh tree-child"}, {read[2], "/bin/sh tree-grandchild"}} {
		if got := commandOf(want.sighting); got != want.command {
			test.Errorf("pid %d, read again under the same name, reads %q, want %q", want.sighting.pid, got,
				want.command)
		}
	}
	delete(commands, 12)
	read[2].ended = true
	tree.take(read, 2*time.Second)
	if got := commandOf(read[2]); got != "/bin/sh tree-grandchild" {
		test.Errorf("pid 12, exited and no longer read, reads %q, want the last command line read", got)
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

// processTreeHungVariable, set to a path holding a copy of this test binary, makes TestProcessTreeHelper start that
// copy blocked on its standard input, which only this helper's end closes, then three short-lived copies of itself
// one after another, then wait on the blocked one, so it hangs until it is stopped. processTreeBlockedVariable makes
// the blocked copy read its standard input to its end and return.
const (
	processTreeHungVariable    = "COHERE_DEV_PROCESS_TREE_HUNG"
	processTreeBlockedVariable = "COHERE_DEV_PROCESS_TREE_BLOCKED"
)

// processTreeSwiftVariable makes TestProcessTreeHelper stand in for a swift test that hangs: it prints
// processTreeSwiftLines, three tests started and two of them ended, then reads its standard input to its end.
const processTreeSwiftVariable = "COHERE_DEV_PROCESS_TREE_SWIFT"

// processTreeSwiftLines is the hanging swift test's output: aHangingTest() starts, records an issue, which is no end,
// and never ends, while a Swift Testing test and an XCTest test start and pass around it.
const processTreeSwiftLines = "◇ Test run started.\n◇ Test aPassingTest() started.\n" +
	"◇ Test aHangingTest() started.\nTest Case '-[Alpha.AlphaTests testPasses]' started.\n" +
	"✔ Test aPassingTest() passed after 0.001 seconds.\n" +
	"✘ Test aHangingTest() recorded an issue at AlphaTests.swift:3:5: Expectation failed: 1 == 2\n" +
	"Test Case '-[Alpha.AlphaTests testPasses]' passed (0.001 seconds).\n"

// TestProcessTreeHelper is the process tree's tests' child, run as this binary under -test.run: with
// processTreeHoldVariable set it holds that long and returns, with processTreeChildrenVariable set it starts that
// many holding copies of itself and waits for each, so none outlives it, and with processTreeSwiftVariable set it
// prints a hanging swift test's lines and blocks. Run with none, as every package run does, it returns at once.
func TestProcessTreeHelper(test *testing.T) {
	test.Parallel()
	if _, set := os.LookupEnv(processTreeSwiftVariable); set {
		if _, writeError := os.Stdout.WriteString(processTreeSwiftLines); writeError != nil {
			test.Fatal(writeError)
		}
		// Ignored: any end of the input, its writer's exit among them, is the end of the hang.
		_, _ = io.Copy(io.Discard, os.Stdin)
		return
	}
	if _, set := os.LookupEnv(processTreeBlockedVariable); set {
		// Ignored: any end of the input, its writer's exit among them, is the end of the block.
		_, _ = io.Copy(io.Discard, os.Stdin)
		return
	}
	if hung, set := os.LookupEnv(processTreeHungVariable); set {
		holdHung(test, hung)
		return
	}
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

// holdHung is TestProcessTreeHelper under processTreeHungVariable: it starts the copy at runner blocked on a pipe whose
// writing end it keeps, so the copy ends when this process does, then three copies of itself holding 100 ms one after
// another, then waits on the blocked copy, which never ends while this process lives.
func holdHung(test *testing.T, runner string) {
	environment := []string{}
	for _, variable := range os.Environ() {
		if !strings.HasPrefix(variable, processTreeHungVariable+"=") {
			environment = append(environment, variable)
		}
	}
	blocked := exec.Command(runner, "-test.run=^TestProcessTreeHelper$")
	blocked.Env = append(slices.Clone(environment), processTreeBlockedVariable+"=1")
	// Held open by the command and never written: the copy reads until this process ends and the kernel closes it.
	if _, pipeError := blocked.StdinPipe(); pipeError != nil {
		test.Fatal(pipeError)
	}
	if startError := blocked.Start(); startError != nil {
		test.Fatal(startError)
	}
	for range 3 {
		held := processTreeHelper(append(slices.Clone(environment), processTreeHoldVariable+"=100ms"))
		if runError := held.Run(); runError != nil {
			test.Error(runError)
		}
	}
	if waitError := blocked.Wait(); waitError != nil {
		test.Error(waitError)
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
	sampled, runError := newProcessSampler(20*time.Millisecond, 5, nil).run(context.Background(), helper)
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
	sampled, runError := newProcessSampler(swiftTreeInterval, swiftTreeKept, nil).run(bounded, exiting)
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

// A table lists every process alive at its last read first, however many ended before them, since a hang's reader
// looks for the long-lived process holding a lock and the earliest are the ones a cut leaves out (#3spjc4q): the two
// earliest still alive are listed under the alive heading, a zombie at the end among those that ended, and the cut
// falls on the rest alone.
func TestTheTableListsEveryProcessAliveAtTheEndFirst(test *testing.T) {
	test.Parallel()
	began := time.Unix(1_000, 0)
	tree := &processTree{root: 10, bound: swiftTreeKept, rows: map[processKey]*processRow{},
		readCommand: func(pid int) string { return fmt.Sprintf("/bin/program-%d", pid) }}
	sighting := func(pid int, ended bool) processSighting {
		return processSighting{pid: pid, parent: 10, started: began.Add(time.Duration(pid) * time.Millisecond),
			name: "program", ended: ended}
	}
	root := processSighting{pid: 10, parent: 1, started: began, name: "swift"}
	tree.take([]processSighting{root, sighting(11, false), sighting(12, false), sighting(13, false)}, 0)
	tree.take([]processSighting{root, sighting(11, false), sighting(14, false), sighting(15, false),
		sighting(16, true)}, time.Second)
	table := tree.table(1)
	aliveAt, endedAt := strings.Index(table, "  alive at the end, at +1.000s:\n"), strings.Index(table,
		"  ended before it:\n")
	if aliveAt < 0 || endedAt < aliveAt {
		test.Fatalf("the table has no alive heading before its ended heading:\n%s", table)
	}
	alive := strings.Join(swiftTreeRowPids(table[aliveAt:endedAt]), " ")
	ended := strings.Join(swiftTreeRowPids(table[endedAt:]), " ")
	if alive != "10 11 14 15" || ended != "16" {
		test.Errorf("the table lists %q alive at the end and %q of those that ended, want 10 11 14 15 and 16:\n%s",
			alive, ended, table)
	}
	if !strings.Contains(table, ": 7 distinct processes, 4 alive at the end and listed first, the first 2 of those "+
		"that ended left out; ") {
		test.Errorf("the heading doesn't say how many are alive and how many of the rest were left out:\n%s", table)
	}
}

// swiftTreeRowPids is the pid of each row of the table in text, in order.
func swiftTreeRowPids(text string) []string {
	pids := []string{}
	for _, row := range swiftTreeRow.FindAllStringSubmatch(text, -1) {
		pids = append(pids, row[1])
	}
	return pids
}

// When a run passes its bound, the sampler reads the stacks of each test runner alive at the end before the run is
// stopped (#3spjc4q): here this binary hangs, waiting on a copy of itself named as SwiftPM's testing helper, blocked on
// a pipe only the hung process holds, after three short-lived copies have come and gone. The table lists the hung
// process and the blocked copy alive at the end, though a cut to one row of the rest leaves the earliest out, and the
// stack reader is asked for the blocked copy alone, while the hung process still runs, its stacks printed after the
// table. The reader here is a stand-in answering a recorded call graph, testdata/blocked_read_stacks.txt, which
// /usr/bin/sample wrote of a Go program blocked in a read; TestTheRealStackSamplerReadsABlockedRead proves the real
// one.
func TestARunPastItsBoundListsItsHungChildAndReadsItsStacks(test *testing.T) {
	test.Parallel()
	recorded, recordedError := os.ReadFile(filepath.Join("testdata", "blocked_read_stacks.txt"))
	if recordedError != nil {
		test.Fatal(recordedError)
	}
	runner := filepath.Join(test.TempDir(), "swiftpm-testing-helper")
	own, readError := os.ReadFile(os.Args[0])
	if readError != nil {
		test.Fatal(readError)
	}
	if writeError := executable_testing.WriteFile(runner, own, 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	// Timing: the blocked copy starts first and never ends while the hung process lives, so the bound only needs the
	// sampler to have read it once, which a loaded box does in well under three seconds.
	bounded, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	hung := exec.CommandContext(bounded, os.Args[0], "-test.run=^TestProcessTreeHelper$")
	hung.Env = append(os.Environ(), processTreeHungVariable+"="+runner)
	asked, stoppedFirst := []int{}, false
	var stopped atomic.Bool
	sampler := newProcessSampler(20*time.Millisecond, swiftTreeKept, &stackSampling{
		programs: []string{"swiftpm-testing-helper"},
		read: func(pid int) (string, error) {
			asked = append(asked, pid)
			// Timing: the stop is asked for the moment the bound passes, so a stop that doesn't wait for the stacks
			// is seen within half a second, and one that waits is never seen at all, so a loaded box can only miss
			// the fault, never invent one.
			for watched := time.Now(); time.Since(watched) < 500*time.Millisecond && !stoppedFirst; {
				stoppedFirst = stopped.Load()
				time.Sleep(10 * time.Millisecond)
			}
			return string(recorded), nil
		},
	})
	// Stopped by the pid this started, once the sampler has read the stacks.
	hung.Cancel = sampler.afterStacks(func() error {
		stopped.Store(true)
		return hung.Process.Kill()
	})
	// Ignored: the hung process is stopped at the bound, so its end is always that stop.
	sampled, _ := sampler.run(bounded, hung)
	table := sampled.table(1)
	aliveAt, endedAt := strings.Index(table, "  alive at the end, at "), strings.Index(table, "  ended before it:\n")
	if aliveAt < 0 || endedAt < aliveAt {
		test.Fatalf("the table has no alive heading before its ended heading:\n%s", table)
	}
	blocked := ""
	for _, row := range swiftTreeRow.FindAllStringSubmatch(table[aliveAt:endedAt], -1) {
		if row[2] == strconv.Itoa(hung.Process.Pid) && strings.HasPrefix(row[3], runner+" ") {
			blocked = row[1]
		}
	}
	if blocked == "" || !strings.Contains(table[aliveAt:endedAt], fmt.Sprintf("  pid %d, ", hung.Process.Pid)) {
		test.Fatalf("the table doesn't list the hung process and its blocked copy alive at the end:\n%s", table)
	}
	if len(asked) != 1 || strconv.Itoa(asked[0]) != blocked {
		test.Fatalf("the stack reader was asked for %v, want the blocked copy's pid %s alone:\n%s", asked, blocked,
			table)
	}
	if stoppedFirst {
		test.Errorf("the hung process was stopped while its stacks were read, so they are of a stop")
	}
	heading := "steward: the stacks of pid " + blocked + ", sampled for 3 s as swift test passed its bound: " + runner +
		" "
	if at := strings.Index(table, heading); at < 0 || !strings.Contains(table[at:],
		"read  (in libsystem_kernel.dylib)") {
		test.Errorf("the table doesn't print the blocked copy's stacks under %q:\n%s", heading, table)
	}
}

// When a run passes its bound, the tests it started and never ended are listed ahead of the table of the processes
// under it, each with the time from its start line to the bound (#4yek22e): here this binary stands in for a swift test
// that starts three tests, ends two and hangs, its output stamped as swiftTests stamps swift's, and the list names
// aHangingTest() alone, its time no longer than the bound.
func TestARunPastItsBoundListsTheTestsItStartedAndNeverEnded(test *testing.T) {
	test.Parallel()
	// Timing: the stand-in prints its lines as it starts, which a box at a load of 100 does in a few seconds, well
	// inside ten.
	bounded, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	swift := exec.CommandContext(bounded, os.Args[0], "-test.run=^TestProcessTreeHelper$")
	swift.Env = append(os.Environ(), processTreeSwiftVariable+"=1")
	// Held open by the command and never written: the stand-in reads until it is stopped.
	if _, pipeError := swift.StdinPipe(); pipeError != nil {
		test.Fatal(pipeError)
	}
	var buffer bytes.Buffer
	output := &stampedOutput{buffer: &buffer}
	swift.Stdout, swift.Stderr = output, output
	sampler := newProcessSampler(20*time.Millisecond, swiftTreeKept, nil)
	// Stopped by the pid this started, once the sampler has read the table for the last time.
	swift.Cancel = sampler.afterStacks(func() error { return swift.Process.Kill() })
	// Ignored: the stand-in is stopped at the bound, so its end is always that stop.
	sampled, _ := sampler.run(bounded, swift)
	written := swiftTestsAfterLines(bounded, output, sampled)
	heading := "steward: 1 test swift test started had not ended at its bound, each with the time from its start " +
		"line to the bound, earliest first:\n"
	if !strings.HasPrefix(written, heading) {
		test.Fatalf("what follows swift's lines doesn't begin with aHangingTest() listed unfinished under %q:\n%s",
			heading, written)
	}
	// The table's own heading, whose interval here is the test's, not swiftTreeHeading's.
	table := strings.Index(written, "\nsteward: the processes under swift test (pid ")
	if table < 0 {
		test.Fatalf("no table of the processes under swift follows the unfinished tests:\n%s", written)
	}
	listed := regexp.MustCompile(`(?m)^  (\d+\.\d)s  (.*)$`).FindAllStringSubmatch(written[:table], -1)
	if len(listed) != 1 || listed[0][2] != "Test aHangingTest()" {
		test.Fatalf("the unfinished tests listed are %q, want Test aHangingTest() alone:\n%s", listed, written)
	}
	// Ignored: the pattern holds a number alone.
	seconds, _ := strconv.ParseFloat(listed[0][1], 64)
	if seconds <= 0 || seconds > 10 {
		test.Errorf("aHangingTest() is listed %ss from its start line to the bound, want more than 0 and no more "+
			"than the bound's 10:\n%s", listed[0][1], written)
	}
}

// realStackSamplerVariable, set to 1, runs TestTheRealStackSamplerReadsABlockedRead, which runs /usr/bin/sample, a
// program this test binary isn't, so it is left out of every package run and proven by a Loom proof job at a pull
// request's head on a pool Mac instead.
const realStackSamplerVariable = "COHERE_DEV_REAL_STACK_SAMPLER"

// The real stack reader, /usr/bin/sample, reads the stacks of a copy of this binary blocked in a read on its standard
// input, and they show that read (#3spjc4q). It runs only with realStackSamplerVariable set to 1, on macOS.
func TestTheRealStackSamplerReadsABlockedRead(test *testing.T) {
	test.Parallel()
	if os.Getenv(realStackSamplerVariable) != "1" {
		test.Skip("runs /usr/bin/sample, a program other than this test binary; set " + realStackSamplerVariable +
			"=1 to run it, as a Loom proof job at a pull request's head does")
	}
	if runtime.GOOS != "darwin" {
		test.Skip("/usr/bin/sample is macOS's, and no stack reader is written for " + runtime.GOOS)
	}
	blocked := processTreeHelper(append(os.Environ(), processTreeBlockedVariable+"=1"))
	input, pipeError := blocked.StdinPipe()
	if pipeError != nil {
		test.Fatal(pipeError)
	}
	if startError := blocked.Start(); startError != nil {
		test.Fatal(startError)
	}
	stacks, sampleError := sampleStacks(blocked.Process.Pid)
	if closeError := input.Close(); closeError != nil {
		test.Error(closeError)
	}
	if waitError := blocked.Wait(); waitError != nil {
		test.Error(waitError)
	}
	if sampleError != nil {
		test.Fatal(sampleError)
	}
	if !strings.Contains(stacks, "Call graph:") || !regexp.MustCompile(
		`\bread\s+\(in libsystem_kernel\.dylib\)`).MatchString(stacks) {
		test.Errorf("the stacks of a copy blocked in a read don't show it:\n%s", stacks)
	}
	test.Logf("the real sampler's stacks of pid %d:\n%s", blocked.Process.Pid, stacks)
}
