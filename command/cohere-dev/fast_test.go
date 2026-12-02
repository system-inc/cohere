package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Every entry the fast tier leaves to the integrate job names a package of this module and is recorded above
// fastBudgetCpuSeconds of CPU, with the wall and the reason it was added for. An entry recorded at or under the budget
// is refused, so one cannot be added unmeasured or below the bar. It judges the numbers in this file, which no load
// moves. Measuring an entry again is a measurement, which belongs to a box, never to a test (#pyy1khx). Under the fast
// tier it skips, since listing the module's packages is the gate's work, not the edit loop's.
func TestEveryIntegrateJobOnlyEntryIsRecordedAboveTheBudget(test *testing.T) {
	test.Parallel()
	if os.Getenv(fastTierVariable) != "" {
		test.Skip("listing the module's packages is the integrate job's, left to it by cohere-dev test --fast")
	}
	root, absolutePathError := filepath.Abs(filepath.Join("..", ".."))
	if absolutePathError != nil {
		test.Fatal(absolutePathError)
	}
	// The entries' own packages, never the whole module, so this test reruns when they change and not whenever any
	// file in the tree does (#0zdyk51). A pattern that names no package fails the listing in go's words.
	patterns := []string{}
	for _, entry := range integrateJobOnly {
		patterns = append(patterns, entry.pattern)
	}
	packages, modulePackagesInError := modulePackagesIn(root, os.Environ(), patterns)
	if modulePackagesInError != nil {
		test.Fatal(modulePackagesInError)
	}
	for _, entry := range integrateJobOnly {
		if !packages[entry.pattern] {
			test.Errorf("%s is not a package of this module", entry.pattern)
		}
		if entry.wallSeconds <= 0 || entry.cpuSeconds <= 0 || entry.reason == "" {
			test.Errorf("%s is listed without its measured wall, CPU or reason", entry.pattern)
		}
		if entry.cpuSeconds <= fastBudgetCpuSeconds {
			test.Errorf(
				"%s is recorded at %.1fs of CPU, at or under the fast budget of %.0fs, so it belongs in the fast tier",
				entry.pattern,
				entry.cpuSeconds,
				float64(fastBudgetCpuSeconds),
			)
		}
	}
}

// The fast tier lists the module's packages in the environment its tests run in, not the caller's, and a
// failed listing says go's own reason. A flag go does not know fails the listing only if the environment
// given is the one go list reads. It lists a module of its own, one package, since listing cohere's would key this
// test on every directory in the tree (#0zdyk51).
func TestTheFastTierListsPackagesInTheRunsEnvironment(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	for name, contents := range map[string]string{"go.mod": "module example.com/fixture\n\ngo 1.27\n",
		"fixture.go": "package fixture\n"} {
		if writeError := os.WriteFile(filepath.Join(root, name), []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	environment := []string{}
	for _, variable := range os.Environ() {
		if !strings.HasPrefix(variable, "GOFLAGS=") {
			environment = append(environment, variable)
		}
	}
	// Last, so it wins over any the process carries: the fixture is no module of any workspace.
	_, modulePackagesInError := modulePackagesIn(root, append(environment, "GOWORK=off", "GOFLAGS=-not-a-go-flag"),
		[]string{"./..."})
	if modulePackagesInError == nil {
		test.Fatal("go list succeeded with a go flag it does not know, so it did not run in the environment given")
	}
	if !strings.Contains(modulePackagesInError.Error(), "not-a-go-flag") {
		test.Errorf("the failed listing says %q, want go's own reason, which names the flag", modulePackagesInError)
	}
}

// The fast tier refuses -count=1 as a whole-module run does, before it runs anything: it would throw away
// the cache the fast tier rests on, across nearly every package, with no slot.
//
// Not parallel: run is the whole command, writing the package-wide streams, which only one goroutine may write; run
// beside another test that writes them, it raced on Home under -race (#bnabymg, Nov 12).
func TestTheFastTierRefusesCountOnce(test *testing.T) {
	for _, arguments := range [][]string{
		{"--fast", "-count=1"},
		{"--fast", "-count", "1"},
		{"--fast", "-v", "--count=1"},
	} {
		// --full-priority, so the refusal is all this asks of run: nothing nices this test process.
		if code := run("test", append([]string{fullPriorityFlag}, arguments...)); code != 2 {
			test.Errorf("cohere-dev test %v exited %d, want 2, the refusal", arguments, code)
		}
	}
}

// The fast tier gives each package the gate's bound, 30 minutes, rather than go test's 10, unless the caller names a
// timeout of its own: at a load of 160 a fresh worktree's internal/go_language ran past 10 minutes and submit refused
// a head that changed none of it (Dec 2).
func TestTheFastTierGivesEachPackageTheGatesBound(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		arguments []string
		want      []string
	}{
		{[]string{"-vet=all"}, []string{"test", "-timeout", sharedBoxTestTimeout, "-vet=all", "./a", "./b"}},
		{[]string{"-vet=all", "-timeout", "5m"}, []string{"test", "-vet=all", "-timeout", "5m", "./a", "./b"}},
		{[]string{"-timeout=45m"}, []string{"test", "-timeout=45m", "./a", "./b"}},
	} {
		if got := fastTierArguments(row.arguments, []string{"./a", "./b"}); !slices.Equal(got, row.want) {
			test.Errorf("fastTierArguments(%q) is %q, want %q", row.arguments, got, row.want)
		}
	}
}
