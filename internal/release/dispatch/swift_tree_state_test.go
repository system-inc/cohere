package dispatch

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/release/packaging"
	"github.com/system-inc/cohere/internal/testing/executable_testing"
)

// The development binary is cached by a hash, and it reports whether its own inputs, the files that hash
// reads, differ from their commit. A hash that leaves that state out serves a binary built in one state to
// a tree in the other (#50wtb2s): a clean tree was refused at land for a binary built while a file was
// dirty, and a dirty tree could be told its build was clean. These tests resolve the development binary
// with the fixture's stand-in for SwiftPM, which reports the state it was handed, and read what each
// language says about itself. Where a test changes the state without changing the inputs' contents, only the
// bit in the hash can tell the two binaries apart.

// testSwiftVersionOutput is what `swift --version` prints, as the resolver is handed it.
const testSwiftVersionOutput = "Apple Swift version 6.4 (" + testToolchain + ")\nTarget: arm64-apple-macosx26.0\n"

// Not parallel: newSwiftFixture swaps the package variable buildSwiftProduct for its own stand-in.
func TestASwiftBinaryBuiltFromADirtyTreeIsNotServedOnceTheTreeIsClean(test *testing.T) {
	fixture := newSwiftFixture(test)
	writeFile(test, fixture.rule(), "two\n")

	dirty, built := fixture.resolveDevelopment(test)
	if !built || !binarySaysModified(test, dirty) {
		test.Fatalf("a binary built from an uncommitted rule says it is clean (built=%v)", built)
	}

	// Committed as it stands, so cohere-swift's inputs read exactly as they did and only their state moved.
	fixture.commit(test, "swift_language")
	clean, built := fixture.resolveDevelopment(test)
	if binarySaysModified(test, clean) {
		test.Fatalf(
			"the clean tree was served a binary that says its tree was modified (built=%v, the same binary: %v)",
			built,
			clean == dirty,
		)
	}
	if !built || clean == dirty {
		test.Fatalf("the clean tree was served the dirty tree's binary (built=%v)", built)
	}
	fixture.expectEveryBuildWasTold(test)
}

// Not parallel: newSwiftFixture swaps the package variable buildSwiftProduct for its own stand-in.
func TestASwiftBinaryBuiltFromACleanTreeIsNotServedOnceTheTreeIsDirty(test *testing.T) {
	fixture := newSwiftFixture(test)

	clean, built := fixture.resolveDevelopment(test)
	if !built || binarySaysModified(test, clean) {
		test.Fatalf("a binary built from a clean tree says it was modified (built=%v)", built)
	}

	// A new commit, then the rule put back on disk as the first commit held it: the inputs read as they did
	// for the clean binary above, and now they differ from their commit.
	writeFile(test, fixture.rule(), "two\n")
	fixture.commit(test, "swift_language")
	writeFile(test, fixture.rule(), "one\n")
	dirty, built := fixture.resolveDevelopment(test)
	if !binarySaysModified(test, dirty) {
		test.Fatalf(
			"the dirty tree was served a binary that claims a clean build (built=%v, the same binary: %v)",
			built,
			dirty == clean,
		)
	}
	if !built || dirty == clean {
		test.Fatalf("the dirty tree was served the clean tree's binary (built=%v)", built)
	}
	fixture.expectEveryBuildWasTold(test)
}

// cohere-swift's bit covers its own inputs and nothing else in the repository: a change anywhere else, the
// language's tests included, leaves it clean and cohere-swift where it was, and a change to its sources sets it,
// tracked or untracked.
//
// Not parallel: newSwiftFixture swaps the package variable buildSwiftProduct for its own stand-in.
func TestTheSwiftTreeBitCoversOnlyTheSwiftPackagesOwnInputs(test *testing.T) {
	fixture := newSwiftFixture(test)
	clean, _ := fixture.resolveDevelopment(test)
	if binarySaysModified(test, clean) {
		test.Fatal("a binary built from a clean tree says it was modified")
	}

	outside := map[string]string{
		"a tracked edit outside swift_language/":    ".gitignore",
		"an untracked file outside swift_language/": "notes.txt",
		"a tracked edit to cohere-swift's tests":    filepath.Join("swift_language", "Tests", "RuleTests.swift"),
		"an untracked file beside the package":      filepath.Join("swift_language", "notes.txt"),
	}
	for change, path := range outside {
		writeFile(test, filepath.Join(fixture.repository, path), "uncommitted\n")
		swiftBinary, built := fixture.resolveDevelopment(test)
		if binarySaysModified(test, swiftBinary) || built || swiftBinary != clean {
			test.Errorf("%s marked cohere-swift modified or moved it (built=%v)", change, built)
		}
	}

	added := filepath.Join(fixture.repository, "swift_language", "Sources", "New.swift")
	writeFile(test, added, "// nobody committed this\n")
	if swiftBinary, _ := fixture.resolveDevelopment(test); !binarySaysModified(test, swiftBinary) {
		test.Error("an untracked file under swift_language/Sources left cohere-swift clean")
	}
	if removeError := os.Remove(added); removeError != nil {
		test.Fatal(removeError)
	}
	writeFile(test, fixture.rule(), "one, uncommitted\n")
	if swiftBinary, _ := fixture.resolveDevelopment(test); !binarySaysModified(test, swiftBinary) {
		test.Error("a tracked edit under swift_language/Sources left cohere-swift clean")
	}
	fixture.expectEveryBuildWasTold(test)
}

