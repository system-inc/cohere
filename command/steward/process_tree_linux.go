package main

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// processStartTicks is the clock /proc/<pid>/stat counts a start in, `USER_HZ`, which Linux fixes at 100 for every
// program whatever the kernel's own tick.
const processStartTicks = 100

// readProcessTable is every process /proc lists, each read from its /proc/<pid>/stat: its parent, its state, a zombie
// `Z` or one being torn down `X` read as exited, and its start, counted in processStartTicks from the boot time
// /proc/stat names. That boot time is in whole seconds, so a start read here may be off by up to a second, which
// moves every row's start alike. A process that ends between the listing and the read is not read.
func readProcessTable() ([]processSighting, error) {
	booted, bootError := processBootTime()
	if bootError != nil {
		return nil, bootError
	}
	entries, readDirectoryError := os.ReadDir("/proc")
	if readDirectoryError != nil {
		return nil, readDirectoryError
	}
	sightings := []processSighting{}
	for _, entry := range entries {
		pid, parseError := strconv.Atoi(entry.Name())
		if parseError != nil {
			continue
		}
		stat, readError := os.ReadFile(filepath.Join("/proc", entry.Name(), "stat"))
		if readError != nil {
			continue
		}
		// The name sits in parentheses and may hold spaces and parentheses, so the fields are read after its last ')':
		// the state first, the parent second and the start twentieth.
		opening, closing := strings.IndexByte(string(stat), '('), strings.LastIndexByte(string(stat), ')')
		if opening < 0 || closing < opening {
			continue
		}
		fields := strings.Fields(string(stat[closing+1:]))
		if len(fields) < 20 {
			continue
		}
		parent, parentError := strconv.Atoi(fields[1])
		ticks, ticksError := strconv.ParseInt(fields[19], 10, 64)
		if parentError != nil || ticksError != nil {
			continue
		}
		sightings = append(sightings, processSighting{
			pid:     pid,
			parent:  parent,
			started: booted.Add(time.Duration(ticks) * time.Second / processStartTicks),
			name:    string(stat[opening+1 : closing]),
			ended:   fields[0] == "Z" || fields[0] == "X",
		})
	}
	return sightings, nil
}

// processBootTime is when the machine booted, the btime line of /proc/stat, in whole seconds.
func processBootTime() (time.Time, error) {
	stat, readError := os.ReadFile("/proc/stat")
	if readError != nil {
		return time.Time{}, readError
	}
	for line := range strings.SplitSeq(string(stat), "\n") {
		if value, found := strings.CutPrefix(line, "btime "); found {
			seconds, parseError := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
			if parseError != nil {
				return time.Time{}, parseError
			}
			return time.Unix(seconds, 0), nil
		}
	}
	return time.Time{}, errors.New("/proc/stat has no btime line")
}

// processCommand is pid's command line, its arguments joined by spaces, read once from /proc/<pid>/cmdline, empty when
// it can't be read or holds nothing, as a zombie's or one still finishing its exec does. It never waits for a command
// line to appear, as process_reading.Command does, since the sampler reads the table again soon.
func processCommand(pid int) string {
	raw, readError := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/cmdline")
	if readError != nil {
		return ""
	}
	return strings.TrimSpace(strings.ReplaceAll(string(raw), "\x00", " "))
}

// sampleStacks answers why no stacks are read on Linux, where the Swift tests don't run and no stack sampler is
// written.
func sampleStacks(pid int) (string, error) {
	return "", errors.New("reading a process's stacks isn't written for linux")
}
