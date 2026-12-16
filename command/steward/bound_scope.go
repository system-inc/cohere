package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// On Linux a bounded run's command runs in a systemd user scope of its own whose TasksMax is held near the margin
// (#pvey02a), so the kernel refuses a storm's forks where the watchdog, looking every 10ms, sees them too late: on
// Home, loaded, a spawner started 116 sleeps under a margin of 32 before the watchdog stopped it. Measured through
// Loom on Home (J-zctbc0w) and Golem (J-76m889h): inside `systemd-run --user --scope -p TasksMax=8` the scope's
// pids.max reads 8 and a fork past it fails. A box with no user manager to ask, a sealed account's say, can make
// no scope, and its run is bounded by the watchdog alone, which it says: on Lunatic a sealed job's systemd-run
// says "Failed to connect to bus: No medium found" (J-p4hnpk2).
//
// The kernel counts tasks, every thread of every process, so on Linux a bounded run's margin is held in tasks,
// threads included. A refusal is always named: when the run ends, its scope's pids.events says how many forks and
// threads the kernel refused, and a Go process that died on "failed to create new OS thread" is then explained.
// The scope is removed the moment it holds nothing, so a keeper holds it open until that count is read: a cat in
// a session of its own, outside the run's group so the group's stop leaves it, reading a pipe steward closes
// once it has read the count, or that closes itself when steward ends.

// cgroupRoot is where the kernel mounts the cgroup v2 hierarchy whose paths /proc/<pid>/cgroup names.
const cgroupRoot = "/sys/fs/cgroup"

// scopeScript runs in the scope as its first process, systemd-run's own, before it becomes the command: it reports
// its cgroup on descriptor 4, starts the keeper on the pipe at descriptor 3, and execs the command with neither, so
// the command leads the run's group as it would run bare.
const scopeScript = `while IFS= read -r line; do echo "$line"; done </proc/self/cgroup >&4
exec 4>&-
setsid cat <&3 >/dev/null 2>&1 &
exec "$@" 3<&-`

// scopeScriptName is the script's $0, which names it in a process listing while it runs.
const scopeScriptName = "steward-scope"

// systemdRunName is the program that makes a user scope, found on the path so a test's stand-in can stand in.
const systemdRunName = "systemd-run"

// scopeProbeDeadline is how long the probe may take to make its scope: a user manager that answers at all answers
// in well under a second, and one that hangs is no scope to hold a run in.
const scopeProbeDeadline = 10 * time.Second

// scopeSpareThreads is what a Go command runs beside its `GOMAXPROCS` threads: sysmon, the template thread, a thread
// blocked in a system call, and the child a fork holds while it execs.
const scopeSpareThreads = 8

// askScope asks once whether this run's command can be held in a user scope, through the systemd-run found on path,
// and keeps it on the bound when it can. When it can't, the run is bounded by the watchdog alone, and says so on say
// with the reason, since a quiet fallback would claim a kernel limit the run does not have. A default margin then
// narrows to defaultBoundedMargin: Linux's wider default is sized in tasks for a kernel to hold, and a watchdog
// counting processes against it would let a storm run far past what the run asked for. A margin given stands.
func (limit *bound) askScope(path string, say io.Writer) {
	scope, refusal := userScope(path)
	if refusal != "" {
		narrowed := ""
		if !limit.marginGiven && limit.margin != defaultBoundedMargin {
			limit.margin = defaultBoundedMargin
			narrowed = fmt.Sprintf("; its margin is the default %d processes", defaultBoundedMargin)
		}
		// Ignored: the line goes to this run's own errors, and a run that can't say it has nowhere else to say it.
		_, _ = fmt.Fprintf(say, "steward: bounded by a watchdog alone: %s%s\n", refusal, narrowed)
		return
	}
	limit.scope = scope
}

