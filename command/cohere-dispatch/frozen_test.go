//go:build !windows

package main

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/command_line/streams"
	"github.com/system-inc/cohere/internal/release/dispatch"
)

// stagedHash names the binary writeFrozenModule stages, so the announcement can be read for it.
const stagedHash = "0123456789abcdef"

// stagedBinaryName is the staged binary's file name, as the launcher names a build from that hash.
var stagedBinaryName = fmt.Sprintf("cohere-%s-%s-%s", runtime.GOOS, runtime.GOARCH, stagedHash)

// stagedCohereVariable tells this test binary, run as the binary writeFrozenModule stages, to play that cohere.
const stagedCohereVariable = "COHERE_DISPATCH_STAGED_COHERE"

// init plays the staged cohere when stagedCohereVariable asks: a line to stdout and then one to stderr, and exit 0.
// The dispatcher runs the staged binary with its own arguments, which name no test, so the part is played here,
// before the test binary reads its flags, and the test starts no process but its own.
func init() {
	if os.Getenv(stagedCohereVariable) != "1" {
		return
	}
	// Ignored: a line that never arrived is missing from what the test reads the dispatcher delivered, which fails it.
	_, _ = fmt.Fprintln(os.Stdout, "the stub cohere on stdout")
	_, _ = fmt.Fprintln(os.Stderr, "the stub cohere on stderr") // Ignored: as the line above.
	os.Exit(0)
}

