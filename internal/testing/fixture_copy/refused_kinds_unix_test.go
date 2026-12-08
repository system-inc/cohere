//go:build unix

package fixture_copy

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// An entry a copy can't keep, a named pipe here, fails the copy, naming the entry and its kind, rather than leaving a
// copy that silently lacks it. Red with the copy skipping an entry of a kind it doesn't copy.
func TestACopyRefusesANamedPipe(test *testing.T) {
	test.Parallel()
	source := filepath.Join(test.TempDir(), "testdata")
	writeTree(test, source, map[string]fs.FileMode{"a/a.go": 0o644}, "package a\n")
	pipe := filepath.Join(source, "a", "pipe")
	if pipeError := syscall.Mkfifo(pipe, 0o600); pipeError != nil {
		test.Fatal(pipeError)
	}
	copied, copyError := testCopies(test).of(source)
	if copyError == nil {
		test.Fatalf("copying %s, which holds a named pipe, made %s, want it refused", source, copied)
	}
	if !strings.Contains(copyError.Error(), pipe) || !strings.Contains(copyError.Error(), "a named pipe") {
		test.Errorf("copying %s returned %q, want it to name %s as a named pipe", source, copyError, pipe)
	}
	// The pipe is still the source's, and the copy is refused again on a later call rather than made without it.
	if _, againError := testCopies(test).of(source); againError == nil {
		test.Errorf("a second copy of %s was made, want it refused as the first was", source)
	}
	if information, statError := os.Lstat(pipe); statError != nil || information.Mode()&fs.ModeNamedPipe == 0 {
		test.Errorf("the source's pipe is %v (%v) after the copy, want it left as it was", information, statError)
	}
}
