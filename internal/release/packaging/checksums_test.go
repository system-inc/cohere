package release

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/executable_testing"
)

// Every check here is shown failing on a tampered binary as well as passing on an intact one, because a
// verification that has never once refused anything has not been shown to look at the bytes. The tamper
// is one flipped byte, the smallest change there is. The launcher's own check of these sums runs Node, so
// it is proven in release.yml ("Prove the launcher runs an intact install and refuses every tamper"),
// against the packages a release stages, rather than here.

// placeholderChecksums stands in for a release's sums where a test builds the dispatcher for some other
// reason, since a dispatcher with none is refused.
var placeholderChecksums = []byte(strings.Repeat("0", 64) + "  cohere-linux-x64/bin/cohere\n")

// fixtureScript is the stand-in platform binary, which the checksums only read.
const fixtureScript = "#!/bin/sh\necho \"fixture ran: $*\"\n"

func TestChecksumsAreLinesShasumChecksAndFailOnAFlippedByte(test *testing.T) {
	test.Parallel()

	// The line both readers of SHA256SUMS take. `shasum -a 256 -c`, which the README tells a reader to run,
	// reads a line as /^[ \t]*(\\?)([\da-fA-F]+)[ \t]([ *^U])(.+)/ (macOS's /usr/bin/shasum, a Perl script,
	// sub verify): a digest of either case, one blank, a mode marker, and the path. The marker is a space
	// for text, `*` for binary, `U` for universal newlines and `^` for bits; the writer uses the text marker,
	// the second of its two spaces, which on Unix hashes a file byte for byte, as the binary marker would.
	// The launcher reads the narrower /^([0-9a-f]{64}) {2}(.+)$/, so this holds the writer to that: 64
	// lowercase hex digits, two for each of SHA-256's 32 bytes, two spaces, the path.
	shasumLine := regexp.MustCompile(`^([0-9a-f]{64})  (.+)$`)

	output := test.TempDir()
	stageFixturePlatform(test, output, Target{GoOperatingSystem: "darwin", GoArchitecture: "arm64"})
	stageFixturePlatform(test, output, Target{GoOperatingSystem: "linux", GoArchitecture: "amd64"})

	checksums, checksumsError := Checksums(output, []string{"cohere-linux-x64", "cohere-darwin-arm64"})
	if checksumsError != nil {
		test.Fatal(checksumsError)
	}

	lines := strings.Split(strings.TrimSuffix(string(checksums), "\n"), "\n")
	wanted := []string{
		"cohere-darwin-arm64/bin/cohere",
		"cohere-darwin-arm64/bin/cohere-swift",
		"cohere-linux-x64/bin/cohere",
		"cohere-linux-x64/bin/cohere-swift",
	}
	if len(lines) != len(wanted) {
		test.Fatalf("SHA256SUMS has %d lines, wanted one per file in each bin/:\n%s", len(lines), checksums)
	}
	for index, line := range lines {
		match := shasumLine.FindStringSubmatch(line)
		if match == nil {
			test.Fatalf("line %d is %q, which is not a lowercase SHA-256, two spaces and a path", index, line)
		}
		if match[2] != wanted[index] {
			test.Errorf("line %d names %s, wanted the file %s, sorted by path", index, match[2], wanted[index])
		}
	}

	// mismatched checks every line the way `shasum -c` does, against the file's sha256 now, and names the
	// files whose bytes no longer match.
	mismatched := func() []string {
		var paths []string
		for _, line := range lines {
			match := shasumLine.FindStringSubmatch(line)
			contents, readError := os.ReadFile(filepath.Join(output, filepath.FromSlash(match[2])))
			if readError != nil {
				test.Fatal(readError)
			}
			if sha256Hex(contents) != match[1] {
				paths = append(paths, match[2])
			}
		}
		return paths
	}
	if paths := mismatched(); len(paths) != 0 {
		test.Fatalf("the sums do not match the files they were taken from: %v", paths)
	}

	flipByte(test, filepath.Join(output, "cohere-linux-x64", "bin", "cohere"))
	if paths := mismatched(); !slices.Equal(paths, []string{"cohere-linux-x64/bin/cohere"}) {
		test.Fatalf("after one byte of cohere-linux-x64/bin/cohere flipped, the files that fail are %v", paths)
	}
}

func TestChecksumsRefuseAPackageWithNothingToCheck(test *testing.T) {
	test.Parallel()

	output := test.TempDir()
	if createDirectoryError := os.MkdirAll(
		filepath.Join(output, "cohere-linux-x64", "bin"),
		0o755,
	); createDirectoryError != nil {
		test.Fatal(createDirectoryError)
	}
	if checksums, checksumsError := Checksums(output, []string{"cohere-linux-x64"}); checksumsError == nil {
		test.Fatalf("an empty bin/ produced sums %q, so a release with no binary would look checked", checksums)
	}

	if checksums, checksumsError := Checksums(output, []string{"cohere-darwin-arm64"}); checksumsError == nil {
		test.Fatalf("a package that was never staged produced sums %q", checksums)
	}
}

