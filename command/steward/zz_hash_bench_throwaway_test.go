package main

import (
	"bufio"
	"compress/gzip"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// layShapedTree lays, under place, a tree of TypeScript's shape at its pin 4c947079: every blob's path, size and mode
// from testdata/zz_hash_bench_manifest.gz, its bytes generated from its path, and returns the tree and its listing as
// `git ls-tree -r -z` writes one, each blob's id computed here, so a box holding no TypeScript can run the bench.
func layShapedTree(test *testing.T, place string) (string, []byte) {
	test.Helper()
	opened, openError := os.Open(filepath.Join("testdata", "zz_hash_bench_manifest.gz"))
	if openError != nil {
		test.Fatal(openError)
	}
	defer opened.Close()
	unzipped, unzipError := gzip.NewReader(opened)
	if unzipError != nil {
		test.Fatal(unzipError)
	}
	tree := filepath.Join(place, "shaped")
	type laid struct{ mode, id, path string }
	entries := []laid{}
	scanner := bufio.NewScanner(unzipped)
	scanner.Buffer(make([]byte, 1<<20), 1<<20)
	for scanner.Scan() {
		mode, rest, _ := strings.Cut(scanner.Text(), " ")
		sizeText, path, _ := strings.Cut(rest, " ")
		size, sizeError := strconv.Atoi(sizeText)
		if sizeError != nil {
			test.Fatal(sizeError)
		}
		seed := []byte(path + "\n")
		contents := make([]byte, size)
		for index := range contents {
			contents[index] = seed[index%len(seed)]
		}
		file := filepath.Join(tree, filepath.FromSlash(path))
		if makeError := os.MkdirAll(filepath.Dir(file), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
		permission := os.FileMode(0o644)
		if mode == "100755" {
			permission = 0o755
		}
		if writeError := os.WriteFile(file, contents, permission); writeError != nil {
			test.Fatal(writeError)
		}
		entries = append(entries, laid{mode: mode, id: fmt.Sprintf("%x", gitBlobHash(contents)), path: path})
	}
	if scanError := scanner.Err(); scanError != nil {
		test.Fatal(scanError)
	}
	sort.Slice(entries, func(left, right int) bool { return entries[left].path < entries[right].path })
	var listing strings.Builder
	for _, entry := range entries {
		fmt.Fprintf(&listing, "%s blob %s\t%s\x00", entry.mode, entry.id, entry.path)
	}
	test.Logf("laid a tree of TypeScript's shape: %d files", len(entries))
	return tree, []byte(listing.String())
}

// TestZZHashBenchThrowaway is a throwaway on a throwaway branch, never for main (#qwm3wc2): the kept copy's proof pass
// (proveKeptEntries) over a copy of TypeScript's tree at its pin, six rounds, each round's wall, user and system time,
// and the files and bytes it proved. It reads its tree and listing from HASH_BENCH_TREE and HASH_BENCH_LISTING, which
// hash_bench_throwaway.sh lays, and skips without them.
func TestZZHashBenchThrowaway(test *testing.T) {
	tree := os.Getenv("HASH_BENCH_TREE")
	listing, readError := os.ReadFile(os.Getenv("HASH_BENCH_LISTING"))
	if os.Getenv("HASH_BENCH_SHAPED") != "" {
		tree, listing = layShapedTree(test, os.Getenv("HASH_BENCH_SHAPED"))
		readError = nil
	}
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
