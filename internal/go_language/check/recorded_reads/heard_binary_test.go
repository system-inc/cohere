package recorded_reads

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/testing/build_inputs"
	"github.com/system-inc/cohere/internal/testing/go_root"
)

// heardBinary is this package's test binary built with the overlay, once for every test of the process that asks:
// where it is, and why it could not be built.
type heardBinary struct {
	once    sync.Once
	path    string
	failure error
}

var builtHeard heardBinary

// builtPattern names the directory the binary is built in, which every test of the process shares and TestMain removes.
const builtPattern = "recorded-reads-*"

// hear runs the child with asked and returns its report, failing test with what the child said when it can't.
func hear(test *testing.T, asked request) report {
	test.Helper()
	builtHeard.once.Do(func() { builtHeard.path, builtHeard.failure = buildHeard(test) })
	if builtHeard.failure != nil {
		test.Fatal(builtHeard.failure)
	}
	directory := test.TempDir()
	asked.Report = filepath.Join(directory, "report.json")
	encoded, encodeError := json.Marshal(asked)
	if encodeError != nil {
		test.Fatal(encodeError)
	}
	requestPath := filepath.Join(directory, "request.json")
	if writeError := os.WriteFile(requestPath, encoded, 0o600); writeError != nil {
		test.Fatal(writeError)
	}
	logPath := filepath.Join(directory, "reads.log")
	output, runError := runHeard(test, requestPath, logPath)
	if runError != nil {
		test.Fatalf("the child that hears: %v\n%s", runError, output)
	}
	written, readError := os.ReadFile(asked.Report)
	if readError != nil {
		test.Fatal(readError)
	}
	var heard report
	if decodeError := json.Unmarshal(written, &heard); decodeError != nil {
		test.Fatal(decodeError)
	}
	log, logError := os.ReadFile(logPath)
	if logError != nil {
		test.Fatal(logError)
	}
	heard.ChildReads = strings.Split(string(log), "\n")
	return heard
}

// stackMargin is how long before the test's own deadline a command it started is stopped, the child to be asked for its
// stacks.
const stackMargin = 20 * time.Second

// beforeDeadline is test's context, done stackMargin before its deadline when it has one, and what releases it.
func beforeDeadline(test *testing.T) (context.Context, context.CancelFunc) {
	test.Helper()
	deadline, hasDeadline := test.Deadline()
	if !hasDeadline {
		return context.WithCancel(test.Context())
	}
	return context.WithDeadline(test.Context(), deadline.Add(-stackMargin))
}

// childTest is the test the child runs as, so go logs what the child reads as it logs what any test does.
const childTest = "TestEachPlantedReadIsHeardWhole"

// runHeard runs the child with the request at requestPath, go's log of what it reads written to logPath, and returns
// what it wrote. A child that hangs is asked,
// before the test's deadline, for where each goroutine stands, by the signal go answers with its stacks: a function of
// go/types that fills in a type under the type's own lock and is heard doing it waits for itself, as one that a later
// Go release adds would until it is among silencings.
func runHeard(test *testing.T, requestPath string, logPath string) ([]byte, error) {
	test.Helper()
	running, cancel := beforeDeadline(test)
	defer cancel()
	child := exec.CommandContext(running, builtHeard.path, "-test.run=^"+childTest+"$",
		"-test.testlogfile="+logPath)
	child.Env = append(os.Environ(), childVariable+"="+requestPath)
	child.Cancel = func() error { return child.Process.Signal(syscall.SIGQUIT) }
	child.WaitDelay = stackMargin / 2
	output, runError := child.CombinedOutput()
	if running.Err() != nil {
		return output, errors.Join(errors.New("it was still running near the test's deadline, and its stacks "+
			"follow: a goroutine in go/types waiting for a type's lock its own stack holds is a fill silencings "+
			"lacks"), runError)
	}
	return output, runError
}

// buildHeard builds this package's test binary with the overlay over the toolchain's go/types, in a temporary directory
// it leaves for TestMain to remove (removeHeard). The build's inputs are recorded first, so go's test cache reruns the
// tests when a file the child compiles moves.
func buildHeard(test *testing.T) (string, error) {
	test.Helper()
	build_inputs.Record(test, ".", "-test", ".")
	root := go_root.GoRoot(test)
	directory, directoryError := os.MkdirTemp("", builtPattern)
	if directoryError != nil {
		return "", directoryError
	}
	builtHeard.path = filepath.Join(directory, "heard.test")
	overlay, _, overlayError := writeOverlay(root, filepath.Join("..", ".."), directory)
	if overlayError != nil {
		return builtHeard.path, fmt.Errorf("writing the overlay: %w", overlayError)
	}
	running, cancel := beforeDeadline(test)
	defer cancel()
	// What it compiles is vetted by the run this test is part of, so vetting it again would only cost time.
	build := exec.CommandContext(running, "go", "test", "-c", "-vet=off", "-overlay", overlay, "-o",
		builtHeard.path, ".")
	// The child links no C, so it is built without cgo, which would ask for a C compiler to build the runtime's.
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	build.WaitDelay = stackMargin / 2
	if output, buildError := build.CombinedOutput(); buildError != nil {
		return builtHeard.path, fmt.Errorf("building the child that hears: %w\n%s", buildError, output)
	}
	return builtHeard.path, nil
}

// removeHeard removes what buildHeard left, each file by its name and then the directory.
func removeHeard() error {
	if builtHeard.path == "" {
		return nil
	}
	directory := filepath.Dir(builtHeard.path)
	entries, readError := os.ReadDir(directory)
	if readError != nil {
		return readError
	}
	var removeErrors []error
	for _, entry := range entries {
		removeErrors = append(removeErrors, os.Remove(filepath.Join(directory, entry.Name())))
	}
	return errors.Join(append(removeErrors, os.Remove(directory))...)
}
