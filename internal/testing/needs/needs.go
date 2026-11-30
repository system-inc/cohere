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
	"path/filepath"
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
// key, as InstalledSwiftToolchain names it. go test keys a result on the test binary, on the value of every variable
// the test process reads, and on the files it opens or stats inside the module, and the toolchain is none of those. It
// answers only through the `swift --version` a test starts, which go never sees, and its files lie outside the module,
// where go reads no open or stat (search.InDir in cmd/go's computeTestInputsID). So after an Xcode or Swift update go
// replayed passes the old toolchain earned (#z31hzmy). The runners set it from SwiftToolchainCommand or the function
// behind it, cohere-dev's pool (budgetEnvironment), the integrate job's tests and release.yml, and SwiftToolchain reads
// it, which puts its value in the key.
const SwiftToolchainVariable = "COHERE_TEST_SWIFT_TOOLCHAIN"

// SwiftToolchainCommand prints the value SwiftToolchainVariable carries, as InstalledSwiftToolchain names it on the
// path, run from the module's root: every runner reaches the one definition through it or its function, so none
// spells the value its own way.
const SwiftToolchainCommand = "go run ./command/cohere-dev swift-toolchain"

// InstalledSwiftToolchain is the Swift toolchain the tools on path name, a list of directories as `PATH` holds them, as
// SwiftToolchainVariable carries it: what `swift --version` prints, its words joined by single spaces as dispatch reads
// it, then ` | developer ` and the directory `xcode-select -p` names, then ` | sdk ` and the macOS SDK's version, from
// `xcrun --show-sdk-version`. Or an error saying which of them didn't answer.
//
// The developer directory and the SDK go in beside swift's words because switching `xcode-select` between the Command
// Line Tools and an Xcode that ship the same compiler, or an Xcode release that moves only the SDK, leaves `swift
// --version` as it was, and go replayed the passes the other developer tools earned (the Go Square's review of #248).
// A path that holds no xcode-select or no xcrun, off a Mac, has no developer directory or SDK of Apple's to name, so
// the value holds swift's words and whichever of the two is there.
//
// Each tool is found on path and run with it as its `PATH`, so a runner asks of the path its tests run with, and with a
// `TMPDIR` of its own, removed after: the driver leaves a TemporaryDirectory.XXXXXX in the one it is handed on every
// `--version` (Swift 6.4.2, Nov 29), which a gate's test that holds its temporary directory empty read as left
// behind, and cohere-dev, asking once a process, would leave one in the account's for every run. xcrun keeps its
// cache there too.
func InstalledSwiftToolchain(path string) (string, error) {
	swift := toolOn(path, "swift")
	if swift == "" {
		return "", fmt.Errorf("no swift is on the path %q, so `swift --version` didn't answer", path)
	}
	temporary, temporaryError := os.MkdirTemp("", "cohere-swift-version-")
	if temporaryError != nil {
		return "", fmt.Errorf("making a temporary directory for `swift --version`: %w", temporaryError)
	}
	// Ignored: a directory left behind costs a stray folder, never the answer.
	defer func() { _ = os.RemoveAll(temporary) }()
	// asked is what a tool printed, or why it didn't answer, said as its command line.
	asked := func(tool string, said string, arguments ...string) (string, error) {
		command := exec.Command(tool, arguments...)
		// Appended last, so each replaces the caller's: exec keeps the last of a variable named twice.
		command.Env = append(os.Environ(), "PATH="+path, "TMPDIR="+temporary)
		output, outputError := command.Output()
		if outputError != nil {
			return "", fmt.Errorf("`%s` didn't answer: %w", said, outputError)
		}
		return string(output), nil
	}
	version, versionError := asked(swift, "swift --version", "--version")
	if versionError != nil {
		return "", versionError
	}
	parts := []string{swiftToolchainOf(version)}
	if xcodeSelect := toolOn(path, "xcode-select"); xcodeSelect != "" {
		developer, developerError := asked(xcodeSelect, "xcode-select -p", "-p")
		if developerError != nil {
			return "", developerError
		}
		parts = append(parts, "developer "+strings.TrimSpace(developer))
	}
	if xcrun := toolOn(path, "xcrun"); xcrun != "" {
		sdk, sdkError := asked(xcrun, "xcrun --show-sdk-version", "--show-sdk-version")
		if sdkError != nil {
			return "", sdkError
		}
		parts = append(parts, "sdk "+strings.TrimSpace(sdk))
	}
	return strings.Join(parts, " | "), nil
}

// toolOn is the executable named tool in the first directory of path that holds one, as exec.LookPath finds it on
// `PATH`, or empty when none does. A directory that isn't absolute is passed over, as exec.LookPath refuses one.
func toolOn(path string, tool string) string {
	for _, directory := range filepath.SplitList(path) {
		if !filepath.IsAbs(directory) {
			continue
		}
		// LookPath of a name holding a separator checks that file alone, an executable one, and on Windows its
		// extensions too.
		if found, lookPathError := exec.LookPath(filepath.Join(directory, tool)); lookPathError == nil {
			return found
		}
	}
	return ""
}

// swiftToolchainOf is versionOutput's words joined by single spaces, as dispatch's swiftToolchain reads it, so the
// same toolchain reads the same however its output was carried.
func swiftToolchainOf(versionOutput string) string {
	return strings.Join(strings.Fields(versionOutput), " ")
}

// SwiftToolchain fails the test unless SwiftToolchainVariable names the toolchain InstalledSwiftToolchain names now on
// `PATH`, for a test that builds or runs cohere-swift with the real toolchain, called after its Tool for swift. Reading
// the variable puts the toolchain in the test's cache key; comparing it with the tools' own answer keeps a stale value
// from standing in for it. Unset is a failure, never a skip or a pass: a pass with the toolchain outside its key is
// the one that replays across a toolchain update. Each failure names SwiftToolchainCommand, never a value to paste: a
// value set once in a shell is the stale key itself the next time Xcode moves.
func SwiftToolchain(test testing.TB) {
	test.Helper()
	carried := os.Getenv(SwiftToolchainVariable)
	installed, installedError := InstalledSwiftToolchain(os.Getenv("PATH"))
	if installedError != nil {
		test.Fatalf("this test builds with the Swift toolchain, and %v", installedError)
	}
	// setIt is how a run sets the variable for itself, every time it runs.
	setIt := fmt.Sprintf("Run it through cohere-dev, which sets it, or set it for the one run: %s=\"$(%s)\" go test "+
		"<packages>", SwiftToolchainVariable, SwiftToolchainCommand)
	if carried == "" {
		test.Fatalf("%s is unset, so the Swift toolchain this test builds with is not in its cache key, and go "+
			"would replay its result after a toolchain update. %s", SwiftToolchainVariable, setIt)
	}
	if carried != installed {
		test.Fatalf("%s names the Swift toolchain %q, and the tools on the path name %q, so this test's cache key "+
			"holds another toolchain than the one it builds with. %s", SwiftToolchainVariable, carried, installed,
			setIt)
	}
}
