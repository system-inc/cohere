//go:build unix

package dispatch

import (
	"bufio"
	"io"
	"os"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// launchWriter is the build tool's standard output, closing launched at its first write.
type launchWriter struct {
	once     sync.Once
	launched chan struct{}
}

func (writer *launchWriter) Write(written []byte) (int, error) {
	writer.once.Do(func() { close(writer.launched) })
	return len(written), nil
}

// A signal to the process building cohere-swift ends the build tool and every compiler it started,
// and the build reports that it was stopped. Before, the signal ended this process alone, and `swift build`
// went on compiling with nobody to read its result (#nqb3mjv).
//
// The tool and its compiler are this test binary (children_test.go). The compiler holds the write end of a
// pipe handed down through the tool and is its only holder once the test closes its own, so the read end
// ends exactly when the compiler does, and no process id is read or signaled by the test.
func TestASignalDuringABuildEndsTheToolAndWhatItStarted(test *testing.T) {
	test.Parallel()
	lifeline, held, pipeError := os.Pipe()
	if pipeError != nil {
		test.Fatal(pipeError)
	}
	// Ignored: each end is closed here on every path out, and one already closed has nothing left to close.
	test.Cleanup(func() { lifeline.Close(); held.Close() })
	tool := testChild(test, "build-tool")
	tool.ExtraFiles = []*os.File{held}
	launch := &launchWriter{launched: make(chan struct{})}
	tool.Stdout = launch

	started := make(chan bool, 1)
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		line, readError := bufio.NewReader(lifeline).ReadString('\n')
		started <- readError == nil && line == "started\n"
		// Ignored: the read ends when every holder of the write end has closed it, which is all it waits for.
		_, _ = io.Copy(io.Discard, lifeline)
	}()

	signals := make(chan os.Signal, 1)
	result := make(chan error, 1)
	go func() { result <- runBuildToolUntil(tool, signals) }()

	select {
	case running := <-started:
		if !running {
			test.Fatal("the tool's compiler never said it was running")
		}
	case <-time.After(time.Minute):
		test.Fatal("the tool never started its compiler")
	}
	// Start reads held's descriptor to hand it down, and Close writes the same file, so the test closes it only
	// once the tool's own standard output has said it launched: that line reaches launch through a copy goroutine
	// Start begins after it has handed the descriptor down, which is the one order the race detector can see (the
	// compiler's "started" reaches the test through a pipe, an order between processes it cannot).
	select {
	case <-launch.launched:
	case <-time.After(time.Minute):
		test.Fatal("the tool never said it launched its compiler")
	}
	if closeError := held.Close(); closeError != nil {
		test.Fatal(closeError)
	}

	signals <- syscall.SIGTERM
	select {
	case resultError := <-result:
		if resultError == nil || !strings.Contains(resultError.Error(), "stopped by terminated") {
			test.Errorf("a stopped build reported %v", resultError)
		}
	case <-time.After(buildToolGrace + 30*time.Second):
		test.Fatal("the build did not end after the signal")
	}

	select {
	case <-ended:
	case <-time.After(10 * time.Second):
		test.Errorf("the compiler the tool started outlived the signal; it ends by itself within %v", compilerLifetime)
	}
}

// A build that ends on its own reports its own result, untouched by the grouping.
func TestABuildToolThatEndsReportsItsOwnExit(test *testing.T) {
	test.Parallel()
	if runBuildToolUntilError := runBuildToolUntil(
		testChild(test, "exit", "0"),
		make(chan os.Signal),
	); runBuildToolUntilError != nil {
		test.Errorf("a tool that succeeded reported %v", runBuildToolUntilError)
	}
	if runBuildToolUntilError := runBuildToolUntil(
		testChild(test, "exit", "3"),
		make(chan os.Signal),
	); runBuildToolUntilError == nil {
		test.Error("a tool that failed reported success")
	}
}
