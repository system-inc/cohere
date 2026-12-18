package main

import (
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/testing/go_telemetry"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
)

// A run with `HOME` set to a scratch directory still uses the machine's pool, the one under the account's own
// home, so it waits its turn with everyone else's and starts no trim of its own (#d0x1fhp). test's closing
// gate set `HOME` to a scratch directory with the go cache passed through, and ran in a pool of its own.
// Status reads the same poolDirectory every token is taken from, and names it. An account whose home in the user
// database can't be written, /var/empty in an integrate job's sandbox on Shackler (J-5xseq90), has no machine's pool to
// make, so the test skips there, naming the home.
func TestARunUnderAScratchHomeUsesTheMachinesPool(test *testing.T) {
	test.Parallel()
	account, currentError := user.Current()
	if currentError != nil {
		test.Fatal(currentError)
	}
	if poolError := poolCanBeMade(account.HomeDir); poolError != nil {
		test.Skipf("the account's home in the user database, %s, can't be written, so the machine's pool can't be "+
			"made there: %v", account.HomeDir, poolError)
	}
	wrapper := cohereDevBinary(test)
	scratch := scratchHome(test)
	status := exec.Command(wrapper, "status")
	status.Env = append(outsideThePool(os.Environ()), "HOME="+scratch)
	output, outputError := status.CombinedOutput()
	if outputError != nil {
		test.Fatalf("steward status: %v\n%s", outputError, output)
	}
	machine := filepath.Join(userCacheDirectoryIn(account.HomeDir), "cohere", "test-slots")
	if !strings.Contains(string(output), "("+machine+")") {
		test.Errorf("under a scratch home the pool is not the machine's, %s:\n%s", machine, output)
	}
	if _, statError := os.Stat(filepath.Join(userCacheDirectoryIn(scratch), "cohere")); !os.IsNotExist(statError) {
		test.Errorf("a scratch home grew a pool of its own (%v)", statError)
	}
}

// stampTime is the stamp's time, or the zero time when it couldn't be read.
func stampTime(stamp os.FileInfo) time.Time {
	if stamp == nil {
		return time.Time{}
	}
	return stamp.ModTime()
}

// A test that reaches the pool in its own process reaches the process's own, never the person's live pool under the
// account's user cache directory, and the process's home is its own, under the temporary directory (#nxycmsy).
// TestTheFastTierRefusesCountOnce is such a test: run makes the pool's directory before it refuses `-count=1`. It runs
// here as a child of this test binary, and its test log must name a pool and none under the account's home. Go logs a
// test's reads only from m.Run on, so a read before it, at package level or early in TestMain, would never show
// there: the child is handed a pool home of the test's in place of the run's, which TestMain replaces with its own, so
// a read made before that lands in the test's home, which must stay empty. Nor is the process's own pool due a trim,
// which would start this test binary as the trim (sealedPoolHome).
func TestATestReachesAPoolOfItsProcesssOwn(test *testing.T) {
	test.Parallel()
	if home := os.Getenv(homeVariable); !strings.HasPrefix(home, os.TempDir()) {
		test.Errorf("this process's pool hangs from %q, not a home of its own under %s", home, os.TempDir())
	}
	directory, poolDirectoryError := poolDirectory()
	if poolDirectoryError != nil {
		test.Fatal(poolDirectoryError)
	}
	if claimCacheLook(directory, time.Now()) {
		test.Errorf("this process's pool %s was due a trim, which would start the test binary as one", directory)
	}
	// Nor is it due later in a long run: the look is stamped ahead of any, not only within the trim's interval, which
	// this package's run outlasted at a load of 60 (#816n907).
	stamp, stampError := os.Stat(filepath.Join(directory, cacheLookStamp))
	if stampError != nil || time.Until(stamp.ModTime()) < time.Hour {
		test.Errorf(
			"this process's pool's look at the Go cache is stamped at %v (%v), want an hour or more ahead, so no "+
				"run of this package, however long, finds it due",
			stampTime(stamp),
			stampError,
		)
	}
	account, currentError := user.Current()
	if currentError != nil {
		test.Fatal(currentError)
	}
	executable, executableError := os.Executable()
	if executableError != nil {
		test.Fatal(executableError)
	}
	log := filepath.Join(test.TempDir(), "testlog.txt")
	child := exec.Command(executable, "-test.run=^TestTheFastTierRefusesCountOnce$", "-test.testlogfile="+log)
	beforeTestMain := test.TempDir()
	child.Env = append(outsideThePool(os.Environ()), homeVariable+"="+beforeTestMain)
	if output, runError := child.CombinedOutput(); runError != nil {
		test.Fatalf("the fast tier's refusal, run alone: %v\n%s", runError, output)
	}
	if entries, readDirectoryError := os.ReadDir(beforeTestMain); readDirectoryError != nil || len(entries) > 0 {
		test.Errorf("the child reached a pool before TestMain hung its own (%v): %s holds %v", readDirectoryError,
			beforeTestMain, entries)
	}
	contents, readError := os.ReadFile(log)
	if readError != nil {
		test.Fatal(readError)
	}
	live := filepath.Join(userCacheDirectoryIn(account.HomeDir), "cohere")
	reached := false
	for line := range strings.SplitSeq(string(contents), "\n") {
		_, path, _ := strings.Cut(line, " ")
		if strings.HasPrefix(path, live+string(filepath.Separator)) || path == live {
			test.Errorf("a test in its own process read the live pool: %s", line)
		}
		reached = reached || strings.HasSuffix(path, filepath.Join("cohere", "test-slots"))
	}
	// A child that reached no pool at all would pass for the wrong reason.
	if !reached {
		test.Errorf("the fast tier's refusal reached no pool, so its log proves nothing:\n%s", contents)
	}
}

