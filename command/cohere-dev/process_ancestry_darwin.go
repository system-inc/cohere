package main

import (
	"fmt"
	"os"
	"time"

	"golang.org/x/sys/unix"
)

// processAncestry is this process and the ones it runs under, itself first, each its pid, its name and when the kernel
// says it began, to the microsecond, read by pid from the kernel's process table. It stops below launchd, pid 1, or
// after processAncestryDepth of them, and at the first it can't read, which it returns as unread beside the ones it
// read: a sandboxed account may be refused another owner's process.
func processAncestry() ([]processStart, error) {
	read := []processStart{}
	for pid := os.Getpid(); pid > 1 && len(read) < processAncestryDepth; {
		information, sysctlError := unix.SysctlKinfoProc("kern.proc.pid", pid)
		if sysctlError != nil {
			return read, fmt.Errorf("pid %d: %w", pid, sysctlError)
		}
		// A pid the kernel no longer holds reads as a zeroed entry rather than an error.
		if int(information.Proc.P_pid) != pid {
			return read, fmt.Errorf("pid %d: no such process", pid)
		}
		started := information.Proc.P_starttime
		read = append(read, processStart{pid: pid, name: unix.ByteSliceToString(information.Proc.P_comm[:]),
			started: time.Unix(started.Sec, int64(started.Usec)*int64(time.Microsecond))})
		pid = int(information.Eproc.Ppid)
	}
	return read, nil
}
