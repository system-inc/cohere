package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// auxiliaryClockTicks is the key of the kernel's `AT_CLKTCK` in a process's auxiliary vector: how many clock ticks a
// second the times of /proc/<pid>/stat are counted in.
const auxiliaryClockTicks = 17

// accountProcesses is every process of this account, by real or effective user id, each with its start time read as
// now less how long ago it started, both in today's wall clock: now is read once, just before /proc/uptime, and each
// process's age is that uptime less the start in clock ticks after boot from the twenty-second field of its
// /proc/<pid>/stat, both counted from boot with suspend included. A start read off /proc/stat's `btime` instead would
// be cut to whole seconds, and read later than true by up to that second, and rest on a boot time the wall clock's
// steps move. The read here can fall short of the truth only one way that makes a start late: /proc/uptime is cut to
// hundredths, so the age can read up to 10 ms short; now is read before the uptime, and the start's ticks are cut
// down, which both make the start read early. So a tick and 10 ms are taken off each start, and a start read is never
// later than the true one, and a process that started before the job never reads as after it; one of the job's own
// that started within a tick and 10 ms after the runner's start can read as before it, which only turns the waiver off
// (keptStampWaiverFor). What no read here can tell is a wall clock stepped forward between the runner's start and this
// read, which moves every start later in today's clock than the runner's; the Mac's start times are kept as the wall
// clock read at each fork, and Shackler is a Mac.
//
// Only a process that ended between the listing and its read is passed over. Every other entry that can't be read is
// an error, so the account never reads as quiet: without `hidepid`, a process's stat and status are readable by every
// account, so a read refused is `hidepid`'s or a security module's, and under `hidepid` even this account's own entries
// aren't all readable, since one that isn't dumpable, a setuid program or one that turned dumpable off, fails the
// kernel's ptrace read check as another account's does, and under `hidepid=invisible` isn't listed at all. So /proc
// mounted with `hidepid` is refused before anything is listed (procHidesProcesses).
func accountProcesses() ([]accountProcess, error) {
	hiding, hideError := procHidesProcesses()
	if hideError != nil {
		return nil, hideError
	}
	if hiding != "" {
		return nil, fmt.Errorf("/proc is mounted with %s, which can hide this account's own processes that aren't "+
			"dumpable", hiding)
	}
	ticks, ticksError := clockTicks()
	if ticksError != nil {
		return nil, ticksError
	}
	tick := time.Second / time.Duration(ticks)
	now := time.Now()
	uptime, uptimeError := uptimeNow()
	if uptimeError != nil {
		return nil, uptimeError
	}
	account := strconv.Itoa(os.Geteuid())
	entries, readDirectoryError := os.ReadDir("/proc")
	if readDirectoryError != nil {
		return nil, readDirectoryError
	}
	listed := []accountProcess{}
	for _, entry := range entries {
		id, parseError := strconv.Atoi(entry.Name())
		if parseError != nil {
			continue
		}
		status, statusError := os.ReadFile(filepath.Join("/proc", entry.Name(), "status"))
		stat, statError := os.ReadFile(filepath.Join("/proc", entry.Name(), "stat"))
		if processEnded(statusError) || processEnded(statError) {
			continue
		}
		if readError := errors.Join(statusError, statError); readError != nil {
			return nil, readError
		}
		if !ownedBy(status, account) {
			continue
		}
		// The command sits in parentheses and may hold spaces, so the fields are read after its last ')', the
		// state first, the stat's third field, so the start time, its twenty-second, is the twentieth read.
		opening, closing := bytes.IndexByte(stat, '('), bytes.LastIndexByte(stat, ')')
		if opening < 0 || closing < opening {
			return nil, fmt.Errorf("/proc/%d/stat holds no command in parentheses", id)
		}
		fields := strings.Fields(string(stat[closing+1:]))
		if len(fields) < 20 {
			return nil, fmt.Errorf("/proc/%d/stat holds %d fields after its command, not its start time", id,
				len(fields))
		}
		startTicks, startError := strconv.ParseUint(fields[19], 10, 64)
		if startError != nil {
			return nil, fmt.Errorf("/proc/%d/stat's start time: %w", id, startError)
		}
		afterBoot := time.Duration(startTicks/ticks)*time.Second + time.Duration(startTicks%ticks)*tick
		listed = append(listed, accountProcess{id: id, name: string(stat[opening+1 : closing]),
			started: now.Add(-(uptime - afterBoot) - tick - 10*time.Millisecond)})
	}
	return listed, nil
}

