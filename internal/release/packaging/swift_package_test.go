package release

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/executable_testing"
)

// The guards read real Mach-O load commands through lipo and vtool, so they are judged on what those tools
// printed for real Mach-O binaries rather than on text written to look like it. Recorded on 2026-11-25 on
// macOS 27.2.1 with Xcode 27.2 (27B52): a Go 1.27.4 program, `func main() {}`, built with `CGO_ENABLED=0` for
// darwin/arm64 as small-arm64 and darwin/amd64 as small-amd64; the two joined by `lipo -create` as
// small-universal; small-arm64 rewritten by `vtool -set-build-version macos 27.0 27.0 -replace` as too-new; and
// small-arm64 with `vtool -remove-build-version macos` as no-build-version. Each is the tool's output, byte for byte.
const (
	// `lipo -archs small-arm64`.
	lipoArm64 = "arm64\n"

	// `lipo -archs small-amd64`.
	lipoAmd64 = "x86_64\n"

	// `lipo -archs small-universal`.
	lipoUniversal = "x86_64 arm64\n"

	// `vtool -show-build small-arm64`: the minimum Go records.
	vtoolGoBuilt = "small-arm64:\nLoad command 6\n      cmd LC_BUILD_VERSION\n  cmdsize 24\n platform MACOS\n" +
		"    minos 13.0\n      sdk 26.2\n   ntools 0\n"

	// `vtool -show-build too-new`: the minimum rewritten to macOS 27.
	vtoolTooNew = "too-new:\nLoad command 14\n      cmd LC_BUILD_VERSION\n  cmdsize 24\n platform MACOS\n" +
		"    minos 27.0\n      sdk 27.0\n   ntools 0\n"

	// `vtool -show-build no-build-version`, which exits 0 having named no minimum.
	vtoolNoBuildVersion = "no-build-version:\n"
)

// TestArchitectureIsReadFromTheBinary holds both directions: a binary for the package's architecture
// passes, and one for the other Mac, or for both, is refused, naming what it was built for.
func TestArchitectureIsReadFromTheBinary(test *testing.T) {
	test.Parallel()

	if judgeArchitectureError := judgeArchitecture(lipoArm64, "small-arm64", "arm64"); judgeArchitectureError != nil {
		test.Fatalf("an arm64 binary was refused as arm64: %v", judgeArchitectureError)
	}
	if judgeArchitectureError := judgeArchitecture(lipoAmd64, "small-amd64", "x86_64"); judgeArchitectureError != nil {
		test.Fatalf("an x86_64 binary was refused as x86_64: %v", judgeArchitectureError)
	}

	for _, testCase := range []struct {
		lipoOutput   string
		architecture string
		says         string
	}{
		{lipoArm64, "x86_64", `"arm64"`},
		{lipoAmd64, "arm64", `"x86_64"`},
		{lipoUniversal, "arm64", `"x86_64 arm64"`},
	} {
		judgeArchitectureError := judgeArchitecture(testCase.lipoOutput, "the binary", testCase.architecture)
		if judgeArchitectureError == nil {
			test.Errorf("lipo's %q was accepted for an %s package", testCase.lipoOutput, testCase.architecture)
			continue
		}
		if !strings.Contains(judgeArchitectureError.Error(), testCase.says) {
			test.Errorf("the refusal does not say what the binary was built for: %v", judgeArchitectureError)
		}
	}
}

