package main

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// A temporary measurement for #qwm3wc2. On Shackler the hash part of a kept tree's move, git's refresh of a fresh
// index, takes about 2.7 s for cohere's 13,500 files and 7.1 s for TypeScript's 67,000, each on git's one thread, and
// the lever proposed is to hash in parallel ourselves. Only Shackler can say what that would take there, so each kept
// checkout is hashed once more, across every core, between its index part and its hash part, and the seconds said on a
// line of their own, never among the lay's parts, so the hash part stays comparable with past jobs. It writes nothing
// and decides nothing, a mismatch or a failure only counted or said, and it is removed or replaced once the numbers
// are read.

// keptHashCount is what a parallel hash of a checkout's files against its commit's blobs found: the blobs listed, how
// many of their files hashed to another id, how many couldn't be hashed, and the workers that hashed them.
type keptHashCount struct {
	files      int
	mismatched int
	unread     int
	workers    int
}

// keptBlob is one blob of the commit: its path in the checkout, from the checkout's root, and its id.
type keptBlob struct {
	path string
	id   string
}

// keptTreeParallelHash is the account line of a parallel hash of checkout's files against its commit, timed from the
// listing of its blobs, since a parallel hash in place of git's refresh would list them too.
func keptTreeParallelHash(checkout keptCheckout) string {
	started := time.Now()
	count, hashError := hashKeptFiles(checkout.place, checkout.commit)
	if hashError != nil {
		return fmt.Sprintf("kept tree %sparallel hash couldn't list its blobs: %v", checkout.label, hashError)
	}
	return fmt.Sprintf("kept tree %sparallel hash %s, %d files, %d mismatched, %d unread, %d workers", checkout.label,
		integrateJobSeconds(time.Since(started)), count.files, count.mismatched, count.unread, count.workers)
}

// hashKeptFiles hashes every file of commit's blobs at place across runtime.NumCPU() workers and counts the files whose
// bytes aren't their blob's and those it couldn't read. A symbolic link is passed over, as is a gitlink, which is no
// blob.
func hashKeptFiles(place string, commit string) (keptHashCount, error) {
	listing, listError := gitOutput(place, "ls-tree", "-r", "-z", "--full-tree", commit)
	if listError != nil {
		return keptHashCount{}, listError
	}
	blobs := []keptBlob{}
	for _, entry := range strings.Split(listing, "\x00") {
		header, path, found := strings.Cut(entry, "\t")
		fields := strings.Fields(header)
		if !found || len(fields) != 3 || fields[1] != "blob" || fields[0] == "120000" {
			continue
		}
		blobs = append(blobs, keptBlob{path: path, id: fields[2]})
	}
	count := keptHashCount{files: len(blobs), workers: runtime.NumCPU()}
	var next atomic.Int64
	tallies := make([]keptHashCount, count.workers)
	var hashing sync.WaitGroup
	for worker := range count.workers {
		hashing.Go(func() {
			buffer := make([]byte, 64*1024)
			for {
				index := int(next.Add(1) - 1)
				if index >= len(blobs) {
					return
				}
				matches, readError := keptFileMatches(filepath.Join(place, filepath.FromSlash(blobs[index].path)),
					blobs[index].id, buffer)
				switch {
				case readError != nil:
					tallies[worker].unread++
				case !matches:
					tallies[worker].mismatched++
				}
			}
		})
	}
	hashing.Wait()
	for _, tally := range tallies {
		count.mismatched += tally.mismatched
		count.unread += tally.unread
	}
	return count, nil
}

// keptFileMatches says whether the file at path hashes, as git hashes a blob, to id, reading it through buffer. What
// stands at path but a regular file is unread, never opened, so a pipe a test left there can't hold the hash.
func keptFileMatches(path string, id string, buffer []byte) (bool, error) {
	information, statError := os.Lstat(path)
	if statError != nil {
		return false, statError
	}
	if !information.Mode().IsRegular() {
		return false, fmt.Errorf("%s is no regular file", path)
	}
	file, openError := os.Open(path)
	if openError != nil {
		return false, openError
	}
	// Ignored: the file is only read.
	defer file.Close()
	hash := sha1.New()
	hash.Write([]byte("blob " + strconv.FormatInt(information.Size(), 10) + "\x00"))
	// Wrapped, so the copy reads through buffer rather than the file's own WriteTo, which allocates for every file.
	read, copyError := io.CopyBuffer(hash, struct{ io.Reader }{file}, buffer)
	if copyError != nil {
		return false, copyError
	}
	return read == information.Size() && hex.EncodeToString(hash.Sum(nil)) == id, nil
}
