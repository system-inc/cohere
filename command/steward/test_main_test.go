package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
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

// TestMain first serves as a stand-in swift when it was started as one (servedSwiftStandIn), before anything else, and
// runs no test. Otherwise it seals git's configuration before any test runs: the test binary links cohere-go, whose
// `git ls-files` at a go.work's root sets no environment of its own, so without this it reads the machine's global and
// system git configuration (sealed_git), and the seal runs every git the tests start without automatic maintenance. A
// child exitedWith starts exits at once, after the seal, with the code it is handed, running no test, and a child
// started as a stand-in verdict-cache program serves as one and runs no test either (serveStandInVerdictCache). Then it
// hangs the process's pool from a home of its own (sealedPoolHome). Once every test has run, it removes that home and
// the wrapper the tests share (sharedWrapper). Before that, a run whose tests passed is held to its shard's reads
// (heldToItsShard).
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
//
// And it seals the temporary folder's sweep: goWorkFolderVariable names an empty directory of its own, so a steward
// the tests start as the trim, which sweeps dead go-build folders first, never sweeps the machine's (go_work_sweep.go).
func TestMain(suite *testing.M) {
	if code, served := servedSwiftStandIn(); served {
		os.Exit(code)
	}
	if sealError := sealed_git.Seal(); sealError != nil {
		panic(sealError)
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
	noGoWork, temporaryError := os.MkdirTemp("", "steward-no-go-work-")
	if temporaryError != nil {
		panic(temporaryError)
	}
	if setError := os.Setenv(goWorkFolderVariable, noGoWork); setError != nil {
		panic(setError)
	}
	code := heldToItsShard(suite.Run(), os.Stderr)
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
	// Ignored: as the empty directory above is.
	_ = os.Remove(noGoWork)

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
// every test in the background with its output nowhere. claimCacheLook stamps the look, and the stamp is moved a day
// ahead, so none is due while this package runs, however long: the interval alone, ten minutes, was shorter than the
// package's 1,758 s at a load of 60 on Dec 17, and TestATestReachesAPoolOfItsProcesssOwn found the pool due (#816n907).
// sealedPoolLookAhead is how far ahead the sealed pool's look at the Go cache is stamped, longer than any run of this
// package.
const sealedPoolLookAhead = 24 * time.Hour

func sealedPoolHome() (string, error) {
	home, temporaryError := os.MkdirTemp("", "steward-test-pool-")
	if temporaryError != nil {
		return "", temporaryError
	}
	if setError := os.Setenv(homeVariable, home); setError != nil {
		return home, setError
	}
	// No floor, so a test's pool runs as many jobs as its tokens however full the machine's disk is.
	if setError := os.Setenv(freeFloorVariable, "0"); setError != nil {
		return home, setError
	}
	directory, poolDirectoryError := poolDirectory()
	if poolDirectoryError != nil {
		return home, poolDirectoryError
	}
	now := time.Now()
	if !claimCacheLook(directory, now) {
		return home, fmt.Errorf("the sealed pool %s couldn't stamp its look at the Go cache", directory)
	}
	ahead := now.Add(sealedPoolLookAhead)
	if chtimesError := os.Chtimes(filepath.Join(directory, cacheLookStamp), ahead, ahead); chtimesError != nil {
		return home, fmt.Errorf("moving the sealed pool's look at the Go cache ahead: %w", chtimesError)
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
