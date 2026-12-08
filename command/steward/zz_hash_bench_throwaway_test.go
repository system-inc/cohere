package main

import (
	"os"
	"syscall"
	"testing"
	"time"
)

// TestZZHashBenchThrowaway is a throwaway on a throwaway branch, never for main (#qwm3wc2): the kept copy's proof pass
// (proveKeptEntries) over a copy of TypeScript's tree at its pin, six rounds, each round's wall, user and system time,
// and the files and bytes it proved. It reads its tree and listing from HASH_BENCH_TREE and HASH_BENCH_LISTING, which
// hash_bench_throwaway.sh lays, and skips without them.
func TestZZHashBenchThrowaway(test *testing.T) {
	tree := os.Getenv("HASH_BENCH_TREE")
	listing, readError := os.ReadFile(os.Getenv("HASH_BENCH_LISTING"))
	if tree == "" || readError != nil {
		test.Skip("no bench tree")
	}
	for round := range 6 {
		entries, entriesError := keptIndexEntries(string(listing))
		if entriesError != nil {
			test.Fatal(entriesError)
		}
		root, rootError := os.OpenRoot(tree)
		if rootError != nil {
			test.Fatal(rootError)
		}
		var before, after syscall.Rusage
		if usageError := syscall.Getrusage(syscall.RUSAGE_SELF, &before); usageError != nil {
			test.Fatal(usageError)
		}
		started := time.Now()
		_, _, proofError := proveKeptEntries(root, entries, nil, func() time.Time { return time.Now().Add(time.Hour) })
		wall := time.Since(started)
		if usageError := syscall.Getrusage(syscall.RUSAGE_SELF, &after); usageError != nil {
			test.Fatal(usageError)
		}
		proven, bytes := 0, int64(0)
		for _, entry := range entries {
			if entry.proven {
				proven++
				bytes += entry.stat.size
			}
		}
		test.Logf("round %d wall %.3fs user %.2fs sys %.2fs proven %d of %d bytes %d (%v)", round, wall.Seconds(),
			time.Duration(syscall.TimevalToNsec(after.Utime)-syscall.TimevalToNsec(before.Utime)).Seconds(),
			time.Duration(syscall.TimevalToNsec(after.Stime)-syscall.TimevalToNsec(before.Stime)).Seconds(),
			proven, len(entries), bytes, proofError)
		if closeError := root.Close(); closeError != nil {
			test.Fatal(closeError)
		}
	}
}