// poolCanBeMade says why the machine's pool can't be made under home, nil when it can: it makes the pool's directory,
// as poolDirectory does for any run, so the answer is the run's own.
func poolCanBeMade(home string) error {
	return os.MkdirAll(filepath.Join(userCacheDirectoryIn(home), "cohere", "test-slots"), 0o755)
}

// The skip's condition: a home that can't be written can't hold the machine's pool, and one that can holds it.
func TestAPoolCanBeMadeOnlyUnderAHomeThatCanBeWritten(test *testing.T) {
	test.Parallel()
	if runtime.GOOS == "windows" {
		test.Skip("a directory's mode bits don't keep its owner from writing it on windows")
	}
	if os.Geteuid() == 0 {
		test.Skip("root writes a directory whatever its mode bits say")
	}
	readOnly := test.TempDir()
	if chmodError := os.Chmod(readOnly, 0o555); chmodError != nil {
		test.Fatal(chmodError)
	}
	// Writable again before the test's cleanup removes it.
	test.Cleanup(func() {
		if chmodError := os.Chmod(readOnly, 0o755); chmodError != nil {
			test.Error(chmodError)
		}
	})
	if poolError := poolCanBeMade(readOnly); poolError == nil {
		test.Errorf("a pool was made under the home %s, which can't be written", readOnly)
	}
	if poolError := poolCanBeMade(test.TempDir()); poolError != nil {
		test.Errorf("no pool was made under a home that can be written: %v", poolError)
	}
}

// A trim refuses a cache outside the user cache directory its pool lives in, since holding that pool keeps
// out none of the builds reading it: it removes nothing, and says so in its pool's log (#d0x1fhp). The setup
// is test's from 04:44: a scratch `HOME`, and a go cache passed in from elsewhere. With the cache beside the
// pool, the trim tests trim under the same scratch `HOME`, so this is the refusal's half of both ways.
func TestATrimRefusesACacheItsPoolDoesNotGuard(test *testing.T) {
	test.Parallel()
	if runtime.GOOS == "windows" {
		test.Skip("the trim holds tokens, a Unix lock")
	}
	wrapper := cohereDevBinary(test)
	home := test.TempDir()
	slots := filepath.Join(userCacheDirectoryIn(home), "cohere", "test-slots")
	if createDirectoryError := os.MkdirAll(slots, 0o755); createDirectoryError != nil {
		test.Fatal(createDirectoryError)
	}
	// Elsewhere: not under the pool home's user cache directory.
	cache := test.TempDir()
	if writeError := os.WriteFile(
		filepath.Join(cache, "README"),
		[]byte("This directory holds cached build artifacts from the Go build system.\n"),
		0o644,
	); writeError != nil {
		test.Fatal(writeError)
	}
	for index := 0; index < 10; index++ {
		path := filepath.Join(
			cache,
			fmt.Sprintf("%02x", index),
			fmt.Sprintf("%02x%s-d", index, strings.Repeat("a", 62)),
		)
		if createDirectoryError := os.MkdirAll(filepath.Dir(path), 0o755); createDirectoryError != nil {
			test.Fatal(createDirectoryError)
		}
		if writeError := os.WriteFile(path, make([]byte, 1024), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
		old := time.Now().Add(-3 * time.Hour)
		if changeTimesError := os.Chtimes(path, old, old); changeTimesError != nil {
			test.Fatal(changeTimesError)
		}
	}
	scratch := scratchHome(test)
	trim := exec.Command(wrapper, trimCacheVerb)
	trim.Env = append(own_go_cache.Environment(outsideThePool(os.Environ()), cache), homeVariable+"="+home,
		"HOME="+scratch, tokensVariable+"=2", cacheCapVariable+"="+strconv.FormatFloat(6*1024.0/(1<<30), 'g', -1, 64))
	output, outputError := trim.CombinedOutput()
	if exited, ok := outputError.(*exec.ExitError); !ok || exited.ExitCode() != 2 {
		test.Errorf("the trim of a cache its pool does not guard did not exit 2 (%v):\n%s", outputError, output)
	}
	remaining := 0
	walkError := filepath.WalkDir(cache, func(path string, entry os.DirEntry, pathError error) error {
		if pathError == nil && !entry.IsDir() && entry.Name() != "README" {
			remaining++
		}
		return pathError
	})
	if walkError != nil {
		test.Fatalf("counting the cache's entries: %v", walkError)
	}
	if remaining != 10 {
		test.Errorf("the trim removed entries from a cache its pool does not guard: %d of 10 left", remaining)
	}
	log := readMaybeMissing(test, filepath.Join(slots, "gocache-trim.log"))
	if !strings.Contains(
		string(log),
		"not trimmed: the Go build cache "+cache+" is outside "+userCacheDirectoryIn(home),
	) {
		test.Errorf("the pool's log does not say why the cache was not trimmed:\n%s", log)
	}
	if _, statError := os.Stat(filepath.Join(userCacheDirectoryIn(scratch), "cohere")); !os.IsNotExist(statError) {
		test.Errorf("the trim made a pool under the scratch home (%v)", statError)
	}
}

// scratchHome is a home of nothing, for `HOME` in a run that must not follow it. Go's telemetry is off in it
// (go_telemetry): a go command run beneath it counts into its home, and the background writer raced the test's
// cleanup ("directory not empty", one run in three).
func scratchHome(test *testing.T) string {
	test.Helper()
	return go_telemetry.OffHome(test)
}
