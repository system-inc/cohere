package dispatch

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/release/packaging"
	"github.com/system-inc/cohere/internal/testing/executable_testing"
)

// cohere-swift a gate runs must come from the commit the gate's cohere was built from. These tests
// stand a script in for SwiftPM, because a real cold build takes minutes and what is under test is
// which tree gets built and when. The script records the tree it was handed, and reports
// sourceTreeModified the way the real manifest does, from git's view of the package it was built in.

const testToolchain = "swiftlang-6.4.0.34.1"

// Not parallel: newSwiftFixture swaps the package variable buildSwiftProduct for its own stand-in, and two
// fixtures at once would build with each other's.
func TestTheCommittedSwiftBinaryIsBuiltFromTheCommitNotTheWorkingTree(test *testing.T) {
	fixture := newSwiftFixture(test)

	first, built, resolveCommittedSwiftBinaryError := resolveCommittedSwiftBinary(
		Run{Progress: Report},
		fixture.paths,
		fixture.head(test),
		testToolchain,
		2,
	)
	if resolveCommittedSwiftBinaryError != nil {
		test.Fatalf("building from the first commit: %v", resolveCommittedSwiftBinaryError)
	}
	if !built {
		test.Fatal("an empty cache reported no build")
	}
	if output := run(test, first); output != "rule=one\n" {
		test.Fatalf("the first binary printed %q", output)
	}

	// An uncommitted edit in the checkout is not part of the commit, so the same binary serves.
	writeFile(test, fixture.rule(), "one, uncommitted\n")
	again, built, resolveCommittedSwiftBinaryError := resolveCommittedSwiftBinary(
		Run{Progress: Report},
		fixture.paths,
		fixture.head(test),
		testToolchain,
		2,
	)
	if resolveCommittedSwiftBinaryError != nil {
		test.Fatalf("resolving with an uncommitted edit on disk: %v", resolveCommittedSwiftBinaryError)
	}
	if built || again != first {
		test.Fatalf("an uncommitted Swift edit changed cohere-swift (built=%v)", built)
	}

	// A committed edit builds a new binary, and the build reads the commit even while the checkout
	// holds a different uncommitted edit. A cache hit above could not show that; this fresh build can.
	writeFile(test, fixture.rule(), "two\n")
	fixture.commit(test, "swift_language")
	writeFile(test, fixture.rule(), "two, uncommitted\n")
	second, built, resolveCommittedSwiftBinaryError := resolveCommittedSwiftBinary(
		Run{Progress: Report},
		fixture.paths,
		fixture.head(test),
		testToolchain,
		2,
	)
	if resolveCommittedSwiftBinaryError != nil {
		test.Fatalf("building from the second commit: %v", resolveCommittedSwiftBinaryError)
	}
	if !built || second == first {
		test.Fatalf("a committed Swift edit did not build a new binary (built=%v)", built)
	}
	if output := run(test, second); output != "rule=two\n" {
		test.Fatalf("cohere-swift for the second commit printed %q, so it was not built from that commit", output)
	}

	// A commit that changes only cohere-swift's tests changes nothing compiled in, so it reuses cohere-swift.
	writeFile(test, filepath.Join(fixture.repository, "swift_language", "Tests", "RuleTests.swift"), "// a new test\n")
	fixture.commit(test, "swift_language/Tests")
	third, built, resolveCommittedSwiftBinaryError := resolveCommittedSwiftBinary(
		Run{Progress: Report},
		fixture.paths,
		fixture.head(test),
		testToolchain,
		2,
	)
	if resolveCommittedSwiftBinaryError != nil {
		test.Fatalf("resolving a tests-only commit: %v", resolveCommittedSwiftBinaryError)
	}
	if built || third != second {
		test.Fatalf("a tests-only commit rebuilt cohere-swift (built=%v)", built)
	}

	if status := gitCommand(test, fixture.paths.SwiftSourceWorktree(), "status", "--porcelain"); status != "" {
		test.Fatalf("the worktree was left dirty:\n%s", status)
	}
}

