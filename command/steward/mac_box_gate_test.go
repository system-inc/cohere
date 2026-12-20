//go:build unix

package main

import (
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/build_inputs"
	"github.com/system-inc/cohere/internal/testing/needs"
)

// macBoxGoList answers a go list as go would for the fixture's module, which the integrate job lists its packages by:
// each directory holding a Go file, by its import path and its directory. Any other go command it answers with nothing.
const macBoxGoList = `[ "$1" = list ] || exit 0
find . -name '*.go' | sed 's|/[^/]*$||' | sort -u | while read -r directory; do
  echo "example.com/fixture/${directory#./} $(pwd -P)/${directory#./}"
done
`

// The box's script works under the scratch directory alone and runs sharedBoxGate against the Go darwin/arm64 the gate
// pins, which `steward go-bump` moves with this test's goroot and digest (#c5e2s7p), and node v24.19.0 darwin-arm64 as
// Shackler holds it, each by its digest.
func TestTheGatesMacScriptCarriesTheMacsPinsAndItsScratch(test *testing.T) {
	test.Parallel()
	for _, want := range []string{
		"set -euo pipefail\n",
		"\nbase=~/scratch/system_cohere_tools\nmkdir -p \"$base\"; cd \"$base\"\n",
		"\ngoroot=\"/opt/loom-tools/go1.27.5\"; " +
			"digest=\"b5713f3d527308e4ddcad5c10de5494c20e2bb48bed9ef3e63b495e6e2a870da\"\n",
		"\nnode=\"/opt/loom-tools/node-v24.19.0\"; " +
			"nodeDigest=\"27db838bb204ef7c21df2931f5656e4c8fb32e6e947f363a402b49714d32b5b1\"\n",
	} {
		if !strings.Contains(macBoxScript, want) {
			test.Errorf("the box's script lacks %q:\n%s", want, macBoxScript)
		}
	}
	if !strings.HasSuffix(macBoxScript, sharedBoxGate) {
		test.Errorf("the box's script does not end with sharedBoxGate, unchanged:\n%s", macBoxScript)
	}
}

// Every script the gate runs on a box parses as bash, and the gate's own opening, as sharedBoxGate spells it, says a
// step it ends as `<step> <seconds>` after boxStepMarker, which is how a landing reads where its gate's time went.
func TestTheGatesScriptsParseAndSayTheirSteps(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate's scripts are bash scripts")
	for name, script := range map[string]string{
		"macBoxScript":      macBoxScript,
		"performanceScript": performanceScript(measuredReference(test).Tag),
	} {
		bash := exec.Command("bash", "-n")
		bash.Stdin = strings.NewReader(script)
		if output, bashError := bash.CombinedOutput(); bashError != nil {
			test.Errorf("%s doesn't parse: %v\n%s", name, bashError, output)
		}
	}
	opening, _, found := strings.Cut(sharedBoxGate, sharedBoxToolchainCheck)
	if !found {
		test.Fatal("sharedBoxGate doesn't hold the toolchain check its opening is cut at")
	}
	bash := exec.Command("bash", "-s")
	bash.Stdin = strings.NewReader("set -euo pipefail\n" + opening + "step toolchain\nstep modules\n")
	output, bashError := bash.CombinedOutput()
	if bashError != nil || !regexp.MustCompile(`\A`+regexp.QuoteMeta(boxStepMarker)+`toolchain [0-9]+\n`+
		regexp.QuoteMeta(boxStepMarker)+`modules [0-9]+\n\z`).Match(output) {
		test.Errorf("the gate's opening said its steps as (%v):\n%s", bashError, output)
	}
}

// A box handed a core budget in boxCoreBudgetVariable keeps a gate to it: the script, as sharedBoxGate spells it, runs
// go with two threads a test binary and half the budget's binaries at once, saying the budget it held, in flags go
// itself accepts: a go command run under them lists a package. A budget of one core holds no binary and refuses.
func TestABoxKeepsToItsCoreBudget(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate's script is a bash script")
	needs.Tool(test, "go", "go itself reads the flags the budget sets")
	// The go command runs outside the module, where nothing of ours is read, so Go's test cache needs no record of it.
	outside := build_inputs.OutsideModule(test, test.TempDir())
	_, after, found := strings.Cut(sharedBoxGate, "# A box that shares herself with other work")
	block, _, closed := strings.Cut(after, "\nfi\n")
	if !found || !closed {
		test.Fatal("sharedBoxGate holds no budget block to run")
	}
	run := func(cores string) (string, error) {
		test.Helper()
		bash := exec.Command("bash", "-s")
		bash.Stdin = strings.NewReader("set -euo pipefail\nrefuse() { echo \"" + sharedBoxRefusedMarker +
			"$*\"; exit 1; }\nGOFLAGS=\"-buildvcs=false -trimpath\"\n# " + block + "\nfi\n" +
			"echo \"GOFLAGS=$GOFLAGS GOMAXPROCS=${GOMAXPROCS:-unset}\"\n" +
			"GOWORK=off go list -e -f 'go read the flags and listed {{.ImportPath}}' runtime\n")
		bash.Dir = outside
		// Without the pool's own `GOMAXPROCS` and `GOFLAGS`, which a token sets, so only the block can set them.
		bash.Env = append(slices.DeleteFunc(os.Environ(), func(variable string) bool {
			return strings.HasPrefix(variable, "GOMAXPROCS=") || strings.HasPrefix(variable, "GOFLAGS=") ||
				strings.HasPrefix(variable, boxCoreBudgetVariable+"=")
		}), boxCoreBudgetVariable+"="+cores)
		output, bashError := bash.CombinedOutput()
		return string(output), bashError
	}
	said, runError := run("10")
	if want := boxBudgetMarker + "10 cores, go test -p 5 on 2 threads each\nGOFLAGS=-buildvcs=false -trimpath -p=5 " +
		"GOMAXPROCS=2\ngo read the flags and listed runtime\n"; runError != nil || said != want {
		test.Errorf("a budget of 10 ran as (%v):\n%s\nwant\n%s", runError, said, want)
	}
	if said, runError := run("1"); runError == nil || !strings.Contains(said, sharedBoxRefusedMarker+
		"a core budget of 1 holds no test binary") {
		test.Errorf("a budget of 1 wasn't refused (%v):\n%s", runError, said)
	}
	if verdict := readTestJson([]byte(boxBudgetMarker + "10 cores, go test -p 5 on 2 threads each\n" + boxStepMarker +
		"tests 60")); verdict.timingReport() != "within 10 cores, go test -p 5 on 2 threads each; by step tests 1m0s" {
		test.Errorf("a budgeted run's timing reads %q", verdict.timingReport())
	}
}
