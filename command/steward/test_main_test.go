package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/testing/sealed_git"
)

// testParallelism is how many of this package's tests run at once when the run names no -test.parallel of its own
// (widenTestParallelism). Its tests wait on child processes, git, bash and a steward verify subprocess, far more than
// on Go threads, so the pool token's `GOMAXPROCS=2`, which go's -test.parallel defaults to, left the binary running
// two at a time while the machine idled: on Kirk's Mac at a load of 17 to 26, 663 s of tests took a 336.7 s wall, a
// ratio of 1.97, and -parallel 8 under the same token ran a 12-test sample of integrate jobs in 12.3 s against 42.8 s
// (#stewtest). The token still bounds each child's threads, each go command's -p, and the tests' own Go work.
const testParallelism = 8

// exitCodeVariable, set in a child of this package's test binary, makes the child exit with the code it holds before
// any test runs, so a test has a real *exec.ExitError of its own process's making and starts no other program
// (exitedWith).
const exitCodeVariable = "COHERE_DEV_TEST_EXIT_CODE"

// TestMain seals git's configuration before any test runs: the test binary links cohere-go, whose `git ls-files` at a
// go.work's root sets no environment of its own, so without this it reads the machine's global and system git
// configuration (sealed_git). A child exitedWith starts exits at once, after the seal, with the code it is handed,
// running no test. Then it hangs the process's pool from a home of its own (sealedPoolHome). Once every test has run,
// it removes that home and the wrapper the tests share (sharedWrapper).
//
// It runs testParallelism of the tests at once, unless the run named -test.parallel (widenTestParallelism).
//
// It seals the Swift toolchain too: swiftPathVariable names an empty directory of its own, so every budget this
// process and the steward it builds hand a test, and every integrate job they run, asks swift, xcode-select and
// xcrun on a path holding none and starts no toolchain of the machine's (the Go Square's review of #248). A test that
// asks a toolchain asks stand-ins on a path of its own.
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
	noSwift, temporaryError := os.MkdirTemp("", "steward-no-swift-")
	if temporaryError != nil {
		panic(temporaryError)
	}
	if setError := os.Setenv(swiftPathVariable, noSwift); setError != nil {
		panic(setError)
	}
	flag.Parse()
	if widenError := widenTestParallelism(flag.CommandLine); widenError != nil {
		panic(widenError)
	}
	code := suite.Run()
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

// widenTestParallelism sets flags' `test.parallel`, parsed, to testParallelism when the command line didn't name it
// and its default, the process's `GOMAXPROCS`, is less: a -parallel the run names always wins, and so does a wider
// default.
func widenTestParallelism(flags *flag.FlagSet) error {
	named := false
	flags.Visit(func(set *flag.Flag) { named = named || set.Name == "test.parallel" })
	parallel := flags.Lookup("test.parallel")
	if named || parallel == nil {
		return nil
	}
	if current, parseError := strconv.Atoi(parallel.Value.String()); parseError != nil || current >= testParallelism {
		return parseError
	}
	return flags.Set("test.parallel", strconv.Itoa(testParallelism))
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

// The package's tests run testParallelism at once when the run names no -test.parallel (#stewtest): the live flag reads
// at least that unless the run named one, and the widening, read alone, leaves a -parallel the command line named, or a
// default already wider, as it found it.
func TestTheTestWidthIsWidenedUnlessTheRunNamesOne(test *testing.T) {
	test.Parallel()
	named := false
	flag.Visit(func(set *flag.Flag) { named = named || set.Name == "test.parallel" })
	live := flag.Lookup("test.parallel")
	if live == nil {
		test.Fatal("the test binary has no test.parallel flag")
	}
	if running, parseError := strconv.Atoi(live.Value.String()); !named && (parseError != nil ||
		running < testParallelism) {
		test.Errorf("the run named no -test.parallel and runs %s tests at once, want at least %d (%v)",
			live.Value.String(), testParallelism, parseError)
	}
	for _, row := range []struct {
		name      string
		arguments []string
		fallback  int
		want      string
	}{
		{"no -parallel named under a narrower default", nil, 2, strconv.Itoa(testParallelism)},
		{"a -parallel named", []string{"-test.parallel=3"}, 2, "3"},
		{"a wider default", nil, testParallelism + 4, strconv.Itoa(testParallelism + 4)},
	} {
		flags := flag.NewFlagSet(row.name, flag.ContinueOnError)
		flags.Int("test.parallel", row.fallback, "")
		if parseError := flags.Parse(row.arguments); parseError != nil {
			test.Fatal(parseError)
		}
		if widenError := widenTestParallelism(flags); widenError != nil {
			test.Fatalf("%s: %v", row.name, widenError)
		}
		if said := flags.Lookup("test.parallel").Value.String(); said != row.want {
			test.Errorf("%s: test.parallel reads %s, want %s", row.name, said, row.want)
		}
	}
}
