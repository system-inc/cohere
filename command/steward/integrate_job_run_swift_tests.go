package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	release "github.com/system-inc/cohere/internal/release/packaging"
)

// The integrate job's Swift tests (#9csbtmc): swift_language's own tests, one package and one test target, about 1,240
// tests in 110 suites, ran in no gate, so a Swift change could land with them red. Swift's sandbox fix (#gcnmps2) made
// them runnable inside Shackler's job sandbox, and the integrate job runs them among its checks, beside the others and
// the Go tests once the box is taken (startBeside): `swift test` of the merge's swift_language, built offline from the
// installed set nameSwiftResolved named, on a SwiftPM scratch kept between jobs so it builds what changed, and
// replayed when nothing its key reads changed.

// swiftTestsPackage is the Swift package whose tests the check runs, relative to the tree's root, and
// swiftTestsManifest the file that says the tree has one.
const (
	swiftTestsPackage  = "swift_language"
	swiftTestsManifest = swiftTestsPackage + "/Package.swift"
)

// swiftTestsFiles are the paths outside swiftTestsPackage its tests read by `#filePath`, each compared whole: the
// contract's fixtures, the git index samples and the text rules' conformance corpus. What they read of the Go rules and
// of policy is keyed by what it is (swiftTestsReads). A Swift test that reads another path outside its package adds it
// here, or a change to that path alone replays a pass that never read it.
var swiftTestsFiles = []string{"documentation/contract/fixtures", "internal/gitignore/testdata/index",
	"internal/text_rules/conformance"}

// swiftTestsXcodegen is the directory Machines installs xcodegen in on Shackler, put first on the Swift tests' path:
// the Xcode tests generate their projects with it, and without it 33 of them fail with exit 127.
const swiftTestsXcodegen = "/opt/loom-tools/xcodegen/2.45.4/bin"

// swiftTestsBound is how long `swift test` may run before it is stopped and refused: 147 s on Sun2 warm, and a cold
// scratch builds swift-syntax and swift-format first.
const swiftTestsBound = 45 * time.Minute

// swiftTestsShownLines is how many of swift test's last lines a refusal prints.
const swiftTestsShownLines = 60

// testsSwiftToolchain is the Swift toolchain the integrate job's tests are handed (withTestsSwiftToolchain): the one
// the tools on their path name (testsSwiftPath), empty when no swift answers there.
func (job *integrateJobRun) testsSwiftToolchain() string {
	return swiftToolchainOn(job.testsSwiftPath())
}

// testsSwiftPath is the path the integrate job's tests find their Swift tools on: the path swiftPathVariable names, or
// the tests' own.
func (job *integrateJobRun) testsSwiftPath() string {
	return settingOr(swiftPathVariable, integrateJobTestsPath(job.git))
}

// swiftTestsKey keys the Swift tests for the replay store by what they read, from the tree's `HEAD` in git alone: the
// whole of swiftTestsPackage, its Package.resolved and so the installed set among it, each of swiftTestsFiles, the
// rule names and policy files they read (swiftTestsReads), the toolchain the job's tests are handed, the one the tools
// on toolchainPath name (testsSwiftPath), so an Xcode update runs them again (#z31hzmy), and the xcodegen they find. A
// tree with no swiftTestsPackage gives no key, and the check runs, finding nothing to test; a toolchain that doesn't
// answer gives none either, since a pass couldn't be told from another toolchain's.
func swiftTestsKey(toolchainPath string) func(root string) (string, []string, error) {
	return func(root string) (string, []string, error) {
		return swiftTestsKeyWith(root, func() string { return swiftToolchainOn(toolchainPath) })
	}
}

// swiftTestsKeyWith is swiftTestsKey with the toolchain asked of toolchainOf, only once the tree holds
// swiftTestsPackage.
func swiftTestsKeyWith(root string, toolchainOf func() string) (string, []string, error) {
	listing, listError := readTreeListing(root, "HEAD")
	if listError != nil {
		return "", nil, listError
	}
	if listing.object(swiftTestsPackage) == "" {
		return "", nil, nil
	}
	toolchain := toolchainOf()
	if toolchain == "" {
		return "", nil, errors.New("no Swift toolchain answered on the tests' path, so a pass can't be told from " +
			"another toolchain's")
	}
	inputs := []string{"toolchain " + toolchain, "xcodegen " + swiftTestsXcodegen}
	// A path the tree doesn't hold is an input as it is, with no object: one that appears later moves the key.
	for _, input := range slices.Concat([]string{swiftTestsPackage}, swiftTestsFiles) {
		inputs = append(inputs, input+" "+listing.object(input))
	}
	reads, readsError := swiftTestsReads(root, listing)
	if readsError != nil {
		return "", nil, readsError
	}
	inputs = append(inputs, reads...)
	slices.Sort(inputs)
	hash := sha256.Sum256([]byte(strings.Join(inputs, "\n")))
	return hex.EncodeToString(hash[:]), inputs, nil
}

