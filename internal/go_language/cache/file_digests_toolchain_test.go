package cache

import (
	"crypto/sha256"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/packages"

	"github.com/system-inc/cohere/internal/go_language/load"
)

// writeKeyedFile writes contents to file, its directory made first.
func writeKeyedFile(test *testing.T, file string, contents string) {
	test.Helper()
	if makeError := os.MkdirAll(filepath.Dir(file), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	if writeError := os.WriteFile(file, []byte(contents), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
}

// keyedDigestOf is the digest Keys took of file, the one file of a package keyed alone through toolchain, as a new run
// keys it, with no digest known.
func keyedDigestOf(test *testing.T, file string, toolchain *load.ToolchainReads) [sha256.Size]byte {
	test.Helper()
	keyed := &packages.Package{ID: "example.com/keyed", PkgPath: "example.com/keyed", Name: "keyed",
		GoFiles: []string{file}}
	keys, keysError := Keys([]*packages.Package{keyed}, fixtureContext, nil, FileDigests{}, nil, toolchain)
	if keysError != nil {
		test.Fatalf("keying %s: %v", file, keysError)
	}
	digest, hashed := keys.Files.Digest(file)
	if !hashed {
		test.Fatalf("keying %s took no digest of it", file)
	}
	return digest
}

// Two runs of a test process key a file of the Go installation through the process's reads of it, which open the file
// once: the second run's digest is the first's though the file changed between, which no test does to the real
// installation, so the second run never read it, and the reads count one read of it from the disk.
func TestTwoRunsHashAFileOfTheGoInstallationOnce(test *testing.T) {
	test.Parallel()
	root := filepath.Join(test.TempDir(), "goroot")
	file := filepath.Join(root, "src", "keyed", "keyed.go")
	writeKeyedFile(test, file, "package keyed\n")
	toolchain := load.NewToolchainReads(root)
	first := keyedDigestOf(test, file, toolchain)
	if first != sha256.Sum256([]byte("package keyed\n")) {
		test.Fatalf("the first run's digest of %s is not the sha256 of its bytes", file)
	}
	writeKeyedFile(test, file, "package keyed // changed\n")
	if second := keyedDigestOf(test, file, toolchain); second != first {
		test.Errorf("the second run read %s again, where the process's reads of the installation hashed it once", file)
	}
	if reads := toolchain.DiskReads()[load.ToolchainRead{Kind: load.DigestRead, Path: file}]; reads != 1 {
		test.Errorf("%s was hashed from the disk %d times through the installation's reads, want once", file, reads)
	}
}

// A file outside the Go installation is read at every run, though a run keys it through the process's reads of the
// installation: one beside it, one named below its root through a `..` element, and one below its root through a link
// out of it. Each changes between two runs, and the second run's digest is of the changed bytes.
func TestAFileOutsideTheGoInstallationIsHashedAtEveryRun(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	root := filepath.Join(directory, "goroot")
	outside := filepath.Join(directory, "outside", "keyed.go")
	writeKeyedFile(test, outside, "package keyed\n")
	linked := filepath.Join(root, "src", "keyed", "linked.go")
	if makeError := os.MkdirAll(filepath.Dir(linked), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	if linkError := os.Symlink(outside, linked); linkError != nil {
		test.Fatal(linkError)
	}
	// Joined by hand, since filepath.Join would clean the `..` away.
	dotted := root + string(filepath.Separator) + ".." + string(filepath.Separator) +
		filepath.Join("outside", "keyed.go")
	toolchain := load.NewToolchainReads(root)
	for index, named := range []string{outside, dotted, linked} {
		before := "package keyed // " + string(rune('a'+index)) + "\n"
		after := "package keyed // " + string(rune('a'+index)) + " changed\n"
		writeKeyedFile(test, outside, before)
		if first := keyedDigestOf(test, named, toolchain); first != sha256.Sum256([]byte(before)) {
			test.Fatalf("the first run's digest of %s is not the sha256 of its bytes", named)
		}
		writeKeyedFile(test, outside, after)
		if second := keyedDigestOf(test, named, toolchain); second != sha256.Sum256([]byte(after)) {
			test.Errorf("the second run's digest of %s is not of its changed bytes: it was served, not read", named)
		}
	}
	for read := range toolchain.DiskReads() {
		test.Errorf("the installation's reads read %s's %s, which is no file of the installation", read.Path, read.Kind)
	}
}
