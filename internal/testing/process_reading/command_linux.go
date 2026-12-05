package process_reading

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strconv"
	"strings"
	"time"
)

// Linux reads a process's command line from the arguments its program was started with, and answers none until its
// exec has laid them out: /proc/<pid>/cmdline is empty while the process has no environment yet (get_mm_cmdline in
// fs/proc/base.c). exec closes the descriptors marked close-on-exec before that, and Go's Start returns once they
// close, so a child just started can read as having no command line. On Golem the first read after Start found none
// in 30 of 50 runs (#7dc333b, J-x8dx1f4). So Command reads again while the process is alive, and only an exited one,
// a zombie or a dead one, is said to have none.

// commandLaidOut is how long Command waits for a living process's command line to appear. It is a bound on readiness,
// never a claim of speed: a program's exec lays out its arguments in microseconds, and the bound is large so that only
// a process that never will, a kernel thread among them, ever reaches it.
const commandLaidOut = 10 * time.Second

// commandPause is how long Command waits between reads of a command line not yet laid out.
const commandPause = 5 * time.Millisecond

// Command is pid's command line, its arguments as it was started with them, read from /proc/<pid>/cmdline, where
// each ends in a zero byte. A process still finishing its exec is read again until its command line appears, as this
// file's opening says, and one that has exited is an error, wrapping ErrNoProcess once no process holds the id.
func Command(pid int) ([]string, error) {
	deadline := time.Now().Add(commandLaidOut)
	for {
		raw, readError := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/cmdline")
		if errors.Is(readError, fs.ErrNotExist) {
			return nil, fmt.Errorf("reading the command line of process %d: %w", pid, ErrorNoProcess)
		}
		if readError != nil {
			return nil, fmt.Errorf("reading the command line of process %d: %w", pid, readError)
		}
		if len(raw) > 0 {
			return strings.Split(strings.TrimSuffix(string(raw), "\x00"), "\x00"), nil
		}
		stat, fields, statError := statusFields(pid)
		if statError != nil {
			return nil, statError
		}
		if len(fields) == 0 {
			return nil, fmt.Errorf("process %d's status %q has no state to read", pid, stat)
		}
		// Z is a zombie, exited and not yet waited for, and X a process being torn down: neither lays out anything.
		if fields[0] == "Z" || fields[0] == "X" {
			return nil, fmt.Errorf("process %d has no command line, as an exited one has", pid)
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("process %d has had no command line for %s in state %s, so it never laid one "+
				"out, as a kernel thread never does", pid, commandLaidOut, fields[0])
		}
		time.Sleep(commandPause)
	}
}
