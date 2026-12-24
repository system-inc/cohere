//go:build unix

package main

import (
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/release/dispatch"
	release "github.com/system-inc/cohere/internal/release/packaging"
	"github.com/system-inc/cohere/internal/testing/needs"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
)

// withTestsKept is environment as a fixture hands it to the tests' script, with testsKeptVariable naming each of its
// variables but the runner's and steward's own, so the fixture's stand-ins read what it handed them, as every
// variable but those reached the tests before the script named the ones they start with. The runner's (`LOOM_`),
// steward's (`STEWARD_`) and the measure's baseline (performanceBaselineVariable) stay out of it, since a test hands
// them to see the script drop them. runnerKindFolderVariable is taken out: on Shackler the test itself runs in a job
// of Loom's, whose kind folder it inherits, and beside the escape the script would refuse the fixture's run.
func withTestsKept(environment []string) []string {
	handed := slices.DeleteFunc(slices.Clone(environment), func(variable string) bool {
		return strings.HasPrefix(variable, runnerKindFolderVariable+"=") ||
			strings.HasPrefix(variable, testsKeptVariable+"=")
	})
	names := []string{}
	for _, setting := range handed {
		name, _, _ := strings.Cut(setting, "=")
		if name == "" || strings.HasPrefix(name, "LOOM_") || strings.HasPrefix(name, "STEWARD_") ||
			name == performanceBaselineVariable || name == performanceOldestVariable || slices.Contains(names, name) {
			continue
		}
		names = append(names, name)
	}
	return append(handed, testsKeptVariable+"="+strings.Join(names, " "))
}

// withoutTestsKept is environment with no escape, as a runner hands the script its environment.
func withoutTestsKept(environment []string) []string {
	return slices.DeleteFunc(environment, func(variable string) bool {
		return strings.HasPrefix(variable, testsKeptVariable+"=")
	})
}

// recordingGo stands in for the pinned go in a run of the gate with no escape: it answers the gate's questions and
// writes the environment each go test starts in to the file its first line names, a path written into the stand-in
// itself, since no variable a test hands reaches it.
const recordingGo = `#!/bin/sh
recorded=RECORDED
case "$1" in
env) [ "$2" = GOOS ] && echo darwin; [ "$2" = GOARCH ] && echo arm64; exit 0 ;;
mod) [ "$2" = verify ] && echo "all modules verified"; exit 0 ;;
test) env > "$recorded"; echo '{"Action":"pass","Package":"example.com/module"}' ;;
esac
exit 0
`

// recordingGoAt is recordingGo writing to recorded.
func recordingGoAt(recorded string) string {
	return strings.Replace(recordingGo, "recorded=RECORDED", "recorded="+shellQuoted(recorded), 1)
}

// testsNamedSettings are a value for every variable sharedBoxTestsVariables names that the gate keeps from what it is
// handed rather than sets itself, as an integrate job on the runner's shared Go cache hands them: the one folder,
// named twice, and no cache program, so the go it starts writes its own cache.
func testsNamedSettings(test *testing.T) []string {
	test.Helper()
	cache := test.TempDir()
	return []string{"HOME=" + test.TempDir(), "USER=loom", "LOGNAME=loom", homeVariable + "=" + test.TempDir(),
		release.SwiftResolvedVariable + "=/opt/loom-tools/swiftpm-cohere/set", needs.SwiftToolchainVariable + "=xcode",
		swiftEngineSharedVariable + "=/shared", swiftEngineLayerVariable + "=/layer", "GOCACHE=" + cache,
		"GOCACHEPROG=", runnerSharedCacheVariable + "=" + cache,
		own_go_cache.TestsGoCacheVariable + "=" + test.TempDir(), "GOMODCACHE=" + test.TempDir(),
		boxCoreBudgetVariable + "=4", "integrateJob=1"}
}

