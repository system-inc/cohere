package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/testing/fixture_copy"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
	"github.com/system-inc/cohere/internal/testing/sealed_git"
)

// exitCodeVariable, set in a child of this package's test binary, makes the child exit with the code it holds before
// any test runs, so a test has a real *exec.ExitError of its own process's making and starts no other program
// (exitedWith).
const exitCodeVariable = "COHERE_DEV_TEST_EXIT_CODE"

// gitWithoutMaintenance is the `GIT_CONFIG_PARAMETERS` TestMain sets, in git's own quoting: automatic maintenance and
// automatic garbage collection off. git 2.54's commit, and its fetch and merge, start a detached `git maintenance run
// --auto` that keeps writing into `.git` after the git that started it has returned, so a test's TempDir cleanup could
// find `.git/objects/info` filling while it removed it and fail the test (#hss44t2, #hszthcw). Every git a test starts
// with os.Environ() inherits it, and so does every git the steward it starts runs; a test that builds an environment
// from nothing and starts a git that writes adds `GIT_CONFIG_PARAMETERS=` followed by it.
const gitWithoutMaintenance = "'maintenance.auto'='false' 'gc.auto'='0'"

// TestMain seals git's configuration before any test runs: the test binary links cohere-go, whose `git ls-files` at a
// go.work's root sets no environment of its own, so without this it reads the machine's global and system git
// configuration (sealed_git). It turns git's automatic maintenance off for every git the tests start, once, here, so
// no test can forget it (gitWithoutMaintenance), replacing any `GIT_CONFIG_PARAMETERS` the run inherited, which a test
// never reads. A child exitedWith starts exits at once, after the seal, with the code it is handed,
// running no test, and a child started as a stand-in verdict-cache program serves as one and runs no test either
// (serveStandInVerdictCache). Then it hangs the process's pool from a home of its own (sealedPoolHome). Once every
// test has run, it removes that home and the wrapper the tests share (sharedWrapper).
//
// It seals the Swift toolchain too: swiftPathVariable names an empty directory of its own, so every budget this
// process and the steward it builds hand a test, and every integrate job they run, asks swift, xcode-select and
// xcrun on a path holding none and starts no toolchain of the machine's (the Go Square's review of #248). A test that
// asks a toolchain asks stand-ins on a path of its own.
//
// And it seals Go's: every go this process and its children start, the steward it builds among them, builds into a
// Go cache of the process's own with no cache program, and reads none of the machine's `GOFLAGS` and no go env file
// (own_go_cache). A box's cache program would serve them through itself, and a person's flags would change what they
// answer. A test about the runner's cache, the flags or the file sets its own.
func TestMain(suite *testing.M) {
	if sealError := sealed_git.Seal(); sealError != nil {
		panic(sealError)
	}
	if setError := os.Setenv("GIT_CONFIG_PARAMETERS", gitWithoutMaintenance); setError != nil {
		panic(setError)
	}
	if code, set := os.LookupEnv(exitCodeVariable); set {
		// Ignored: the parent writes the code with strconv.Itoa, so it is a number, and a 0 from a bad one fails the
		// parent's check of the error it gets.
		exit, _ := strconv.Atoi(code)
		os.Exit(exit)
	}
	if len(os.Args) == 4 && os.Args[1] == standInVerdictCacheArgument {
		os.Exit(serveStandInVerdictCache(os.Args[2], os.Args[3]))
	}
	goCacheError := own_go_cache.Seal()
	if goCacheError != nil {
		panic(goCacheError)
	}
	poolHome, poolHomeError := sealedPoolHome()
	if poolHomeError != nil {
		panic(poolHomeError)
	}
	noSwift, temporaryError := os.MkdirTemp("", "steward-no-swift-")
	if temporaryError != nil {
		panic(temporaryError)
	}
	if setError := os.Setenv(swiftPathVariable, noSwift); setError != nil {
		panic(setError)
	}
	code := suite.Run()
	fixtureCopiesError := fixture_copy.Remove()
	if fixtureCopiesError != nil {
		// Ignored: the process exits with this line as its whole report, and a write to stderr that fails has nowhere
		// else to go.
		_, _ = fmt.Fprintln(os.Stderr, fixtureCopiesError)
		os.Exit(2)
	}
	// Ignored: a temporary directory of this test binary's own, as the wrapper's below is.
	_ = os.RemoveAll(poolHome)
	if sharedWrapper.directory != "" {
		// Ignored: a temporary directory of this test binary's own, which costs only its space if it outlives the
		// run, and the run's verdict is already decided.
		_ = os.RemoveAll(sharedWrapper.directory)
	}
	// Ignored: an empty directory left behind costs a stray folder, never a verdict, and os.Exit runs no deferral.
	_ = os.Remove(noSwift)

	os.Exit(code)
}

