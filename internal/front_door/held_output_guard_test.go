package front_door

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/testing/needs"
	"github.com/system-inc/cohere/internal/testing/process_reading"
)

// A command a test ran has exited, but its captured output never closes: exec's Wait sits in
// awaitGoroutines until the test binary's -timeout, which by default is ten minutes of silence before a
// dump nobody reads as the answer. Two things cause it. Something the command started outlives it and
// still holds the pipe's write end, or the pipe's read end was closed out from under the poller by a
// stray Close, a second *os.File on one descriptor finalized after the first was closed, so the reader
// waits for a readiness that never comes. The second hung the run's tests for 20 minutes on 2026-10-03
// (#zqsdzbq): verdict_test.go wrapped another file's descriptor and dropped the wrapper.
//
// So the package's tests run under a watch. A goroutine still waiting on a command's output past
// heldOutputDeadline after the command exited ends the test binary with a report: the stuck goroutine,
// which names its test, and every process holding the other end of a pipe this process reads. When
// none does, the report says the read end was most likely closed behind the poller.

// heldOutputDeadline is how long a command's output may stay open after the command has exited. Copying
// what is left in a pipe takes microseconds, so anything near this is a defect, never a slow machine.
const heldOutputDeadline = 2 * time.Minute

// watchForHeldOutput checks every interval for a goroutine waiting on an exited command's output, and
// calls fail with a report, naming the processes holders lists, once one has waited past deadline. It returns a
// function that stops the watch. TestMain's watch lists them with pipeHolders.
func watchForHeldOutput(
	deadline time.Duration,
	interval time.Duration,
	holders func() ([]string, error),
	fail func(report string),
) func() {
	stop := make(chan struct{})
	go func() {
		firstSeen := map[string]time.Time{}
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
			}
			now := time.Now()
			waiting := goroutinesWaitingOnOutput()
			for identifier := range firstSeen {
				if _, still := waiting[identifier]; !still {
					delete(firstSeen, identifier)
				}
			}
			for identifier, stack := range waiting {
				if _, seen := firstSeen[identifier]; !seen {
					firstSeen[identifier] = now
					continue
				}
				if now.Sub(firstSeen[identifier]) >= deadline {
					fail(heldOutputReport(stack, now.Sub(firstSeen[identifier]), holders))
					return
				}
			}
		}
	}()
	return func() { close(stop) }
}

// goroutinesWaitingOnOutput is every goroutine in exec's wait for a command's output after the command
// exited, by goroutine id, with its stack.
func goroutinesWaitingOnOutput() map[string]string {
	buffer := make([]byte, 1<<20)
	for {
		written := runtime.Stack(buffer, true)
		if written < len(buffer) {
			buffer = buffer[:written]
			break
		}
		buffer = make([]byte, 2*len(buffer))
	}
	waiting := map[string]string{}
	for _, stack := range strings.Split(string(buffer), "\n\n") {
		if !strings.Contains(stack, "os/exec.(*Cmd).awaitGoroutines") {
			continue
		}
		if fields := strings.Fields(stack); len(fields) > 1 && fields[0] == "goroutine" {
			waiting[fields[1]] = stack
		}
	}
	return waiting
}

// heldOutputReport says which goroutine is stuck, for how long, and who holds the other end of the pipes
// this process reads, as holders lists them.
func heldOutputReport(stack string, waited time.Duration, holders func() ([]string, error)) string {
	var report strings.Builder
	fmt.Fprintf(&report, "a command exited and its output has stayed open at least %s since:\n\n%s\n\n",
		waited.Round(time.Second), stack)
	listed, holdersError := holders()
	switch {
	case holdersError != nil:
		fmt.Fprintf(&report, "the holders could not be listed: %v\n", holdersError)
	case len(listed) == 0:
		report.WriteString(
			"no other process holds the other end of any pipe this process reads, so the read end was most " +
				"likely closed out from under the poller: look for a second *os.File made on one descriptor " +
				"(os.NewFile on a descriptor something else owns), whose finalizer closes it again after its number " +
				"was reused\n",
		)
	default:
		report.WriteString(
			"processes, other than this one's running children, holding the other end of a pipe this process reads:\n",
		)
		for _, holder := range listed {
			fmt.Fprintf(&report, "  %s\n", holder)
		}
	}
	return report.String()
}