// The tests start with the variables sharedBoxTestsVariables names and none other (#eamnw9x), so a variable a runner
// adds reaches no test until it is named: run with no escape, as a runner runs it, the gate hands its go test every
// named variable and neither a variable nothing names nor one that moves every job, the measure's baseline, the Go
// cache's size and the commit the job runs at (#d49qcjg, #a4amf0j), nor the job's facts the runner hands steward
// (#6mnvk9x). The integrate job's environment lines, bash's own list of what the tests start with, name the named
// variables exactly. The run says what it took, and reads the core budget it was handed after taking it out. The two
// of the runner's variables a test reads, the Swift engine's, are named, held to dispatch's own names.
func TestTheTestsStartWithTheNamedVariablesAlone(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate is a bash script")
	needs.Tool(test, "sha256sum", "the gate digests the toolchain with it, as the boxes do")
	if kept := strings.Fields(sharedBoxTestsRunnerVariables); !slices.Equal(kept,
		[]string{dispatch.SwiftEngineSharedVariable, dispatch.SwiftEngineLayerVariable}) {
		test.Errorf("the tests keep %v of the runner's variables, want dispatch's own two", kept)
	}
	named := strings.Fields(sharedBoxTestsVariables)
	for _, name := range named {
		if strings.Count(" "+sharedBoxTestsVariables+" ", " "+name+" ") != 1 {
			test.Errorf("the tests' variables name %s more than once", name)
		}
	}
	recorded := filepath.Join(test.TempDir(), "environment")
	unnamed := []string{"EXAMPLE_NEW_RUNNER_VARIABLE", performanceBaselineVariable,
		performanceOldestVariable, "LOOM_CACHE_GO_BYTES",
		"LOOM_CACHE_GO_BYTES_BEFORE", "LOOM_JOB_COMMIT", "STEWARD_BASE", "STEWARD_TASK", "STEWARD_PREVIOUS_BASELINE"}
	handed := append(testsNamedSettings(test), "EXAMPLE_NEW_RUNNER_VARIABLE=1", performanceBaselineVariable+"=e30=",
		performanceOldestVariable+"=e30=",
		"LOOM_CACHE_GO_BYTES=74973028352", "LOOM_CACHE_GO_BYTES_BEFORE=74973028352",
		"LOOM_JOB_COMMIT="+strings.Repeat("a", 40), "STEWARD_BASE="+strings.Repeat("b", 40), "STEWARD_TASK=6mnvk9x",
		"STEWARD_PREVIOUS_BASELINE=e30=")
	_, output, gateError := gateRunWithGo(test, recordingGoAt(recorded), "", func(_ string, bash *exec.Cmd) {
		bash.Env = withoutTestsKept(bash.Env)
	}, handed...)
	if gateError != nil {
		test.Fatalf("the gate failed: %v\n%s", gateError, output)
	}
	environment := "\n" + string(readMaybeMissing(test, recorded))
	if environment == "\n" {
		test.Fatalf("the stand-in go recorded no environment:\n%s", output)
	}
	// The shared cache names no program, so the one named variable the gate isn't handed here is `GOCACHEPROG`, which a
	// job on the runner's program alone is.
	started := slices.DeleteFunc(slices.Clone(named), func(name string) bool { return name == "GOCACHEPROG" })
	for _, name := range started {
		if !strings.Contains(environment, "\n"+name+"=") {
			test.Errorf("the tests' environment lacks %s:\n%s", name, environment)
		}
	}
	for _, kept := range []string{swiftEngineSharedVariable + "=/shared", swiftEngineLayerVariable + "=/layer",
		"USER=loom", "GOMAXPROCS=" + boxCoreBudgetThreads} {
		if !strings.Contains(environment, "\n"+kept+"\n") {
			test.Errorf("the tests' environment lacks %s:\n%s", kept, environment)
		}
	}
	said := "\n" + string(output)
	listed := []string{}
	dropped := ""
	for line := range strings.SplitSeq(said, "\n") {
		if rest, isListed := strings.CutPrefix(line, boxEnvironmentMarker); isListed {
			name, _, _ := strings.Cut(rest, " ")
			listed = append(listed, name)
		}
		if rest, isDropped := strings.CutPrefix(line, boxDroppedMarker); isDropped {
			dropped = " " + rest + " "
		}
	}
	if want := slices.Sorted(slices.Values(started)); !slices.Equal(listed, want) {
		test.Errorf("the tests start with\n  %q\nwant the named variables\n  %q", listed, want)
	}
	for _, name := range unnamed {
		if strings.Contains(environment, "\n"+name+"=") {
			test.Errorf("the tests' environment holds %s:\n%s", name, environment)
		}
		if !strings.Contains(dropped, " "+name+" ") {
			test.Errorf("the run doesn't say it dropped %s:%s", name, said)
		}
	}
	if !strings.Contains(said, "\n"+boxSeriesMarker+"a core budget of 4 cores") {
		test.Errorf("the run didn't keep the core budget it took out of the tests' environment:%s", said)
	}
}

// The escape is a test's alone: the gate handed testsKeptVariable in a job of Loom's, which runnerKindFolderVariable
// says, refuses to start the tests, in words naming both, and its go runs no test.
func TestTheGateRefusesTheTestsEscapeInAJobOfLoomsRunner(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate is a bash script")
	needs.Tool(test, "sha256sum", "the gate digests the toolchain with it, as the boxes do")
	recorded := filepath.Join(test.TempDir(), "environment")
	_, output, gateError := gateRunWithGo(test, recordingGoAt(recorded), "", func(_ string, bash *exec.Cmd) {
		bash.Env = append(bash.Env, runnerKindFolderVariable+"=/kinds/integrate")
	})
	said := string(output)
	if gateError == nil || !strings.Contains(said, sharedBoxRefusedMarker+testsKeptVariable+" keeps variables") ||
		!strings.Contains(said, runnerKindFolderVariable+" says this is a job of Loom's runner") {
		test.Errorf("the gate handed the escape in a job of Loom's didn't refuse naming both (%v):\n%s", gateError,
			said)
	}
	if len(readMaybeMissing(test, recorded)) != 0 {
		test.Errorf("the refused gate ran a go test:\n%s", said)
	}
}
