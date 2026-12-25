package main

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/system-inc/cohere/command/steward/internal/swift_tests_read_paths"
	release "github.com/system-inc/cohere/internal/release/packaging"
)

// The integrate job's Swift tests (#9csbtmc): swift_language's own tests, one package and one test target, about 1,240
// tests in 110 suites, ran in no gate, so a Swift change could land with them red. Swift's sandbox fix (#gcnmps2) made
// them runnable inside Shackler's job sandbox, and the integrate job runs them among its checks, in their own step
// after the Go tests (collectBeside): `swift test` of the merge's swift_language, built offline from the installed set
// nameSwiftResolved named, on a SwiftPM scratch kept between jobs so it builds what changed, and replayed when nothing
// its key reads changed.

// swiftTestsManifest is the file that says the tree has the Swift package whose tests the check runs.
const swiftTestsManifest = swift_tests_read_paths.Package + "/Package.swift"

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

// swiftTestsWithoutGoCache is environment without the runner's Go cache, neither the program that serves it,
// `GOCACHEPROG`, nor its folder, `GOCACHE`. Loom's runner takes a put through that program for the job's own unless a
// Go test's program started the one that made it, which it knows by a name ending `.test`, and no Swift test's ends so:
// a go a Swift test started would put results under the job's name (#fm9c50d). The folder goes with it, since a go
// handed the folder alone would write what every integrate job reads, with nothing recording that it did. A go started
// here falls back to the account's own cache.
func swiftTestsWithoutGoCache(environment []string) []string {
	return release.WithoutVariable(release.WithoutVariable(environment, "GOCACHEPROG"), "GOCACHE")
}

// swiftTestsKey keys the Swift tests for the replay store by what they read, from the tree's `HEAD` in git alone: the
// whole of swift_tests_read_paths.Package, its Package.resolved and so the installed set among it, each of
// swift_tests_read_paths.Files, the policy files they read (swiftTestsReads), the toolchain the job's tests are
// handed, the one the tools on toolchainPath name (testsSwiftPath), so an Xcode update runs them again (#z31hzmy), and
// the xcodegen they find, by its contents (swiftTestsXcodegenFound). A tree with no swift_tests_read_paths.Package
// gives no key, and the check runs, finding nothing to test; a toolchain that doesn't answer or an xcodegen that
// doesn't read gives none either, since a pass couldn't be told from another's.
func swiftTestsKey(toolchainPath string, installed string) func(root string) (string, []string, error) {
	return func(root string) (string, []string, error) {
		return swiftTestsKeyWith(root, func() string { return swiftToolchainOn(toolchainPath) },
			func() (string, error) { return swiftTestsXcodegenFound(installed) })
	}
}

// xcodegenInstalled is the directory the job's Swift tests find their xcodegen installed in.
func (job *integrateJobRun) xcodegenInstalled() string {
	return cmp.Or(job.xcodegen, swiftTestsXcodegen)
}

// swiftTestsXcodegenWhole is the key's input for an xcodegen whose whole install was read (swiftTestsXcodegenFound).
var swiftTestsXcodegenWhole = regexp.MustCompile(`^xcodegen [0-9a-f]{64}$`)

// swiftTestsPassStays is why a pass of the Swift tests keyed by inputs stays on the Mac that made it, empty when it may
// stand on another: only a key holding xcodegen's whole install may travel. One found elsewhere is keyed by its own
// bytes and none of the setting presets beside it, so two Macs with other presets would share a pass.
func swiftTestsPassStays(inputs []string) string {
	if slices.ContainsFunc(inputs, swiftTestsXcodegenWhole.MatchString) {
		return ""
	}
	return "its key doesn't hold xcodegen's whole install, so another Mac's may differ at the same key"
}

// swiftTestsXcodegenFound is what the Swift tests' key holds of the xcodegen they find, by what it is and never by
// where it lies, so two Macs whose xcodegens differ under one path never share a pass, and an install changed in place
// runs the tests again: the digest of the whole install holding installed, its bin directory (folderDigest), since
// xcodegen reads its setting presets from beside it. Where nothing is installed there, it is the bytes of the one the
// job's own path finds, or `none`.
func swiftTestsXcodegenFound(installed string) (string, error) {
	if information, statError := os.Stat(installed); statError == nil && information.IsDir() {
		digest, _, digestError := folderDigest(filepath.Dir(installed))
		return digest, digestError
	}
	found, lookError := exec.LookPath("xcodegen")
	if errors.Is(lookError, exec.ErrNotFound) {
		return "none", nil
	}
	if lookError != nil {
		return "", lookError
	}
	digest, digestError := wholeTreeToolDigest(found)
	return "on the job's path " + digest, digestError
}

