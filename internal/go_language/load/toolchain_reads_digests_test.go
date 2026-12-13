package load

import (
	"crypto/sha256"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
)

// Many asks at once of a file of the Go installation's digest hash it once, every other ask waiting for that one, and
// a digest that failed is not kept: the next ask hashes the file again, so a passing failure lasts one ask, as every
// read of the installation's reads (ToolchainReads).
func TestTheInstallationsDigestsAreHashedOnceAndKeepOnlyWhatSucceeded(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	file := filepath.Join(root, "src", "hashed.go")
	if makeError := os.MkdirAll(filepath.Dir(file), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	if writeError := os.WriteFile(file, []byte("package hashed\n"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	toolchain := NewToolchainReads(root)
	failed := errors.New("too many files open")
	if _, digestError := toolchain.FileDigest(file, func() ([sha256.Size]byte, error) {
		return [sha256.Size]byte{}, failed
	}); !errors.Is(digestError, failed) {
		test.Fatalf("a digest of %s whose read failed gave %v, want the read's failure", file, digestError)
	}
	var hashes atomic.Int64
	want := sha256.Sum256([]byte("package hashed\n"))
	var asking sync.WaitGroup
	for range 16 {
		asking.Go(func() {
			digest, digestError := toolchain.FileDigest(file, func() ([sha256.Size]byte, error) {
				hashes.Add(1)
				return want, nil
			})
			if digestError != nil || digest != want {
				test.Errorf("an ask of %s's digest gave %x with %v, want %x", file, digest, digestError, want)
			}
		})
	}
	asking.Wait()
	if hashes.Load() != 1 {
		test.Errorf("16 asks at once hashed %s %d times, want once", file, hashes.Load())
	}
}
