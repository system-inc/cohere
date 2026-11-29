package release

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/system-inc/cohere/internal/testing/build_inputs"
	"github.com/system-inc/cohere/internal/testing/executable_testing"
)

// smallMacBinaryTemplate is the one small macOS binary the package builds, the first time a test asks for
// one. Both tests that read it read it unchanged (vtool writes its rewrite to a path of its own), so one
// `go build` serves them. TestMain removes it.
var smallMacBinaryTemplate struct {
	once       sync.Once
	root       string
	binary     string
	buildError error
}

// smallMacBinary is a tiny Go program built for arm64 macOS, built once and shared. The guards below read
// real Mach-O load commands, so they are tested against a real Mach-O rather than a byte pattern written to
// look like one.
func smallMacBinary(test *testing.T) string {
	test.Helper()

	if runtime.GOOS != "darwin" {
		test.Skip("NOT MEASURED: lipo and vtool are macOS tools, and cohere-swift is only packaged on macOS")
	}

	smallMacBinaryTemplate.once.Do(func() {
		// Said first and cleared when the build is done, so a build the first test's Fatal stopped reads as
		// failed to every test after it, rather than as a binary at an empty path.
		smallMacBinaryTemplate.buildError = errors.New("the test that built it stopped before the build finished")

		directory, temporaryDirectoryError := os.MkdirTemp("", "cohere-small-mac-binary-")
		if temporaryDirectoryError != nil {
			smallMacBinaryTemplate.buildError = temporaryDirectoryError
			return
		}
		smallMacBinaryTemplate.root = directory
		writeFile(test, filepath.Join(directory, "go.mod"), "module small\n\ngo 1.21\n")
		writeFile(test, filepath.Join(directory, "main.go"), "package main\n\nfunc main() {}\n")

		binary := filepath.Join(directory, "small")
		command := exec.Command("go", "build", "-o", binary, ".")
		command.Dir = build_inputs.OutsideModule(test, directory)
		command.Env = append(command.Environ(), "GOOS=darwin", "GOARCH=arm64", "CGO_ENABLED=0")
		if output, outputError := command.CombinedOutput(); outputError != nil {
			smallMacBinaryTemplate.buildError = fmt.Errorf("building the sample binary: %w\n%s", outputError, output)
			return
		}
		smallMacBinaryTemplate.binary, smallMacBinaryTemplate.buildError = binary, nil
	})
	if smallMacBinaryTemplate.buildError != nil {
		test.Fatal(smallMacBinaryTemplate.buildError)
	}
	return smallMacBinaryTemplate.binary
}

// TestArchitectureIsReadFromTheBinary holds both directions: a binary for the package's architecture
// passes, and one for the other Mac is refused, naming what it was built for.
func TestArchitectureIsReadFromTheBinary(test *testing.T) {
	test.Parallel()

	arm := smallMacBinary(test)
	if requireArchitectureError := requireArchitecture(arm, "arm64"); requireArchitectureError != nil {
		test.Fatalf("an arm64 binary was refused as arm64: %v", requireArchitectureError)
	}

	requireArchitectureError := requireArchitecture(arm, "x86_64")
	if requireArchitectureError == nil {
		test.Fatal("an arm64 binary was accepted for an x86_64 package")
	}
	if !strings.Contains(requireArchitectureError.Error(), "arm64") {
		test.Fatalf("the refusal does not say what the binary was built for: %v", requireArchitectureError)
	}
}