// swiftTestsScratch is the SwiftPM scratch the Swift tests build in, kept between jobs so SwiftPM builds only what
// changed: beside the replay store, in the runner's steward folder or its shared Go cache folder, and under the job's
// own scratch when it has neither.
func (job *integrateJobRun) swiftTestsScratch() string {
	if kept := job.replayDirectory(); kept != "" {
		return filepath.Join(kept, "steward-swift-tests")
	}
	return filepath.Join(job.scratch, "swift-tests")
}

// swiftTests runs `swift test` of tree's swiftTestsPackage on scratch, SwiftPM's (swiftTestsScratch), and returns its
// exit code, what the landing says of it, empty when it checked nothing, and whether it ran. It builds offline from the
// installed set release.SwiftResolvedVariable names (release.SwiftResolvedArguments), in the job's own environment
// with swiftTestsXcodegen first on its path, and passes only when swift test exits 0 and says a test ran: a run of no
// tests vouches for nothing. A refusal names the first failing test and prints swift test's last lines. It runs beside
// the job's steps (startBeside), so it says its lines on errorStream and its account's through say, never on a stream
// of the package's, and it is stopped when stopping ends, saying so rather than refusing.
func swiftTests(stopping context.Context, tree string, scratch string, errorStream *bufio.Writer,
	say func(line string)) (int, string, bool) {
	if _, statError := os.Stat(filepath.Join(tree, filepath.FromSlash(swiftTestsManifest))); statError != nil {
		if !errors.Is(statError, os.ErrNotExist) {
			fmt.Fprintf(errorStream, "steward: reading the Swift package's manifest: %v\n", statError)
			return 1, "", false
		}
		fmt.Fprintf(errorStream, "steward: no %s here, so no Swift tests to run\n", swiftTestsManifest)
		return 0, "", false
	}
	flags, flagsError := release.SwiftResolvedArguments(scratch)
	if flagsError != nil {
		fmt.Fprintf(errorStream, "steward: the Swift tests can't build offline, so none ran: %v\n", flagsError)
		return 1, "", true
	}
	environment := os.Environ()
	if information, statError := os.Stat(swiftTestsXcodegen); statError == nil && information.IsDir() {
		environment = append(release.WithoutVariable(environment, "PATH"),
			"PATH="+swiftTestsXcodegen+string(os.PathListSeparator)+os.Getenv("PATH"))
	} else {
		say(fmt.Sprintf("swift-tests no xcodegen at %s, so its path is the job's own and the Xcode tests that "+
			"generate a project fail with exit 127", swiftTestsXcodegen))
	}
	arguments := slices.Concat([]string{"test", "--package-path", swiftTestsPackage, "--scratch-path", scratch},
		flags)
	bounded, cancel := context.WithTimeout(stopping, swiftTestsBound)
	defer cancel()
	started := time.Now()
	swift := exec.CommandContext(bounded, "swift", arguments...)
	swift.Dir, swift.Env = tree, environment
	// Interrupted by the pid this started, never a group or a name, so SwiftPM stops the build and the tests it
	// started; one that hasn't exited by the WaitDelay is killed, and a child of swift's still holding its output then
	// is cut off, so the job's end never waits on it.
	swift.Cancel = func() error { return swift.Process.Signal(os.Interrupt) }
	swift.WaitDelay = 10 * time.Second
	output, runError := swift.CombinedOutput()
	spent := integrateJobSeconds(time.Since(started))
	read, failing := readSwiftTests(string(output))
	refusal := ""
	switch {
	case stopping.Err() != nil:
		fmt.Fprintf(errorStream, "steward: swift test was stopped after %s, since a step beside it refused\n", spent)
		return 1, "", true
	case errors.Is(bounded.Err(), context.DeadlineExceeded):
		refusal = fmt.Sprintf("swift test ran past its bound of %s and was stopped, so the Swift tests have no "+
			"verdict", swiftTestsBound)
	case runError != nil:
		refusal = fmt.Sprintf("swift test ended (%s) after %s", describeEnd(runError), spent)
		if failing != "" {
			refusal += ", its first failing test " + failing
		} else {
			refusal += ", naming no failing test"
		}
	case read.tests+read.xcTests == 0:
		refusal = "swift test exited 0 after " + spent + " and said no test ran, which vouches for nothing"
	}
	if refusal != "" {
		// Every issue the run recorded, whole, then its last lines: a long suite's issues come minutes before its end.
		issues := ""
		if recorded := swiftTestsIssues(string(output)); len(recorded) > 0 {
			issues = fmt.Sprintf(" The issues it recorded:\n%s\n", strings.Join(recorded, "\n"))
		}
		fmt.Fprintf(errorStream, "steward: %s, so nothing integrates.%s Its last %d lines, of `swift %s`:\n%s\n",
			refusal, issues, swiftTestsShownLines, strings.Join(arguments, " "),
			lastLines(output, swiftTestsShownLines))
		return 1, "", true
	}
	say(fmt.Sprintf("swift-tests ran %s in %s", read.said(), spent))
	return 0, "swift test of " + swiftTestsPackage + ", " + read.said(), true
}
