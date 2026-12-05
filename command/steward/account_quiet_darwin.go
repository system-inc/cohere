package main

import (
	"os"
	"time"

	"golang.org/x/sys/unix"
)

// accountProcesses is every process of this account, by real or effective user id, as the Linux read matches them,
// each with its start time as the kernel keeps it, to the microsecond: a read of the kernel's process table by each
// id, kern.proc.ruid and kern.proc.uid, taken as one list by process id, so a process whose real id is the account's
// but whose effective id isn't, or the other way, is listed all the same.
func accountProcesses() ([]accountProcess, error) {
	listed := []accountProcess{}
	seen := map[int32]bool{}
	// Each read by this process's own id of its kind: its effective id for the effective listing, its real id for
	// the real one.
	for _, read := range []struct {
		name    string
		account int
	}{{"kern.proc.uid", os.Geteuid()}, {"kern.proc.ruid", os.Getuid()}} {
		processes, sysctlError := unix.SysctlKinfoProcSlice(read.name, read.account)
		if sysctlError != nil {
			return nil, sysctlError
		}
		for _, process := range processes {
			if seen[process.Proc.P_pid] {
				continue
			}
			seen[process.Proc.P_pid] = true
			listed = append(listed, accountProcess{
				id:   int(process.Proc.P_pid),
				name: unix.ByteSliceToString(process.Proc.P_comm[:]),
				started: time.Unix(process.Proc.P_starttime.Sec,
					int64(process.Proc.P_starttime.Usec)*int64(time.Microsecond)),
			})
		}
	}
	return listed, nil
}