// writeFrozenModule writes a cohere module whose binary cache holds one binary, a link to this test binary, which
// plays the staged cohere under stagedCohereVariable, and returns the module's root. A dispatcher run there with
// --frozen announces that binary and runs it. A link is written rather than a copy, so no file is open for writing
// while another test forks.
func writeFrozenModule(test *testing.T) string {
	root := test.TempDir()
	module := []byte("module github.com/system-inc/cohere\n")
	if writeError := os.WriteFile(filepath.Join(root, "go.mod"), module, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	binaries := filepath.Join(root, ".cache", "cohere", "bin")
	if createDirectoryError := os.MkdirAll(binaries, 0o755); createDirectoryError != nil {
		test.Fatal(createDirectoryError)
	}
	executable, executableError := os.Executable()
	if executableError != nil {
		test.Fatal(executableError)
	}
	if linkError := os.Symlink(executable, filepath.Join(binaries, stagedBinaryName)); linkError != nil {
		test.Fatal(linkError)
	}
	return root
}

// The --frozen announcement is written to a buffer, and the binary it announces writes to the terminal itself,
// so it reaches the caller only if the dispatcher delivers it before handing the terminal over: before the
// exec when it waits, which drops the buffer whole, and before the child starts when it returns early, or it
// lands after everything cohere said. Both modes are run with stdout and stderr on one pipe, so the order
// the caller reads is the order it was written in. COHERE_BINARY is emptied, since a binary named that way is
// run with nothing buffered ahead of it, and so tests neither flush.
func TestTheFrozenAnnouncementArrivesWholeBeforeCohereSpeaks(test *testing.T) {
	test.Parallel()
	dispatcher := buildBinary(test, ".")
	expected := regexp.MustCompile(
		`^cohere: --frozen, so the rules on disk were never checked against this binary\.\n` +
			`  running: ` + regexp.QuoteMeta(stagedBinaryName) + `\n` +
			`  hash:    ` + stagedHash + `\n` +
			`  built:   \d{4}-\d\d-\d\d \d\d:\d\d:\d\d\n` +
			`the stub cohere on stdout\n` +
			`the stub cohere on stderr\n$`)
	for _, mode := range []struct {
		name string
		wait string
	}{{"waiting, through exec", "1"}, {"returning early, through a child", ""}} {
		test.Run(mode.name, func(test *testing.T) {
			test.Parallel()
			command := exec.Command(dispatcher, "--frozen")
			// The dispatcher here is a test binary outside the module, so the module is named, as a person names
			// theirs.
			module := writeFrozenModule(test)
			command.Dir = module
			command.Env = append(os.Environ(), "COHERE_BINARY=", "CI=", "COHERE_WAIT="+mode.wait,
				stagedCohereVariable+"=1", dispatch.SourceVariable+"="+module)
			var output bytes.Buffer
			command.Stdout, command.Stderr = &output, &output
			if runError := command.Run(); runError != nil {
				test.Fatalf("the frozen run failed: %v\n%s", runError, output.String())
			}
			if !expected.MatchString(output.String()) {
				test.Fatalf("the announcement did not arrive whole and first, "+
					"so a frozen run can read as an ordinary one:\n%s", output.String())
			}
		})
	}
}

// panicChildVariable tells a test binary run by TestAPanicDeliversWhatWasWrittenBeforeIt to be the dispatcher
// that panics.
const panicChildVariable = "COHERE_DISPATCH_PANIC_CHILD"

// panicMarker is what the panicking dispatcher writes to stderr first.
const panicMarker = "written to stderr before the panic"

// panicOnce is a stream that panics on its first write and takes every later one, so a deferred flush of the
// stream the panic came from does not panic a second time over the first.
type panicOnce struct {
	panicked bool
}

func (stream *panicOnce) Write(data []byte) (int, error) {
	if !stream.panicked {
		stream.panicked = true
		panic("the output stream broke")
	}
	return len(data), nil
}

// A panic in main still delivers what was written to stderr before it. The test binary runs itself as the
// dispatcher, with --frozen and waiting, so the announcement and a line before it sit in stderr's buffer when
// the exec's Finish flushes stdout first, and stdout is a stream that panics there. Nothing else would flush
// stderr after that, so the lines arrive only through the show finishedExitCode defers. The child is a process
// of its own running this test alone, so the globals it sets are shared with no other test, and the test runs in
// parallel.
func TestAPanicDeliversWhatWasWrittenBeforeIt(test *testing.T) {
	test.Parallel()
	if os.Getenv(panicChildVariable) == "1" {
		// Ignored: Setenv fails only for a name holding "=" or a NUL, and this one holds neither. The child is a
		// process of its own, so the staged binary the dispatcher would exec, had it not panicked, plays the staged
		// cohere and exits cleanly, rather than this test binary running every test again.
		_ = os.Setenv(stagedCohereVariable, "1")
		fmt.Fprintln(streams.Errors, panicMarker)
		streams.Output = bufio.NewWriter(&panicOnce{})
		fmt.Fprintln(streams.Output, "held in the buffer until the exec")
		os.Args = []string{"cohere-dispatch", "--frozen"}
		main()
		return
	}
	executable, executableError := os.Executable()
	if executableError != nil {
		test.Fatal(executableError)
	}
	command := exec.Command(executable, "-test.run=^TestAPanicDeliversWhatWasWrittenBeforeIt$")
	module := writeFrozenModule(test)
	command.Dir = module
	command.Env = append(os.Environ(), panicChildVariable+"=1", "COHERE_BINARY=", "CI=", "COHERE_WAIT=1",
		dispatch.SourceVariable+"="+module)
	var stderr bytes.Buffer
	command.Stderr = &stderr
	if runError := command.Run(); runError == nil {
		test.Fatalf("the dispatcher that panics exited cleanly:\n%s", stderr.String())
	}
	text := stderr.String()
	panicAt := strings.Index(text, "panic: the output stream broke")
	if panicAt < 0 {
		test.Fatalf("the dispatcher did not panic where the test made it:\n%s", text)
	}
	before := text[:panicAt]
	if !strings.Contains(before, panicMarker) || !strings.Contains(before, "  hash:    "+stagedHash+"\n") {
		test.Fatalf("what was written to stderr before the panic did not arrive ahead of its report:\n%s", text)
	}
}