func TestChecksumsRefuseALinkInBin(test *testing.T) {
	test.Parallel()

	if runtime.GOOS == "windows" {
		test.Skip("creating a symbolic link needs a privilege Windows does not grant by default")
	}
	output := test.TempDir()
	stageFixturePlatform(test, output, Target{GoOperatingSystem: "linux", GoArchitecture: "amd64"})
	if symlinkError := os.Symlink(
		"/bin/sh",
		filepath.Join(output, "cohere-linux-x64", "bin", "shell"),
	); symlinkError != nil {
		test.Fatal(symlinkError)
	}
	if checksums, checksumsError := Checksums(output, []string{"cohere-linux-x64"}); checksumsError == nil {
		test.Fatalf("a link in bin/ was hashed as though it were the package's own file:\n%s", checksums)
	}
}

func TestDispatcherPublishesItsChecksums(test *testing.T) {
	test.Parallel()

	// Staged and left out of `files` is the failure this catches: npm publish would drop SHA256SUMS, and
	// every install would then refuse to run, from a package that looked complete in dist/.
	manifest := decodeManifest(test, mustDispatcherManifest(test, "1.2.3"))
	files, _ := manifest["files"].([]any)
	if !slices.Contains(files, any(ChecksumsFileName)) {
		test.Fatalf("the dispatcher's files are %v, so npm publish would leave %s out", files, ChecksumsFileName)
	}

	module, absolutePathError := filepath.Abs(filepath.Join("..", "..", ".."))
	if absolutePathError != nil {
		test.Fatal(absolutePathError)
	}
	staged, buildDispatcherPackageError := buildDispatcherPackage(
		Options{ModuleDirectory: module, OutputDirectory: test.TempDir(), Version: "1.0.0"},
		placeholderChecksums,
	)
	if buildDispatcherPackageError != nil {
		test.Fatal(buildDispatcherPackageError)
	}
	shipped, readError := os.ReadFile(filepath.Join(staged.Directory, ChecksumsFileName))
	if readError != nil {
		test.Fatalf("the dispatcher package does not hold %s: %v", ChecksumsFileName, readError)
	}
	if !bytes.Equal(shipped, placeholderChecksums) {
		test.Fatalf("the dispatcher holds %q, not the sums it was given", shipped)
	}

	if _, buildDispatcherPackageError := buildDispatcherPackage(
		Options{ModuleDirectory: module, OutputDirectory: test.TempDir(), Version: "1.0.0"},
		nil,
	); buildDispatcherPackageError == nil {
		test.Fatalf("a dispatcher was staged with no checksums, and its launcher would run nothing anywhere")
	}
}

// stageFixturePlatform writes a platform package whose bin/ holds the fixture cohere and a cohere-swift.
func stageFixturePlatform(test *testing.T, output string, target Target) {
	test.Helper()
	directory := filepath.Join(output, target.DirectoryName())
	manifest, platformManifestError := PlatformManifest(target, "1.0.0")
	if platformManifestError != nil {
		test.Fatal(platformManifestError)
	}
	writeFile(test, filepath.Join(directory, "package.json"), string(manifest))
	for _, name := range []string{BinaryFileName(target.GoOperatingSystem), SwiftBinaryFileName} {
		writeFixtureExecutable(test, filepath.Join(directory, "bin", name))
	}
}

// writeFixtureExecutable writes the fixture script, executable whatever the umask.
func writeFixtureExecutable(test *testing.T, path string) {
	test.Helper()
	writeExecutable(test, path, 0o755)
	if writeError := executable_testing.WriteFile(path, []byte(fixtureScript), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
}

// flipByte flips one bit of a file in place, the case of its first "f", so the size holds and only the
// bytes differ.
func flipByte(test *testing.T, path string) {
	test.Helper()
	contents, readError := os.ReadFile(path)
	if readError != nil {
		test.Fatal(readError)
	}
	index := bytes.IndexByte(contents, 'f')
	if index < 0 {
		index = len(contents) / 2
	}
	contents[index] ^= 0x20
	if writeError := executable_testing.WriteFile(path, contents, 0o755); writeError != nil {
		test.Fatal(writeError)
	}
}

func sha256Hex(contents []byte) string {
	digest := sha256.Sum256(contents)
	return hex.EncodeToString(digest[:])
}
