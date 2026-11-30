package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// The bounded flags are read wherever go's flags are, and only before exec's command, whose flags are its own;
// a margin or a deadline bounds a run on its own, and a value that bounds nothing is refused.
func TestBoundedFlagsAreReadBeforeTheCommandsOwn(test *testing.T) {
	test.Parallel()
	// The default margin is this platform's: processes on macOS, tasks on Linux.
	byDefault := fmt.Sprintf("%d 15m0s", platformBoundedMargin)
	for _, row := range []struct {
		arguments []string
		leading   bool
		kept      string
		bounded   string
	}{
		{[]string{"-run", "X", "./internal/edit"}, false, "-run X ./internal/edit", "none"},
		{[]string{"-run", "X", "--bounded", "./internal/edit"}, false, "-run X ./internal/edit", byDefault},
		{[]string{"--bounded-margin", "64", "./internal/edit"}, false, "./internal/edit", "64 15m0s"},
		{[]string{"--bounded-deadline=30s", "--bounded-margin=8", "."}, false, ".", "8 30s"},
		{[]string{"./internal/edit", "-args", "--bounded"}, false, "./internal/edit -args --bounded", "none"},
		{[]string{"--bounded", "--", "probe", "--bounded"}, true, "-- probe --bounded", byDefault},
		{[]string{"--bounded", "probe", "--bounded-margin", "1"}, true, "probe --bounded-margin 1", byDefault},
	} {
		kept, limit, readError := withoutBoundedFlags(row.arguments, row.leading)
		if readError != nil {
			test.Errorf("%q: %v", row.arguments, readError)
			continue
		}
		bounded := "none"
		if limit != nil {
			bounded = fmt.Sprintf("%d %s", limit.margin, limit.deadline)
		}
		if strings.Join(kept, " ") != row.kept || bounded != row.bounded {
			test.Errorf("%q read as %q bounded %s, want %q bounded %s",
				row.arguments, kept, bounded, row.kept, row.bounded)
		}
	}
	for _, arguments := range [][]string{
		{"--bounded=5"},
		{"--bounded-margin", "0"},
		{"--bounded-margin=many"},
		{"--bounded-deadline", "-1s"},
		{"--bounded-deadline=soon"},
		{"--bounded-deadline"},
	} {
		if _, _, readError := withoutBoundedFlags(arguments, false); readError == nil {
			test.Errorf("%q was not refused", arguments)
		}
	}
}

// On Linux a bounded command runs behind systemd-run in a user scope of its own, collected when it ends, through the
// script that reports its cgroup and starts its keeper, and whose task limit is the margin and one more for the
// watchdog to see the group pass it, plus the command's own threads and the keeper (#pvey02a).
func TestABoundedCommandsUserScopeHoldsItsMarginAndItsOwnThreads(test *testing.T) {
	test.Parallel()
	words := scopeArguments(46, "go", []string{"test", "-run", "X", "./internal/edit"})
	want := []string{
		"--user", "--scope", "--quiet", "--collect", "-p", "TasksMax=46", "--", "sh", "-c", scopeScript,
		"cohere-dev-scope", "go", "test", "-run", "X", "./internal/edit",
	}
	if strings.Join(words, "\x00") != strings.Join(want, "\x00") {
		test.Errorf("the scope's arguments are %q, want %q", words, want)
	}
	if tasks := scopeTasks(32, []string{"HOME=/nowhere", "GOMAXPROCS=4"}); tasks != 32+1+4+8+1 {
		test.Errorf("a margin of 32 under GOMAXPROCS=4 holds the scope to %d tasks, want %d", tasks, 32+1+4+8+1)
	}
}

// Every task the kernel refused a bounded run's scope is named when the run ends, read from the pids.events of the
// cgroup the scope reported; none refused says nothing; and a report or a file that can't be read is said, so a
// refusal is never left unsaid (#pvey02a).
func TestTheKernelsRefusalsAtTheMarginAreNamed(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	for scope, events := range map[string]string{"refused": "max 3\n", "clean": "max 0\n", "odd": "nothing\n"} {
		directory := filepath.Join(root, "user.slice", scope+".scope")
		if createError := os.MkdirAll(directory, 0o755); createError != nil {
			test.Fatal(createError)
		}
		writeError := os.WriteFile(filepath.Join(directory, "pids.events"), []byte(events), 0o644)
		if writeError != nil {
			test.Fatal(writeError)
		}
	}
	unread := "cohere-dev: the kernel's refusals at the margin of 32 could not be read: "
	for _, row := range []struct {
		report string
		said   string
	}{
		{"0::/user.slice/refused.scope\n", "cohere-dev: the kernel refused 3 tasks at the margin of 32"},
		{"12:pids:/elsewhere\n0::/user.slice/refused.scope\n", "cohere-dev: the kernel refused 3 tasks at the margin"},
		{"0::/user.slice/clean.scope\n", ""},
		{"0::/user.slice/odd.scope\n", unread + "pids.events has no max line"},
		{"0::/user.slice/gone.scope\n", unread + "open "},
		{"", unread + "the scope reported no cgroup v2 path"},
	} {
		said := kernelRefusals(root, row.report, 32)
		if !strings.HasPrefix(said, row.said) || (row.said == "") != (said == "") {
			test.Errorf("a scope reporting %q says %q, want %q", row.report, said, row.said)
		}
	}
}

// A process whose /proc status can't be read because it ended, as a missing file or as `ESRCH` caught mid-exit, or
// because it is another account's, is left out of the count; any other failure of the read fails the count.
func TestAnEndedOrForeignProcessIsLeftOutOfTheCount(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		failure error
		left    bool
	}{
		{&fs.PathError{Op: "open", Path: "/proc/1/status", Err: syscall.ENOENT}, true},
		{&fs.PathError{Op: "read", Path: "/proc/1/status", Err: syscall.ESRCH}, true},
		{&fs.PathError{Op: "open", Path: "/proc/1/status", Err: syscall.EACCES}, true},
		{&fs.PathError{Op: "read", Path: "/proc/1/status", Err: syscall.EIO}, false},
	} {
		if left := notThisAccounts(row.failure); left != row.left {
			test.Errorf("a read failing with %v is left out: %t, want %t", row.failure, left, row.left)
		}
	}
}
