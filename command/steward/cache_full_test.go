//go:build darwin || linux

package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A trim that can't bring the cache down, since all of it was used just now, leaves a note, and the next run says the
// cache is full and that a box can take the run. A commit gate says nothing, and neither does a run once a later trim
// has brought the cache down.
func TestARunSaysTheCacheIsFullOfRecentWork(test *testing.T) {
	test.Parallel()
	pool := newQuietTrimCase(test)
	const said = "a Loom box can run it"
	// Claimed, so no run here starts a look of its own beside the trims the test runs.
	if !claimCacheLook(pool.slots, time.Now()) {
		test.Fatal("the case's pool was looked at before the test began")
	}
	age := func(old time.Duration) {
		used := time.Now().Add(-old)
		entries, globError := filepath.Glob(filepath.Join(pool.cache, "*", "*-d"))
		if globError != nil || len(entries) != 10 {
			test.Fatalf("the case's cache holds %d entries, want 10: %v", len(entries), globError)
		}
		for _, entry := range entries {
			if changeTimesError := os.Chtimes(entry, used, used); changeTimesError != nil {
				test.Fatal(changeTimesError)
			}
		}
	}
	if output := pool.run(test, "exec", "--", pool.wrapper, "status"); strings.Contains(output, said) {
		test.Errorf("a run before any trim says the cache is full:\n%s", output)
	}

	age(0)
	pool.trimWithin(test)
	if remaining := pool.size(test); remaining != 10*1024 {
		test.Fatalf("a trim of entries used just now left %d bytes of 10 KB", remaining)
	}
	if output := pool.run(test, "exec", "--", pool.wrapper, "status"); strings.Count(output, said) != 1 {
		test.Errorf("a run after a trim that left the cache full doesn't say so once:\n%s", output)
	}
	if output := pool.run(test, "exec", "--gate", "--", pool.wrapper, "status"); strings.Contains(output, said) {
		test.Errorf("a commit gate says a box can run it:\n%s", output)
	}

	age(3 * time.Hour)
	pool.trimWithin(test)
	if output := pool.run(test, "exec", "--", pool.wrapper, "status"); strings.Contains(output, said) {
		test.Errorf("a run after a trim that brought the cache down still says it is full:\n%s", output)
	}
}

// The note is believed for cacheFullLifetime, only while it reads, and only of a cache left at seven eighths of its cap
// or more. A look under the cap takes it away once the cache is smaller than that, and never writes one. Each case
// gives its note an age and asks at one moment, so how long a case waits for its turn never decides what it reads.
func TestTheCacheFullNoteIsBelievedOnlyWhileItHolds(test *testing.T) {
	test.Parallel()
	const capBytes = 64 << 30
	const nearly = capBytes / 8 * cacheFullEighthsOfCap
	now := time.Now()
	atTheLine := func(directory string) { noteCacheAfterTrim(directory, nearly, capBytes) }
	for _, row := range []struct {
		name  string
		leave func(directory string)
		// age is how long before the run asks the note was written.
		age  time.Duration
		want string
	}{
		{name: "left at the line", leave: atTheLine, want: "holds 56.0 GB of work"},
		{name: "left under the line", leave: func(directory string) {
			noteCacheAfterTrim(directory, nearly-1, capBytes)
		}},
		{name: "a smaller look after", leave: func(directory string) {
			noteCacheAfterTrim(directory, nearly, capBytes)
			clearCacheFullNote(directory, nearly-1, capBytes)
		}},
		{name: "a look as large after", leave: func(directory string) {
			noteCacheAfterTrim(directory, nearly, capBytes)
			clearCacheFullNote(directory, nearly+1, capBytes)
		}, want: "holds 56.0 GB of work"},
		{name: "a large look alone", leave: func(directory string) {
			clearCacheFullNote(directory, capBytes, capBytes)
		}},
		{name: "as old as it may be", leave: atTheLine, age: cacheFullLifetime, want: "holds 56.0 GB of work"},
		{name: "too old", leave: atTheLine, age: cacheFullLifetime + time.Second},
		{name: "not a number", leave: func(directory string) {
			path := filepath.Join(directory, cacheFullNote)
			if writeError := os.WriteFile(path, []byte("full\n"), 0o644); writeError != nil {
				test.Error(writeError)
			}
		}},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			directory := test.TempDir()
			row.leave(directory)
			written := now.Add(-row.age)
			if timesError := os.Chtimes(filepath.Join(directory, cacheFullNote), written, written); timesError != nil &&
				!errors.Is(timesError, fs.ErrNotExist) {
				test.Fatal(timesError)
			}
			said := cacheFullSaid(directory, false, now)
			if (said == "") != (row.want == "") || !strings.Contains(said, row.want) {
				test.Errorf("a run says %q, want it to hold %q", said, row.want)
			}
		})
	}
}
