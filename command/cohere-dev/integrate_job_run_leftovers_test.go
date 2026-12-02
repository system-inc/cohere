//go:build unix

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/needs"
)

// writeReadOnlyLeftover writes a file in a directory its owner can't write, under place, as a test that leaves a module
// cache behind leaves it.
func writeReadOnlyLeftover(test *testing.T, place string) {
	test.Helper()
	locked := filepath.Join(place, "module", "locked")
	writeFixtureFile(test, filepath.Join(locked, "go.mod"), "module locked\n")
	if changeError := os.Chmod(locked, 0o500); changeError != nil {
		test.Fatal(changeError)
	}
	// So a failed removal never leaves the test's own temporary directory unremovable.
	test.Cleanup(func() {
		if changeError := os.Chmod(locked, 0o755); changeError != nil && !errors.Is(changeError, os.ErrNotExist) {
			test.Error(changeError)
		}
	})
}

// A tree a test left with a directory its owner can't write is removed whole, and a path that isn't there is removed
// already (#ca09g8n).
func TestALeftoverIsRemovedWholeThoughATestLeftItReadOnly(test *testing.T) {
	test.Parallel()
	place := filepath.Join(test.TempDir(), "leftover")
	writeReadOnlyLeftover(test, place)
	if removeError := removeWhole(place); removeError != nil {
		test.Fatalf("the leftover wasn't removed: %v", removeError)
	}
	if _, statError := os.Lstat(place); !errors.Is(statError, os.ErrNotExist) {
		test.Errorf("the leftover is still there: %v", statError)
	}
	if removeError := removeWhole(place); removeError != nil {
		test.Errorf("a path that isn't there wasn't removed already: %v", removeError)
	}
}

// The tests' leftovers, the work directories the go tests kept and the tests' temporary directory, are set aside once
// the tests are read and removed beside the checks, each said with its size and seconds after the checks' step, and
// gone when the job ends; what a job killed before its end left aside is removed before the tests (#ca09g8n).
func TestAnIntegrateJobRemovesTheTestsLeftoversBesideItsChecks(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	scratch := filepath.Join(fixture.home, integrateJobScratch)
	temporary := filepath.Join(filepath.Dir(scratch), "temporary")
	leftovers := filepath.Join(scratch, "leftovers")
	writeReadOnlyLeftover(test, temporary)
	writeReadOnlyLeftover(test, filepath.Join(leftovers, "0-test-work"))
	writeFixtureFile(test, filepath.Join(fixture.replies, "tests.work", "go-build1", "b001", "importcfg"), "\n")
	ran := fixture.integrateJob(fixture.merged())
	if ran.exit != 0 {
		test.Fatalf("the integrate job exited %d:\n%s", ran.exit, ran.errors)
	}
	for _, said := range []string{integrateJobMarker + "disk leftovers a job before left at " + leftovers +
		" removed in ", integrateJobMarker + "disk leftovers waited for "} {
		if !strings.Contains(ran.errors, said) {
			test.Errorf("the job doesn't say %q:\n%s", said, ran.errors)
		}
	}
	// The checks run around the tests, and the leftovers are removed beside the run after them.
	checks := strings.LastIndex(ran.errors, integrateJobMarker+"step checks ")
	for _, what := range []string{"tests' work directories", "tests' temporary directory"} {
		at := strings.Index(ran.errors, integrateJobMarker+"disk "+what+" ")
		line, _, _ := strings.Cut(ran.errors[max(at, 0):], "\n")
		if at < checks || !strings.Contains(line, " removed beside the checks in ") {
			test.Errorf("the job doesn't say the %s removed beside the checks, after their step:\n%s", what,
				ran.errors)
		}
	}
	for _, place := range []string{filepath.Join(scratch, "test-work"), temporary, leftovers} {
		if _, statError := os.Lstat(place); !errors.Is(statError, os.ErrNotExist) {
			test.Errorf("%s is still there after the job: %v", place, statError)
		}
	}
}

// An integrate job's gate leaves its tests' temporary directory for the job to remove beside its checks, and a gate
// box's run removes its own at its end, as before (#ca09g8n).
func TestOnlyAnIntegrateJobsGateLeavesItsTemporaryDirectory(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate is a bash script")
	needs.Tool(test, "sha256sum", "the gate digests the toolchain with it, as the boxes do")
	for _, row := range []struct {
		name      string
		job       []string
		leftThere bool
	}{{"an integrate job", []string{"integrateJob=1"}, true}, {"a gate box", nil, false}} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			temporary := filepath.Join(test.TempDir(), "temporary")
			writeFixtureFile(test, filepath.Join(temporary, "left"), "left\n")
			_, output, gateError := gateRun(test, append([]string{"GATE_BARRIER=" + test.TempDir(),
				"GATE_BARRIER_COUNT=1", "gatetemp=" + temporary}, row.job...)...)
			if gateError != nil {
				test.Fatalf("the gate failed (%v):\n%s", gateError, output)
			}
			if _, statError := os.Lstat(temporary); (statError == nil) != row.leftThere {
				test.Errorf("the temporary directory is there %t after the gate, want %t", statError == nil,
					row.leftThere)
			}
		})
	}
}