// The build SwiftPM runs is handed the state the caller computed and nothing else: one this process
// inherited is taken out, so a committed build, which is handed none, reads git.
//
// Not parallel: it puts a fake swift first on PATH, and sets the variable in this process, with test.Setenv.
func TestTheSwiftBuildIsHandedOnlyTheStatedTreeState(test *testing.T) {
	bin := test.TempDir()
	product := test.TempDir()
	recorded := filepath.Join(test.TempDir(), "stated")
	writeFile(test, filepath.Join(product, "cohere-swift"), "#!/bin/sh\n")
	fake := "#!/bin/sh\ncase \"$*\" in\n*--show-bin-path*) echo " + product + " ;;\n" +
		"*) printf '%s' \"${" + release.SwiftSourceTreeModifiedVariable + "-unset}\" > " + recorded + " ;;\nesac\n"
	if writeError := executable_testing.WriteFile(filepath.Join(bin, "swift"), []byte(fake), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	if chmodError := os.Chmod(filepath.Join(bin, "swift"), 0o755); chmodError != nil {
		test.Fatal(chmodError)
	}
	test.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	test.Setenv(release.SwiftSourceTreeModifiedVariable, "true")

	stated := func(environment []string) string {
		test.Helper()
		if buildError := buildSwiftProductWithSwiftPm(
			test.TempDir(),
			test.TempDir(),
			filepath.Join(test.TempDir(), "bin", "cohere-swift"),
			environment,
		); buildError != nil {
			test.Fatal(buildError)
		}
		return readFile(test, recorded)
	}

	if got := stated([]string{release.SwiftSourceTreeModifiedVariable + "=false"}); got != "false" {
		test.Errorf("a build handed a clean tree was told %q", got)
	}
	if got := stated(nil); got != "unset" {
		test.Errorf("a build handed no state was told %q, inherited from this process", got)
	}
}

// cohere-swift's real manifest takes the stated answer over git's, both ways, and reads git when nothing is
// stated. The stand-in package's manifest is the real one's `sourceTreeModified`, copied from it here, so
// the expression under test is the one cohere-swift builds with.
func TestTheSwiftManifestPrefersTheStatedTreeState(test *testing.T) {
	test.Parallel()
	// A land job, where cohere-swift can't be built, skips it by name.
	if runtime.GOOS != "darwin" {
		test.Skip("cohere-swift is built only on macOS")
	}
	if _, lookPathError := exec.LookPath("swift"); lookPathError != nil {
		test.Skip("no swift toolchain on PATH")
	}

	manifest := readFile(test, filepath.Join("..", "..", "..", "swift_language", "Package.swift"))
	start := strings.Index(manifest, "let sourceTreeModified =")
	end := strings.Index(manifest[max(start, 0):], "\n    }\n")
	if start < 0 || end < 0 {
		test.Fatal(
			"swift_language/Package.swift holds no `let sourceTreeModified =` closed by `    }`, so this test reads nothing",
		)
	}
	expression := manifest[start : start+end+len("\n    }\n")]

	module := test.TempDir()
	packageDirectory := filepath.Join(module, "swift_language")
	writeFile(test, filepath.Join(packageDirectory, "Package.swift"), "// swift-tools-version:6.2\n"+
		"import PackageDescription\n"+expression+
		"let package = Package(name: \"Stand\",\n"+
		"    products: [.executable(name: \"cohere-swift\", targets: [\"Stand\"])],\n"+
		"    targets: [.executableTarget(name: \"Stand\", swiftSettings: sourceTreeModified ? [.define(\"TREE_MODIFIED\")] : [])])\n")
	writeFile(test, filepath.Join(packageDirectory, "Sources", "Stand", "main.swift"),
		"#if TREE_MODIFIED\nprint(\"modified\")\n#else\nprint(\"clean\")\n#endif\n")
	writeFile(test, filepath.Join(module, ".gitignore"), ".scratch/\n")
	gitCommand(test, module, "init", "-q")
	gitCommand(test, module, "add", ".")
	gitCommand(test, module, "commit", "-q", "-m", "stand-in binary")

	scratch := filepath.Join(module, ".scratch")
	says := func(environment []string) string {
		test.Helper()
		binaryPath := filepath.Join(test.TempDir(), "cohere-swift")
		buildError := buildSwiftProductWithSwiftPm(packageDirectory, scratch, binaryPath, environment)
		if buildError != nil {
			test.Fatal(buildError)
		}
		return strings.TrimSpace(run(test, binaryPath))
	}
	stating := func(modified string) []string {
		return []string{release.SwiftSourceTreeModifiedVariable + "=" + modified}
	}

	if got := says(nil); got != "clean" {
		test.Fatalf("a clean tree with nothing stated built a binary that says %q", got)
	}
	if got := says(stating("true")); got != "modified" {
		test.Errorf("a clean tree stated modified built a binary that says %q", got)
	}
	writeFile(test, filepath.Join(module, "notes.txt"), "uncommitted\n")
	if got := says(stating("false")); got != "clean" {
		test.Errorf("a dirty tree stated clean built a binary that says %q", got)
	}
	if got := says(nil); got != "modified" {
		test.Errorf("a dirty tree with nothing stated built a binary that says %q", got)
	}
}

// A worktree whose TypeScript is a symlink to another checkout's, as most of the house's are, is one git
// status refuses unless submodules are left out. Its state still reads: clean when clean, modified when a
// file nobody committed is in it, and never for an ignored one.
//
// git's own answer is what is read here, so this builds a real superproject with git.
func TestTheTreeStateReadsInAWorktreeWhoseSubmoduleIsASymlink(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	compilerSource := filepath.Join(root, "compiler")
	superproject := filepath.Join(root, "cohere")
	writeFile(test, filepath.Join(compilerSource, "tsc", "go.mod"), "module example.com/tsc\n\ngo 1.27\n")
	gitCommand(test, compilerSource, "init", "-q")
	gitCommand(test, compilerSource, "add", "tsc")
	gitCommand(test, compilerSource, "commit", "-q", "-m", "pinned compiler")
	writeFile(test, filepath.Join(superproject, "go.mod"), "module github.com/system-inc/cohere\n\ngo 1.27\n")
	gitCommand(test, superproject, "init", "-q")
	gitCommand(test, root, "clone", "-q", compilerSource, filepath.Join(superproject, "TypeScript"))
	pin := strings.TrimSpace(gitCommand(test, compilerSource, "rev-parse", "HEAD"))
	gitCommand(test, superproject, "update-index", "--add", "--cacheinfo", "160000,"+pin+",TypeScript")
	gitCommand(test, superproject, "add", "go.mod")
	gitCommand(test, superproject, "commit", "-q", "-m", "first")

	submodule := filepath.Join(superproject, "TypeScript")
	elsewhere := filepath.Join(test.TempDir(), "TypeScript")
	if renameError := os.Rename(submodule, elsewhere); renameError != nil {
		test.Fatal(renameError)
	}
	if symlinkError := os.Symlink(elsewhere, submodule); symlinkError != nil {
		test.Fatal(symlinkError)
	}

	if workingTreeModified(superproject) {
		test.Fatal("a clean worktree whose submodule is a symlink reads as modified")
	}
	writeFile(test, filepath.Join(superproject, "ignored.log"), "ignored\n")
	writeFile(test, filepath.Join(superproject, ".git", "info", "exclude"), "ignored.log\n")
	if workingTreeModified(superproject) {
		test.Fatal("an ignored file made the tree read as modified")
	}
	writeFile(test, filepath.Join(superproject, "notes.txt"), "uncommitted\n")
	if !workingTreeModified(superproject) {
		test.Fatal("an untracked file left the tree reading clean")
	}
}

// resolveDevelopment resolves cohere-swift from the fixture's working tree, failing the test on error.
func (fixture *swiftFixture) resolveDevelopment(test *testing.T) (string, bool) {
	test.Helper()
	binaryPath, built, resolveSwiftBinaryError := ResolveSwiftBinary(fixture.paths, "", 2, testSwiftVersionOutput)
	if resolveSwiftBinaryError != nil {
		test.Fatalf("resolving the development binary: %v", resolveSwiftBinaryError)
	}
	return binaryPath, built
}

// expectEveryBuildWasTold fails the test if a development build was left to read git for itself, a moment
// apart from the answer its hash holds.
func (fixture *swiftFixture) expectEveryBuildWasTold(test *testing.T) {
	test.Helper()
	for index, stated := range fixture.stated {
		if stated != "true" && stated != "false" {
			test.Errorf("development build %d was handed %q for the tree's state", index+1, stated)
		}
	}
}

// binarySaysModified is the sourceTreeModified a binary's provenance record reports.
func binarySaysModified(test *testing.T, binaryPath string) bool {
	test.Helper()
	var record struct {
		Kind               string `json:"kind"`
		SourceTreeModified *bool  `json:"sourceTreeModified"`
	}
	output := run(test, binaryPath, "--contract", "2", "--version")
	if json.Unmarshal([]byte(strings.TrimSpace(output)), &record) != nil || record.Kind != "provenance" ||
		record.SourceTreeModified == nil {
		test.Fatalf("%s printed no provenance record naming sourceTreeModified: %q", binaryPath, output)
	}
	return *record.SourceTreeModified
}
