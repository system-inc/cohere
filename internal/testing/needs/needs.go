// Package needs skips a test, by name, when the machine it runs on lacks what the test checks: a tool on the path,
// or the platform the code under test exists for. A skip is never a pass: go test reports it, and the integrate
// job's account names every test its box skipped as run nowhere, so a skip is seen on every landing. A failure here
// instead would refuse every landing on a box that simply lacks the tool. SwiftToolchain alone fails: what it lacks is
// not the machine's but the runner's, a toolchain left out of the test's cache key, under which a pass is the bug.
package needs

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"
)

// Tool returns the path of a tool, or skips the test, naming the tool and why the test needs it.
func Tool(test testing.TB, tool string, why string) string {
	test.Helper()
	found, lookPathError := exec.LookPath(tool)
	if lookPathError != nil {
		test.Skipf("%s is not on the path, and %s: %v", tool, why, lookPathError)
	}
	return found
}

// OptInPhrase opens the skip of a test no gate runs, a measurement or a census over a tree of the asker's choosing,
// which runs only when its variable is set. The integrate job reads it in its box's skips: a test that is opt-in is
// no gate's, so its account names it as opt-in rather than as run nowhere (#xc29pnd).
const OptInPhrase = "opt-in, run with "

// OptIn returns the value of variable, or skips the test when it is unset, naming it opt-in by OptInPhrase and saying
// what the run is for. It is for tests no gate runs; a test a gate runs, whose input is merely missing, is Tool's.
func OptIn(test testing.TB, variable string, why string) string {
	test.Helper()
	value := os.Getenv(variable)
	if value == "" {
		test.Skipf("%s%s set: %s", OptInPhrase, variable, why)
	}
	return value
}

// NoRace skips the test in a binary built with -race, saying why the race detector's cost breaks what it checks:
// a test that holds CPU or wall time to a bound, say, since the detector slows instrumented code several times
// over. The integrate job runs every package plainly first, so such a test is still checked on every landing.
func NoRace(test testing.TB, why string) {
	test.Helper()
	if raceDetector {
		test.Skipf("this test does not run under -race, since %s", why)
	}
}

// Platform skips the test unless it runs on the operating system named, as Go names it, saying why the test needs it.
func Platform(test testing.TB, operatingSystem string, why string) {
	test.Helper()
	if runtime.GOOS != operatingSystem {
		test.Skipf("this test runs on %s only, since %s; this is %s/%s", operatingSystem, why, runtime.GOOS,
			runtime.GOARCH)
	}
}

// SwiftToolchainVariable carries the Swift toolchain a test builds or runs cohere-swift with into the test's cache
// key: what `swift --version` printed, its words joined by single spaces, as dispatch names a toolchain. go test keys
// a result on the test binary, on the value of every variable the test process reads, and on the files it opens or
// stats inside the module, and the toolchain is none of those. It answers only through a `swift --version` the test
// starts, which go never sees, and its files lie outside the module, where go reads no open or stat (search.InDir in
// cmd/go's computeTestInputsID). So after an Xcode or Swift update go replayed passes the old toolchain earned
// (#z31hzmy). The runners set it, cohere-dev's pool (budgetEnvironment) and the gate's script (sharedBoxGate), and
// SwiftToolchain reads it, which puts its value in the key.
const SwiftToolchainVariable = "COHERE_TEST_SWIFT_TOOLCHAIN"

// InstalledSwiftToolchain is the Swift toolchain the path's `swift` names, as SwiftToolchainVariable carries it, or an
// error saying why `swift --version` didn't answer.
//
// Asked with a `TMPDIR` of its own, removed after: the driver leaves a TemporaryDirectory.XXXXXX in the one it is
// handed on every `--version` (Swift 6.4.2, Nov 29), which a gate's test that holds its temporary directory empty
// read as left behind, and cohere-dev, asking once a process, would leave one in the account's for every run.
func InstalledSwiftToolchain() (string, error) {
	temporary, temporaryError := os.MkdirTemp("", "cohere-swift-version-")
	if temporaryError != nil {
		return "", fmt.Errorf("making a temporary directory for `swift --version`: %w", temporaryError)
	}
	// Ignored: a directory left behind costs a stray folder, never the answer.
	defer func() { _ = os.RemoveAll(temporary) }()
	command := exec.Command("swift", "--version")
	command.Env = append(os.Environ(), "TMPDIR="+temporary)
	output, outputError := command.Output()
	if outputError != nil {
		return "", fmt.Errorf("`swift --version` didn't answer: %w", outputError)
	}
	return swiftToolchainOf(string(output)), nil
}

// swiftToolchainOf is versionOutput's words joined by single spaces, as dispatch's swiftToolchain reads it, so the
// same toolchain reads the same however its output was carried.
func swiftToolchainOf(versionOutput string) string {
	return strings.Join(strings.Fields(versionOutput), " ")
}

// SwiftToolchain fails the test unless SwiftToolchainVariable names the toolchain `swift --version` names now, for a
// test that builds or runs cohere-swift with the real toolchain, called after its Tool for swift. Reading the
// variable puts the toolchain in the test's cache key; comparing it with swift's own answer keeps a stale value from
// standing in for it. Unset is a failure, never a skip or a pass: a pass with the toolchain outside its key is the
// one that replays across a toolchain update.
func SwiftToolchain(test testing.TB) {
	test.Helper()
	carried := swiftToolchainOf(os.Getenv(SwiftToolchainVariable))
	installed, installedError := InstalledSwiftToolchain()
	if installedError != nil {
		test.Fatalf("this test builds with the Swift toolchain, and %v", installedError)
	}
	if carried == "" {
		test.Fatalf("%s is unset, so the Swift toolchain this test builds with is not in its cache key, and go "+
			"would replay its result after a toolchain update. Run it through cohere-dev, or set %s to what "+
			"`swift --version` prints: %s", SwiftToolchainVariable, SwiftToolchainVariable, installed)
	}
	if carried != installed {
		test.Fatalf("%s names the Swift toolchain %q, and `swift --version` names %q, so this test's cache key "+
			"holds another toolchain than the one it builds with", SwiftToolchainVariable, carried, installed)
	}
}