// userScope is the systemd-run on path that made a user scope with a task limit, or why there is none: it is not on
// the path, or its probe failed, as it does with no user manager or no delegated pids controller.
func userScope(path string) (string, string) {
	systemdRun := findOnPath(path, systemdRunName)
	if systemdRun == "" {
		return "", systemdRunName + " is not on the path"
	}
	probeContext, cancel := context.WithTimeout(context.Background(), scopeProbeDeadline)
	defer cancel()
	probe := exec.CommandContext(
		probeContext, systemdRun, "--user", "--scope", "--quiet", "-p", "TasksMax=4", "--", "true",
	)
	output, probeError := probe.CombinedOutput()
	if probeError == nil {
		return systemdRun, ""
	}
	said := strings.Join(strings.Fields(string(output)), " ")
	if errors.Is(probeContext.Err(), context.DeadlineExceeded) {
		said = fmt.Sprintf("no answer in %s", scopeProbeDeadline)
	}
	if said == "" {
		return "", fmt.Sprintf("%s could not make a user scope: %v", systemdRun, probeError)
	}
	return "", fmt.Sprintf("%s could not make a user scope: %v: %s", systemdRun, probeError, said)
}

// findOnPath is the first executable file named name in path's directories, "" when there is none. path is given,
// not read from this process, so a test can hand it a directory of its own.
func findOnPath(path string, name string) string {
	for _, directory := range filepath.SplitList(path) {
		if directory == "" {
			continue
		}
		candidate := filepath.Join(directory, name)
		fileInformation, statError := os.Stat(candidate)
		if statError == nil && fileInformation.Mode().IsRegular() && fileInformation.Mode().Perm()&0o111 != 0 {
			return candidate
		}
	}
	return ""
}

// scopeArguments are systemd-run's arguments that run a command in a transient user scope holding tasks at once.
// `--scope` execs the command in systemd-run's own process once the scope holds it (run.c, start_transient_scope),
// so the process steward started, the leader of the run's group, is the command itself, and the group's
// `SIGTERM` and `SIGKILL` reach it as they would reach the command run bare; scopeScript, which runs first, execs
// the command in place too. `--collect` unloads the scope even when the command fails, so a run stopped at its
// margin leaves no failed unit behind.
func scopeArguments(tasks int, name string, arguments []string) []string {
	return append([]string{
		"--user", "--scope", "--quiet", "--collect", "-p", "TasksMax=" + strconv.Itoa(tasks), "--",
		"sh", "-c", scopeScript, scopeScriptName, name,
	}, arguments...)
}

// scopeTasks is a scope's TasksMax for a margin, in tasks, every thread of every process in the scope. It is the
// margin and one more, each a thread at the least, so the group can pass its margin by one for the watchdog to see
// and name, even once the command that started them has ended; plus the command's own threads, its `GOMAXPROCS`
// and scopeSpareThreads beside them; plus one for the keeper. A process of many threads beneath the command, a go
// command's compile or test binary, spends its threads from the same limit, which is why Linux's default margin
// is wider than macOS's.
func scopeTasks(margin int, environment []string) int {
	threads := runtime.NumCPU()
	for _, variable := range environment {
		if value, isThreads := strings.CutPrefix(variable, "GOMAXPROCS="); isThreads {
			if parsed, parseError := strconv.Atoi(value); parseError == nil && parsed > 0 {
				threads = parsed
			}
		}
	}
	return margin + 1 + threads + scopeSpareThreads + 1
}

// kernelRefusals is the line a run says about the forks and threads the kernel refused its scope at the margin,
// read from the pids.events of the cgroup report names under root: "" when there were none, and that they could
// not be read when the report or the file can't be, so a refusal is never left unsaid.
func kernelRefusals(root string, report string, margin int) string {
	unread := func(why error) string {
		return fmt.Sprintf("steward: the kernel's refusals at the margin of %d could not be read: %v", margin, why)
	}
	path := ""
	for line := range strings.SplitSeq(report, "\n") {
		if cgroup, isUnified := strings.CutPrefix(line, "0::"); isUnified {
			path = cgroup
		}
	}
	if path == "" {
		return unread(fmt.Errorf("the scope reported no cgroup v2 path, but %q", report))
	}
	events, readError := os.ReadFile(filepath.Join(root, path, "pids.events"))
	if readError != nil {
		return unread(readError)
	}
	for line := range strings.SplitSeq(string(events), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 || fields[0] != "max" {
			continue
		}
		refused, parseError := strconv.Atoi(fields[1])
		if parseError != nil {
			return unread(fmt.Errorf("pids.events reads %q", line))
		}
		if refused == 0 {
			return ""
		}
		return fmt.Sprintf("steward: the kernel refused %d tasks at the margin of %d", refused, margin)
	}
	return unread(fmt.Errorf("pids.events has no max line: %q", events))
}
