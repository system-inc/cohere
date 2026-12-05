//go:build unix

package driver

import (
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// Discovery runs on every run, so it never opens a `.a` file: it records the path, and only an empty project's check
// reads the first bytes (checkEmptyProject). A named pipe never ends an open for reading until something writes it,
// so a walk that opened it would not return.
func TestDiscoveryRecordsAnAdamicCandidateWithoutOpeningIt(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeTree(test, root, map[string]string{"tsconfig.json": `{"include": ["src"]}`})
	pipe := filepath.Join(root, "geometry.a")
	if makePipeError := syscall.Mkfifo(pipe, 0o644); makePipeError != nil {
		test.Fatal(makePipeError)
	}

	type walk struct {
		found         discovery
		discoverError error
	}
	walked := make(chan walk, 1)
	go func() {
		found, discoverProjectsError := discoverProjects(root, nil)
		walked <- walk{found: found, discoverError: discoverProjectsError}
	}()
	select {
	case result := <-walked:
		if result.discoverError != nil {
			test.Fatal(result.discoverError)
		}
		if candidates := result.found.adamicCandidatesOwnedByRoot(); len(candidates) != 1 || candidates[0] != pipe {
			test.Errorf("the candidates are %q, want [%s]", candidates, pipe)
		}
	case <-time.After(20 * time.Second):
		test.Fatal("discovery did not return: it opened a .a file")
	}
}
