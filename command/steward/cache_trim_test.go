//go:build darwin || linux

package main

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/testing/process_reading"
)

// trimWithin runs the case's trim in its environment with more beside it, ended after a minute, which a trim that waits
// for something reaches and one that doesn't never nears.
func (trimCase quietTrimCase) trimWithin(test *testing.T, more ...string) {
	test.Helper()
	bounded, cancel := context.WithTimeout(test.Context(), time.Minute)
	defer cancel()
	trim := exec.CommandContext(bounded, trimCase.wrapper, trimCacheVerb)
	trim.Env = append(append([]string{}, trimCase.environment...), more...)
	if output, trimError := trim.CombinedOutput(); trimError != nil {
		test.Fatalf("the trim ended %v (%v):\n%s", trimError, bounded.Err(), output)
	}
}

// With every token held the trim runs at once and takes none: a full pool is what fills the cache, so a trim that
// waited its turn there would let the disk fill while it waited (#ay04sty).
func TestTheCacheTrimRunsWithEveryTokenHeld(test *testing.T) {
	test.Parallel()
	pool := newQuietTrimCase(test)
	for range 2 {
		held, takeSlotError := takeSlot(pool.slots, 2, "a run already going")
		if takeSlotError != nil || held == nil {
			test.Fatalf("taking a token for the test: %v", takeSlotError)
		}
		defer held.release()
	}
	pool.trimWithin(test)
	if remaining := pool.size(test); remaining > 6*1024/4*3 {
		test.Errorf("with every token held the trim left %d bytes, over three quarters of the 6 KB cap", remaining)
	}
	if log := pool.log(test); strings.Count(log, "\n") != 1 || !strings.Contains(log, " trimmed from ") {
		test.Errorf("with every token held the trim logged:\n%s", log)
	}
	if line, readError := os.ReadFile(filepath.Join(pool.slots, cacheTrimLock)); readError != nil || len(line) != 0 {
		test.Errorf("a trim that ended left %q in its lock (%v), which the next to find it taken would read", line,
			readError)
	}
}

// A trim that finds another holding the lock removes nothing and says which holds it and for how long, in the log and
// in steward status, or that the lock is held when its line doesn't read. Silence there read as health for an hour.
func TestACacheTrimSaysWhoHoldsTheLock(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name  string
		write func(lock *os.File)
		want  string
	}{
		{name: "its line written", write: func(lock *os.File) {
			holdCacheTrimLock(lock, time.Now().Add(-48*time.Minute))
		}, want: "not looked at: another trim, process " + strconv.Itoa(os.Getpid()) +
			", has held the trim's lock since "},
		{name: "no line yet", write: func(*os.File) { /* As it is before a trim has written its own. */ },
			want: "not looked at: another trim holds the trim's lock, and its line in gocache-trim.lock doesn't say " +
				"since when"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			pool := newQuietTrimCase(test)
			lock, openError := os.OpenFile(filepath.Join(pool.slots, cacheTrimLock), os.O_CREATE|os.O_RDWR, 0o644)
			if openError != nil {
				test.Fatal(openError)
			}
			// Ignored: the test reads the lock through the trim, and its descriptor holds nothing left to write.
			defer lock.Close()
			if taken, lockError := tryLockFile(lock); lockError != nil || !taken {
				test.Fatalf("taking the trim's lock for the test: %t, %v", taken, lockError)
			}
			defer unlockFile(lock)
			row.write(lock)
			pool.trimWithin(test)
			if remaining := pool.size(test); remaining != 10*1024 {
				test.Errorf("a trim that found the lock taken left %d bytes of 10 KB", remaining)
			}
			log, status := pool.log(test), pool.run(test, "status")
			if !strings.Contains(log, row.want) || !strings.Contains(status, row.want) {
				test.Errorf("the log and the status don't both say %q:\n%s\n%s", row.want, log, status)
			}
			if row.name == "its line written" && !strings.Contains(log, ", 48m") {
				test.Errorf("the log doesn't say the lock was held 48 minutes:\n%s", log)
			}
		})
	}
}

// A window opened after the trim's first look at it, while the cache is found and measured, holds too: the trim looks
// again before it removes anything. The go it asks for the cache opens the window. That go also names the trim and
// waits while the test reads how nice it is: it runs beside a full pool, and so at the pool's niceness. The test reads
// it itself, since a job on a landing Mac can't start `ps`.
func TestAQuietWindowOpenedDuringTheTrimHoldsToo(test *testing.T) {
	test.Parallel()
	pool := newQuietTrimCase(test)
	tools := test.TempDir()
	named, read := filepath.Join(tools, "named"), filepath.Join(tools, "read")
	writeExecutableFixture(test, filepath.Join(tools, "go"), strings.NewReplacer("NAMED", named, "READ", read,
		"STEWARD", pool.wrapper, "CACHE", pool.cache).Replace(`#!/bin/sh
echo "$PPID" > 'NAMED.writing' && mv 'NAMED.writing' 'NAMED'
tries=0
while [ ! -e 'READ' ] && [ $tries -lt 300 ]; do sleep 0.1; tries=$((tries + 1)); done
'STEWARD' quiet on --for 10m "lint_rules' pairs" > /dev/null || exit 1
printf '%s\n\n' 'CACHE'
`))
	type reading struct {
		niceness  int
		readError error
	}
	readings := make(chan reading, 1)
	go func() {
		niceness, readError := nicenessNamedAt(test.Context(), named)
		readings <- reading{niceness, errors.Join(readError, os.WriteFile(read, nil, 0o644))}
	}()
	// Above the pool's own, which a run of these tests through the pool already has: no process lowers its own.
	const asked = testNiceness + 7
	pool.trimWithin(test, "PATH="+tools+string(filepath.ListSeparator)+os.Getenv("PATH"),
		nicenessVariable+"="+strconv.Itoa(asked))
	if remaining := pool.size(test); remaining != 10*1024 {
		test.Errorf("a window opened during the trim did not hold it: %d bytes left of 10 KB", remaining)
	}
	log := pool.log(test)
	if !strings.Contains(log, "cap, not trimmed: a quiet window holds until") ||
		!strings.Contains(log, "lint_rules' pairs") || strings.Contains(log, "not looked at") {
		test.Errorf("the trim's log doesn't say a window opened after its first look stopped it:\n%s", log)
	}
	if got := <-readings; got.readError != nil || got.niceness != asked {
		test.Errorf("the trim runs at niceness %d (%v), want the pool's, %d here", got.niceness, got.readError, asked)
	}
}

// nicenessNamedAt waits for the file at path to name a process, by its id, and reads that process's niceness.
func nicenessNamedAt(ended context.Context, path string) (int, error) {
	for {
		contents, readError := os.ReadFile(path)
		if readError == nil {
			id, parseError := strconv.Atoi(strings.TrimSpace(string(contents)))
			if parseError != nil {
				return 0, parseError
			}
			return process_reading.Niceness(id)
		}
		if !errors.Is(readError, fs.ErrNotExist) {
			return 0, readError
		}
		select {
		case <-ended.Done():
			return 0, ended.Err()
		case <-time.After(10 * time.Millisecond):
		}
	}
}
