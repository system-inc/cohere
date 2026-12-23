package main

import (
	"time"

	"golang.org/x/sys/unix"
)

// processExiting is `P_WEXIT` in the kernel's sys/proc.h, which x/sys names no constant for: a process the kernel is
// taking down. It runs none of its program any more, and can stay so for days when something holds it.
const processExiting = 0x2000

// tableSaysEnded reports whether the process table says process has ended: no process has its id, one that started at
// another time does, or it is exiting or waits to be reaped. The kernel answers `ESRCH` when asked where an ended
// process works, and a sandbox could answer the same of one that runs, so placeProcess's word alone isn't taken where
// a worktree is removed on it. A table that can't be read says nothing ended.
func tableSaysEnded(process accountProcess) bool {
	current, sysctlError := unix.SysctlKinfoProcSlice("kern.proc.pid", process.id)
	if sysctlError != nil {
		return false
	}
	if len(current) == 0 || current[0].Proc.P_stat == darwinZombie || current[0].Proc.P_flag&processExiting != 0 {
		return true
	}
	started := current[0].Proc.P_starttime
	return !time.Unix(started.Sec, int64(started.Usec)*int64(time.Microsecond)).Equal(process.started)
}