// processEnded says whether a read of a process's /proc entry failed because the process ended between the listing
// and the read: its file gone, or `ESRCH` when the read caught it while it exited.
func processEnded(readError error) bool {
	return errors.Is(readError, fs.ErrNotExist) || errors.Is(readError, syscall.ESRCH)
}

// procHidesProcesses is the `hidepid` option /proc is mounted with, as /proc/self/mountinfo says it, empty when it is
// mounted with none, `hidepid=0` or `hidepid=off`, the kernel's two names for showing every process.
func procHidesProcesses() (string, error) {
	mounts, readError := os.ReadFile("/proc/self/mountinfo")
	if readError != nil {
		return "", readError
	}
	for _, line := range strings.Split(string(mounts), "\n") {
		// The mount point is the fifth field, and the options are the sixth and, after the ` - `, the third.
		fields := strings.Fields(line)
		if len(fields) < 5 || fields[4] != "/proc" {
			continue
		}
		for _, field := range fields[5:] {
			for _, option := range strings.Split(field, ",") {
				if value, found := strings.CutPrefix(option, "hidepid="); found && value != "0" && value != "off" {
					return option, nil
				}
			}
		}
	}
	return "", nil
}

// uptimeNow is how long ago the machine booted, suspend included, as the first number of /proc/uptime says it, in
// seconds and the hundredths the kernel cuts it to, read as whole numbers so nothing is lost to a float.
func uptimeNow() (time.Duration, error) {
	contents, readError := os.ReadFile("/proc/uptime")
	if readError != nil {
		return 0, readError
	}
	fields := strings.Fields(string(contents))
	if len(fields) == 0 {
		return 0, errors.New("/proc/uptime is empty")
	}
	whole, fraction, _ := strings.Cut(fields[0], ".")
	seconds, secondsError := strconv.ParseInt(whole, 10, 64)
	fractionValue, fractionError := int64(0), error(nil)
	if fraction != "" {
		fractionValue, fractionError = strconv.ParseInt(fraction, 10, 64)
	}
	if parseError := errors.Join(secondsError, fractionError); parseError != nil {
		return 0, fmt.Errorf("/proc/uptime says %q, not seconds and a fraction: %w", fields[0], parseError)
	}
	if len(fraction) > 9 {
		return 0, fmt.Errorf("/proc/uptime says %q, a fraction finer than nanoseconds", fields[0])
	}
	for range 9 - len(fraction) {
		fractionValue *= 10
	}
	return time.Duration(seconds)*time.Second + time.Duration(fractionValue), nil
}

// ownedBy says whether status, a /proc/<pid>/status, holds account, a user id, as its real or its effective user id,
// the first two of its `Uid` line.
func ownedBy(status []byte, account string) bool {
	scanner := bufio.NewScanner(bytes.NewReader(status))
	for scanner.Scan() {
		name, value, _ := strings.Cut(scanner.Text(), ":")
		if fields := strings.Fields(value); name == "Uid" && len(fields) >= 2 {
			return fields[0] == account || fields[1] == account
		}
	}
	return false
}

// clockTicks is how many clock ticks a second the kernel counts /proc's times in, read from this process's auxiliary
// vector, where the kernel hands it (auxiliaryClockTicks).
func clockTicks() (uint64, error) {
	vector, vectorError := unix.Auxv()
	if vectorError != nil {
		return 0, fmt.Errorf("reading the auxiliary vector for its clock ticks: %w", vectorError)
	}
	for _, pair := range vector {
		if pair[0] == auxiliaryClockTicks && pair[1] > 0 {
			return uint64(pair[1]), nil
		}
	}
	return 0, errors.New("the auxiliary vector holds no clock ticks a second")
}