// TestMinimumMacOsIsReadFromTheBinary judges one binary twice: as Go built it, which passes, and with its
// recorded minimum rewritten to macOS 27 by vtool, which is refused. The rewritten copy is the case the guard
// exists for, a binary built against a deployment target newer than the release promises.
func TestMinimumMacOsIsReadFromTheBinary(test *testing.T) {
	test.Parallel()

	if judgeMinimumMacOsError := judgeMinimumMacOs(
		vtoolGoBuilt,
		"small-arm64",
		MinimumSwiftBinaryMacOs,
	); judgeMinimumMacOsError != nil {
		test.Fatalf("a binary Go built for an old macOS was refused: %v", judgeMinimumMacOsError)
	}

	judgeMinimumMacOsError := judgeMinimumMacOs(vtoolTooNew, "too-new", MinimumSwiftBinaryMacOs)
	if judgeMinimumMacOsError == nil {
		test.Fatal("a binary requiring macOS 27 was accepted for a release promising macOS 15")
	}
	if !strings.Contains(judgeMinimumMacOsError.Error(), "requires macOS 27.0") {
		test.Fatalf("the refusal does not name the minimum it found: %v", judgeMinimumMacOsError)
	}

	// A binary with no build version, which vtool shows without complaint: refused rather than passed.
	if judgeMinimumMacOsError := judgeMinimumMacOs(
		vtoolNoBuildVersion,
		"no-build-version",
		MinimumSwiftBinaryMacOs,
	); judgeMinimumMacOsError == nil ||
		!strings.Contains(judgeMinimumMacOsError.Error(), "records no minimum macOS") {
		test.Fatalf("a binary recording no minimum was not refused for it: %v", judgeMinimumMacOsError)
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

// TestTheReleasesSwiftPmCallsAreGivenExactlyTheirArguments holds the arguments buildSwiftBinary gives SwiftPM, all but
// an installed set's (TestAReleasesSwiftPmCallsCarryTheInstalledSetsFlags), since no test builds cohere-swift. The one
// that earns it is `--manifest-cache none`: without it SwiftPM's shared manifest cache answers a build from an earlier
// evaluation of the same commit, so a binary built after a tracked file was edited says its tree was clean, and nothing
// a release runs can tell (check-swift-provenance.sh says so).
func TestTheReleasesSwiftPmCallsAreGivenExactlyTheirArguments(test *testing.T) {
	test.Parallel()

	want := []string{"--package-path", "the package", "--scratch-path", "the scratch", "--manifest-cache", "none"}
	if location := swiftLocation("the package", "the scratch"); !slices.Equal(location, want) {
		test.Errorf("each SwiftPM call reads the package at %q, want %q", location, want)
	}

	want = []string{"build", "-c", "release", "--arch", "arm64", "--product", SwiftBinaryFileName,
		"--disable-automatic-resolution", "-Xswiftc", "-DCOHERE_RELEASE_STAMP"}
	if arguments := swiftBuildArguments("arm64"); !slices.Equal(arguments, want) {
		test.Errorf("swift is asked to build cohere-swift with %q, want %q", arguments, want)
	}
}

// TestTheSwiftTreeStateIsAskedOfTheSwiftPackagesInputs holds the arguments readSwiftTreeState gives git, since no test
// starts git: the module's own status under cohere-swift's three inputs, submodules left out, which is the question
// the answers below were recorded for.
func TestTheSwiftTreeStateIsAskedOfTheSwiftPackagesInputs(test *testing.T) {
	test.Parallel()

	want := []string{"-C", "the module", "--no-optional-locks", "status", "--porcelain=v1", "--untracked-files=normal",
		"--ignore-submodules=all", "--", "swift_language/Package.swift", "swift_language/Package.resolved",
		"swift_language/Sources"}
	if arguments := swiftTreeStateArguments("the module"); !slices.Equal(arguments, want) {
		test.Errorf("git is asked %q, want %q", arguments, want)
	}
}

// git's answers to swiftTreeStateArguments, recorded on 2026-11-29 with git 2.54.0 (Apple Git-157) on macOS 27.2.1 by
// running `git -C <directory>` and the arguments the test above holds. The first three are a steward worktree at
// 419073c6 whose TypeScript is a symbolic link to the main checkout's: as checked out, it printed nothing on either
// stream and exited 0; with a line appended to ProgramVersion.swift and an untracked Uncommitted.swift beside it, the
// two lines of gitModifiedSwiftTree and exit 0. Asked in a directory outside any repository, it printed
// gitNotARepository on standard error and exited 128. In that same worktree `git status --porcelain`, the whole
// tree with submodules counted, printed gitSymbolicLinkRefused on standard error and exited 128, which is how git
// fails a question about that tree.
const (
	gitModifiedSwiftTree = " M swift_language/Sources/CohereSwift/Command/ProgramVersion.swift\n" +
		"?? swift_language/Sources/CohereSwift/Command/Uncommitted.swift\n"

	gitNotARepository = "fatal: not a git repository (or any of the parent directories): .git\n"

	gitSymbolicLinkRefused = "error: expected submodule path 'TypeScript' not to be a symbolic link\n"
)

// TestGitsSwiftTreeStateAnswersAreJudged holds the mapping from git's answer to the state a release states: nothing
// printed is clean, a change printed is modified, and a git that failed, or never ran, is a refusal carrying git's
// words, never clean. The exit 128 is this test binary's own (exitedWith), the *exec.ExitError a real git gives.
func TestGitsSwiftTreeStateAnswersAreJudged(test *testing.T) {
	test.Parallel()

	if modified, judgeError := judgeSwiftTreeState(nil, nil, nil); judgeError != nil || modified {
		test.Errorf("a worktree git called clean was judged modified %v (%v), want clean", modified, judgeError)
	}
	if modified, judgeError := judgeSwiftTreeState(
		nil,
		[]byte(gitModifiedSwiftTree),
		nil,
	); judgeError != nil || !modified {
		test.Errorf("a worktree git called modified was judged modified %v (%v), want modified", modified, judgeError)
	}

	exited := exitedWith(test, 128)
	for _, testCase := range []struct {
		outputError    error
		standardError  string
		gitPrintedThis string
	}{
		{exited, gitSymbolicLinkRefused, "expected submodule path 'TypeScript' not to be a symbolic link"},
		{exited, gitNotARepository, "not a git repository"},
		{errors.New("exec: \"git\": executable file not found in $PATH"), "", "executable file not found"},
	} {
		modified, judgeError := judgeSwiftTreeState(testCase.outputError, nil, []byte(testCase.standardError))
		if judgeError == nil {
			test.Errorf("git's %v (%q) was judged modified %v with no error, so a git that told nothing could "+
				"stamp the tree", testCase.outputError, testCase.standardError, modified)
			continue
		}
		if !errors.Is(judgeError, testCase.outputError) ||
			!strings.Contains(judgeError.Error(), testCase.gitPrintedThis) {
			test.Errorf("the refusal drops git's exit or its words %q: %v", testCase.gitPrintedThis, judgeError)
		}
	}
}

// TestEverySwiftPmCallOfAReleaseStatesTheTreeState holds the environment of each SwiftPM call buildSwiftBinary makes:
// what it inherited, with the tree's state stated once as staging read it, and a statement it inherited taken out.
// Without the statement the manifest reads git itself, and a git that fails reads as clean there.
func TestEverySwiftPmCallOfAReleaseStatesTheTreeState(test *testing.T) {
	test.Parallel()

	for _, modified := range []bool{true, false} {
		inherited := []string{"PATH=/the/path", SwiftSourceTreeModifiedVariable + "=" + strconv.FormatBool(!modified)}
		command := swiftCommand(inherited, modified, "build", "--product", SwiftBinaryFileName)

		want := []string{"PATH=/the/path", SwiftSourceTreeModifiedVariable + "=" + strconv.FormatBool(modified)}
		if !slices.Equal(command.Env, want) {
			test.Errorf("a tree read as modified %v was stated to swift as %q, want %q", modified, command.Env, want)
		}
		if wantArguments := []string{"swift", "build", "--product", SwiftBinaryFileName}; !slices.Equal(
			command.Args,
			wantArguments,
		) {
			test.Errorf("swift is run as %q, want %q", command.Args, wantArguments)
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
	return writeContractPair(test, test.TempDir(), cohereVersion, binaryScript)
}

// writeContractPair writes contractPair's stand-ins into directory, as cohere and cohere-swift, which is how a
// staged Mac package's bin/ names them.
func writeContractPair(
	test *testing.T,
	directory string,
	cohereVersion string,
	binaryScript string,
) (coherePath string, swiftBinaryPath string) {
	test.Helper()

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

// stampedVersion is the version the stand-in binaries below say they are, and the one the release is told it
// stamped.
const stampedVersion = "0.2.0"

// speaksContract is a binary stamped with stampedVersion and stampedCommit that answers
// `--contract <its> --version` with its provenance record and refuses any other contract the way the real one
// does: a sentence on stderr and exit 2.
func speaksContract(contract string) string {
	return `if [ "$1" != --contract ] || [ "$3" != --version ]; then exit 9; fi
if [ "$2" != ` + contract + ` ]; then ` +
		`echo "cohere-swift speaks contract ` + contract + `, and the driver asked for $2" >&2; exit 2; fi
echo '{"kind":"provenance","contract":` + contract +
		`,"program":"cohere-swift","version":"` + stampedVersion +
		`","commit":"` + stampedCommit + `"}'`
}

// TestSwiftContractAcceptsAMatchingPair is the positive half. Without it, a check that refused every pair
// would pass the controls below.
func TestSwiftContractAcceptsAMatchingPair(test *testing.T) {
	test.Parallel()

	coherePath, swiftBinaryPath := contractPair(test, "cohere 1.0.0\n  swift contract: 3", speaksContract("3"))
	if requireSwiftContractError := requireSwiftContract(
		coherePath,
		swiftBinaryPath,
		stampedVersion,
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
		{"cohere-swift's commit was not stamped", "cohere 1.0.0\n  swift contract: 3",
			`echo '{"kind":"provenance","contract":3,"version":"` + stampedVersion + `","commit":"dev"}'`,
			`built from "dev"`},
		{"cohere-swift's version was not stamped", "cohere 1.0.0\n  swift contract: 3",
			`echo '{"kind":"provenance","contract":3,"version":"dev","commit":"` + stampedCommit + `"}'`,
			`is version "dev"`},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()

			coherePath, swiftBinaryPath := contractPair(test, testCase.cohereVersion, testCase.binaryScript)
			requireSwiftContractError := requireSwiftContract(
				coherePath,
				swiftBinaryPath,
				stampedVersion,
				stampedCommit,
			)
			if requireSwiftContractError == nil {
				test.Fatal("a mismatched pair was staged")
			}
			if !strings.Contains(requireSwiftContractError.Error(), testCase.says) {
				test.Fatalf("refused, but without saying %q: %v", testCase.says, requireSwiftContractError)
			}
		})
	}
}

// TestSwiftReleaseStampHoldsTheVersionAndTheCommit holds the file ProgramVersion.swift reads under
// COHERE_RELEASE_STAMP: both names, each with the value the release gave it, inside the define. Without the
// version in it, a release built a cohere-swift that named a version nobody released (#7d9tnyh).
func TestSwiftReleaseStampHoldsTheVersionAndTheCommit(test *testing.T) {
	test.Parallel()

	stamp := filepath.Join(test.TempDir(), SwiftReleaseStampFileName)
	if writeSwiftReleaseStampError := writeSwiftReleaseStamp(
		stamp,
		stampedVersion,
		stampedCommit,
	); writeSwiftReleaseStampError != nil {
		test.Fatal(writeSwiftReleaseStampError)
	}
	written, readError := os.ReadFile(stamp)
	if readError != nil {
		test.Fatal(readError)
	}
	expected := "#if COHERE_RELEASE_STAMP\n    enum ReleaseStamp {\n" +
		"        static let version = \"" + stampedVersion + "\"\n" +
		"        static let commit = \"" + stampedCommit + "\"\n" +
		"    }\n#endif\n"
	if string(written) != expected {
		test.Fatalf("the release stamp reads\n%s\nand should read\n%s", written, expected)
	}
}

// recordedSwiftProvenance is what a staged cohere-swift answered to `--contract 4 --version`, recorded by
// staging darwin-arm64 at 0.2.0 from 6ee1f083 with this stamp's change in the tree, as
// `cohere-release -version 0.2.0 -only darwin/arm64`, and running the staged bin/cohere-swift on 2026-11-29, Swift
// 6.4.2 on an Apple silicon Mac.
const recordedSwiftProvenance = `{"commit":"6ee1f083a173465746c839296a116e9784f460f0","contract":4,` +
	`"kind":"provenance","program":"cohere-swift","sourceTreeModified":false,"swiftFormat":"604.0.0",` +
	`"swiftSyntax":"604.0.0","toolchain":"swiftlang-6.4.2.1.9","version":"0.2.0"}` + "\n"

// TestSwiftProvenanceNamesTheVersionReleased judges a real cohere-swift's record: staged as the version it names,
// it passes, and staged as any other, as 0.2.1 or as the 0.1.0 every build said before the version was stamped,
// it is refused, naming both versions.
func TestSwiftProvenanceNamesTheVersionReleased(test *testing.T) {
	test.Parallel()

	const recordedCommit = "6ee1f083a173465746c839296a116e9784f460f0"
	if judgeSwiftProvenanceError := judgeSwiftProvenance(
		SwiftBinaryFileName,
		[]byte(recordedSwiftProvenance),
		4,
		"0.2.0",
		recordedCommit,
	); judgeSwiftProvenanceError != nil {
		test.Fatalf("a cohere-swift naming the version released was refused: %v", judgeSwiftProvenanceError)
	}

	for _, released := range []string{"0.2.1", "0.1.0"} {
		judgeSwiftProvenanceError := judgeSwiftProvenance(
			SwiftBinaryFileName,
			[]byte(recordedSwiftProvenance),
			4,
			released,
			recordedCommit,
		)
		if judgeSwiftProvenanceError == nil {
			test.Fatalf("a cohere-swift that says 0.2.0 was staged in release %s", released)
		}
		if !strings.Contains(judgeSwiftProvenanceError.Error(), `is version "0.2.0"`) ||
			!strings.Contains(judgeSwiftProvenanceError.Error(), "release is version "+released) {
			test.Fatalf("refused in release %s without naming both versions: %v", released, judgeSwiftProvenanceError)
		}
	}
}
