//go:build unix

package main

import (
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	treestamp "github.com/system-inc/steward-go/source/tree"
)

// keptStampSettled settles repository's checkout onto its `HEAD` as a kept tree's move settles one, the hash under a
// clock an hour on, so every file the fixture wrote moments ago that holds its blob's bytes is proven and only what
// the test changed before it is left for the checkout to write, and returns what the settle carries to the stamp.
func keptStampSettled(test *testing.T, reader gitReader, repository string) keptSettled {
	test.Helper()
	settled, doubt := settleWorkingFiles(reader, &copyTimes{}, keptCheckout{place: repository, commit: "HEAD"},
		keptIndexLater, giveTreeBack)
	if doubt != "" {
		test.Fatalf("the settle doubted: %s", doubt)
	}
	return settled
}

// keptStampNoSleep is the stamp's sleep for a pass that must never wait: one whose recency refusal is waived, or one
// that must doubt before it waits.
func keptStampNoSleep(test *testing.T) func(time.Duration) {
	return func(wait time.Duration) {
		test.Errorf("the stamp asked to sleep %v, where it must never wait", wait)
	}
}

// A file the checkout wrote, rewritten before the stamp with bytes of its own size that aren't the merge's and its
// modification time put back, so only a hash can tell, has the stamp doubt the tree, naming it, so the job copies it
// afresh, the stamp put on it before its hash going with it. The stamp's clock is real, its recency refusal waived, so
// only the hash decides. Left alone, the same file is stamped with its blob's time, the root with its names' and
// `.git` with treestamp.GitEntryTime.
func TestAFileRewrittenAfterTheCheckoutHasTheTreeCopiedAfresh(test *testing.T) {
	test.Parallel()
	for _, rewritten := range []bool{false, true} {
		repository, git, reader := keptIndexRepository(test)
		same := filepath.Join(repository, "same.txt")
		writeFixtureFile(test, same, "sane\n")
		settled := keptStampSettled(test, reader, repository)
		if rewritten {
			keptRewrite(test, same)
		}
		job := &integrateJobRun{tree: repository}
		stampError := job.stampMovedTrees("", []keptSettled{settled}, true, keptStampSeams{now: time.Now,
			sleep: keptStampNoSleep(test)})
		if rewritten {
			want := "1 tracked file(s) differ from the merge's after its checkout: same.txt"
			if stampError == nil || stampError.Error() != want {
				test.Errorf("the stamp of a tree whose same.txt was rewritten after its checkout said %v, not %q",
					stampError, want)
			}
			continue
		}
		if stampError != nil {
			test.Fatalf("the stamp of a tree left alone doubted it: %v", stampError)
		}
		stamp, timeError := treestamp.ObjectTime(keptIndexBlob(test, repository, git, "same.txt").id)
		if timeError != nil {
			test.Fatal(timeError)
		}
		stamps, directoriesError := treestamp.DirectoryTimes(settled.listing)
		if directoriesError != nil {
			test.Fatal(directoriesError)
		}
		stamped := map[string]time.Time{"same.txt": stamp, ".": stamps["."], ".git": treestamp.GitEntryTime()}
		for path, want := range stamped {
			if information, statError := os.Lstat(filepath.Join(repository, path)); statError != nil ||
				!information.ModTime().Equal(want) {
				test.Errorf("%s isn't at its stamp %v after the stamp: %v", path, want, statError)
			}
		}
	}
}

// A file the checkout wrote, rewritten once its hash is done with bytes of its own size that aren't the merge's, is
// never left at its blob's stamp, though its proof passed: the stamp came before the hash, so the write moves the
// file's modification time off it, and Go's test cache, which replays a result only for files at the size and time
// they had, reads it as changed. Stamped after its hash, the write would be stamped over, and the file trusted at its
// blob's time with bytes nothing hashed. The stamp's clock is real, its recency refusal waived, as a job whose account
// is quiet runs it.
func TestAFileRewrittenAfterItsHashIsNeverAtItsStamp(test *testing.T) {
	test.Parallel()
	repository, git, reader := keptIndexRepository(test)
	same := filepath.Join(repository, "same.txt")
	writeFixtureFile(test, same, "sane\n")
	settled := keptStampSettled(test, reader, repository)
	stamp, timeError := treestamp.ObjectTime(keptIndexBlob(test, repository, git, "same.txt").id)
	if timeError != nil {
		test.Fatal(timeError)
	}
	var rewrites atomic.Int64
	hashed := func(path string) {
		rewrites.Add(1)
		writeFixtureFile(test, path, "sane\n")
	}
	job := &integrateJobRun{tree: repository}
	if stampError := job.stampMovedTrees("", []keptSettled{settled}, true, keptStampSeams{hashed: hashed,
		now: time.Now, sleep: keptStampNoSleep(test)}); stampError != nil {
		test.Fatalf("the stamp doubted the tree, though same.txt held its blob's bytes when it was hashed: %v",
			stampError)
	}
	contents, readError := os.ReadFile(same)
	if readError != nil {
		test.Fatal(readError)
	}
	if rewrites.Load() != 1 || string(contents) != "sane\n" {
		test.Fatalf("same.txt was rewritten %d times once hashed, not once, and holds %q", rewrites.Load(), contents)
	}
	if information, statError := os.Lstat(same); statError != nil || information.ModTime().Equal(stamp) {
		test.Errorf("same.txt, rewritten once its hash was done, is at its blob's stamp %v, trusted with bytes "+
			"nothing hashed: %v", stamp, statError)
	}
}

