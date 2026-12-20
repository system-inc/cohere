//go:build unix

package main

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/release/dispatch"
	"github.com/system-inc/cohere/internal/testing/needs"
)

// The tests start in an environment that holds none of the runner's variables that move every job (#d49qcjg): the Go
// cache's size before and after its trim, and the commit the job runs at, on which Go keyed every test that starts a
// process with its own environment, so J-95mbxe4 reran nine packages whose binaries were the last job's. The two a test
// reads, the Swift engine's, stay, held to dispatch's own names, and the run says what it took. The job's facts the
// runner hands steward, its `STEWARD_` variables, go too (#6mnvk9x): steward reads them before the script runs, and a
// test that inherited one would have an outcome that depends on which job ran it. The measure's baseline goes under
// both its names, since it is main's last landed record and moves every job (#a4amf0j).
func TestTheTestsSeeNoRunnerVariableThatMovesEveryJob(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate is a bash script")
	needs.Tool(test, "sha256sum", "the gate digests the toolchain with it, as the boxes do")
	if kept := strings.Fields(sharedBoxTestsRunnerVariables); !slices.Equal(kept,
		[]string{dispatch.SwiftEngineSharedVariable, dispatch.SwiftEngineLayerVariable}) {
		test.Errorf("the tests keep %v of the runner's variables, want dispatch's own two", kept)
	}
	seen := filepath.Join(test.TempDir(), "environment")
	_, output, gateError := gateRun(test, "GATE_BARRIER="+test.TempDir(), "GATE_BARRIER_COUNT=1",
		"GATE_ENVIRONMENT="+seen, "LOOM_CACHE_GO_BYTES=74973028352", "LOOM_CACHE_GO_BYTES_BEFORE=74973028352",
		"LOOM_CACHE_GO_REMOVED=0", "LOOM_JOB_COMMIT="+strings.Repeat("a", 40), "LOOM_CACHE_SWIFT_SHARED=/shared",
		"LOOM_CACHE_SWIFT_LAYER=/layer", "STEWARD_BASE="+strings.Repeat("b", 40),
		"STEWARD_CANDIDATE="+strings.Repeat("c", 40), "STEWARD_TASK=6mnvk9x", performanceBaselineVariable+"=e30=",
		"STEWARD_PREVIOUS_BASELINE=e30=")
	if gateError != nil {
		test.Fatalf("the gate failed: %v\n%s", gateError, output)
	}
	environment := string(readMaybeMissing(test, seen))
	if environment == "" {
		test.Fatalf("the stand-in go recorded no environment:\n%s", output)
	}
	for _, dropped := range []string{"LOOM_CACHE_GO_BYTES=", "LOOM_CACHE_GO_BYTES_BEFORE=", "LOOM_CACHE_GO_REMOVED=",
		"LOOM_JOB_COMMIT=", "STEWARD_BASE=", "STEWARD_CANDIDATE=", "STEWARD_TASK=", performanceBaselineVariable + "=",
		"STEWARD_PREVIOUS_BASELINE="} {
		if strings.Contains("\n"+environment, "\n"+dropped) {
			test.Errorf("the tests' environment holds %s:\n%s", dropped, environment)
		}
	}
	for _, kept := range []string{"LOOM_CACHE_SWIFT_SHARED=/shared", "LOOM_CACHE_SWIFT_LAYER=/layer"} {
		if !strings.Contains("\n"+environment, "\n"+kept+"\n") {
			test.Errorf("the tests' environment lacks %s:\n%s", kept, environment)
		}
	}
	want := boxDroppedMarker + performanceBaselineVariable + " LOOM_CACHE_GO_BYTES LOOM_CACHE_GO_BYTES_BEFORE " +
		"LOOM_CACHE_GO_REMOVED LOOM_JOB_COMMIT STEWARD_BASE STEWARD_CANDIDATE STEWARD_PREVIOUS_BASELINE STEWARD_TASK\n"
	if !strings.Contains(string(output), want) {
		test.Errorf("the run doesn't say %q:\n%s", want, output)
	}
}
