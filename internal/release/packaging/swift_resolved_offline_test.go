//go:build darwin

package release

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// swiftResolvedOfflineGate opts into TestATrimmedSwiftScratchBuildsCohereSwiftOffline, which builds cohere-swift for
// minutes from a real installed set, so it runs only where a Mac holds one and asks for it.
const swiftResolvedOfflineGate = "COHERE_SWIFT_RESOLVED_OFFLINE_PROOF"

// A scratch trimmed as Loom's runner trimmed swift-build's (J-mzqnb9e), one package gone from its `checkouts` and a
// build's `out` and `manifest.pif` left half there, is emptied whole and copied from the real installed set, and
// cohere-swift then builds from it in release with SwiftResolvedArguments' flags and fetches nothing. The scratch is a
// copy of the set's, in a folder of the test's own; the set itself is only read.
//
// Opt-in, since it needs a Mac holding the set and takes a cold release build: set swiftResolvedOfflineGate to 1 and
// SwiftResolvedVariable to the set under /opt/loom-tools/swiftpm-cohere named by the sha256 of
// swift_language/Package.resolved, with swift on `PATH`, and give go test a timeout of half an hour.
//
// Not parallel: it reads the set SwiftResolvedVariable names, which the job sets for the whole process.
func TestATrimmedSwiftScratchBuildsCohereSwiftOffline(test *testing.T) {
	if os.Getenv(swiftResolvedOfflineGate) != "1" {
		test.Skip("set " + swiftResolvedOfflineGate + "=1 and " + SwiftResolvedVariable + " to the installed set " +
			"under /opt/loom-tools/swiftpm-cohere named by the sha256 of swift_language/Package.resolved, on a Mac " +
			"with swift, to build cohere-swift offline from a trimmed scratch (a cold release build, minutes)")
	}
	set := os.Getenv(SwiftResolvedVariable)
	if set == "" {
		test.Fatalf("%s=1 names no set in %s", swiftResolvedOfflineGate, SwiftResolvedVariable)
	}
	installed := filepath.Join(set, "scratch")
	scratch := filepath.Join(test.TempDir(), "swift-build")
	if makeError := os.MkdirAll(scratch, 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	for _, command := range [][]string{{"cp", "-R", installed + "/.", scratch}, {"chmod", "-R", "u+w", scratch}} {
		if output, runError := exec.Command(command[0], command[1:]...).CombinedOutput(); runError != nil {
			test.Fatalf("%s: %v: %s", strings.Join(command, " "), runError, output)
		}
	}
	packages, readError := os.ReadDir(filepath.Join(installed, "checkouts"))
	if readError != nil {
		test.Fatal(readError)
	}
	var names []string
	for _, entry := range packages {
		if !strings.HasPrefix(entry.Name(), ".") {
			names = append(names, entry.Name())
		}
	}
	if len(names) == 0 {
		test.Fatalf("the installed set's %s holds no package", filepath.Join(installed, "checkouts"))
	}
	gone := names[0]
	if slices.Contains(names, "swift-format") {
		gone = "swift-format"
	}
	if removeError := os.RemoveAll(filepath.Join(scratch, "checkouts", gone)); removeError != nil {
		test.Fatal(removeError)
	}
	writeFile(test, filepath.Join(scratch, "out", "junk"), "a trimmed build's\n")
	writeFile(test, filepath.Join(scratch, "manifest.pif"), "a trimmed build's\n")
	test.Logf("the scratch %s is the set's with %s gone and a junk out and manifest.pif", scratch, gone)

	flags, argumentsError := SwiftResolvedArguments(scratch)
	if argumentsError != nil {
		test.Fatal(argumentsError)
	}
	for _, name := range []string{"out", "manifest.pif"} {
		if _, statError := os.Stat(filepath.Join(scratch, name)); statError == nil {
			test.Errorf("the trimmed scratch's %s stayed after the set was copied again", name)
		}
	}
	if _, statError := os.Stat(filepath.Join(scratch, "checkouts", gone)); statError != nil {
		test.Fatalf("the gone %s wasn't copied back: %v", gone, statError)
	}

	module := cohereModule(test)
	arguments := append([]string{"build", "-c", "release", "--manifest-cache", "none", "--product", "cohere-swift",
		"--package-path", filepath.Join(module, "swift_language"), "--scratch-path", scratch}, flags...)
	test.Logf("swift %s", strings.Join(arguments, " "))
	output, buildError := exec.Command("swift", arguments...).CombinedOutput()
	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	for _, line := range lines {
		if strings.Contains(line, "Fetching") || strings.Contains(line, "Cloning") ||
			strings.Contains(line, "Updating") {
			test.Logf("SwiftPM said: %s", line)
		}
	}
	test.Logf("the build's last lines:\n%s", strings.Join(lines[max(0, len(lines)-15):], "\n"))
	if buildError != nil {
		test.Fatalf("swift build from the trimmed scratch failed: %v", buildError)
	}
	if strings.Contains(string(output), "Fetching") {
		test.Fatal("swift build from the trimmed scratch fetched a package, so the scratch didn't hold the set")
	}
}