// Not parallel: newSwiftFixture swaps the package variable buildSwiftProduct for its own stand-in, and two
// fixtures at once would build with each other's.
func TestAnOlderCommitGetsItsOwnSwiftBinaryWhileTheCheckoutIsCleanAtANewerOne(test *testing.T) {
	// The case no provenance check can catch. A member commits, the checkout is clean at the new
	// commit, and a gate still running the cohere built from the previous one asks for cohere-swift. A
	// working-tree build would hand it the newer binary, and that binary would honestly report a clean
	// tree. Only building the commit asked for gets this right.
	fixture := newSwiftFixture(test)
	older := fixture.head(test)
	writeFile(test, fixture.rule(), "two\n")
	fixture.commit(test, "swift_language")

	swiftBinary, _, resolveCommittedSwiftBinaryError := resolveCommittedSwiftBinary(
		Run{Progress: Report},
		fixture.paths,
		older,
		testToolchain,
		2,
	)
	if resolveCommittedSwiftBinaryError != nil {
		test.Fatalf("building the older commit's binary: %v", resolveCommittedSwiftBinaryError)
	}
	if output := run(test, swiftBinary); output != "rule=one\n" {
		test.Fatalf("the older commit got a binary printing %q, which is the newer commit's", output)
	}
}

// Not parallel: newSwiftFixture swaps the package variable buildSwiftProduct for its own stand-in, and two
// fixtures at once would build with each other's.
func TestADirtySwiftWorktreeIsRefusedNotForced(test *testing.T) {
	fixture := newSwiftFixture(test)
	if _, _, resolveCommittedSwiftBinaryError := resolveCommittedSwiftBinary(
		Run{Progress: Report},
		fixture.paths,
		fixture.head(test),
		testToolchain,
		2,
	); resolveCommittedSwiftBinaryError != nil {
		test.Fatalf("first build: %v", resolveCommittedSwiftBinaryError)
	}

	stray := filepath.Join(fixture.paths.SwiftSourceWorktree(), "swift_language", "Sources", "Stray.swift")
	writeFile(test, stray, "// someone wrote here\n")
	writeFile(test, fixture.rule(), "two\n")
	fixture.commit(test, "swift_language")

	_, _, resolveCommittedSwiftBinaryError := resolveCommittedSwiftBinary(
		Run{Progress: Report},
		fixture.paths,
		fixture.head(test),
		testToolchain,
		2,
	)
	if resolveCommittedSwiftBinaryError == nil ||
		!strings.Contains(resolveCommittedSwiftBinaryError.Error(), "changes nobody should have made") {
		test.Fatalf("a dirty worktree was moved or built from: %v", resolveCommittedSwiftBinaryError)
	}
	if _, statError := os.Stat(stray); statError != nil {
		test.Fatalf("the refusal discarded the stray file, which forcing would do: %v", statError)
	}
}

// Not parallel: newSwiftFixture swaps the package variable buildSwiftProduct for its own stand-in, and two
// fixtures at once would build with each other's.
func TestACommittedSwiftBinaryReportingAModifiedTreeIsNotCached(test *testing.T) {
	fixture := newSwiftFixture(test)
	fixture.reportModified = true

	_, _, resolveCommittedSwiftBinaryError := resolveCommittedSwiftBinary(
		Run{Progress: Report},
		fixture.paths,
		fixture.head(test),
		testToolchain,
		2,
	)
	if resolveCommittedSwiftBinaryError == nil ||
		!strings.Contains(resolveCommittedSwiftBinaryError.Error(), "modified source tree") {
		test.Fatalf("a binary reporting a modified tree was accepted: %v", resolveCommittedSwiftBinaryError)
	}
	// A cache that was never created holds nothing a refused binary could have left.
	entries, readDirectoryError := os.ReadDir(fixture.paths.BinaryDirectory())
	if readDirectoryError != nil && !errors.Is(readDirectoryError, os.ErrNotExist) {
		test.Fatalf("reading the binary cache: %v", readDirectoryError)
	}
	for _, entry := range entries {
		test.Errorf("a refused binary left %s in the cache", entry.Name())
	}
}

// swiftFixture is a repository holding a binary package, with a stand-in for SwiftPM.
type swiftFixture struct {
	repository     string
	paths          Paths
	reportModified bool
	// stated is what each build was told about its tree, in order: the value of
	// release.SwiftSourceTreeModifiedVariable it was handed, or empty when it was handed none.
	stated []string
}