// The stamp hashes only what the settle's hash left unproven, the files its checkout wrote: here three of 65, each
// hashed once, and every file it hashes is one of them.
func TestTheStampHashesOnlyWhatTheCheckoutWrote(test *testing.T) {
	test.Parallel()
	repository, _, reader := keptIndexBulkRepository(test)
	for _, index := range []int{3, 31, 60} {
		path := keptIndexBulkPath(repository, index)
		contents, readError := os.ReadFile(path)
		if readError != nil {
			test.Fatal(readError)
		}
		contents[0] = 'B'
		writeFixtureFile(test, path, string(contents))
	}
	settled := keptStampSettled(test, reader, repository)
	unproven := map[string]bool{}
	for _, entry := range settled.entries {
		if !entry.proven && entry.blob.mode != 0o160000 && entry.blob.mode != 0o120000 {
			unproven[filepath.Join(repository, filepath.FromSlash(entry.blob.path))] = true
		}
	}
	var hashed atomic.Int64
	var stray atomic.Value
	between := func(path string) {
		hashed.Add(1)
		if !unproven[path] {
			stray.Store(path)
		}
	}
	job := &integrateJobRun{tree: repository}
	if stampError := job.stampMovedTrees("", []keptSettled{settled}, true, keptStampSeams{between: between,
		now: time.Now, sleep: keptStampNoSleep(test)}); stampError != nil {
		test.Fatalf("the stamp doubted: %v", stampError)
	}
	if len(unproven) != 3 || hashed.Load() != int64(len(unproven)) || stray.Load() != nil {
		test.Errorf("the stamp hashed %d files, one of them %v outside the set, and the settle left %d unproven, not 3",
			hashed.Load(), stray.Load(), len(unproven))
	}
}

// With its recency refusal standing, the stamp stamps what the checkout wrote and asks to sleep until its newest change
// time is the refusal's second old, before it hashes any file, then proves them all; with the refusal waived it never
// sleeps, and proves them all the same.
func TestTheStampWaitsTheSecondOnlyWhenItsRefusalStands(test *testing.T) {
	test.Parallel()
	for _, waived := range []bool{false, true} {
		repository, _, reader := keptIndexRepository(test)
		writeFixtureFile(test, filepath.Join(repository, "same.txt"), "sane\n")
		settled := keptStampSettled(test, reader, repository)
		var hashed atomic.Int64
		waits, hashedBefore := []time.Duration{}, []int64{}
		// The clock stands at the moment the checkout wrote the file and only the sleep moves it, so the second is
		// never up before the stamp asks, however long the machine took to get there.
		written := statusOf(test, filepath.Join(repository, "same.txt"))
		clock := time.Unix(written.changed.Unix())
		sleep := func(wait time.Duration) {
			waits, hashedBefore = append(waits, wait), append(hashedBefore, hashed.Load())
			clock = clock.Add(wait)
		}
		job := &integrateJobRun{tree: repository}
		if stampError := job.stampMovedTrees("", []keptSettled{settled}, waived, keptStampSeams{
			between: func(string) { hashed.Add(1) }, now: func() time.Time { return clock },
			sleep: sleep}); stampError != nil {
			test.Fatalf("the stamp, its refusal waived %t, doubted: %v", waived, stampError)
		}
		if waived {
			if len(waits) != 0 {
				test.Errorf("the stamp with its refusal waived asked to sleep %v", waits)
			}
			continue
		}
		if len(waits) != 1 || waits[0] <= 0 || waits[0] > keptRecentChange+keptRecentWaitMargin ||
			hashedBefore[0] != 0 || hashed.Load() != 1 {
			test.Errorf("the stamp with its refusal standing asked to sleep %v, having hashed %v files before, and "+
				"hashed %d in all, not once for at most %v before hashing its one file", waits, hashedBefore,
				hashed.Load(), keptRecentChange+keptRecentWaitMargin)
		}
	}
}

