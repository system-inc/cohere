package main

import (
	"errors"
	"os"
	"os/exec"
	"strconv"
	"testing"

	"github.com/system-inc/cohere/internal/testing/sealed_git"
)

// exitCodeVariable, set in a child of this package's test binary, makes the child exit with the code it holds before
// any test runs, so a test has a real *exec.ExitError of its own process's making and starts no other program
// (exitedWith).
const exitCodeVariable = "COHERE_DEV_TEST_EXIT_CODE"

// TestMain seals git's configuration before any test runs: the test binary links cohere-go, whose `git ls-files` at a
// go.work's root sets no environment of its own, so without this it reads the machine's global and system git
// configuration (sealed_git). A child exitedWith starts exits at once, after the seal, with the code it is handed,
// running no test. Then it hangs the process's pool from a home of its own (sealedPoolHome). Once every test has run,
// it removes that home and the wrapper the tests share (sharedWrapper).
func TestMain(suite *testing.M) {
	if sealError := sealed_git.Seal(); sealError != nil {
		panic(sealError)
	}
	if code, set := os.LookupEnv(exitCodeVariable); set {
		// Ignored: the parent writes the code with strconv.Itoa, so it is a number, and a 0 from a bad one fails the
		// parent's check of the error it gets.
		exit, _ := strconv.Atoi(code)
		os.Exit(exit)
	}
	poolHome, poolHomeError := sealedPoolHome()
	if poolHomeError != nil {
		panic(poolHomeError)
	}
	code := suite.Run()
	// Ignored: a temporary directory of this test binary's own, as the wrapper's below is.
	_ = os.RemoveAll(poolHome)
	if sharedWrapper.directory != "" {
		// Ignored: a temporary directory of this test binary's own, which costs only its space if it outlives the
		// run, and the run's verdict is already decided.
		_ = os.RemoveAll(sharedWrapper.directory)
	}
	os.Exit(code)
}

// sealedPoolHome makes a home of this test process's own, in a fresh temporary directory, and hangs the pool from it
// (homeVariable), whatever the run that started the process named, so a test that reaches the pool in its own process,
// as run does before it refuses an argument, reads and writes no pool but this one, never the person's live pool under
// their user cache directory, nor an integrate job's (#nxycmsy). A test about the machine's pool reaches it on
// purpose, and a child started with outsideThePool's environment finds the account's home as any run does.
func sealedPoolHome() (string, error) {
	home, temporaryError := os.MkdirTemp("", "cohere-dev-test-pool-")
	if temporaryError != nil {
		return "", temporaryError
	}
	return home, os.Setenv(homeVariable, home)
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