// TestMinimumMacOsIsReadFromTheBinary uses one binary twice: as Go built it, which passes, and with its
// recorded minimum rewritten to macOS 27 by vtool, which is refused. The rewritten copy is the case the
// guard exists for, a binary built against a deployment target newer than the release promises.
func TestMinimumMacOsIsReadFromTheBinary(test *testing.T) {
	test.Parallel()

	binary := smallMacBinary(test)
	if requireMinimumMacOsError := requireMinimumMacOs(
		binary,
		MinimumSwiftBinaryMacOs,
	); requireMinimumMacOsError != nil {
		test.Fatalf("a binary Go built for an old macOS was refused: %v", requireMinimumMacOsError)
	}

	tooNew := filepath.Join(test.TempDir(), "too-new")
	rewrite := exec.Command(
		"vtool",
		"-set-build-version",
		"macos",
		"27.0",
		"27.0",
		"-replace",
		"-output",
		tooNew,
		binary,
	)
	if output, outputError := rewrite.CombinedOutput(); outputError != nil {
		test.Fatalf("rewriting the minimum macOS: %v\n%s", outputError, output)
	}

	requireMinimumMacOsError := requireMinimumMacOs(tooNew, MinimumSwiftBinaryMacOs)
	if requireMinimumMacOsError == nil {
		test.Fatal("a binary requiring macOS 27 was accepted for a release promising macOS 15")
	}
	if !strings.Contains(requireMinimumMacOsError.Error(), "requires macOS 27.0") {
		test.Fatalf("the refusal does not name the minimum it found: %v", requireMinimumMacOsError)
	}
}

// TestMacOsVersionsCompareByNumber holds the comparison the guard rests on, including the case a string
// comparison gets wrong: 9 sorts after 15 as text and before it as a version.
func TestMacOsVersionsCompareByNumber(test *testing.T) {
	test.Parallel()

	cases := []struct {
		version string
		than    string
		newer   bool
	}{
		{"27.0", "15.0", true},
		{"15.0", "15.0", false},
		{"15", "15.0", false},
		{"15.1", "15.0", true},
		{"14.9", "15.0", false},
		{"9.0", "15.0", false},
		{"15.0.1", "15.0", false},
	}
	for _, testCase := range cases {
		newer, macOsVersionIsNewerError := macOsVersionIsNewer(testCase.version, testCase.than)
		if macOsVersionIsNewerError != nil {
			test.Fatalf("comparing %s with %s: %v", testCase.version, testCase.than, macOsVersionIsNewerError)
		}
		if newer != testCase.newer {
			test.Errorf("%s newer than %s: got %v, want %v", testCase.version, testCase.than, newer, testCase.newer)
		}
	}

	if _, macOsVersionIsNewerError := macOsVersionIsNewer("fifteen", "15.0"); macOsVersionIsNewerError == nil {
		test.Error("a version that is not a number was compared")
	}
}

// TestSwiftArchitectureNamesEveryMacTarget ties the Go-to-Swift architecture names to Targets, so a Mac
// target added later without a Swift name fails here rather than in a release.
func TestSwiftArchitectureNamesEveryMacTarget(test *testing.T) {
	test.Parallel()

	for _, target := range Targets {
		if !ShipsSwiftBinary(target.GoOperatingSystem) {
			continue
		}
		if _, swiftArchitectureError := swiftArchitecture(target.GoArchitecture); swiftArchitectureError != nil {
			test.Errorf("%s ships cohere-swift and has no Swift architecture: %v", target, swiftArchitectureError)
		}
	}
}

// contractPair writes a stand-in cohere whose `--version` prints cohereVersion, and a stand-in binary that
// runs binaryScript with its arguments in "$@". Shell scripts rather than real builds, because what is
// under test is how the release reads the two answers, and a real binary takes fifteen minutes to build.
func contractPair(
	test *testing.T,
	cohereVersion string,
	binaryScript string,
) (coherePath string, swiftBinaryPath string) {
	test.Helper()

	directory := test.TempDir()
	coherePath = filepath.Join(directory, "cohere")
	swiftBinaryPath = filepath.Join(directory, SwiftBinaryFileName)
	writeExecutable(test, coherePath, 0o755)
	if writeError := executable_testing.WriteFile(
		coherePath,
		[]byte("#!/bin/sh\n[ \"$1\" = --version ] || exit 9\nprintf '%s\\n' '"+
			strings.ReplaceAll(cohereVersion, "\n", "' '")+
			"'\n"),
		0o755,
	); writeError != nil {
		test.Fatal(writeError)
	}
	writeExecutable(test, swiftBinaryPath, 0o755)
	if writeError := executable_testing.WriteFile(
		swiftBinaryPath,
		[]byte("#!/bin/sh\n"+binaryScript+"\n"),
		0o755,
	); writeError != nil {
		test.Fatal(writeError)
	}
	return coherePath, swiftBinaryPath
}

