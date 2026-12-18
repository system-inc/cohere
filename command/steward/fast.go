package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"sort"
	"strings"

	"github.com/system-inc/cohere/internal/command_line/streams"
	"github.com/system-inc/cohere/internal/testing/listed_directories"
)

// The fast tier is the edit loop (#nxgt2ca, ruled by @system_cohere on Kirk's two-tier call):
//
//	go run ./command/steward verify --fast
//
// It runs every package of the module except the ones integrateJobOnly names, and Go's test cache decides
// what actually runs: a package whose inputs an edit did not touch answers from the cache, and one whose
// tests import the edited code or read the edited file runs. That is the measured dependency set, kept by
// Go, so nothing here maps edits to packages.
//
// It takes no slot: it is the edit loop and has to stay instant. It prints the machine's load when it
// starts, so a fast run beside a whole-module run is visible. It is never the integrate job, and says so last.

// fastTierVariable tells a package's tests that the fast tier is running them, so a test the integrate job
// alone runs can skip itself.
const fastTierVariable = "COHERE_FAST_TIER"

// fastBudgetCpuSeconds is what a package must cost in CPU, user plus system, measured alone
// with -count=1 and its test binary already built, to join integrateJobOnly. Anything at or under it stays
// in the edit loop. TestEveryIntegrateJobOnlyEntryIsRecordedAboveTheBudget holds every entry's recorded cost
// above it.
//
// CPU and not wall, because wall moves with the machine's load and CPU does not (#1qbez1f). With a 2s wall
// budget beside it, the registry's replay of ESLint's own rows passed two gates at 2.5s and 3.5s under load
// and failed the third at 1.1s on a quieter machine, while its CPU read 10.5 to 12.7s throughout. A gate
// whose verdict depends on who else is running is a flaky test.
//
// CPU is steadier than wall, not load-invariant. A heavily parallel package's CPU inflates under contention:
// command/cohere read 926 to 933s of CPU at load 105 to 166 against 49.4s at load about 10, and
// cross_compile 36 to 41s against 26. Every change load made was upward, so a reading at low load is the
// low one.
const fastBudgetCpuSeconds = 15

// integrateJobOnlyEntry is one thing the fast tier leaves to the integrate job.
type integrateJobOnlyEntry struct {
	// pattern is the package, as `go test` names it from the module root.
	pattern string

	// wallSeconds and cpuSeconds are its cost measured alone with -count=1 on a quiet machine, when it was
	// added. The CPU is held above fastBudgetCpuSeconds; the wall is what the fast tier prints, for a reader, and
	// judges nothing.
	wallSeconds, cpuSeconds float64

	reason string
}

// integrateJobOnly is everything the fast tier leaves to the integrate job, each measured on 2026-10-05 as its
// entry says.
var integrateJobOnly = []integrateJobOnlyEntry{
	{
		// At load about 10.
		pattern:     "./internal/driver",
		wallSeconds: 9.2, cpuSeconds: 49.4,
		reason: "it imports every package, so every code edit reruns it, and about 260 of its runs are the real " +
			"binary type-checking a project",
	},
	{
		// At load about 10.
		pattern:     "./internal/release/cross_compile",
		wallSeconds: 2.4, cpuSeconds: 26.0,
		reason: "it type-checks all of cohere for each of the six release targets",
	},
}

// fastTest runs the fast tier of the module at root, the working directory's when it is empty, in the environment
// given, and returns go test's exit code. Under the bound, when there is one, it is one go test at the token's share;
// without one, its packages run in lanes (lanes.go), so a token the run borrowed goes back between two batches to
// anyone who waits in line (#q4a1a3z). token is the run's.
func fastTest(root string, base []string, arguments []string, limit *bound, token *steppedToken) int {
	fmt.Fprintf(streams.Errors, "steward: fast tier, at load %s\n", machineLoad())
	// Listing the module's packages takes a moment, and a person watches for the run to begin.
	streams.Show(streams.Errors)

	packages, modulePackagesError := modulePackagesIn(root, base, []string{"./..."})
	if modulePackagesError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", modulePackagesError)
		return 1
	}
	leftOut := map[string]bool{}
	for _, entry := range integrateJobOnly {
		if !packages[entry.pattern] {
			fmt.Fprintf(
				streams.Errors,
				"steward: the fast tier's integrate-job-only list names %s, which is not a package of this "+
					"module; fix integrateJobOnly in command/steward/fast.go\n",
				entry.pattern,
			)
			return 2
		}
		leftOut[entry.pattern] = true
	}

	selected := []string{}
	for pattern := range packages {
		if !leftOut[pattern] {
			selected = append(selected, pattern)
		}
	}
	sort.Strings(selected)

	code := 0
	if limit != nil {
		code = runAttached(limit, root, append(slices.Clone(base), fastTierVariable+"=1"), "go",
			goShareArguments(base, fastTierArguments(arguments, selected)))
	} else {
		code = testInLanes(token, selected, func(environment []string, batch []string, output io.Writer,
			errorsOutput io.Writer) int {
			share := withoutVcsStamping(environment)
			return runCaptured(root, append(slices.Clone(share), fastTierVariable+"=1"), "go",
				goShareArguments(share, fastTierArguments(arguments, batch)), output, errorsOutput)
		})
	}

	fmt.Fprintln(streams.Errors, "steward: the fast tier left these to the integrate job:")
	for _, entry := range integrateJobOnly {
		fmt.Fprintf(streams.Errors, "  %s (%.1fs alone): %s\n", entry.pattern, entry.wallSeconds, entry.reason)
	}
	fmt.Fprintln(
		streams.Errors,
		"fast tier: not the integrate job, which runs every package when the pull request is queued.",
	)
	return code
}

