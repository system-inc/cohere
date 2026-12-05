package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// auxiliaryClockTicks is the key of the kernel's `AT_CLKTCK` in a process's auxiliary vector: how many clock ticks a
// second the times of /proc/<pid>/stat are counted in.
const auxiliaryClockTicks = 17

// accountProcesses is every process of this account, by real or effective user id, each with its start time: the
// boot's time from /proc/stat's `btime`, in whole seconds, and the process's start in clock ticks after it from the
// twenty-second field of its /proc/<pid>/stat. Both are cut down, never rounded up, so a start read is never later than
// the true one, and a process that started before the job never reads as after it. That fails safe at a known cost:
// `btime` is whole seconds, so a process of the job's own that started within a second after the runner's start can
// read as before it, and the stamp's waiver is then off and it waits the second (keptStampWaiverFor). The Mac's read is
// to the microsecond, so Shackler's jobs don't pay it. A process that ends between the listing and the read, or is
// another account's, is passed over (notThisAccounts).
func accountProcesses() ([]accountProcess, error) {
	ticks, ticksError := clockTicks()
	if ticksError != nil {
		return nil, ticksError
	}
	booted, bootError := bootTime()
	if bootError != nil {
		return nil, bootError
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
		if notThisAccounts(statusError) || notThisAccounts(statError) {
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
		started, startError := strconv.ParseUint(fields[19], 10, 64)
		if startError != nil {
			return nil, fmt.Errorf("/proc/%d/stat's start time: %w", id, startError)
		}
		listed = append(listed, accountProcess{id: id, name: string(stat[opening+1 : closing]),
			started: booted.Add(time.Duration(started/ticks)*time.Second +
				time.Duration(started%ticks)*time.Second/time.Duration(ticks))})
	}
	return listed, nil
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

// bootTime is when the machine booted, as /proc/stat's `btime` line says it, in whole seconds.
func bootTime() (time.Time, error) {
	stat, readError := os.ReadFile("/proc/stat")
	if readError != nil {
		return time.Time{}, readError
	}
	scanner := bufio.NewScanner(bytes.NewReader(stat))
	for scanner.Scan() {
		if value, found := strings.CutPrefix(scanner.Text(), "btime "); found {
			seconds, parseError := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
			if parseError != nil {
				return time.Time{}, fmt.Errorf("/proc/stat's btime: %w", parseError)
			}
			return time.Unix(seconds, 0), nil
		}
	}
	return time.Time{}, errors.New("/proc/stat holds no btime line")
}
