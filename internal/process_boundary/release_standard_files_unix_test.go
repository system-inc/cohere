//go:build !windows

package process_boundary

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/testing/fixture_copy"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
	"github.com/system-inc/cohere/internal/testing/sealed_git"
)

// notesVariable names the notes file for the child this test binary starts of itself, which releases its standard
// files and then crashes, in place of running the tests.
const notesVariable = "COHERE_TEST_RELEASE_NOTES"

// TestMain plays the child when a test started one. Otherwise it seals git and go away from the machine's own
// configuration, which a test never reads, runs the tests, and removes the fixture copies they made.
func TestMain(suite *testing.M) {
	if notesPath, isChild := os.LookupEnv(notesVariable); isChild {
		releaseThenCrash(notesPath)
	}
	if sealError := errors.Join(sealed_git.Seal(), own_go_cache.Seal()); sealError != nil {
		// Ignored: the process exits with this line as its whole report, and a write to stderr that fails has nowhere
		// else to go.
		_, _ = fmt.Fprintln(os.Stderr, sealError)
		os.Exit(2)
	}
	code := suite.Run()
	if fixtureCopiesError := fixture_copy.Remove(); fixtureCopiesError != nil {
		// Ignored: as the seal's error above.
		_, _ = fmt.Fprintln(os.Stderr, fixtureCopiesError)
		os.Exit(2)
	}
	os.Exit(code)
}

// releaseThenCrash says a line on each stream, releases both, says another on each, waits for its standard input to
// end, and dies of a panic on a goroutine of its own, which no deferred call of main's could catch.
func releaseThenCrash(notesPath string) {
	say := func(when string) {
		// Ignored: the test reads these lines, and fails on one it does not find.
		_, _ = fmt.Fprintln(os.Stdout, when+", on stdout")
		_, _ = fmt.Fprintln(os.Stderr, when+", on stderr") // Ignored: as the line above.
	}
	say("before")
	releaseStandardFiles(notesPath)
	say("after")
	// Ignored: the end of the input is all this waits for, however it comes.
	_, _ = io.Copy(io.Discard, os.Stdin)
	go panic("a crash after the verdict")
	select {}
}

// A caller that captures both streams reads their end while the process that released them still runs, holding only
// what was said before, and what the process says afterward, a crash included, is in the notes file.
func TestACapturingCallerIsNotHeldByAProcessThatReleasedItsStreams(test *testing.T) {
	test.Parallel()
	notesPath := filepath.Join(test.TempDir(), "notes")
	executable, executableError := os.Executable()
	if executableError != nil {
		test.Fatal(executableError)
	}
	reader, writer, pipeError := os.Pipe()
	if pipeError != nil {
		test.Fatal(pipeError)
	}
	// Ignored: read to its end, or the test has failed.
	defer reader.Close()
	command := exec.Command(executable)
	command.Env = append(os.Environ(), notesVariable+"="+notesPath)
	command.Stdout, command.Stderr = writer, writer
	// The child lives until this is closed, so the end of its streams can't be its exit's doing.
	lifeline, stdinPipeError := command.StdinPipe()
	if stdinPipeError != nil {
		test.Fatal(stdinPipeError)
	}
	if startError := command.Start(); startError != nil {
		test.Fatal(startError)
	}
	// Ignored: this process's copy of the write end, never written.
	_ = writer.Close()

	if deadlineError := reader.SetReadDeadline(time.Now().Add(30 * time.Second)); deadlineError != nil {
		test.Fatal(deadlineError)
	}
	captured, readError := io.ReadAll(reader)
	// Ignored: the child reads the end of its input either way, as this process's exit would close it too.
	_ = lifeline.Close()
	waitError := command.Wait()
	if readError != nil {
		test.Fatalf(
			"the streams never ended while the child lived, so a caller capturing them waits for it: %v",
			readError,
		)
	}
	if string(captured) != "before, on stdout\nbefore, on stderr\n" {
		test.Errorf("the caller read %q, want only what was said before the release", captured)
	}
	var exitError *exec.ExitError
	if !errors.As(waitError, &exitError) {
		test.Fatalf("the child ended with %v, want its crash", waitError)
	}
	notes, notesError := os.ReadFile(notesPath)
	if notesError != nil {
		test.Fatal(notesError)
	}
	if !strings.HasPrefix(string(notes), "after, on stderr\n") ||
		!strings.Contains(string(notes), "panic: a crash after the verdict") {
		test.Errorf("the notes hold %q, want what was said after the release and the crash", notes)
	}
}