// pipeHolders lists, as "pid <pid> <command>: <parent, start and command line>", every process holding the
// far end of a pipe this process has open past its standard streams, leaving out this process's own running children: a
// command another test is still running holds its pipe as it should. Each lsof writes to a file rather than a pipe
// (outputThroughFile): a pipe of its own would be among this process's pipes, and once that lsof exits the kernel may
// give the same address to another process's new pipe, another test binary's lsof under load, which would then read
// as a holder (#8bsgnt9). On Linux it reads /proc rather than lsof (procPipeHolders).
func pipeHolders() ([]string, error) {
	if runtime.GOOS == "linux" {
		return procPipeHolders("/proc")
	}
	own, outputError := outputThroughFile("lsof", "-n", "-P", "-F", "pftdn", "-p", strconv.Itoa(os.Getpid()))
	if outputError != nil {
		return nil, fmt.Errorf("lsof on this process: %w", outputError)
	}
	farEnds := map[string]bool{}
	for _, open := range lsofFiles(own) {
		// Not this process's own standard streams, which are pipes to whatever ran it. lsof leaves a pipe's
		// access blank on macOS, so the direction can't be read; every pipe exec opens to capture a command's
		// output is past these three.
		if open.kind == "PIPE" && open.descriptor != "0" && open.descriptor != "1" && open.descriptor != "2" &&
			strings.HasPrefix(open.name, "->") {
			farEnds[strings.TrimPrefix(open.name, "->")] = true
		}
	}
	if len(farEnds) == 0 {
		return nil, nil
	}
	everyone, outputError := outputThroughFile("lsof", "-n", "-P", "-F", "pcftdn")
	if outputError != nil && len(everyone) == 0 {
		return nil, fmt.Errorf("lsof on every process: %w", outputError)
	}
	self := strconv.Itoa(os.Getpid())
	seen := map[string]bool{}
	var holders []string
	for _, open := range lsofFiles(everyone) {
		if open.kind != "PIPE" || !farEnds[open.device] || open.pid == self || seen[open.pid] {
			continue
		}
		seen[open.pid] = true
		// A process that has exited holds nothing now, the lsof that listed it included.
		if holder, holds := describeHolder(open.pid, open.command); holds {
			holders = append(holders, holder)
		}
	}
	return holders, nil
}

// outputThroughFile is what the command name run with arguments writes to its standard output, run with that output a
// temporary file rather than a pipe and its error discarded, so the run opens no pipe in this process, and the error
// of its run. The file is removed before it returns.
func outputThroughFile(name string, arguments ...string) ([]byte, error) {
	file, createError := os.CreateTemp("", "cohere-held-output-*")
	if createError != nil {
		return nil, createError
	}
	// Ignored: a temporary file left behind changes nothing the report says.
	defer os.Remove(file.Name())
	// Ignored: the file was only written by the command, through a descriptor of its own.
	defer file.Close()
	command := exec.Command(name, arguments...)
	command.Stdout = file
	runError := command.Run()
	output, readError := os.ReadFile(file.Name())
	if readError != nil {
		return nil, readError
	}
	return output, runError
}

