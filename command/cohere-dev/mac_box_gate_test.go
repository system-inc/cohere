//go:build unix

package main

import (
	"os"
	"os/exec"
	"path/filepath"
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

// The box's script works under the scratch directory alone, fetches from the Macs' mirrors, and runs sharedBoxGate
// against go1.27.1 darwin/arm64 and node v24.19.0 darwin-arm64 as the Macs hold them, by their digests read on Sun2 and
// Marin.
func TestTheGatesMacScriptCarriesTheMacsPinsAndItsScratch(test *testing.T) {
	test.Parallel()
	for _, want := range []string{
		"set -euo pipefail\n",
		"\nbase=~/scratch/system_cohere_tools\nmkdir -p \"$base\"; cd \"$base\"\n",
		"mirrors=/opt/loom-mirrors;",
		`fetch -q "$mirrors/cohere.git" "$commit"`,
		`fetch -q "$mirrors/TypeScript.git" "$pin"`,
		`GIT_CONFIG_GLOBAL="$safe"`,
		"\ngoroot=\"/opt/loom-tools/go\"; " +
			"digest=\"4256a1b77627be7a90f81396a371991e6232f1d1f0d55df55d4ad1f58f43405b\"\n",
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

// The box's script, run with bash against mirrors of its own: a mirror that lacks the commit is asked again and then
// refused in the marker's words, a mirror that can't be read is refused at once in git's, and a mirror holding the
// commit has it fetched and checked out under ~/scratch/system_cohere_tools, reaching sharedBoxGate, which here finds
// no toolchain, with the tests' temporary directory made under /tmp and gone with the run. Each leaves no
// configuration file of its own behind.
func TestTheGatesMacScriptWaitsForItsMirrorAndWorksInItsScratch(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the box's script is a bash script")
	source := test.TempDir()
	mirrors := test.TempDir()
	run := func(directory string, arguments ...string) string {
		test.Helper()
		git := exec.Command("git", arguments...)
		git.Dir = directory
		git.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null")
		output, gitError := git.CombinedOutput()
		if gitError != nil {
			test.Fatalf("git %v: %v\n%s", arguments, gitError, output)
		}
		return strings.TrimSpace(string(output))
	}
	writeFixtureFile(test, filepath.Join(source, "go.mod"), "module example.com/module\n\ngo 1.27\n")
	run(source, "init", "-q")
	run(source, "add", ".")
	run(source, "-c", "user.name=test", "-c", "user.email=test@example.com", "commit", "-q", "-m", "a module")
	commit := run(source, "rev-parse", "HEAD")
	run(mirrors, "init", "-q", "--bare", "cohere.git")
	run(source, "push", "-q", filepath.Join(mirrors, "cohere.git"), "HEAD:refs/heads/main")
	noGo := filepath.Join(test.TempDir(), "no-go")
	for _, row := range []struct {
		name    string
		mirrors string
		commit  string
		said    string
	}{
		{"a mirror lacking the commit", mirrors, strings.Repeat("0", 40),
			sharedBoxRefusedMarker + macBoxMirrorLacks + strings.Repeat("0", 40)},
		{"a mirror that can't be read", filepath.Join(mirrors, "missing"), commit,
			sharedBoxRefusedMarker + filepath.Join(mirrors, "missing") + "/cohere.git didn't read: "},
		{"a mirror holding the commit", mirrors, commit, sharedBoxRefusedMarker + "there is no go at " + noGo},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			home, temporaryRoot := test.TempDir(), test.TempDir()
			script := strings.Replace(macBoxScript, macBoxMirrorLine, "mirrors="+row.mirrors+"; tries=2; pause=0", 1)
			script = strings.Replace(script, `goroot="`+macBoxGoroot+`"`, `goroot="`+noGo+`"`, 1)
			// The toolchain's refusal names the temporary directory, so the test sees what the script set before it.
			script = strings.Replace(script, `refuse "there is no go at $goroot"`,
				`refuse "there is no go at $goroot, temporary at $TMPDIR"`, 1)
			if script == macBoxScript {
				test.Fatal("the script's mirror line or goroot was not found to replace")
			}
			bash := exec.Command("bash", "-s", "--", row.commit, "", "", "./...")
			bash.Dir = test.TempDir()
			bash.Stdin = strings.NewReader(script)
			bash.Env = append(os.Environ(), "HOME="+home, "TMPDIR="+temporaryRoot, "GIT_CONFIG_NOSYSTEM=1")
			output, bashError := bash.CombinedOutput()
			if bashError == nil || !strings.Contains(string(output), row.said) {
				test.Fatalf("the script did not refuse, saying %q (%v):\n%s", row.said, bashError, output)
			}
			scratch := filepath.Join(home, "scratch", "system_cohere_tools")
			if _, statError := os.Stat(filepath.Join(scratch, macBoxSafeSettings)); !os.IsNotExist(statError) {
				test.Errorf("the script left its configuration file behind: %v", statError)
			}
			if row.commit != commit || row.mirrors != mirrors {
				return
			}
			if checkedOut := run(filepath.Join(scratch, "tree"), "rev-parse", "HEAD"); checkedOut != commit {
				test.Errorf("the scratch tree is at %s, want %s", checkedOut, commit)
			}
			// The tests' temporary directory is under the account's `TMPDIR`, never a fixed /tmp, and it goes with the
			// run.
			_, temporary, found := strings.Cut(strings.TrimSpace(string(output)), "temporary at ")
			if !found || !strings.HasPrefix(temporary, temporaryRoot+"/cohere-gate.") {
				test.Fatalf("the tests' temporary directory wasn't made under %s:\n%s", temporaryRoot, output)
			}
			if _, statError := os.Stat(temporary); !os.IsNotExist(statError) {
				test.Errorf("the tests' temporary directory %s outlived the run: %v", temporary, statError)
			}
		})
	}
}

// Every script the gate runs on a box parses as bash, and the gate's own opening, as sharedBoxGate spells it, says a
// step it ends as `<step> <seconds>` after boxStepMarker, which is how a landing reads where its gate's time went.
func TestTheGatesScriptsParseAndSayTheirSteps(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate's scripts are bash scripts")
	for name, script := range map[string]string{"macBoxScript": macBoxScript, "performanceScript": performanceScript} {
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
