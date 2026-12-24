//go:build !windows

package driver

import (
	"fmt"
	"os"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// heldTableLock takes directory's lock as a run about to write does, and returns its release.
func heldTableLock(test *testing.T, directory string) func() {
	test.Helper()
	release, isHeld := holdTableLock(directory, time.Second)
	if !isHeld {
		test.Fatal("nobody holds the lock, and it was not taken")
	}
	return release
}

// A run that reads the table waits while another run holds its lock, and reads the moment the lock is
// released. Without the hold the wait returns at once, which is what makes the wait here mean something.
func TestARunReadingTheTableWaitsForTheWriter(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	release, taken := holdTableReadLock(directory, time.Second)
	release()
	if !taken {
		test.Fatal("with nobody holding the lock the read lock was not taken")
	}

	releaseWriter := heldTableLock(test, directory)
	finished := make(chan bool)
	go func() {
		release, taken := holdTableReadLock(directory, time.Minute)
		release()
		finished <- taken
	}()
	select {
	case <-finished:
		test.Fatal("the read lock was taken while the writer still held the lock")
	case <-time.After(200 * time.Millisecond):
	}
	releasedAt := time.Now()
	releaseWriter()
	select {
	case taken := <-finished:
		if !taken {
			test.Error("the read lock reported giving up, though the writer released well inside the bound")
		}
		test.Logf("read %s after the release", time.Since(releasedAt))
	case <-time.After(time.Minute):
		test.Fatal("the read lock was not taken after the writer released it")
	}
}

// A writer waits for a reader holding the lock shared, so no file is renamed under a read in progress.
func TestAWriterWaitsForAReader(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	releaseReader, taken := holdTableReadLock(directory, time.Second)
	if !taken {
		test.Fatal("the read lock was not taken")
	}
	written := make(chan bool, 1)
	go func() {
		release, isHeld := holdTableLock(directory, time.Minute)
		release()
		written <- isHeld
	}()
	select {
	case <-written:
		test.Fatal("the writer took the lock while a reader held it")
	case <-time.After(200 * time.Millisecond):
	}
	releaseReader()
	select {
	case isHeld := <-written:
		if !isHeld {
			test.Error("the writer gave up, though the reader let go well inside the bound")
		}
	case <-time.After(time.Minute):
		test.Fatal("the writer did not take the lock after the reader released it")
	}
}

// A writer that never finishes costs the next run its bound, and the run goes ahead. The writer holds the lock
// until the test ends, so a lock that never gave up would never return here, a hang go test's -timeout
// fails. Only the floor is timed: load lengthens a wait and never shortens it.
func TestAStuckWriterCostsTheNextRunItsBound(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	release := heldTableLock(test, directory)
	defer release()
	for name, hold := range map[string]func(string, time.Duration) (func(), bool){
		"read": holdTableReadLock, "write": holdTableLock,
	} {
		start := time.Now()
		if releaseNext, isHeld := hold(directory, 100*time.Millisecond); isHeld {
			releaseNext()
			test.Fatalf("the next run may %s while the writer still holds the lock", name)
		}
		if waited := time.Since(start); waited < 100*time.Millisecond {
			test.Errorf("a run about to %s gave up after %s, inside its bound of 100ms", name, waited)
		}
	}
}

// A lone run, with a lock file left by an earlier run and nobody holding it, pays an open and a lock. The middle one of
// a thousand is held to the bound, which is under the pause between two asks (lockTable): one made to wait even once
// is over it, and a busy machine, which holds up some of the thousand for longer than that, leaves the middle one be.
// Not parallel: it times lock round trips in microseconds, which tests competing for the CPU in parallel would
// stretch
func TestALoneRunPaysAlmostNothingToWait(test *testing.T) {
	directory := test.TempDir()
	heldTableLock(test, directory)()
	if _, statError := os.Stat(tableLockPath(directory)); statError != nil {
		test.Fatalf("the writer left no lock file, so this measures the missing-file path: %v", statError)
	}
	const rounds = 1000
	took := make([]time.Duration, rounds)
	for round := range took {
		start := time.Now()
		release, taken := holdTableReadLock(directory, tableWriterWait)
		if !taken {
			test.Fatal("the read lock gave up with nobody holding it")
		}
		release()
		took[round] = time.Since(start)
	}
	slices.Sort(took)
	middle := took[rounds/2]
	test.Logf("%s for the middle one of %d lone runs", middle, rounds)
	if middle > time.Millisecond {
		test.Errorf("a lone run's lock costs %s, want microseconds", middle)
	}
}

// The lock makes the table's files whole against each other (#45ekc65). A writer replaces a run and then,
// after a pause, the findings recorded beside it, both naming the same write; a reader reads both under the
// shared lock and must never see one write's run beside another's findings. Run under -race, so the
// goroutines' sharing is checked too. Without the reader's lock the pause between the two renames is where
// it sees them disagree, and this test fails. The writer goes on past its fewest writes until the reader has read
// beside it often enough to tell, however long a busy machine takes over that, up to a minute.
// Not parallel: its reader and writer poll one lock against each other, which tests competing for the CPU in
// parallel would only draw out
func TestAReaderNeverSeesOneWritersRunBesideAnothersFindings(test *testing.T) {
	directory := test.TempDir()
	identity := cacheTableIdentity(testInvocation)
	const fewestWrites = 60
	const fewestReads = 30
	marker := func(index int) string { return fmt.Sprintf("write %d", index) }

	done := make(chan struct{})
	writerError := make(chan error, 1)
	// reads counts the reads that saw both files, and writes is the writer's own until done is closed.
	var reads atomic.Int64
	writes := 0
	deadline := time.Now().Add(time.Minute)
	go func() {
		defer close(done)
		for ; writes < fewestWrites || reads.Load() < fewestReads && time.Now().Before(deadline); writes++ {
			release, _ := holdTableLock(directory, 10*time.Second)
			table := program.NewCacheTable()
			table.Runs["--no-fix"] = &program.RunCache{Key: marker(writes)}
			table.Findings = &program.LintCache{Key: program.HashRuleSet([]string{marker(writes)})}
			writeCacheTableError := program.WriteCacheTable(
				directory,
				table,
				identity,
				program.CacheTableSections{Runs: []string{"--no-fix"}},
				program.PathAnchor{},
			)
			time.Sleep(2 * time.Millisecond)
			if writeCacheTableError == nil {
				writeCacheTableError = program.WriteCacheTable(
					directory,
					table,
					identity,
					program.CacheTableSections{Findings: true},
					program.PathAnchor{},
				)
			}
			release()
			if writeCacheTableError != nil {
				writerError <- writeCacheTableError
				return
			}
			// Runs are never back to back with no gap at all, and flock is not fair: a writer retaking the lock
			// the instant it let go would starve the reader, which polls.
			time.Sleep(3 * time.Millisecond)
		}
	}()

	disagreements := 0
	for reading := true; reading; {
		select {
		case <-done:
			reading = false
		default:
		}
		release, _ := holdTableReadLock(directory, 10*time.Second)
		// Ignored: a table not read, before the first write or for any other reason, holds neither file and is
		// skipped below, and a reader that never reads fails the test on its count of reads.
		table, _ := program.ReadCacheTable(
			directory,
			identity,
			program.CacheTableSections{Runs: []string{"--no-fix"}, Findings: true},
			program.PathAnchor{},
		)
		release()
		run := table.Runs["--no-fix"]
		if run == nil || table.Findings == nil {
			continue
		}
		reads.Add(1)
		if table.Findings.Key != program.HashRuleSet([]string{run.Key}) {
			disagreements++
		}
	}
	select {
	case writeError := <-writerError:
		test.Fatalf("writing: %v", writeError)
	default:
	}
	if reads.Load() < fewestReads {
		test.Fatalf(
			"only %d reads saw both files across %d writes, so the reader barely overlapped the writer",
			reads.Load(),
			writes,
		)
	}
	if disagreements > 0 {
		test.Errorf("%d of %d reads saw a run beside findings from another write", disagreements, reads.Load())
	}
}