// stampedCommit is the commit the stand-in binaries below say they were built from, and the one the
// release is told it stamped.
const stampedCommit = "0123456789abcdef0123456789abcdef01234567"

// speaksContract is a binary stamped with stampedCommit that answers `--contract <its> --version` with its
// provenance record and refuses any other contract the way the real one does: a sentence on stderr and
// exit 2.
func speaksContract(contract string) string {
	return `if [ "$1" != --contract ] || [ "$3" != --version ]; then exit 9; fi
if [ "$2" != ` + contract + ` ]; then ` +
		`echo "cohere-swift speaks contract ` + contract + `, and the front door asked for $2" >&2; exit 2; fi
echo '{"kind":"provenance","contract":` + contract +
		`,"program":"cohere-swift","version":"0.1.0","commit":"` + stampedCommit + `"}'`
}

// TestSwiftContractAcceptsAMatchingPair is the positive half. Without it, a check that refused every pair
// would pass the controls below.
func TestSwiftContractAcceptsAMatchingPair(test *testing.T) {
	test.Parallel()

	coherePath, swiftBinaryPath := contractPair(test, "cohere 1.0.0\n  swift contract: 3", speaksContract("3"))
	if requireSwiftContractError := requireSwiftContract(
		coherePath,
		swiftBinaryPath,
		stampedCommit,
	); requireSwiftContractError != nil {
		test.Fatalf("a pair speaking the same contract was refused: %v", requireSwiftContractError)
	}
}

// TestSwiftContractRefusesAMismatchedPair holds each way a pair can disagree, and that each refusal says
// which.
func TestSwiftContractRefusesAMismatchedPair(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name          string
		cohereVersion string
		binaryScript  string
		says          string
	}{
		{
			"cohere-swift refuses the flag",
			"cohere 1.0.0\n  swift contract: 4",
			speaksContract("3"),
			"refused contract 4",
		},
		{"cohere-swift accepts the flag and its record names another contract", "cohere 1.0.0\n  swift contract: 3",
			`echo '{"kind":"provenance","contract":2}'`, "speaks contract 2"},
		{"cohere-swift answers with something that is not provenance", "cohere 1.0.0\n  swift contract: 3",
			`echo '{"kind":"summary","contract":3}'`, "not a provenance record"},
		{"cohere-swift's record names no contract", "cohere 1.0.0\n  swift contract: 3",
			`echo '{"kind":"provenance"}'`, "not a provenance record"},
		{"cohere names no contract", "cohere 1.0.0", speaksContract("3"), "names no Swift contract"},
		{"cohere-swift was not stamped", "cohere 1.0.0\n  swift contract: 3",
			`echo '{"kind":"provenance","contract":3,"commit":"dev"}'`, `built from "dev"`},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()

			coherePath, swiftBinaryPath := contractPair(test, testCase.cohereVersion, testCase.binaryScript)
			requireSwiftContractError := requireSwiftContract(coherePath, swiftBinaryPath, stampedCommit)
			if requireSwiftContractError == nil {
				test.Fatal("a mismatched pair was staged")
			}
			if !strings.Contains(requireSwiftContractError.Error(), testCase.says) {
				test.Fatalf("refused, but without saying %q: %v", testCase.says, requireSwiftContractError)
			}
		})
	}
}