// procPipeHolders is pipeHolders on Linux, read from the proc filesystem under root: there both ends of a pipe
// read as one `pipe:[inode]` link in /proc/<pid>/fd, which lsof prints with no far end to match, so the lsof
// reading named no holder on Home (#acdf5mc). A process whose descriptors can't be read, another account's or
// one that has exited, holds nothing this test can name.
func procPipeHolders(root string) ([]string, error) {
	self := strconv.Itoa(os.Getpid())
	ownPipes := map[string]bool{}
	ownDescriptors, readDirectoryError := os.ReadDir(root + "/" + self + "/fd")
	if readDirectoryError != nil {
		return nil, fmt.Errorf("reading this process's descriptors: %w", readDirectoryError)
	}
	for _, descriptor := range ownDescriptors {
		// Not this process's own standard streams, which are pipes to whatever ran it.
		if descriptor.Name() == "0" || descriptor.Name() == "1" || descriptor.Name() == "2" {
			continue
		}
		// Ignored: a descriptor closed since the listing holds no pipe.
		target, _ := os.Readlink(root + "/" + self + "/fd/" + descriptor.Name())
		if strings.HasPrefix(target, "pipe:") {
			ownPipes[target] = true
		}
	}
	if len(ownPipes) == 0 {
		return nil, nil
	}
	processes, readDirectoryError := os.ReadDir(root)
	if readDirectoryError != nil {
		return nil, fmt.Errorf("listing processes: %w", readDirectoryError)
	}
	var holders []string
	for _, process := range processes {
		pid := process.Name()
		if _, notNumber := strconv.Atoi(pid); notNumber != nil || pid == self {
			continue
		}
		// Ignored: a process that exited, or another account's, has no descriptors this test can read.
		descriptors, _ := os.ReadDir(root + "/" + pid + "/fd")
		holds := slices.ContainsFunc(descriptors, func(descriptor os.DirEntry) bool {
			// Ignored: a descriptor closed since the listing holds no pipe.
			target, _ := os.Readlink(root + "/" + pid + "/fd/" + descriptor.Name())
			return ownPipes[target]
		})
		if !holds {
			continue
		}
		// Ignored: a process that exited since holds nothing, and describeHolder reads it as gone.
		command, _ := os.ReadFile(root + "/" + pid + "/comm")
		if holder, holds := describeHolder(pid, strings.TrimSpace(string(command))); holds {
			holders = append(holders, holder)
		}
	}
	return holders, nil
}

// describeHolder is the line pipeHolders gives the process pid, named command, holding one of this process's pipes,
// "pid <pid> <command>: <parent, start and command line>", and whether it holds the pipe at all: a process that has
// exited holds nothing, and neither does one of this process's own running children, a command another test is still
// running or the lsof asking. Its parent, start and command line are read in process (process_reading), never through
// ps, which is setuid on macOS and refused in an integrate job's sandbox; one that can't be read is named with why.
func describeHolder(pid string, command string) (string, bool) {
	id, parseError := strconv.Atoi(pid)
	if parseError != nil {
		return fmt.Sprintf("pid %s %s: not a process id: %v", pid, command, parseError), true
	}
	description, describeError := process_reading.Describe(id)
	switch {
	case errors.Is(describeError, process_reading.ErrorNoProcess):
		return "", false
	case describeError != nil:
		return fmt.Sprintf("pid %s %s: couldn't be described: %v", pid, command, describeError), true
	case description.Parent == os.Getpid():
		return "", false
	}
	return fmt.Sprintf("pid %s %s: %s", pid, command, description), true
}

// lsofFile is one open file from lsof's field output.
type lsofFile struct {
	pid, command, descriptor, kind, device, name string
}

// lsofFiles parses `lsof -F` output, where each line is one field: p and c begin a process, f begins a
// file, and t, d and n describe it.
func lsofFiles(output []byte) []lsofFile {
	var files []lsofFile
	var pid string
	var command string
	for _, line := range bytes.Split(output, []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		value := string(line[1:])
		switch line[0] {
		case 'p':
			pid, command = value, ""
		case 'c':
			command = value
		case 'f':
			files = append(files, lsofFile{pid: pid, command: command, descriptor: value})
		case 't', 'd', 'n':
			if len(files) == 0 {
				continue
			}
			last := &files[len(files)-1]
			switch line[0] {
			case 't':
				last.kind = value
			case 'd':
				last.device = value
			case 'n':
				last.name = value
			}
		}
	}
	return files
}