// With its recency refusal standing, a file the checkout wrote whose change time is made new after the wait and before
// its hash, its bytes and its modification time left as they are, is missed: the refusal is what holds it, so it is
// never stamped, keeping the time the checkout wrote, and the stamp doubts the tree, naming it.
func TestAFileChangedAfterTheStampsWaitIsMissed(test *testing.T) {
	test.Parallel()
	repository, _, reader := keptIndexRepository(test)
	same := filepath.Join(repository, "same.txt")
	writeFixtureFile(test, same, "sane\n")
	settled := keptStampSettled(test, reader, repository)
	written := statusOf(test, same)
	// The clock stands at the moment the checkout wrote the file and only the sleep moves it, so the stamp always asks
	// to sleep, however long the machine took to get there. The sleep is real too, so the change after it is stamped at
	// least as late as the clock then reads, and is recent by it.
	clock := time.Unix(written.changed.Unix())
	sleep := func(wait time.Duration) {
		time.Sleep(wait)
		clock = clock.Add(wait)
		// A mode set to the one it has changes nothing but the change time.
		if changeError := os.Chmod(same, 0o644); changeError != nil {
			test.Error(changeError)
		}
	}
	job := &integrateJobRun{tree: repository}
	stampError := job.stampMovedTrees("", []keptSettled{settled}, false, keptStampSeams{
		now: func() time.Time { return clock }, sleep: sleep})
	if want := "1 tracked file(s) differ from the merge's after its checkout: same.txt"; stampError == nil ||
		stampError.Error() != want {
		test.Errorf("the stamp of a tree whose same.txt changed after the wait said %v, not %q", stampError, want)
	}
	if after := statusOf(test, same); after.modified != written.modified {
		test.Errorf("same.txt, changed after the wait, was stamped: its time was %+v as the checkout wrote it, and is "+
			"%+v", written.modified, after.modified)
	}
}

// With its recency refusal standing, a change time among what the checkout wrote that is ahead of the stamp's clock is
// a doubt before anything is hashed or stamped, saying so, and the stamp never sleeps: the wait read off that clock
// would last the whole gap.
func TestAChangeTimeAheadOfTheStampsClockIsADoubt(test *testing.T) {
	test.Parallel()
	repository, _, reader := keptIndexRepository(test)
	same := filepath.Join(repository, "same.txt")
	writeFixtureFile(test, same, "sane\n")
	settled := keptStampSettled(test, reader, repository)
	written := statusOf(test, same)
	job := &integrateJobRun{tree: repository}
	behind := func() time.Time { return time.Now().Add(-time.Hour) }
	stampError := job.stampMovedTrees("", []keptSettled{settled}, false, keptStampSeams{now: behind,
		sleep: keptStampNoSleep(test)})
	if want := "the newest change time among the files its checkout wrote, "; stampError == nil ||
		!strings.HasPrefix(stampError.Error(), want) || !strings.Contains(stampError.Error(), " ahead of the clock") {
		test.Errorf("the stamp under a clock an hour behind said %v, not %q and ahead of the clock", stampError, want)
	}
	if after := statusOf(test, same); after.modified != written.modified {
		test.Errorf("same.txt was stamped under a clock behind its change time: %+v, then %+v", written.modified,
			after.modified)
	}
}

// The waiver is on only when the job's start is given, in the runner's one shape, UTC with nine digits of nanoseconds
// even at a round second, and the account read quiet since it; and the copy says which way it went, naming the start
// or the reason. A time in any shape the runner doesn't write is refused, however readable.
func TestTheStampsWaiverNeedsTheJobsStartAndAQuietAccount(test *testing.T) {
	test.Parallel()
	start := "2026-12-05T10:00:00.123456789Z"
	quiet := func(time.Time) (bool, string) { return true, "" }
	busy := func(time.Time) (bool, string) { return false, "process 7 (zsh) of the account started before" }
	for _, row := range []struct {
		started    string
		quietSince func(time.Time) (bool, string)
		waived     bool
		said       string
	}{
		{start, quiet, true, "waived, the account quiet since " + start},
		{start, busy, false, "waited the second: process 7 (zsh) of the account started before"},
		{"", quiet, false, "waited the second: " + jobStartedVariable + " is unset"},
		{"2026-12-05T10:00:00.000000000Z", quiet, true,
			"waived, the account quiet since 2026-12-05T10:00:00.000000000Z"},
		{"yesterday", quiet, false, "waited the second: " + jobStartedVariable + ` is "yesterday", not the runner's`},
		{"2026-12-05T10:00:00Z", quiet, false, "waited the second: " + jobStartedVariable +
			` is "2026-12-05T10:00:00Z"`},
		{"2026-12-05T10:00:00.123Z", quiet, false, "waited the second: " + jobStartedVariable +
			` is "2026-12-05T10:00:00.123Z"`},
		{"2026-12-05T10:00:00.000000000+00:00", quiet, false, "waited the second: " + jobStartedVariable +
			` is "2026-12-05T10:00:00.000000000+00:00"`},
	} {
		waiver := keptStampWaiverFor(row.started, row.quietSince)
		if waiver.waived != row.waived || !strings.HasPrefix(waiver.said, row.said) {
			test.Errorf("a start of %q reads as waived %t, saying %q, not waived %t saying %q", row.started,
				waiver.waived, waiver.said, row.waived, row.said)
		}
	}
}
