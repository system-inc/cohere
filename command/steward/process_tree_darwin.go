package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/system-inc/cohere/internal/testing/process_reading"
	"golang.org/x/sys/unix"
)

// darwinZombie is p_stat's `SZOMB` in the kernel's sys/proc.h: a process that has exited and waits for its parent to
// reap it, which x/sys names no constant for.
const darwinZombie = 5

// readProcessTable is every process this account owns, by real user id, read from the kernel in one kern.proc.ruid
// sysctl, as accountProcessCount reads them: the job's sandbox lets a process read its own account's processes so,
// and refuses to start ps, which is setuid (process_reading).
func readProcessTable() ([]processSighting, error) {
	processes, sysctlError := unix.SysctlKinfoProcSlice("kern.proc.ruid", os.Getuid())
	if sysctlError != nil {
		return nil, sysctlError
	}
	sightings := make([]processSighting, 0, len(processes))
	for _, process := range processes {
		started := process.Proc.P_starttime
		sightings = append(sightings, processSighting{
			pid:     int(process.Proc.P_pid),
			parent:  int(process.Eproc.Ppid),
			started: time.Unix(started.Sec, int64(started.Usec)*int64(time.Microsecond)),
			name:    unix.ByteSliceToString(process.Proc.P_comm[:]),
			ended:   process.Proc.P_stat == darwinZombie,
		})
	}
	return sightings, nil
}

// processCommand is pid's command line, its arguments joined by spaces, read with the kern.procargs2 sysctl
// (process_reading.Command), empty when it can't be read, as an exited process's can't.
func processCommand(pid int) string {
	arguments, commandError := process_reading.Command(pid)
	if commandError != nil {
		return ""
	}
	return strings.Join(arguments, " ")
}

// stackSampler is macOS's sampling tool, which reads a process's threads' stacks for a time and writes them as a call
// graph. It suspends the process for each read and signals nothing.
const stackSampler = "/usr/bin/sample"

// sampleStacks is pid's stacks as stackSampler reads them over stackSampleSeconds, its call graph whole, which it
// writes to its standard output, saying its progress on its standard error, or why they couldn't be read.
func sampleStacks(pid int) (string, error) {
	var stacks bytes.Buffer
	var said bytes.Buffer
	sampler := exec.Command(stackSampler, strconv.Itoa(pid), strconv.Itoa(stackSampleSeconds), "-file", "/dev/stdout")
	sampler.Stdout, sampler.Stderr = &stacks, &said
	if runError := sampler.Run(); runError != nil {
		return "", fmt.Errorf("%s %d ended (%w): %s", stackSampler, pid, runError, strings.TrimSpace(said.String()))
	}
	return stacks.String(), nil
}