// swiftTestsKeyWith is swiftTestsKey with the toolchain asked of toolchainOf and the xcodegen of xcodegenOf, each only
// once the tree holds swift_tests_read_paths.Package.
func swiftTestsKeyWith(
	root string,
	toolchainOf func() string,
	xcodegenOf func() (string, error),
) (string, []string, error) {
	listing, listError := readTreeListing(root, "HEAD")
	if listError != nil {
		return "", nil, listError
	}
	if listing.object(swift_tests_read_paths.Package) == "" {
		return "", nil, nil
	}
	toolchain := toolchainOf()
	if toolchain == "" {
		return "", nil, errors.New("no Swift toolchain answered on the tests' path, so a pass can't be told from " +
			"another toolchain's")
	}
	xcodegen, xcodegenError := xcodegenOf()
	if xcodegenError != nil {
		return "", nil, fmt.Errorf("the xcodegen the Swift tests find doesn't read, so a pass can't be told from "+
			"another xcodegen's: %w", xcodegenError)
	}
	inputs := []string{"toolchain " + toolchain, "xcodegen " + xcodegen}
	// A path the tree doesn't hold is an input as it is, with no object: one that appears later moves the key.
	for _, input := range slices.Concat([]string{swift_tests_read_paths.Package}, swift_tests_read_paths.Files) {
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

// swiftTests runs `swift test` of tree's swift_tests_read_paths.Package on scratch, SwiftPM's (swiftTestsScratch), and
// returns its exit code, what the landing says of it, empty when it checked nothing, and whether it ran. It builds
// offline from the installed set release.SwiftResolvedVariable names (release.SwiftResolvedArguments), in the job's own
// environment without the runner's Go cache (swiftTestsWithoutGoCache) and with installed, the directory xcodegen is
// installed in, first on its path, and passes only when swift test exits 0 and says a test ran, one that didn't skip
// itself: a run of none vouches for nothing. A pass names each test that skipped (swiftTestsRead.said), and a refusal
// the first failing test, printing swift test's last lines. It runs on a goroutine of its own (startBeside), so it says
// its lines on errorStream and its account's through say, never on a stream of the package's, and it is stopped when
// stopping ends, saying so rather than refusing. While swift runs, the processes under it are sampled (runSampled): a
// refusal writes them after swift's own lines, one at the bound first naming each test still running
// (swiftTestsAfterLines), and a pass says how many there were.
func swiftTests(stopping context.Context, tree string, scratch string, installed string,
	errorStream *bufio.Writer, say func(line string)) (int, string, bool) {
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
	environment := swiftTestsWithoutGoCache(os.Environ())
	if information, statError := os.Stat(installed); statError == nil && information.IsDir() {
		environment = append(release.WithoutVariable(environment, "PATH"),
			"PATH="+installed+string(os.PathListSeparator)+os.Getenv("PATH"))
	} else {
		say(fmt.Sprintf("swift-tests no xcodegen at %s, so its path is the job's own and the Xcode tests that "+
			"generate a project fail with exit 127", installed))
	}
	arguments := slices.Concat([]string{"test", "--package-path", swift_tests_read_paths.Package, "--scratch-path",
		scratch}, flags)
	bounded, cancel := context.WithTimeout(stopping, swiftTestsBound)
	defer cancel()
	started := time.Now()
	swift := exec.CommandContext(bounded, "swift", arguments...)
	swift.Dir, swift.Env = tree, environment
	// Interrupted by the pid this started, never a group or a name, so SwiftPM stops the build and the tests it
	// started; one that hasn't exited by the WaitDelay is killed, and a child of swift's still holding its output then
	// is cut off, so the job's end never waits on it.
	// The stop waits for the sampler's last read of the process table and, past the bound, the test runners' stacks,
	// so a hang's stacks are read while it still hangs (#3spjc4q).
	sampler := newProcessSampler(swiftTreeInterval, swiftTreeKept,
		&stackSampling{programs: swiftTestRunners, read: sampleStacks})
	swift.Cancel = sampler.afterStacks(func() error { return swift.Process.Signal(os.Interrupt) })
	swift.WaitDelay = 10 * time.Second
	// Each line is stamped as it arrives, so a run stopped at its bound can say how long each test still running had
	// run (swiftTestsAfterLines); one writer for both streams, so exec writes to it from one goroutine.
	var output bytes.Buffer
	stamped := &stampedOutput{buffer: &output}
	swift.Stdout, swift.Stderr = stamped, stamped
	sampled, runError := sampler.run(bounded, swift)
	spent := integrateJobSeconds(time.Since(started))
	read, failing := readSwiftTests(output.String())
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
	case read.ran() <= 0:
		refusal = "swift test exited 0 after " + spent + " and every test skipped itself, " + read.said() +
			", which vouches for nothing"
	}
	if refusal != "" {
		// Every issue the run recorded, whole, then its last lines: a long suite's issues come minutes before its end.
		issues := ""
		if recorded := swiftTestsIssues(output.String()); len(recorded) > 0 {
			issues = fmt.Sprintf(" The issues it recorded:\n%s\n", strings.Join(recorded, "\n"))
		}
		fmt.Fprintf(errorStream, "steward: %s, so nothing integrates.%s Its last %d lines, of `swift %s`:\n%s\n",
			refusal, issues, swiftTestsShownLines, strings.Join(arguments, " "),
			lastLines(output.Bytes(), swiftTestsShownLines))
		fmt.Fprintln(errorStream, swiftTestsAfterLines(bounded, stamped, sampled))
		return 1, "", true
	}
	say(fmt.Sprintf("swift-tests ran %s in %s", read.said(), spent))
	say(sampled.summary())
	return 0, "swift test of " + swift_tests_read_paths.Package + ", " + read.said(), true
}