// modulePackagesIn is every package patterns name in the module at root, or the working directory's when it is empty,
// named as `go test` names it from the module root: the fast tier's `./...`, the whole module, or a test's own few, so
// a test lists only the directories it judges, never every one in the tree, which go test's cache would key it on
// (#0zdyk51).
//
// The root module's only: the fast tier is not the integrate job, so it leaves the other modules go.work
// names (the shims, static_single_assignment) to the gate and to `steward test ./...` (workspace.go).
//
// It is listed in the environment the run's tests get. It once listed in the caller's own, so in a worktree with
// TypeScript a symlink, from a shell with no go flags, go list failed on VCS stamping and the fast tier
// stopped there (2026-11-05). go's stderr goes in the error, which said only "exit status 1" without it.
//
// go is told root with -C rather than started in it, because starting a process in a directory stats that directory in
// this process, and Go's test cache keys that stat on the directory's size and time: the module's root would rerun a
// test for any new entry there.
func modulePackagesIn(root string, environment []string, patterns []string) (map[string]bool, error) {
	// Tab-separated, since a directory's path may hold a space, and the ignored files joined by a zero byte, which no
	// file name holds. They sit before the go.mod, which every line has, so trimming the output's end trims no field.
	arguments := append([]string{"list", "-f",
		"{{.ImportPath}}\t{{.Module.Path}}\t{{.Dir}}\t{{join .IgnoredGoFiles \"\\x00\"}}\t{{.Module.GoMod}}"},
		patterns...)
	// -C must be go's first argument, before the subcommand. An empty root is the working directory, go's own.
	if root != "" {
		arguments = append([]string{"-C", root}, arguments...)
	}
	command := exec.Command("go", arguments...)
	command.Env = environment
	output, outputError := command.Output()
	if outputError != nil {
		if exited, ok := outputError.(*exec.ExitError); ok && len(exited.Stderr) > 0 {
			return nil, fmt.Errorf(
				"listing the module's packages: %w\n%s",
				outputError,
				strings.TrimSpace(string(exited.Stderr)),
			)
		}
		return nil, fmt.Errorf("listing the module's packages: %w", outputError)
	}
	packages := map[string]bool{}
	listed := []listed_directories.Package{}
	for _, line := range strings.Split(strings.TrimSpace(string(output)), "\n") {
		fields := strings.Split(line, "\t")
		if len(fields) != 5 {
			continue
		}
		relative := strings.TrimPrefix(fields[0], fields[1])
		packages["."+relative] = true
		listed = append(listed, listed_directories.Package{ImportPath: fields[0], Directory: fields[2], Root: true,
			MainModule: true, MainGoMod: fields[4],
			// The package's own files the constraints leave out, which decide whether it is a package at all, and
			// not its tests', which never do (#pp8rm6e).
			IgnoredFiles: listed_directories.WithoutTestFiles(
				strings.FieldsFunc(fields[3], func(character rune) bool { return character == 0 }),
			)})
	}
	// What go list read, read again in this process, so a test that lists packages has its result keyed on them: each
	// listed package's directory, its ignored files and its module's go.mod, and for `./...` every directory the walk
	// looked in, so a package added, emptied or removed is a changed input (#cmpsz8p). Handed no packages, Open keyed a
	// pattern with no `/...` on nothing at all (the Go Square's must on #0zdyk51).
	listed_directories.Open(root, patterns, listed)
	return packages, nil
}

// machineLoad is the one-minute load average, or "unknown" where it cannot be read.
func machineLoad() string {
	if load := oneMinuteLoad(boundedMachineRunner(machineReadBound)); load != "" {
		return load
	}
	if contents, readError := os.ReadFile("/proc/loadavg"); readError == nil {
		if fields := strings.Fields(string(contents)); len(fields) > 0 {
			return fields[0]
		}
	}
	return "unknown"
}

// oneMinuteLoad is the one-minute load average as `sysctl -n vm.loadavg` says it, run through run, empty where it
// can't be read: the fast tier's line and the integrate job's report (readReportMachine) read it alike.
func oneMinuteLoad(run machineRunner) string {
	output, runError := run(machineSysctl, nil, "-n", "vm.loadavg")
	if runError != nil {
		return ""
	}
	// "{ 3.12 2.90 2.71 }"
	if fields := strings.Fields(strings.Trim(strings.TrimSpace(string(output)), "{}")); len(fields) > 0 {
		return fields[0]
	}
	return ""
}

// fastTierArguments is the go command the fast tier runs: go test with arguments, then the packages selected, each
// package given the gate's own bound (sharedBoxTestTimeout) unless arguments name a timeout. go test's default of 10
// minutes a package ended internal/go_language at 600 s on Kirk's Mac at a load of 160, in a fresh worktree whose test
// cache held nothing, so `steward submit` refused a head no package of which it had changed (Dec 2), as the same
// bound once failed a landing on Sun2 (#er5mbvc).
func fastTierArguments(arguments []string, selected []string) []string {
	timeout := []string{"-timeout", sharedBoxTestTimeout}
	for _, argument := range arguments {
		if argument == "-timeout" || argument == "--timeout" || strings.HasPrefix(argument, "-timeout=") ||
			strings.HasPrefix(argument, "--timeout=") {
			timeout = nil
		}
	}
	return slices.Concat([]string{"test"}, timeout, arguments, selected)
}
