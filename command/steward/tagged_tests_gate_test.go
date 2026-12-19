//go:build unix

package main

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/needs"
	"github.com/system-inc/cohere/internal/testing/tagged_tests"
)

// The gate's script runs a tagged package's tests in jobs of their own: its plain one with the tag and exactly the run
// the row names, and its -race one, with the run the row names for it, when the package's race token is among the
// run's, each under the step the readers of step lines know (tagged_tests.JobStep, tagged_tests.RaceJobStep).
func TestTheGateRunsATaggedPackagesTestsWithItsTagAndRun(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate is a bash script")
	needs.Tool(test, "sha256sum", "the gate digests the toolchain with it, as the boxes do")
	log := filepath.Join(test.TempDir(), "asked")
	row := tagged_tests.Row{Directory: "internal/probe", Tag: "mytag"}
	hold := func(_ string, bash *exec.Cmd) {
		bash.Args[2] = strings.Replace(bash.Args[2], "shift 5\n",
			"shift 5\ntaggedJobs='internal/probe mytag ^(TestA|TestB)$ ^(TestA)$'\n", 1)
		bash.Args = append(bash.Args, "./internal/probe")
	}
	_, output, gateError := gateRunWithGo(test, plantedGo, "./internal/probe", hold, "GATE_LOG="+log)
	if gateError != nil {
		test.Fatalf("the gate failed: %v\n%s", gateError, output)
	}
	asked := string(readMaybeMissing(test, log))
	const options = "test -count=1 -timeout " + sharedBoxTestTimeout + " -json "
	for _, want := range []string{
		options + "-tags mytag -run ^(TestA|TestB)$ ./internal/probe",
		options + "-race -tags mytag -run ^(TestA)$ ./internal/probe",
	} {
		if !strings.Contains(asked, want) {
			test.Errorf("the gate never asked go for %q:\n%s", want, asked)
		}
	}
	for _, step := range []string{tagged_tests.JobStep(row), tagged_tests.RaceJobStep(row)} {
		if !strings.Contains(string(output), boxStepMarker+step+" ") {
			test.Errorf("the gate said no %s step:\n%s", step, output)
		}
	}
}
