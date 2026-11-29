package main

import (
	"errors"
	"os"
	"os/exec"
	"strconv"
	"testing"
)

// exitCodeVariable, set in a child of this package's test binary, makes the child exit with the code it holds before
// any test runs, so a test has a real *exec.ExitError of its own process's making and starts no other program
// (exitedWith).
const exitCodeVariable = "COHERE_DEV_TEST_EXIT_CODE"

// TestMain runs the package's tests, but in a child exitedWith starts, which exits at once with the code it is handed,
// running no test.
func TestMain(suite *testing.M) {
	if code, set := os.LookupEnv(exitCodeVariable); set {
		// Ignored: the parent writes the code with strconv.Itoa, so it is a number, and a 0 from a bad one fails the
		// parent's check of the error it gets.
		exit, _ := strconv.Atoi(code)
		os.Exit(exit)
	}
	os.Exit(suite.Run())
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