// sealedPoolHome makes a home of this test process's own, in a fresh temporary directory, and hangs the pool from it
// (homeVariable), whatever the run that started the process named, so a test that reaches the pool in its own process,
// as run does before it refuses an argument, reads and writes no pool but this one, never the person's live pool under
// their user cache directory, nor an integrate job's (#nxycmsy). A test about the machine's pool reaches it on
// purpose, and a child started with outsideThePool's environment finds the account's home as any run does.
//
// The pool it makes has just looked at the Go cache: a fresh pool is due a trim, and the first in-process run to reach
// the end of its token would start os.Executable(), this test binary, as the trim, which reads no flag and so runs
// every test in the background with its output nowhere. claimCacheLook stamps the look, so none is due for the
// interval, longer than any run of this package.
func sealedPoolHome() (string, error) {
	home, temporaryError := os.MkdirTemp("", "steward-test-pool-")
	if temporaryError != nil {
		return "", temporaryError
	}
	if setError := os.Setenv(homeVariable, home); setError != nil {
		return home, setError
	}
	directory, poolDirectoryError := poolDirectory()
	if poolDirectoryError != nil {
		return home, poolDirectoryError
	}
	if !claimCacheLook(directory, time.Now()) {
		return home, fmt.Errorf("the sealed pool %s couldn't stamp its look at the Go cache", directory)
	}
	return home, nil
}

// exitedWith is the error a program that exited with code returns from Run: this test binary run again as a child
// that exits with it at once (TestMain).
func exitedWith(test *testing.T, code int) error {
	test.Helper()
	executable, executableError := os.Executable()
	if executableError != nil {
		test.Fatal(executableError)
	}
	child := exec.Command(executable)
	child.Env = append(os.Environ(), exitCodeVariable+"="+strconv.Itoa(code))
	runError := child.Run()
	if exited := (*exec.ExitError)(nil); !errors.As(runError, &exited) || exited.ExitCode() != code {
		test.Fatalf("the test binary asked to exit %d ended %v", code, runError)
	}
	return runError
}

// Every git a test starts runs with automatic maintenance and garbage collection off (gitWithoutMaintenance): in a
// fresh repository, read through os.Environ() as the tests start their git, sealed from the machine's configuration
// as they are, `maintenance.auto` is false and `gc.auto` is 0, set by TestMain and by nothing the repository holds.
func TestEveryTestGitRunsWithoutAutomaticMaintenance(test *testing.T) {
	test.Parallel()
	repository := test.TempDir()
	environment := append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	git := func(arguments ...string) string {
		test.Helper()
		command := exec.Command("git", arguments...)
		command.Dir, command.Env = repository, environment
		output, gitError := command.CombinedOutput()
		if gitError != nil {
			test.Fatalf("git %s: %v\n%s", strings.Join(arguments, " "), gitError, output)
		}
		return strings.TrimSpace(string(output))
	}
	git("init", "-q", "-b", "main")
	for name, want := range map[string]string{"maintenance.auto": "false", "gc.auto": "0"} {
		if got := git("config", "--get", name); got != want {
			test.Errorf("a test's git reads %s as %q, want %q", name, got, want)
		}
	}
}