func newSwiftFixture(test *testing.T) *swiftFixture {
	test.Helper()
	root := test.TempDir()
	repository := filepath.Join(root, "cohere")
	writeFile(test, filepath.Join(repository, "swift_language", "Package.swift"), "// swift-tools-version:6.0\n")
	writeFile(test, filepath.Join(repository, "swift_language", "Package.resolved"), "{}\n")
	writeFile(test, filepath.Join(repository, "swift_language", "Sources", "Rule.swift"), "one\n")
	writeFile(test, filepath.Join(repository, "swift_language", "Tests", "RuleTests.swift"), "// tests\n")
	writeFile(test, filepath.Join(repository, ".gitignore"), "/.cache/\n")
	gitCommand(test, repository, "init", "-q")
	gitCommand(test, repository, "add", "swift_language", ".gitignore")
	gitCommand(test, repository, "commit", "-q", "-m", "first")

	fixture := &swiftFixture{
		repository: repository,
		paths:      Paths{ModuleDirectory: repository, CacheDirectory: filepath.Join(repository, ".cache", "cohere")},
	}

	original := buildSwiftProduct
	buildSwiftProduct = fixture.fakeBuild
	test.Cleanup(func() { buildSwiftProduct = original })
	// Emptied, so a job whose runner names a shared folder or a layer, as Loom's integrate job does, neither serves
	// these tests a binary nor takes one from them. A test of the folders names its own.
	test.Setenv(SwiftEngineSharedVariable, "")
	test.Setenv(SwiftEngineLayerVariable, "")
	return fixture
}

// fakeBuild writes a binary that prints the rule it was built from and the provenance the real
// manifest would compute for packageDirectory: the state the build was handed when it was handed one, and
// git's answer otherwise.
func (fixture *swiftFixture) fakeBuild(
	_ Run,
	packageDirectory string,
	scratchDirectory string,
	binaryPath string,
	environment []string,
) error {
	rule, readError := os.ReadFile(filepath.Join(packageDirectory, "Sources", "Rule.swift"))
	if readError != nil {
		return readError
	}
	stated := ""
	for _, variable := range environment {
		if value, found := strings.CutPrefix(variable, release.SwiftSourceTreeModifiedVariable+"="); found {
			stated = value
		}
	}
	fixture.stated = append(fixture.stated, stated)
	modified := stated == "true"
	if stated == "" {
		status, gitOutputError := askGit(Paths{}, packageDirectory, "status", "--porcelain")
		if gitOutputError != nil {
			return gitOutputError
		}
		modified = strings.TrimSpace(status) != ""
	}
	modified = modified || fixture.reportModified

	script := fmt.Sprintf(
		"#!/bin/sh\nif [ \"$3\" = \"--version\" ]; then\n  echo '{\"kind\":\"provenance\",\"sourceTreeModified\":%t}'\n  exit 0\nfi\necho 'rule=%s'\n",
		modified,
		strings.TrimSpace(string(rule)),
	)
	// The product is written in the scratch path and installed with copyExecutable, as the real build installs
	// SwiftPM's, so a file already at binaryPath is kept here as it is there.
	product := filepath.Join(scratchDirectory, "cohere-swift")
	for _, directory := range []string{scratchDirectory, filepath.Dir(binaryPath)} {
		if createDirectoryError := os.MkdirAll(directory, 0o755); createDirectoryError != nil {
			return createDirectoryError
		}
	}
	if writeError := executable_testing.WriteFile(product, []byte(script), 0o755); writeError != nil {
		return writeError
	}
	return copyExecutable(product, binaryPath)
}

func (fixture *swiftFixture) rule() string {
	return filepath.Join(fixture.repository, "swift_language", "Sources", "Rule.swift")
}

func (fixture *swiftFixture) head(test *testing.T) string {
	test.Helper()
	return strings.TrimSpace(gitCommand(test, fixture.repository, "rev-parse", "HEAD"))
}

func (fixture *swiftFixture) commit(test *testing.T, paths ...string) {
	test.Helper()
	gitCommand(test, fixture.repository, append([]string{"add"}, paths...)...)
	gitCommand(test, fixture.repository, "commit", "-q", "-m", "next")
}