// failHeldOutput ends the test binary with the report, since no test can recover from a goroutine that
// never returns and waiting for -timeout only delays the same failure with less said.
func failHeldOutput(report string) {
	// Ignored: the exit below fails the helper either way, and the test that started it fails on the report
	// it does not find.
	_, _ = fmt.Fprintf(os.Stderr, "\nheld output: %s", report)
	os.Exit(2)
}

// The watch names the process that holds a command's output open after the command has exited. The
// command here is this test binary, starting a sleeping child of its own that holds its output and exiting: the
// child inherits the pipe, so the test's wait for output hangs exactly as a leaked descendant would make it. Run in
// a child test binary, since the watch ends the binary it runs in.
//
// The holders come from a lookup of the helper's own, which names the one process its command started, from the id
// the command wrote, rather than from lsof and ps over every process on the machine: the tests read only what they
// started. procPipeHolders is shown on a proc tree of its own below; the lsof reading is not run here.
//
// Nothing here times the watch, since load stretches it (#wwhrpm0). It took 25.27s at the load of the cold
// rebuilds after a cache clear, which outlasted a 25s sleep and a 20s bound, and failed a healthy run. The
// holder sleeps until this test's lifeline is gone, so it outlasts the watch at any load, and ends with the test. A
// watch that never fires leaves the helper waiting on the holder, a hang go test's -timeout fails.
func TestAHeldOutputNamesItsHolder(test *testing.T) {
	test.Parallel()
	if lifeline := os.Getenv("COHERE_HELD_OUTPUT_HELPER"); lifeline != "" {
		holderFile := filepath.Join(filepath.Dir(lifeline), "holder")
		started := func() ([]string, error) {
			holder, readError := os.ReadFile(holderFile)
			if readError != nil {
				return nil, readError
			}
			return []string{
				"pid " + string(holder) + " " + string(ownChildSleep) + ": this test binary's own child",
			}, nil
		}
		watchForHeldOutput(2*time.Second, 200*time.Millisecond, started, failHeldOutput)
		// Ignored: the command is here to hang on its output. The watch ends this binary first, or the Fatal
		// below says it did not, so how the command ends is never read.
		_, _ = ownChild(test, ownChildStartHolder, lifeline, holderFile).CombinedOutput()
		test.Fatal("the command's output closed while the holder it started still held it")
	}
	if runtime.GOOS == "windows" {
		test.Skip("a Windows child inherits its parent's output by handle, which this has never been run to show")
	}

	lifeline := ownChildLifeline(test)
	helper := exec.Command(os.Args[0], "-test.run=^TestAHeldOutputNamesItsHolder$", "-test.count=1")
	helper.Env = append(os.Environ(), "COHERE_HELD_OUTPUT_HELPER="+lifeline)
	test.Cleanup(func() {
		if helper.Process != nil {
			// Ignored: the helper was waited for, so Go knows it ended and signals nothing; a kill is here only for a
			// run that stopped before the wait.
			_ = helper.Process.Kill()
		}
	})
	outputFile, createError := os.Create(test.TempDir() + "/output")
	if createError != nil {
		test.Fatal(createError)
	}
	// Ignored: the helper writes it, through descriptors of its own, and this one is never written.
	defer outputFile.Close()
	// A file, not a buffer: the helper's holder inherits whatever the helper writes to, and a buffer's pipe
	// would hang this test on the same holder.
	helper.Stdout, helper.Stderr = outputFile, outputFile
	runError := helper.Run()
	output, readError := os.ReadFile(outputFile.Name())
	if readError != nil {
		test.Fatal(readError)
	}
	if runError == nil {
		test.Fatalf("the helper passed, so the watch never fired:\n%s", output)
	}
	holder, readError := os.ReadFile(filepath.Join(filepath.Dir(lifeline), "holder"))
	if readError != nil {
		test.Fatalf("the helper's command never wrote its holder's id: %v\n%s", readError, output)
	}
	for _, want := range []string{
		"held output: a command exited",
		"TestAHeldOutputNamesItsHolder",
		"holding the other end of a pipe this process reads:\n  pid " + string(holder) + " " +
			string(ownChildSleep) + ":",
	} {
		if !bytes.Contains(output, []byte(want)) {
			test.Errorf("the report does not say %q:\n%s", want, output)
		}
	}
}

