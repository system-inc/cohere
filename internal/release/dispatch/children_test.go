package dispatch

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/testing/fixture_copy"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
)

// testChildVariable makes this test binary one of the children a test here starts, in the role it names, so the
// tests start no program but their own: a build tool and the compiler it starts (build_group_unix_test.go), and a
// tool that ends with a given exit code.
const testChildVariable = "COHERE_DISPATCH_TEST_CHILD"

// compilerLifetime bounds a stand-in compiler. It is the only cleanup a compiler that outlived its signal gets, since a
// test signals no process it did not start itself, and it is far longer than a test waits for one to end.
const compilerLifetime = 45 * time.Second

// TestMain runs the tests, or, run by the name git, the replayed git (recorded_git_test.go), or, started with
// testChildVariable set, the child that role names. The tests run with none of the machine's Go configuration, which
// every go command the launcher's builds start inherits: a Go cache of the process's own with no cache program, no
// `GOFLAGS` and no go env file (own_go_cache).
func TestMain(suite *testing.M) {
	if playsRecordedGit() {
		os.Exit(playGit(os.Args[1:]))
	}
	role := os.Getenv(testChildVariable)
	if role != "" {
		os.Exit(runTestChild(role, os.Args[1:]))
	}
	goCacheError := own_go_cache.Seal()
	if goCacheError != nil {
		// Ignored: standard error is the last place left to say it, and the exit code says it again.
		fmt.Fprintln(os.Stderr, goCacheError)
		os.Exit(2)
	}
	code := suite.Run()
	fixtureCopiesError := fixture_copy.Remove()
	if fixtureCopiesError != nil {
		// Ignored: the process exits with this line as its whole report, and a write to stderr that fails has nowhere
		// else to go.
		_, _ = fmt.Fprintln(os.Stderr, fixtureCopiesError)
		os.Exit(2)
	}

	os.Exit(code)
}

// playGit is the replayed git's whole life, printing its answer and returning the code git would exit with.
func playGit(arguments []string) int {
	answer, refusal := playRecordedGit(arguments)
	if refusal != nil {
		// Ignored: standard error is the last place left to say it, and the exit code says it again.
		fmt.Fprintln(os.Stderr, "recorded git:", refusal)
		return 128
	}
	if _, writeError := os.Stdout.Write(answer); writeError != nil {
		return 1
	}
	return 0
}

// runTestChild is a child's whole life, returning the code it exits with.
//
//   - "build-tool" starts a "compiler" in its own process group, the way `swift build` starts its compilers, hands it
//     the descriptor it was handed as its first extra file, says "launched" on its standard output, and waits for it.
//   - "compiler" writes a line to that descriptor, the sign it is running, and holds it open until it ends: a signal
//     ends it, and otherwise it ends after compilerLifetime.
//   - "exit" ends at once with the code in its first argument.
//   - "swift" and "failing-swift" are swift asked its version, run through a link named swift
//     (swift_version_test.go), exiting 0 and 1.
func runTestChild(role string, arguments []string) int {
	switch role {
	case "build-tool":
		held := os.NewFile(3, "lifeline")
		executable, executableError := os.Executable()
		if executableError != nil {
			// Ignored: standard error is the last place left to say it, and the exit code says it again.
			fmt.Fprintln(os.Stderr, executableError)
			return 1
		}
		compiler := exec.Command(executable)
		compiler.Env = append(os.Environ(), testChildVariable+"=compiler")
		compiler.ExtraFiles = []*os.File{held}
		if startError := compiler.Start(); startError != nil {
			// Ignored: standard error is the last place left to say it, and the exit code says it again.
			fmt.Fprintln(os.Stderr, startError)
			return 1
		}
		// The compiler holds its own copy, so it alone keeps the line open.
		// Ignored: a descriptor this child holds no longer is closed by its exit either way.
		held.Close()
		// Ignored: a parent that stopped reading has nothing left to be told, and the exit code says the rest.
		_, _ = os.Stdout.WriteString("launched\n")
		if waitError := compiler.Wait(); waitError != nil {
			return 1
		}
		return 0
	case "compiler":
		held := os.NewFile(3, "lifeline")
		if _, writeError := held.WriteString("started\n"); writeError != nil {
			return 1
		}
		time.Sleep(compilerLifetime)
		return 0
	case "exit":
		code, parseError := strconv.Atoi(arguments[0])
		if parseError != nil {
			return 2
		}
		return code
	case "swift":
		return playSwiftVersion(arguments, 0)
	case "failing-swift":
		return playSwiftVersion(arguments, 1)
	}
	// Ignored: standard error is the last place left to say it, and the exit code says it again.
	fmt.Fprintf(os.Stderr, "%s names no child this test binary plays: %q\n", testChildVariable, role)
	return 2
}

// testChild is this test binary, unstarted, set to play role with arguments.
func testChild(test *testing.T, role string, arguments ...string) *exec.Cmd {
	test.Helper()
	executable, executableError := os.Executable()
	if executableError != nil {
		test.Fatal(executableError)
	}
	command := exec.Command(executable, arguments...)
	command.Env = append(os.Environ(), testChildVariable+"="+role)
	return command
}
