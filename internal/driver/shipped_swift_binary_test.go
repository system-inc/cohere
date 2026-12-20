//go:build unix

// The stand-in children here are /bin/sh scripts, so the file builds on Unix, where the child ships.

package driver

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/release/dispatch"
	"github.com/system-inc/cohere/internal/release/packaging"
	"github.com/system-inc/cohere/internal/release/provenance"
	"github.com/system-inc/cohere/internal/testing/build_inputs"
)

// stampedCohere returns this command's binary stamped with version, built on the first call for it.
func stampedCohere(test *testing.T, version string) string {
	test.Helper()
	stampedBinaries.Lock()
	stamped := stampedBinaries.byVersion[version]
	if stamped == nil {
		stamped = &stampedBinary{}
		stampedBinaries.byVersion[version] = stamped
	}
	stampedBinaries.Unlock()
	build_inputs.Record(test, ".", childCoherePackage)
	stamped.once.Do(func() {
		stamped.directory, stamped.buildError = os.MkdirTemp("", "cohere-test-stamped-binary-")
		if stamped.buildError != nil {
			return
		}
		stamped.path = filepath.Join(stamped.directory, "cohere")
		// Unstamped by git, as buildCohere's is.
		build := exec.Command("go", "build", "-buildvcs=false", "-o", stamped.path,
			"-ldflags=-X "+provenance.StampPackage+".version="+version, childCoherePackage)
		stamped.output, stamped.buildError = build.CombinedOutput()
	})
	if stamped.buildError != nil {
		test.Fatalf("cannot build cohere stamped %s: %v\n%s", version, stamped.buildError, stamped.output)
	}
	return stamped.path
}

// runInstalled runs an installed cohere from directory with no child named by the override, so the
// run resolves the child the way an installed one does. The override is cleared in the child's
// environment alone, not this process's, so the tests that call it run in parallel (#nxgt2ca).
func runInstalled(test *testing.T, binary string, directory string, arguments ...string) (string, int) {
	test.Helper()
	return runCohereWithEnvironment(
		test,
		binary,
		directory,
		[]string{dispatch.SwiftBinaryOverrideVariable + "="},
		arguments...,
	)
}

// Where the child does not ship, a Swift package is refused by name before anything is looked for or
// built, whichever kind of cohere is running. The child named by the override still runs: it is the
// child developer's, and naming one is saying what to run.
// Not parallel: it sets the package-level swiftBinaryPlatform
func TestSwiftIsRefusedByNameWhereCohereSwiftDoesNotShip(test *testing.T) {
	// Outside any cohere module, so a resolver that skipped the refusal fails at once on the checkout it
	// cannot find, rather than starting a Swift build from the module this test runs in.
	outside := test.TempDir()
	invocation := testInvocationIn(outside, dispatch.SwiftBinaryOverrideVariable+"=")
	original := swiftBinaryPlatform
	test.Cleanup(func() { swiftBinaryPlatform = original })
	location := projectLocation{Root: "/work/Toy"}
	for _, platform := range []release.Target{
		{GoOperatingSystem: "linux", GoArchitecture: "amd64"},
		{GoOperatingSystem: "linux", GoArchitecture: "arm64"},
		{GoOperatingSystem: "windows", GoArchitecture: "amd64"},
		{GoOperatingSystem: "windows", GoArchitecture: "arm64"},
	} {
		swiftBinaryPlatform = platform
		for _, provenance := range []provenance.Provenance{{Version: "1.0.0"}, {Version: "dev"}} {
			_, _, resolveSwiftBinaryError := resolveSwiftBinary(invocation, location, provenance)
			want := "Swift is not available on this platform (" + platform.String() +
				"): cohere-swift ships only for macOS, so no Swift in /work/Toy was checked"
			if resolveSwiftBinaryError == nil || resolveSwiftBinaryError.Error() != want {
				test.Errorf(
					"%s, cohere %s: got %v\nwant %s",
					platform,
					provenance.Version,
					resolveSwiftBinaryError,
					want,
				)
			}
		}
	}

	// The control: on macOS the same released cohere gets past the platform, to its sibling.
	swiftBinaryPlatform = release.Target{GoOperatingSystem: "darwin", GoArchitecture: "arm64"}
	if _, _, resolveSwiftBinaryError := resolveSwiftBinary(
		invocation,
		location,
		provenance.Provenance{Version: "1.0.0"},
	); resolveSwiftBinaryError == nil ||
		!strings.Contains(resolveSwiftBinaryError.Error(), "install has no cohere-swift") {
		test.Errorf("on macOS a released cohere was not sent to its sibling: %v", resolveSwiftBinaryError)
	}

	swiftBinary := fakeSwiftBinary(test, "")
	named := testInvocationIn(outside, dispatch.SwiftBinaryOverrideVariable+"="+swiftBinary)
	swiftBinaryPlatform = release.Target{GoOperatingSystem: "linux", GoArchitecture: "amd64"}
	if binaryPath, _, resolveSwiftBinaryError := resolveSwiftBinary(
		named,
		location,
		provenance.Provenance{Version: "1.0.0"},
	); resolveSwiftBinaryError != nil || binaryPath != swiftBinary {
		test.Errorf("the override was refused on linux: %q, %v", binaryPath, resolveSwiftBinaryError)
	}
}