// The lsof that asks which pipes this process holds opens none itself (#8bsgnt9): listed through outputThroughFile,
// this process holds two pipes fewer than listed through exec's Output, which reads the lsof's output through one
// pipe and its error through another. Once that lsof exits, the kernel may give either address to another process's
// pipe, and a stranger then reads as a holder.
//
// Not parallel: it counts this process's pipes, which a parallel test's commands would open and close between the
// two listings.
func TestTheLsofThatAsksOpensNoPipe(test *testing.T) {
	if runtime.GOOS == "windows" || runtime.GOOS == "linux" {
		test.Skip("pipeHolders reads lsof only on a Unix other than Linux")
	}
	needs.Tool(test, "lsof", "lsof names a pipe's holders here")
	pipes := func(output []byte) int {
		count := 0
		for _, open := range lsofFiles(output) {
			if open.kind == "PIPE" && open.descriptor != "0" && open.descriptor != "1" && open.descriptor != "2" &&
				strings.HasPrefix(open.name, "->") {
				count++
			}
		}
		return count
	}
	arguments := []string{"-n", "-P", "-F", "pftdn", "-p", strconv.Itoa(os.Getpid())}
	throughFile, fileError := outputThroughFile("lsof", arguments...)
	throughPipe, pipeError := exec.Command("lsof", arguments...).Output()
	if fileError != nil || pipeError != nil {
		test.Fatalf("listing this process: %v, %v", fileError, pipeError)
	}
	if fromFile, fromPipe := pipes(throughFile), pipes(throughPipe); fromFile != fromPipe-2 {
		test.Errorf("listed through a file this process holds %d pipes, through Output %d: want the file's two fewer, "+
			"the lsof's own output and error", fromFile, fromPipe)
	}
}

// On Linux the holders are read from /proc, where both ends of a pipe are one `pipe:[inode]` link. Shown on a proc
// tree built here, so it runs on any Unix: the process holding the far end of this process's pipe is named with
// its command, one holding another pipe is not, and neither are this process's standard streams. The holder is
// this test's parent, a process that is running and is not this one's child.
func TestTheHoldersOfAPipeAreReadFromProc(test *testing.T) {
	test.Parallel()
	if runtime.GOOS == "windows" {
		test.Skip("a holder's parent and start are read only on macOS and Linux")
	}
	root := test.TempDir()
	self, parent := strconv.Itoa(os.Getpid()), strconv.Itoa(os.Getppid())
	links := map[string]string{
		self + "/fd/0":   "pipe:[7]",
		self + "/fd/5":   "pipe:[42]",
		parent + "/fd/1": "pipe:[42]",
		"1/fd/1":         "pipe:[7]",
		"1/fd/3":         "pipe:[99]",
	}
	for link, target := range links {
		if makeError := os.MkdirAll(filepath.Join(root, filepath.Dir(link)), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
		if linkError := os.Symlink(target, filepath.Join(root, link)); linkError != nil {
			test.Fatal(linkError)
		}
	}
	for pid, command := range map[string]string{parent: "holder", "1": "init"} {
		writeError := os.WriteFile(filepath.Join(root, pid, "comm"), []byte(command+"\n"), 0o644)
		if writeError != nil {
			test.Fatal(writeError)
		}
	}
	holders, holdersError := procPipeHolders(root)
	if holdersError != nil {
		test.Fatal(holdersError)
	}
	if len(holders) != 1 || !strings.HasPrefix(holders[0], "pid "+parent+" holder: ") {
		test.Errorf("the holders are %q, want this test's parent alone, named as holder", holders)
	}
}
